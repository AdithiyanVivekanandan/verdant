"""Dedicated TimescaleDB time-series storage integration with durable outbox reconciliation.

Supabase PostgreSQL remains the authoritative relational store for users,
farms, fields, crops, sensors, schedules, and decisions; high-volume
sensor telemetry is dual-written to the Docker TimescaleDB hypertable when
``TIMESCALE_URL`` is configured, with a durable ``telemetry_sync_outbox``
table in Supabase/PostgreSQL to guarantee zero lost writes on partial failures.
"""

from __future__ import annotations

from datetime import datetime, timezone
from typing import Any, Optional

from sqlalchemy import create_engine, text
from sqlalchemy.engine import Engine
from sqlalchemy.orm import Session

from app.core.config import settings
from app.models.platform import TelemetrySyncOutbox

_ts_engine: Optional[Engine] = None
_ts_initialized = False


def get_timescale_engine() -> Optional[Engine]:
    global _ts_engine
    if not settings.TIMESCALE_URL:
        return None
    if _ts_engine is None:
        _ts_engine = create_engine(settings.TIMESCALE_URL, pool_pre_ping=True, future=True)
    return _ts_engine


def ensure_hypertable() -> bool:
    global _ts_initialized
    if _ts_initialized:
        return True
    eng = get_timescale_engine()
    if eng is None:
        return False
    try:
        with eng.begin() as conn:
            conn.execute(text("""
                CREATE TABLE IF NOT EXISTS sensor_telemetry (
                    event_id VARCHAR(96) NOT NULL,
                    recorded_at TIMESTAMPTZ NOT NULL,
                    field_id INTEGER NOT NULL,
                    sensor_id INTEGER NULL,
                    moisture_percentage DOUBLE PRECISION NOT NULL,
                    soil_temperature DOUBLE PRECISION NULL,
                    source VARCHAR(32) NOT NULL DEFAULT 'iot_rest',
                    PRIMARY KEY (event_id, recorded_at)
                );
            """))
            conn.execute(text(
                "SELECT create_hypertable('sensor_telemetry', 'recorded_at', if_not_exists => TRUE);"
            ))
            conn.execute(text(
                "CREATE INDEX IF NOT EXISTS ix_sensor_telemetry_field_time ON sensor_telemetry (field_id, recorded_at DESC);"
            ))
            # Optional retention & compression policies (safe no-op if unsupported by license)
            conn.execute(text("""
                DO $$
                BEGIN
                    PERFORM add_retention_policy('sensor_telemetry', INTERVAL '365 days', if_not_exists => TRUE);
                EXCEPTION WHEN OTHERS THEN
                    NULL;
                END $$;
            """))
        _ts_initialized = True
        return True
    except Exception:
        return False


def write_telemetry_point(
    *,
    event_id: str,
    field_id: int,
    sensor_id: Optional[int],
    moisture_percentage: float,
    soil_temperature: Optional[float],
    recorded_at: datetime,
    source: str,
) -> tuple[bool, str]:
    if not ensure_hypertable():
        return False, "timescaledb_unavailable"
    eng = get_timescale_engine()
    if eng is None:
        return False, "timescaledb_not_configured"
    ts = recorded_at if recorded_at.tzinfo else recorded_at.replace(tzinfo=timezone.utc)
    try:
        with eng.begin() as conn:
            conn.execute(
                text("""
                    INSERT INTO sensor_telemetry (event_id, recorded_at, field_id, sensor_id, moisture_percentage, soil_temperature, source)
                    VALUES (:event_id, :recorded_at, :field_id, :sensor_id, :moisture_percentage, :soil_temperature, :source)
                    ON CONFLICT (event_id, recorded_at) DO NOTHING
                """),
                {
                    "event_id": event_id,
                    "recorded_at": ts,
                    "field_id": field_id,
                    "sensor_id": sensor_id,
                    "moisture_percentage": moisture_percentage,
                    "soil_temperature": soil_temperature,
                    "source": source,
                },
            )
        return True, ""
    except Exception as exc:
        return False, str(exc)[:200]


def dual_write_with_outbox(
    db: Session,
    *,
    event_id: str,
    reading_id: int,
    field_id: int,
    sensor_id: Optional[int],
    moisture_percentage: float,
    soil_temperature: Optional[float],
    recorded_at: datetime,
    source: str,
) -> str:
    """Attempt immediate TimescaleDB write; on failure, persist durable outbox entry."""
    ts = recorded_at if recorded_at.tzinfo else recorded_at.replace(tzinfo=timezone.utc)
    if settings.TIMESCALE_URL:
        ok, err = write_telemetry_point(
            event_id=event_id,
            field_id=field_id,
            sensor_id=sensor_id,
            moisture_percentage=moisture_percentage,
            soil_temperature=soil_temperature,
            recorded_at=ts,
            source=source,
        )
        if ok:
            return "synced"
    else:
        err = "timescaledb_not_configured"

    existing = db.query(TelemetrySyncOutbox).filter(TelemetrySyncOutbox.event_id == event_id).first()
    if existing is None:
        db.add(
            TelemetrySyncOutbox(
                event_id=event_id,
                reading_id=reading_id,
                field_id=field_id,
                payload_json={
                    "sensor_id": sensor_id,
                    "moisture_percentage": moisture_percentage,
                    "soil_temperature": soil_temperature,
                    "recorded_at": ts.isoformat(),
                    "source": source,
                },
                status="pending",
                attempts=1,
                last_error=err,
            )
        )
        db.commit()
    return "pending_outbox"


def reconcile_telemetry_outbox(db: Session, limit: int = 100) -> dict[str, int]:
    """Replay pending outbox entries to TimescaleDB idempotently."""
    pending = (
        db.query(TelemetrySyncOutbox)
        .filter(TelemetrySyncOutbox.status.in_(["pending", "failed"]))
        .order_by(TelemetrySyncOutbox.created_at.asc())
        .limit(limit)
        .all()
    )
    synced = 0
    failed = 0
    for row in pending:
        p = row.payload_json or {}
        rec_dt = datetime.fromisoformat(p["recorded_at"]) if p.get("recorded_at") else datetime.now(timezone.utc)
        ok, err = write_telemetry_point(
            event_id=row.event_id,
            field_id=row.field_id,
            sensor_id=p.get("sensor_id"),
            moisture_percentage=float(p.get("moisture_percentage", 0.0)),
            soil_temperature=p.get("soil_temperature"),
            recorded_at=rec_dt,
            source=str(p.get("source", "outbox")),
        )
        row.attempts += 1
        if ok:
            row.status = "synced"
            row.synced_at = datetime.now(timezone.utc)
            row.last_error = ""
            synced += 1
        else:
            row.status = "failed"
            row.last_error = err
            failed += 1
    db.commit()
    return {"processed": len(pending), "synced": synced, "failed": failed}


def timescale_health() -> dict[str, Any]:
    if not settings.TIMESCALE_URL:
        return {"configured": False, "status": "not_configured"}
    eng = get_timescale_engine()
    if eng is None:
        return {"configured": True, "status": "unavailable"}
    try:
        with eng.connect() as conn:
            conn.execute(text("SELECT 1"))
        return {"configured": True, "status": "connected", "hypertable_ready": _ts_initialized}
    except Exception as exc:
        return {"configured": True, "status": "unavailable", "detail": str(exc)[:120]}
