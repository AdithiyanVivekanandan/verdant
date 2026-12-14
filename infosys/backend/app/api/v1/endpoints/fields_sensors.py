"""1:1 Fields & Sensors endpoints matching infosys/api/internal/api/fields.go and sensors.go."""

from __future__ import annotations

from datetime import datetime, timezone
import hashlib
import hmac
import logging
import secrets
from typing import Optional

from fastapi import APIRouter, Depends, Header, HTTPException, Query, Request, status
from pydantic import BaseModel
from sqlalchemy import desc, text
from sqlalchemy.orm import Session

from app.api.deps import get_current_user
from app.core.database import get_db
from app.models import Field, NotificationAuditLog, Profile, Sensor, SensorReading, SensorReadingRaw
from app.services.timescale import reconcile_timescale_outbox, write_telemetry

fields_router = APIRouter()
sensors_router = APIRouter()


def _serialize_field(f: Field) -> dict:
    return {
        "id": f.id,
        "user_id": str(f.user_id),
        "field_name": f.field_name,
        "farmer_name": f.farmer_name,
        "location": f.location,
        "village": f.village,
        "district": f.district,
        "state": f.state,
        "latitude": f.latitude,
        "longitude": f.longitude,
        "area_acres": f.area_acres,
        "crop_type": f.crop_type,
        "soil_type": f.soil_type,
        "growth_stage": f.growth_stage,
        "sowing_date": f.sowing_date.isoformat() if f.sowing_date else None,
        "created_at": f.created_at.isoformat() if f.created_at else None,
        "updated_at": f.updated_at.isoformat() if f.updated_at else None,
    }


def _serialize_reading(r: SensorReading, field_name: Optional[str] = None, sensor_identifier: Optional[str] = None) -> dict:
    return {
        "id": r.id,
        "field_id": r.field_id,
        "sensor_id": r.sensor_id,
        "moisture_percentage": r.moisture_percentage,
        "soil_temperature": r.soil_temperature,
        "growth_stage": r.growth_stage,
        "source": r.source,
        "recorded_at": r.recorded_at.isoformat() if r.recorded_at else None,
        "ingested_at": r.ingested_at.isoformat() if r.ingested_at else None,
        "validation_status": r.validation_status,
        "field_name": field_name,
        "sensor_identifier": sensor_identifier,
    }


class FieldCreate(BaseModel):
    field_name: str
    farmer_name: Optional[str] = None
    location: str
    village: Optional[str] = None
    district: Optional[str] = None
    state: Optional[str] = None
    latitude: Optional[float] = None
    longitude: Optional[float] = None
    area_acres: float
    crop_type: str
    soil_type: str
    growth_stage: str
    sowing_date: Optional[datetime] = None


class FieldUpdate(BaseModel):
    field_name: Optional[str] = None
    farmer_name: Optional[str] = None
    location: Optional[str] = None
    village: Optional[str] = None
    district: Optional[str] = None
    state: Optional[str] = None
    latitude: Optional[float] = None
    longitude: Optional[float] = None
    area_acres: Optional[float] = None
    crop_type: Optional[str] = None
    soil_type: Optional[str] = None
    growth_stage: Optional[str] = None
    sowing_date: Optional[datetime] = None


class SensorCreate(BaseModel):
    sensor_identifier: str
    sensor_type: str = "capacitive"
    installation_date: Optional[datetime] = None


class ReadingCreate(BaseModel):
    field_id: int
    sensor_id: Optional[int] = None
    sensor_identifier: Optional[str] = None
    moisture_percentage: Optional[float] = None
    moisture: Optional[float] = None
    measurement_unit: str = "%"
    soil_temperature: Optional[float] = None
    growth_stage: Optional[str] = None
    crop_growth_stage: Optional[str] = None
    recorded_at: Optional[datetime] = None
    idempotency_key: Optional[str] = None


@fields_router.get("/")
@fields_router.get("", include_in_schema=False)
def list_fields(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    rows = db.query(Field).filter(Field.user_id == current_user.id).order_by(Field.id.asc()).all()
    return [_serialize_field(f) for f in rows]


@fields_router.post("/", status_code=status.HTTP_201_CREATED)
@fields_router.post("", status_code=status.HTTP_201_CREATED, include_in_schema=False)
def create_field(payload: FieldCreate, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    f = Field(
        user_id=current_user.id,
        field_name=payload.field_name,
        farmer_name=payload.farmer_name or current_user.full_name,
        location=payload.location,
        village=payload.village,
        district=payload.district,
        state=payload.state,
        latitude=payload.latitude,
        longitude=payload.longitude,
        area_acres=payload.area_acres,
        crop_type=payload.crop_type,
        soil_type=payload.soil_type,
        growth_stage=payload.growth_stage,
        sowing_date=payload.sowing_date,
    )
    db.add(f)
    db.commit()
    db.refresh(f)
    return _serialize_field(f)


@fields_router.get("/{field_id}")
def get_field(field_id: int, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    return _serialize_field(f)


@fields_router.put("/{field_id}")
def update_field(field_id: int, payload: FieldUpdate, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    for k, v in payload.model_dump(exclude_unset=True).items():
        setattr(f, k, v)
    db.commit()
    db.refresh(f)
    return _serialize_field(f)


@fields_router.delete("/{field_id}", status_code=status.HTTP_204_NO_CONTENT)
def delete_field(field_id: int, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    db.delete(f)
    db.commit()


@fields_router.get("/{field_id}/sensors")
def list_sensors(field_id: int, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    rows = db.query(Sensor).filter(Sensor.field_id == field_id).all()
    return [
        {
            "id": s.id,
            "field_id": s.field_id,
            "sensor_identifier": s.sensor_identifier,
            "sensor_type": s.sensor_type,
            "connection_status": s.connection_status,
            "last_seen_at": s.last_seen_at.isoformat() if s.last_seen_at else None,
            "calibration_offset": s.calibration_offset,
            "calibration_scale": s.calibration_scale,
            "created_at": s.created_at.isoformat() if s.created_at else None,
        }
        for s in rows
    ]


@fields_router.post("/{field_id}/sensors", status_code=status.HTTP_201_CREATED)
def add_sensor(field_id: int, payload: SensorCreate, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    s = Sensor(
        field_id=field_id,
        farmer_id=current_user.id,
        sensor_identifier=payload.sensor_identifier,
        sensor_type=payload.sensor_type,
        installation_date=payload.installation_date,
    )
    db.add(s)
    db.commit()
    db.refresh(s)
    return {"id": s.id, "field_id": s.field_id, "sensor_identifier": s.sensor_identifier, "sensor_type": s.sensor_type}


def _normalize_moisture_unit(raw_val: Optional[float], unit: str) -> Optional[float]:
    if raw_val is None:
        return None
    u = (unit or "%").strip().lower()
    if u in {"%", "pct", "percent"}:
        return float(raw_val)
    if u in {"ratio", "vwc", "fraction"}:
        return float(raw_val) * 100.0
    if u in {"cb", "kpa", "cbar"}:
        # Approximate tensiometer centibar/kPa (0..200) -> VWC % (65..10%)
        return round(max(5.0, min(85.0, 65.0 - float(raw_val) * 0.28)), 2)
    raise HTTPException(status_code=422, detail=f"Unsupported measurement_unit '{unit}'")


def _quarantine_invalid_reading(
    db: Session,
    *,
    farmer_id,
    field_id: int,
    sensor_identifier: str,
    raw_moisture: Optional[float],
    unit: str,
    source: str,
    reason: str,
) -> None:
    db.add(
        SensorReadingRaw(
            farmer_id=farmer_id,
            field_id=field_id,
            sensor_identifier=sensor_identifier,
            raw_moisture=raw_moisture,
            measurement_unit=unit,
            data_quality_status="quarantined",
            ingestion_source=source,
        )
    )
    db.add(
        NotificationAuditLog(
            actor_user_id=farmer_id,
            target_user_id=farmer_id,
            field_id=field_id,
            action="sensor_reading_quarantined",
            details_json={"sensor": sensor_identifier, "raw_moisture": raw_moisture, "unit": unit, "reason": reason},
        )
    )
    db.commit()


def _create_reading_impl(payload: ReadingCreate, source: str, db: Session, current_user: Profile) -> dict:
    f = db.query(Field).filter(Field.id == payload.field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")

    # Sensor-to-field ownership validation & identifier resolution
    resolved_sensor: Optional[Sensor] = None
    if payload.sensor_id is not None:
        resolved_sensor = db.query(Sensor).filter(Sensor.id == payload.sensor_id).first()
        if not resolved_sensor or resolved_sensor.field_id != f.id:
            raise HTTPException(status_code=403, detail="Sensor does not belong to target field")
    elif payload.sensor_identifier:
        resolved_sensor = (
            db.query(Sensor)
            .filter(Sensor.field_id == f.id, Sensor.sensor_identifier == payload.sensor_identifier)
            .first()
        )
        if not resolved_sensor:
            raise HTTPException(status_code=403, detail="Sensor identifier not registered to target field")

    raw_val = payload.moisture_percentage if payload.moisture_percentage is not None else payload.moisture
    moisture = _normalize_moisture_unit(raw_val, payload.measurement_unit)
    if moisture is None or moisture < 0 or moisture > 100:
        _quarantine_invalid_reading(
            db,
            farmer_id=current_user.id,
            field_id=f.id,
            sensor_identifier=payload.sensor_identifier or (resolved_sensor.sensor_identifier if resolved_sensor else ""),
            raw_moisture=raw_val,
            unit=payload.measurement_unit,
            source=source,
            reason="moisture_out_of_range_0_100",
        )
        raise HTTPException(status_code=422, detail="moisture_percentage must be between 0 and 100")

    if payload.soil_temperature is not None and (payload.soil_temperature < -10.0 or payload.soil_temperature > 65.0):
        _quarantine_invalid_reading(
            db,
            farmer_id=current_user.id,
            field_id=f.id,
            sensor_identifier=payload.sensor_identifier or (resolved_sensor.sensor_identifier if resolved_sensor else ""),
            raw_moisture=raw_val,
            unit=payload.measurement_unit,
            source=source,
            reason="soil_temperature_out_of_range_-10_65C",
        )
        raise HTTPException(status_code=422, detail="soil_temperature must be between -10°C and 65°C")

    if payload.idempotency_key:
        existing = db.query(SensorReading).filter(SensorReading.idempotency_key == payload.idempotency_key).first()
        if existing:
            return _serialize_reading(existing, field_name=f.field_name)

    ts = payload.recorded_at or datetime.now(timezone.utc)
    if ts.tzinfo is None:
        ts = ts.replace(tzinfo=timezone.utc)

    sensor_id = resolved_sensor.id if resolved_sensor else payload.sensor_id
    r = SensorReading(
        field_id=f.id,
        sensor_id=sensor_id,
        moisture_percentage=round(float(moisture), 2),
        soil_temperature=payload.soil_temperature,
        growth_stage=payload.growth_stage or payload.crop_growth_stage or f.growth_stage,
        source=source,
        recorded_at=ts,
        validation_status="valid",
        idempotency_key=payload.idempotency_key,
    )
    db.add(r)
    if resolved_sensor:
        resolved_sensor.last_seen_at = ts
        resolved_sensor.connection_status = "online"
    db.commit()
    db.refresh(r)

    write_telemetry(
        event_id=f"sr-{r.id}",
        field_id=f.id,
        sensor_id=r.sensor_id,
        moisture_percentage=r.moisture_percentage,
        soil_temperature=r.soil_temperature,
        recorded_at=r.recorded_at,
        source=source,
        db=db,
    )
    try:
        from app.services.alert_engine import evaluate_field_alerts
        from app.services.notification_orchestrator import route_alert_resolution_to_jobs, route_alert_to_jobs
        evaluate_field_alerts(
            db, f, on_alert_created=route_alert_to_jobs, on_alert_resolved=route_alert_resolution_to_jobs,
        )
    except Exception:
        db.rollback()
        logging.getLogger(__name__).exception("Alert routing failed after recording field telemetry")
    return _serialize_reading(r, field_name=f.field_name)


@sensors_router.post("/{sensor_id}/rotate-key")
def rotate_sensor_device_key(
    sensor_id: int,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    s = db.query(Sensor).filter(Sensor.id == sensor_id).first()
    if not s:
        raise HTTPException(status_code=404, detail="Sensor not found")
    f = db.query(Field).filter(Field.id == s.field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=403, detail="Not authorized for this sensor")
    raw_key = f"vd_{secrets.token_urlsafe(24)}"
    key_hash = hashlib.sha256(raw_key.encode("utf-8")).hexdigest()
    if db.bind and db.bind.dialect.name == "postgresql":
        db.execute(
            text("UPDATE sensors SET device_api_key_hash = :h WHERE id = :sid"),
            {"h": key_hash, "sid": s.id},
        )
        db.commit()
    return {"sensor_id": s.id, "device_api_key": raw_key}


@sensors_router.post("/device-ingest", status_code=status.HTTP_201_CREATED)
async def device_authenticated_ingest(
    request: Request,
    payload: ReadingCreate,
    x_device_key: Optional[str] = Header(None, alias="X-Device-Key"),
    x_device_signature: Optional[str] = Header(None, alias="X-Device-Signature"),
    db: Session = Depends(get_db),
):
    """Device-level API key / HMAC-SHA256 authenticated ingestion endpoint."""
    if not payload.sensor_identifier and payload.sensor_id is None:
        raise HTTPException(status_code=400, detail="sensor_identifier or sensor_id required")
    s = (
        db.query(Sensor).filter(Sensor.id == payload.sensor_id).first()
        if payload.sensor_id is not None
        else db.query(Sensor).filter(Sensor.sensor_identifier == payload.sensor_identifier, Sensor.field_id == payload.field_id).first()
    )
    if not s or s.field_id != payload.field_id:
        raise HTTPException(status_code=403, detail="Sensor does not belong to field")

    stored_hash = None
    if db.bind and db.bind.dialect.name == "postgresql":
        row = db.execute(text("SELECT device_api_key_hash FROM sensors WHERE id = :sid"), {"sid": s.id}).first()
        stored_hash = row[0] if row else None
    if not stored_hash:
        raise HTTPException(status_code=401, detail="Device API key not provisioned for sensor")

    authorized = False
    if x_device_key and hmac.compare_digest(hashlib.sha256(x_device_key.encode("utf-8")).hexdigest(), stored_hash):
        authorized = True
    elif x_device_signature:
        raw_body = await request.body()
        expected = hmac.new(stored_hash.encode("utf-8"), raw_body, hashlib.sha256).hexdigest()
        authorized = hmac.compare_digest(x_device_signature, expected)

    if not authorized:
        raise HTTPException(status_code=401, detail="Invalid device API key or HMAC signature")

    f = db.query(Field).filter(Field.id == s.field_id).first()
    owner = db.query(Profile).filter(Profile.id == f.user_id).first()
    return _create_reading_impl(payload, "iot_device", db, owner)


@sensors_router.post("/reconcile-timescale")
def trigger_timescale_reconciliation(
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    return reconcile_timescale_outbox(db)


@sensors_router.post("/", status_code=status.HTTP_201_CREATED)
@sensors_router.post("/readings", status_code=status.HTTP_201_CREATED)
def create_manual_reading(payload: ReadingCreate, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    return _create_reading_impl(payload, "manual", db, current_user)


@sensors_router.post("/ingest", status_code=status.HTTP_201_CREATED)
def ingest_rest(payload: ReadingCreate, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    return _create_reading_impl(payload, "iot_sensor", db, current_user)


@sensors_router.post("/mqtt", status_code=status.HTTP_201_CREATED)
def ingest_mqtt(payload: ReadingCreate, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    return _create_reading_impl(payload, "mqtt", db, current_user)


@sensors_router.get("/")
def list_readings(
    field_id: Optional[int] = Query(None),
    limit: int = Query(100, le=500),
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    fields = {f.id: f for f in db.query(Field).filter(Field.user_id == current_user.id).all()}
    if not fields:
        return []
    q = db.query(SensorReading).filter(SensorReading.field_id.in_(list(fields.keys())))
    if field_id is not None:
        if field_id not in fields:
            raise HTTPException(status_code=404, detail="Field not found")
        q = q.filter(SensorReading.field_id == field_id)
    rows = q.order_by(desc(SensorReading.recorded_at)).limit(limit).all()
    return [_serialize_reading(r, field_name=fields[r.field_id].field_name) for r in rows]


@sensors_router.get("/latest/{field_id}")
def latest_reading(field_id: int, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    r = db.query(SensorReading).filter(SensorReading.field_id == field_id).order_by(desc(SensorReading.recorded_at)).first()
    return _serialize_reading(r, field_name=f.field_name) if r else None
