from fastapi import APIRouter, Depends, HTTPException, Response, status
from sqlalchemy.exc import IntegrityError
from sqlalchemy.orm import Session
from typing import List, Optional
from datetime import datetime, timezone, timedelta
from uuid import UUID

from app.core.database import get_db
from app.api.deps import get_current_user
from pydantic import BaseModel, Field as PydanticField
from app.models.base import Profile, Sensor, SensorReading
from app.models.platform import SensorReadingRaw
from app.services.sensor_ingestion import ingest_sensor_reading, import_csv_readings
from app.crud import (
    create_reading,
    get_readings,
    get_latest_reading_for_field,
    get_sensor_for_field,
    get_field_by_id,
)
from app.schemas import SensorReadingCreate, SensorReadingOut

router = APIRouter()


@router.post("/", response_model=SensorReadingOut, status_code=status.HTTP_201_CREATED)
def submit_reading(
    reading_in: SensorReadingCreate,
    response: Response,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    # field must belong to user
    field = get_field_by_id(db, reading_in.field_id, current_user.id)
    if not field:
        raise HTTPException(status_code=404, detail="Field not found")

    # if sensor_id provided, verify it belongs to the field
    if reading_in.sensor_id is not None:
        sensor = get_sensor_for_field(db, reading_in.field_id, reading_in.sensor_id)
        if not sensor:
            raise HTTPException(
                status_code=400,
                detail="Sensor ID does not belong to the selected field",
            )

    # Manual entries through this endpoint are always labelled manual. A
    # separate ingestion path would be required to claim an IoT source.
    reading_in.source = "manual"

    # normalize recorded_at to UTC
    recorded_at = reading_in.recorded_at or datetime.now(timezone.utc)
    if recorded_at.tzinfo is None:
        recorded_at = recorded_at.replace(tzinfo=timezone.utc)
    if recorded_at > datetime.now(timezone.utc) + timedelta(minutes=10):
        raise HTTPException(
            status_code=400,
            detail="Recorded time is in the future. Check the date and time.",
        )
    reading_in.recorded_at = recorded_at

    if reading_in.idempotency_key:
        existing = (
            db.query(SensorReading)
            .filter(
                SensorReading.idempotency_key == reading_in.idempotency_key,
                SensorReading.field_id == reading_in.field_id,
            )
            .first()
        )
        if existing:
            response.status_code = status.HTTP_200_OK
            return existing

    try:
        reading = create_reading(db, reading_in)
    except IntegrityError:
        db.rollback()
        if reading_in.idempotency_key:
            existing = (
                db.query(SensorReading)
                .filter(SensorReading.idempotency_key == reading_in.idempotency_key)
                .first()
            )
            if existing:
                response.status_code = status.HTTP_200_OK
                return existing
        raise HTTPException(
            status_code=status.HTTP_409_CONFLICT,
            detail="This reading was already recorded.",
        )
    return reading


@router.get("/", response_model=List[SensorReadingOut])
def list_readings(
    field_id: Optional[int] = None,
    start_date: Optional[datetime] = None,
    end_date: Optional[datetime] = None,
    limit: int = 100,
    offset: int = 0,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    return get_readings(
        db,
        field_id=field_id,
        user_id=current_user.id,
        start_date=start_date,
        end_date=end_date,
        limit=limit,
        offset=offset,
    )


@router.get("/latest/{field_id}", response_model=Optional[SensorReadingOut])
def latest_reading(
    field_id: int,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    field = get_field_by_id(db, field_id, current_user.id)
    if not field:
        raise HTTPException(status_code=404, detail="Field not found")
    return get_latest_reading_for_field(db, field_id)


class TelemetryIngestRequest(BaseModel):
    field_id: int
    sensor_id: Optional[int] = None
    sensor_identifier: str = ""
    moisture: Optional[float] = None
    moisture_percentage: Optional[float] = None
    soil_temperature: Optional[float] = None
    ec: Optional[float] = None
    unit: str = "%"
    recorded_at: Optional[datetime] = None
    idempotency_key: Optional[str] = None
    growth_stage: Optional[str] = None


class CSVImportRequest(BaseModel):
    field_id: int
    csv_content: str


class SensorCalibrationUpdate(BaseModel):
    calibration_offset: float = 0.0
    calibration_scale: float = PydanticField(default=1.0, gt=0.0, le=5.0)
    measurement_unit: Optional[str] = None


@router.post("/readings", response_model=SensorReadingOut, status_code=status.HTTP_201_CREATED)
def submit_reading_alias(
    reading_in: SensorReadingCreate,
    response: Response,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    return submit_reading(reading_in, response, db, current_user)


@router.post("/ingest", status_code=status.HTTP_201_CREATED)
def ingest_telemetry(
    payload: TelemetryIngestRequest,
    response: Response,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    field = get_field_by_id(db, payload.field_id, current_user.id)
    if not field:
        raise HTTPException(status_code=404, detail="Field not found")
    val = payload.moisture if payload.moisture is not None else payload.moisture_percentage
    res = ingest_sensor_reading(
        db,
        user_id=current_user.id,
        field=field,
        raw_moisture=val,
        raw_temperature=payload.soil_temperature,
        raw_ec=payload.ec,
        measurement_unit=payload.unit,
        sensor_id=payload.sensor_id,
        sensor_identifier=payload.sensor_identifier,
        recorded_at=payload.recorded_at,
        ingestion_source="iot_rest",
        idempotency_key=payload.idempotency_key,
        growth_stage=payload.growth_stage,
    )
    if res.status == "rejected":
        raise HTTPException(status_code=422, detail=res.reason)
    if res.status == "duplicate":
        response.status_code = status.HTTP_200_OK
    return {
        "status": res.status,
        "reading_id": res.reading.id if res.reading else None,
        "raw_id": res.raw_id,
        "moisture_percentage": res.reading.moisture_percentage if res.reading else None,
        "is_stale_out_of_order": res.is_stale_out_of_order,
        "reason": res.reason,
    }


@router.post("/mqtt", status_code=status.HTTP_201_CREATED)
def ingest_mqtt(
    payload: TelemetryIngestRequest,
    response: Response,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    field = get_field_by_id(db, payload.field_id, current_user.id)
    if not field:
        raise HTTPException(status_code=404, detail="Field not found")
    val = payload.moisture if payload.moisture is not None else payload.moisture_percentage
    res = ingest_sensor_reading(
        db,
        user_id=current_user.id,
        field=field,
        raw_moisture=val,
        raw_temperature=payload.soil_temperature,
        raw_ec=payload.ec,
        measurement_unit=payload.unit,
        sensor_id=payload.sensor_id,
        sensor_identifier=payload.sensor_identifier,
        recorded_at=payload.recorded_at,
        ingestion_source="mqtt",
        idempotency_key=payload.idempotency_key,
        growth_stage=payload.growth_stage,
    )
    if res.status == "rejected":
        raise HTTPException(status_code=422, detail=res.reason)
    if res.status == "duplicate":
        response.status_code = status.HTTP_200_OK
    return {
        "status": res.status,
        "reading_id": res.reading.id if res.reading else None,
        "raw_id": res.raw_id,
        "moisture_percentage": res.reading.moisture_percentage if res.reading else None,
        "is_stale_out_of_order": res.is_stale_out_of_order,
    }


@router.post("/import-csv")
def import_csv(
    payload: CSVImportRequest,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    field = get_field_by_id(db, payload.field_id, current_user.id)
    if not field:
        raise HTTPException(status_code=404, detail="Field not found")
    return import_csv_readings(db, user_id=current_user.id, field=field, csv_text=payload.csv_content)


@router.get("/raw")
def list_raw_readings(
    field_id: Optional[int] = None,
    limit: int = 50,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    q = db.query(SensorReadingRaw).filter(SensorReadingRaw.farmer_id == current_user.id)
    if field_id is not None:
        q = q.filter(SensorReadingRaw.field_id == field_id)
    rows = q.order_by(SensorReadingRaw.server_recorded_at.desc()).limit(min(limit, 200)).all()
    return [
        {
            "id": r.id,
            "field_id": r.field_id,
            "sensor_identifier": r.sensor_identifier,
            "raw_moisture": r.raw_moisture,
            "raw_temperature": r.raw_temperature,
            "measurement_unit": r.measurement_unit,
            "data_quality_status": r.data_quality_status,
            "rejection_reason": r.rejection_reason,
            "ingestion_source": r.ingestion_source,
            "device_timestamp": r.device_timestamp.isoformat() if r.device_timestamp else None,
            "server_recorded_at": r.server_recorded_at.isoformat() if r.server_recorded_at else None,
        }
        for r in rows
    ]


@router.patch("/{sensor_id}/calibration")
def calibrate_sensor(
    sensor_id: int,
    payload: SensorCalibrationUpdate,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    sensor = db.query(Sensor).filter(Sensor.id == sensor_id).first()
    if not sensor:
        raise HTTPException(status_code=404, detail="Sensor not found")
    field = get_field_by_id(db, sensor.field_id, current_user.id)
    if not field:
        raise HTTPException(status_code=404, detail="Sensor not found")
    sensor.calibration_offset = payload.calibration_offset
    sensor.calibration_scale = payload.calibration_scale
    if payload.measurement_unit:
        sensor.measurement_unit = payload.measurement_unit
    sensor.calibrated_at = datetime.now(timezone.utc)
    db.commit()
    db.refresh(sensor)
    return {
        "id": sensor.id,
        "sensor_identifier": sensor.sensor_identifier,
        "calibration_offset": sensor.calibration_offset,
        "calibration_scale": sensor.calibration_scale,
        "measurement_unit": sensor.measurement_unit,
        "calibrated_at": sensor.calibrated_at.isoformat(),
    }
