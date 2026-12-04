"""Sensor ingestion, validation, calibration, deduplication, and out-of-order handling."""

from __future__ import annotations

import csv
import io
from dataclasses import dataclass
from datetime import datetime, timedelta, timezone
from typing import Any, Optional
from uuid import UUID

from sqlalchemy import desc
from sqlalchemy.orm import Session

from app.models.base import Field, Sensor, SensorReading
from app.models.platform import SensorReadingRaw
from app.services.realtime import event_bus


@dataclass
class IngestionResult:
    status: str  # "accepted" | "duplicate" | "rejected"
    reading: Optional[SensorReading] = None
    raw_id: Optional[int] = None
    reason: str = ""
    is_stale_out_of_order: bool = False


def normalize_moisture_unit(value: float, unit: str) -> tuple[Optional[float], str]:
    """Convert supported moisture units to volumetric % (0-100)."""
    u = (unit or "%").strip().lower()
    if u in {"%", "pct", "percent", "vwc"}:
        if 0.0 <= value <= 100.0:
            return round(value, 3), ""
        return None, f"Moisture percentage {value} out of physical bounds [0, 100]"
    if u in {"fraction", "ratio", "m3/m3"}:
        pct = value * 100.0
        if 0.0 <= pct <= 100.0:
            return round(pct, 3), ""
        return None, f"Volumetric fraction {value} out of physical bounds [0, 1]"
    if u in {"kpa", "cb", "centibar"}:
        # Tensiometer suction (0 kPa = saturated ~55%, 100 kPa = dry ~10%)
        if 0.0 <= value <= 200.0:
            pct = max(5.0, min(60.0, 55.0 - (value * 0.42)))
            return round(pct, 3), ""
        return None, f"Suction reading {value} {unit} out of bounds [0, 200]"
    return None, f"Unsupported measurement unit: {unit}"


def ingest_sensor_reading(
    db: Session,
    *,
    user_id: UUID,
    field: Field,
    raw_moisture: Optional[float],
    raw_temperature: Optional[float] = None,
    raw_ec: Optional[float] = None,
    measurement_unit: str = "%",
    sensor_id: Optional[int] = None,
    sensor_identifier: str = "",
    recorded_at: Optional[datetime] = None,
    ingestion_source: str = "rest",
    idempotency_key: Optional[str] = None,
    growth_stage: Optional[str] = None,
) -> IngestionResult:
    now = datetime.now(timezone.utc)
    ts = recorded_at or now
    if ts.tzinfo is None:
        ts = ts.replace(tzinfo=timezone.utc)

    # Resolve sensor if identifier provided
    sensor: Optional[Sensor] = None
    if sensor_id is not None:
        sensor = db.query(Sensor).filter(Sensor.id == sensor_id, Sensor.field_id == field.id).first()
    elif sensor_identifier:
        sensor = (
            db.query(Sensor)
            .filter(Sensor.sensor_identifier == sensor_identifier, Sensor.field_id == field.id)
            .first()
        )

    # Deduplication check
    if idempotency_key:
        existing = (
            db.query(SensorReading)
            .filter(SensorReading.idempotency_key == idempotency_key, SensorReading.field_id == field.id)
            .first()
        )
        if existing is not None:
            return IngestionResult(status="duplicate", reading=existing, reason="Duplicate idempotency key")

    # Validate timestamp (reject far future > 10m or absurdly old > 5 years)
    rejection_reason = ""
    if ts > now + timedelta(minutes=10):
        rejection_reason = "Device timestamp is in the future (>10m)"
    elif ts < now - timedelta(days=365 * 5):
        rejection_reason = "Device timestamp is older than 5 years"
    elif raw_moisture is None:
        rejection_reason = "Missing moisture value"
    elif raw_temperature is not None and (raw_temperature < -30.0 or raw_temperature > 70.0):
        rejection_reason = f"Soil temperature {raw_temperature}C out of physical range [-30, 70]"

    calibrated_pct: Optional[float] = None
    if not rejection_reason and raw_moisture is not None:
        norm_pct, unit_err = normalize_moisture_unit(float(raw_moisture), measurement_unit)
        if unit_err:
            rejection_reason = unit_err
        else:
            scale = sensor.calibration_scale if sensor else 1.0
            offset = sensor.calibration_offset if sensor else 0.0
            calibrated = (norm_pct * scale) + offset
            calibrated_pct = round(max(0.0, min(100.0, calibrated)), 3)

    quality_status = "rejected" if rejection_reason else "valid"

    # Always write raw audit record
    raw_row = SensorReadingRaw(
        farmer_id=user_id,
        field_id=field.id,
        sensor_id=sensor.id if sensor else None,
        sensor_identifier=sensor.sensor_identifier if sensor else sensor_identifier,
        raw_moisture=raw_moisture,
        raw_temperature=raw_temperature,
        raw_ec=raw_ec,
        measurement_unit=measurement_unit,
        data_quality_status=quality_status,
        rejection_reason=rejection_reason,
        ingestion_source=ingestion_source,
        idempotency_key=idempotency_key,
        device_timestamp=ts,
        server_recorded_at=now,
    )
    db.add(raw_row)

    if rejection_reason:
        db.commit()
        return IngestionResult(status="rejected", raw_id=raw_row.id, reason=rejection_reason)

    # Duplicate timestamp check for same sensor
    if sensor is not None:
        dup_ts = (
            db.query(SensorReading)
            .filter(
                SensorReading.field_id == field.id,
                SensorReading.sensor_id == sensor.id,
                SensorReading.recorded_at == ts,
            )
            .first()
        )
        if dup_ts is not None:
            raw_row.data_quality_status = "duplicate"
            db.commit()
            return IngestionResult(status="duplicate", reading=dup_ts, raw_id=raw_row.id, reason="Duplicate sensor timestamp")

    # Out-of-order check: compare against latest valid reading for this field
    latest_valid = (
        db.query(SensorReading)
        .filter(SensorReading.field_id == field.id, SensorReading.validation_status == "valid")
        .order_by(desc(SensorReading.recorded_at))
        .first()
    )
    is_out_of_order = False
    if latest_valid is not None:
        latest_ts = latest_valid.recorded_at
        if latest_ts.tzinfo is None:
            latest_ts = latest_ts.replace(tzinfo=timezone.utc)
        if ts < latest_ts:
            is_out_of_order = True

    reading = SensorReading(
        field_id=field.id,
        sensor_id=sensor.id if sensor else None,
        moisture_percentage=calibrated_pct,
        soil_temperature=raw_temperature,
        growth_stage=growth_stage or field.growth_stage,
        source=ingestion_source,
        recorded_at=ts,
        ingested_at=now,
        validation_status="valid",
        idempotency_key=idempotency_key,
    )
    db.add(reading)

    if sensor is not None:
        last_seen = sensor.last_seen_at
        if last_seen is not None and last_seen.tzinfo is None:
            last_seen = last_seen.replace(tzinfo=timezone.utc)
        if last_seen is None or ts >= last_seen:
            sensor.last_seen_at = ts
            sensor.connection_status = "online"

    db.commit()
    db.refresh(reading)

    # Dual-write to TimescaleDB hypertable with durable outbox fallback
    try:
        from app.services.timescale import dual_write_with_outbox

        dual_write_with_outbox(
            db,
            event_id=f"sr-{reading.id}",
            reading_id=reading.id,
            field_id=field.id,
            sensor_id=sensor.id if sensor else None,
            moisture_percentage=reading.moisture_percentage,
            soil_temperature=reading.soil_temperature,
            recorded_at=reading.recorded_at,
            source=ingestion_source,
        )
    except Exception:
        pass

    # Only recalculate affected field & notify frontend if reading is NOT stale out-of-order
    if not is_out_of_order:
        try:
            from app.services.farm_intelligence import recompute_field_intelligence

            snapshot = recompute_field_intelligence(db, field, trigger_reason=f"sensor_{ingestion_source}")
            event_bus.publish(
                str(user_id),
                "field_reading_updated",
                {
                    "field_id": field.id,
                    "field_name": field.field_name,
                    "moisture_percentage": reading.moisture_percentage,
                    "recorded_at": reading.recorded_at.isoformat(),
                    "status_code": snapshot.status_code if snapshot else "unknown",
                    "decision_label": snapshot.decision_label if snapshot else "",
                },
                field_id=field.id,
                idempotency_key=f"reading:{reading.id}",
            )
        except Exception:
            # Never fail ingestion if downstream intelligence refresh hits a transient issue
            pass

    return IngestionResult(
        status="accepted",
        reading=reading,
        raw_id=raw_row.id,
        is_stale_out_of_order=is_out_of_order,
    )


def import_csv_readings(
    db: Session,
    *,
    user_id: UUID,
    field: Field,
    csv_text: str,
) -> dict[str, Any]:
    reader = csv.DictReader(io.StringIO(csv_text))
    accepted = 0
    duplicates = 0
    rejected = 0
    errors: list[str] = []

    for idx, row in enumerate(reader, start=1):
        try:
            raw_m = row.get("moisture_percentage") or row.get("moisture") or row.get("raw_moisture")
            moisture_val = float(raw_m) if raw_m not in (None, "") else None
            raw_t = row.get("soil_temperature") or row.get("temperature")
            temp_val = float(raw_t) if raw_t not in (None, "") else None
            ts_str = row.get("recorded_at") or row.get("timestamp")
            ts_val = datetime.fromisoformat(ts_str.replace("Z", "+00:00")) if ts_str else None
            res = ingest_sensor_reading(
                db,
                user_id=user_id,
                field=field,
                raw_moisture=moisture_val,
                raw_temperature=temp_val,
                measurement_unit=row.get("unit", "%"),
                sensor_identifier=row.get("sensor_identifier", ""),
                recorded_at=ts_val,
                ingestion_source="csv_import",
                idempotency_key=row.get("idempotency_key") or None,
            )
            if res.status == "accepted":
                accepted += 1
            elif res.status == "duplicate":
                duplicates += 1
            else:
                rejected += 1
                errors.append(f"Row {idx}: {res.reason}")
        except Exception as exc:
            rejected += 1
            errors.append(f"Row {idx}: {exc}")

    return {
        "accepted": accepted,
        "duplicates": duplicates,
        "rejected": rejected,
        "errors": errors[:20],
    }
