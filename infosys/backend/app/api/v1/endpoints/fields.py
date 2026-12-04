from fastapi import APIRouter, Depends, HTTPException, status
from sqlalchemy.exc import IntegrityError
from sqlalchemy.orm import Session
from typing import List, Optional
from uuid import UUID
from pydantic import BaseModel

from app.core.database import get_db
from app.api.deps import get_current_user
from app.models.base import Profile
from app.models.platform import SoilAnalysis, CropCycle
from app.crud import (
    get_fields_by_user,
    get_field_by_id,
    create_field,
    update_field,
    delete_field,
    get_sensor_for_field,
    create_sensor,
    get_sensors_for_field,
)
from app.schemas import (
    FieldCreate, FieldUpdate, FieldOut, SensorCreate, SensorOut,
)

router = APIRouter()


@router.post("/", response_model=FieldOut, status_code=status.HTTP_201_CREATED)
def create_field_endpoint(
    field_in: FieldCreate,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    field = create_field(db, field_in, current_user.id)
    return field


@router.get("/", response_model=List[FieldOut])
def list_fields(
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    return get_fields_by_user(db, current_user.id)


@router.get("/{field_id}", response_model=FieldOut)
def get_field(
    field_id: int,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    field = get_field_by_id(db, field_id, current_user.id)
    if not field:
        raise HTTPException(status_code=404, detail="Field not found")
    return field


@router.put("/{field_id}", response_model=FieldOut)
def update_field_endpoint(
    field_id: int,
    field_in: FieldUpdate,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    field = get_field_by_id(db, field_id, current_user.id)
    if not field:
        raise HTTPException(status_code=404, detail="Field not found")
    return update_field(db, field, field_in)


@router.delete("/{field_id}", status_code=status.HTTP_204_NO_CONTENT)
def delete_field_endpoint(
    field_id: int,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    field = get_field_by_id(db, field_id, current_user.id)
    if not field:
        raise HTTPException(status_code=404, detail="Field not found")
    delete_field(db, field)
    return None


@router.get("/{field_id}/sensors", response_model=List[SensorOut])
def list_sensors(
    field_id: int,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    field = get_field_by_id(db, field_id, current_user.id)
    if not field:
        raise HTTPException(status_code=404, detail="Field not found")
    return get_sensors_for_field(db, field_id)


@router.post("/{field_id}/sensors", response_model=SensorOut, status_code=status.HTTP_201_CREATED)
def add_sensor(
    field_id: int,
    sensor_in: SensorCreate,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    field = get_field_by_id(db, field_id, current_user.id)
    if not field:
        raise HTTPException(status_code=404, detail="Field not found")

    existing = next(
        (s for s in get_sensors_for_field(db, field_id)
         if s.sensor_identifier == sensor_in.sensor_identifier),
        None,
    )
    if existing:
        raise HTTPException(
            status_code=status.HTTP_409_CONFLICT,
            detail="This sensor is already attached to the field.",
        )
    try:
        return create_sensor(db, field_id, sensor_in)
    except IntegrityError:
        db.rollback()
        raise HTTPException(
            status_code=status.HTTP_409_CONFLICT,
            detail="This sensor is already attached to the field.",
        )


@router.get("/{field_id}/sensors/health")
def field_sensors_health(
    field_id: int,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    from datetime import datetime, timezone
    field = get_field_by_id(db, field_id, current_user.id)
    if not field:
        raise HTTPException(status_code=404, detail="Field not found")
    sensors = get_sensors_for_field(db, field_id)
    now = datetime.now(timezone.utc)
    result = []
    for s in sensors:
        last_seen = s.last_seen_at
        if last_seen is not None and last_seen.tzinfo is None:
            last_seen = last_seen.replace(tzinfo=timezone.utc)
        age_min = round((now - last_seen).total_seconds() / 60.0, 1) if last_seen else None
        if age_min is None:
            health = "unknown"
        elif age_min <= (s.expected_interval_minutes or 60) * 1.5:
            health = "online"
        elif age_min <= (s.offline_after_minutes or 180):
            health = "delayed"
        else:
            health = "offline"
        result.append({
            "id": s.id,
            "sensor_identifier": s.sensor_identifier,
            "sensor_type": s.sensor_type,
            "connection_status": health,
            "last_seen_at": last_seen.isoformat() if last_seen else None,
            "age_minutes": age_min,
            "calibration_offset": s.calibration_offset,
            "calibration_scale": s.calibration_scale,
            "measurement_unit": s.measurement_unit,
        })
    return {"field_id": field_id, "sensors": result}


class SoilAnalysisCreate(BaseModel):
    ph: Optional[float] = None
    ec_ds_m: Optional[float] = None
    organic_carbon_pct: Optional[float] = None
    nitrogen_kg_ha: Optional[float] = None
    phosphorus_kg_ha: Optional[float] = None
    potassium_kg_ha: Optional[float] = None
    soil_texture: str = ""
    lab_name: str = ""


class CropCycleCreate(BaseModel):
    crop_type: str
    variety: str = ""
    season: str = "kharif"
    sowing_date: str
    current_stage: str = "initial"
    notes: str = ""


@router.get("/{field_id}/soil-analyses")
def list_soil_analyses(
    field_id: int,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    field = get_field_by_id(db, field_id, current_user.id)
    if not field:
        raise HTTPException(status_code=404, detail="Field not found")
    rows = db.query(SoilAnalysis).filter(SoilAnalysis.field_id == field_id).order_by(SoilAnalysis.sampled_at.desc()).all()
    return [
        {
            "id": str(r.id),
            "ph": r.ph,
            "ec_ds_m": r.ec_ds_m,
            "organic_carbon_pct": r.organic_carbon_pct,
            "nitrogen_kg_ha": r.nitrogen_kg_ha,
            "phosphorus_kg_ha": r.phosphorus_kg_ha,
            "potassium_kg_ha": r.potassium_kg_ha,
            "soil_texture": r.soil_texture,
            "lab_name": r.lab_name,
            "sampled_at": r.sampled_at.isoformat(),
        }
        for r in rows
    ]


@router.post("/{field_id}/soil-analyses", status_code=status.HTTP_201_CREATED)
def create_soil_analysis(
    field_id: int,
    payload: SoilAnalysisCreate,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    field = get_field_by_id(db, field_id, current_user.id)
    if not field:
        raise HTTPException(status_code=404, detail="Field not found")
    row = SoilAnalysis(user_id=current_user.id, field_id=field_id, **payload.model_dump())
    db.add(row)
    db.commit()
    db.refresh(row)
    return {"id": str(row.id), "field_id": field_id, "ph": row.ph}


@router.get("/{field_id}/crop-cycles")
def list_crop_cycles(
    field_id: int,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    field = get_field_by_id(db, field_id, current_user.id)
    if not field:
        raise HTTPException(status_code=404, detail="Field not found")
    rows = db.query(CropCycle).filter(CropCycle.field_id == field_id).order_by(CropCycle.sowing_date.desc()).all()
    return [
        {
            "id": str(r.id),
            "crop_type": r.crop_type,
            "variety": r.variety,
            "season": r.season,
            "sowing_date": r.sowing_date.isoformat(),
            "current_stage": r.current_stage,
            "status": r.status,
        }
        for r in rows
    ]


@router.post("/{field_id}/crop-cycles", status_code=status.HTTP_201_CREATED)
def create_crop_cycle(
    field_id: int,
    payload: CropCycleCreate,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    from datetime import date
    field = get_field_by_id(db, field_id, current_user.id)
    if not field:
        raise HTTPException(status_code=404, detail="Field not found")
    row = CropCycle(
        user_id=current_user.id,
        field_id=field_id,
        crop_type=payload.crop_type,
        variety=payload.variety,
        season=payload.season,
        sowing_date=date.fromisoformat(payload.sowing_date),
        current_stage=payload.current_stage,
        notes=payload.notes,
    )
    db.add(row)
    db.commit()
    db.refresh(row)
    return {"id": str(row.id), "crop_type": row.crop_type, "status": row.status}
