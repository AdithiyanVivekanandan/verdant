"""TimescaleDB telemetry writer, retention/compression policies, durable outbox & health check."""

from __future__ import annotations

from datetime import datetime, timezone
from typing import Any, Optional

from sqlalchemy import create_engine, text
from sqlalchemy.engine import Engine
from sqlalchemy.orm import Session

from app.core.config import settings

_ts_engine: Optional[Engine] = None
_ts_ready = False


def get_ts_engine() -> Optional[Engine]:
    global _ts_engine
    if not settings.TIMESCALE_URL:
        return None
    if _ts_engine is None:
        _ts_engine = create_engine(settings.TIMESCALE_URL, pool_pre_ping=True, future=True)
    return _ts_engine


def _ensure_hypertable_and_policies(conn) -> None:
    global _ts_ready
    if _ts_ready:
        return
    conn.execute(text("""
        CREATE TABLE IF NOT EXISTS sensor_telemetry (
            event_id VARCHAR(96) NOT NULL,
            recorded_at TIMESTAMPTZ NOT NULL,
            field_id INTEGER NOT NULL,
            sensor_id INTEGER NULL,
            moisture_percentage DOUBLE PRECISION NOT NULL,
            soil_temperature DOUBLE PRECISION NULL,
            source VARCHAR(32) NOT NULL DEFAULT 'rest',
            PRIMARY KEY (event_id, recorded_at)
        );
    """))
    conn.execute(text("SELECT create_hypertable('sensor_telemetry', 'recorded_at', if_not_exists => TRUE);"))
    try:
        conn.execute(text("""
            ALTER TABLE sensor_telemetry SET (
                timescaledb.compress,
                timescaledb.compress_segmentby = 'field_id'
            );
        """))
        conn.execute(text("SELECT add_compression_policy('sensor_telemetry', INTERVAL '7 days', if_not_exists => TRUE);"))
    except Exception:
        pass
    try:
        conn.execute(text("SELECT add_retention_policy('sensor_telemetry', INTERVAL '180 days', if_not_exists => TRUE);"))
    except Exception:
        pass
    _ts_ready = True


def write_telemetry(
    *,
    event_id: str,
    field_id: int,
    sensor_id: Optional[int],
    moisture_percentage: float,
    soil_temperature: Optional[float],
    recorded_at: datetime,
    source: str,
    db: Optional[Session] = None,
) -> bool:
    eng = get_ts_engine()
    ts = recorded_at if recorded_at.tzinfo else recorded_at.replace(tzinfo=timezone.utc)
    ok = False
    err_msg = ""
    if eng is not None:
        try:
            with eng.begin() as conn:
                _ensure_hypertable_and_policies(conn)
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
            ok = True
        except Exception as exc:
            err_msg = str(exc)[:250]

    # Durable outbox record on PostgreSQL if write failed
    if not ok and db is not None and db.bind and db.bind.dialect.name == "postgresql":
        try:
            db.execute(
                text("""
                    INSERT INTO timescale_outbox (event_id, field_id, sensor_id, moisture_percentage, soil_temperature, recorded_at, source, status, attempt_count, last_error)
                    VALUES (:event_id, :field_id, :sensor_id, :moisture_percentage, :soil_temperature, :recorded_at, :source, 'pending', 1, :err)
                    ON CONFLICT (event_id) DO NOTHING
                """),
                {
                    "event_id": event_id,
                    "field_id": field_id,
                    "sensor_id": sensor_id,
                    "moisture_percentage": moisture_percentage,
                    "soil_temperature": soil_temperature,
                    "recorded_at": ts,
                    "source": source,
                    "err": err_msg or "timescaledb_unavailable",
                },
            )
            db.commit()
        except Exception:
            db.rollback()
    return ok


def reconcile_timescale_outbox(db: Session, *, limit: int = 50) -> dict[str, int]:
    """Retry pending TimescaleDB dual-write outbox rows."""
    if not (db.bind and db.bind.dialect.name == "postgresql"):
        return {"attempted": 0, "synced": 0}
    rows = db.execute(
        text("SELECT id, event_id, field_id, sensor_id, moisture_percentage, soil_temperature, recorded_at, source FROM timescale_outbox WHERE status = 'pending' ORDER BY created_at ASC LIMIT :lim"),
        {"lim": limit},
    ).mappings().all()
    synced = 0
    for r in rows:
        ok = write_telemetry(
            event_id=r["event_id"],
            field_id=r["field_id"],
            sensor_id=r["sensor_id"],
            moisture_percentage=r["moisture_percentage"],
            soil_temperature=r["soil_temperature"],
            recorded_at=r["recorded_at"],
            source=r["source"],
        )
        if ok:
            db.execute(
                text("UPDATE timescale_outbox SET status = 'synced', synced_at = NOW(), attempt_count = attempt_count + 1 WHERE id = :id"),
                {"id": r["id"]},
            )
            synced += 1
        else:
            db.execute(
                text("UPDATE timescale_outbox SET attempt_count = attempt_count + 1 WHERE id = :id"),
                {"id": r["id"]},
            )
    if rows:
        db.commit()
    return {"attempted": len(rows), "synced": synced}


def timescale_health() -> dict[str, Any]:
    if not settings.TIMESCALE_URL:
        return {"configured": False, "status": "not_configured"}
    eng = get_ts_engine()
    if eng is None:
        return {"configured": True, "status": "unavailable"}
    try:
        with eng.begin() as conn:
            _ensure_hypertable_and_policies(conn)
            conn.execute(text("SELECT 1"))
        return {"configured": True, "status": "connected", "policies": ["compression_7d", "retention_180d"]}
    except Exception as exc:
        return {"configured": True, "status": "unavailable", "detail": str(exc)[:120]}
