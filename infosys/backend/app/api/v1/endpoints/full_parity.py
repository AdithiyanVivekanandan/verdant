"""Complete 1:1 parity endpoints for all remaining Go Fiber routes."""

from __future__ import annotations

import csv
import io
import sys
import uuid
from datetime import date, datetime, timedelta, timezone
from pathlib import Path
from typing import Literal, Optional
from uuid import UUID

import httpx
from fastapi import APIRouter, Depends, File, Form, HTTPException, UploadFile, status
from pydantic import BaseModel, Field as InputField
from sqlalchemy import desc
from sqlalchemy.orm import Session
from starlette.concurrency import run_in_threadpool

from app.api.deps import get_current_user
from app.core.config import settings
from app.core.database import get_db
from app.models import (
    AIAuditLog,
    Conversation,
    CropCycle,
    FarmerBriefPreference,
    FarmerFeedbackOutcome,
    FarmerIrrigationPreference,
    FarmerMemory,
    FarmTask,
    Field,
    FieldIrrigationSettings,
    IrrigationPrediction,
    IrrigationSchedule,
    KnowledgeRecord,
    KnowledgeSource,
    Message,
    ModelOpsAudit,
    Profile,
    Sensor,
    SensorReading,
    SensorReadingRaw,
    SoilAnalysis,
    ToolConfirmation,
    VisionDiagnosis,
    WeatherForecastSnapshot,
    WeatherRecord,
)
from app.services.agronomy import (
    compute_crop_growth_stage,
    crop_thresholds,
    evaluate_soil_ph,
    predict_next_best_crops,
)
from app.services.farm_evidence import crop_financial_estimate
from app.services.hydraulics import compute_irrigation_hydraulics
from app.services.irrigation_guidance import save_optimizer_schedule
from app.services.weather_context import get_live_weather_context
from app.services.ml_alert_bridge import field_inference_inputs, registered_inference_model

parity_router = APIRouter()


# --- Sensors Health, CSV Import, Raw, Calibration ---
@parity_router.get("/fields/{field_id}/sensors/health")
def field_sensors_health(field_id: int, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    sensors = db.query(Sensor).filter(Sensor.field_id == field_id).all()
    now = datetime.now(timezone.utc)
    items = []
    for s in sensors:
        ls = s.last_seen_at
        if ls and ls.tzinfo is None:
            ls = ls.replace(tzinfo=timezone.utc)
        age = round((now - ls).total_seconds() / 60.0, 1) if ls else None
        items.append({
            "id": s.id,
            "sensor_identifier": s.sensor_identifier,
            "sensor_type": s.sensor_type,
            "connection_status": "online" if (age is not None and age <= 120) else ("delayed" if age is not None else "unknown"),
            "last_seen_at": ls.isoformat() if ls else None,
            "calibration_offset": s.calibration_offset,
            "calibration_scale": s.calibration_scale,
        })
    return {"field_id": field_id, "sensors": items}


class CSVImportBody(BaseModel):
    field_id: int
    csv_content: str


@parity_router.post("/sensors/import-csv")
def import_csv_readings(payload: CSVImportBody, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    f = db.query(Field).filter(Field.id == payload.field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    reader = csv.DictReader(io.StringIO(payload.csv_content))
    imported = 0
    for row in reader:
        val = row.get("moisture_percentage") or row.get("moisture")
        if val is None:
            continue
        m = float(val)
        if 0 <= m <= 100:
            db.add(SensorReading(field_id=f.id, moisture_percentage=m, source="csv_import", recorded_at=datetime.now(timezone.utc), validation_status="valid"))
            imported += 1
    db.commit()
    return {"accepted": imported}


@parity_router.get("/sensors/raw")
def list_raw_readings(field_id: Optional[int] = None, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    q = db.query(SensorReadingRaw).filter(SensorReadingRaw.farmer_id == current_user.id)
    if field_id is not None:
        q = q.filter(SensorReadingRaw.field_id == field_id)
    rows = q.order_by(desc(SensorReadingRaw.server_recorded_at)).limit(50).all()
    return [{"id": r.id, "field_id": r.field_id, "raw_moisture": r.raw_moisture, "data_quality_status": r.data_quality_status} for r in rows]


class CalibrationBody(BaseModel):
    calibration_offset: float = 0.0
    calibration_scale: float = 1.0


@parity_router.patch("/sensors/{sensor_id}/calibration")
def calibrate_sensor(sensor_id: int, payload: CalibrationBody, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    s = db.query(Sensor).filter(Sensor.id == sensor_id).first()
    if not s:
        raise HTTPException(status_code=404, detail="Sensor not found")
    f = db.query(Field).filter(Field.id == s.field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Sensor not found")
    s.calibration_offset = payload.calibration_offset
    s.calibration_scale = payload.calibration_scale
    s.calibrated_at = datetime.now(timezone.utc)
    db.commit()
    return {"id": s.id, "calibration_offset": s.calibration_offset, "calibration_scale": s.calibration_scale}


# --- Weather Snapshots ---
@parity_router.get("/weather/snapshots/{field_id}")
def weather_snapshots(field_id: int, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    rows = db.query(WeatherForecastSnapshot).filter(WeatherForecastSnapshot.field_id == field_id).order_by(desc(WeatherForecastSnapshot.fetched_at)).limit(10).all()
    return [{"id": r.id, "provider": r.provider, "expected_rain_mm": r.expected_rain_mm, "fetched_at": r.fetched_at.isoformat()} for r in rows]


# --- Brief Preferences PUT ---
class BriefPrefBody(BaseModel):
    timezone: str = "Asia/Kolkata"
    morning_brief_time: str = "06:30"
    evening_brief_enabled: bool = True
    detail_level: str = "concise"


@parity_router.put("/brief/preferences")
def put_brief_prefs(payload: BriefPrefBody, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    p = db.query(FarmerBriefPreference).filter(FarmerBriefPreference.user_id == current_user.id).first()
    if not p:
        p = FarmerBriefPreference(user_id=current_user.id)
        db.add(p)
    p.timezone = payload.timezone
    p.morning_brief_time = payload.morning_brief_time
    p.evening_brief_enabled = payload.evening_brief_enabled
    p.detail_level = payload.detail_level
    db.commit()
    return payload.model_dump()


# --- Irrigation ML Schedule, History, Settings, Preferences ---
@parity_router.post("/irrigation/ml/schedule/{field_id}")
async def ml_schedule_field(field_id: int, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    now = datetime.now(timezone.utc)
    prepared = field_inference_inputs(db, f, now)
    if not prepared:
        return {"field_id": f.id, "action": "unavailable",
                "reason": "A supported crop, recent soil moisture and current weather and forecast are required."}
    inputs, _ = prepared
    w_ctx = get_live_weather_context(db, f.id, now=now)
    age_h = inputs["data_age_hours"]
    if current_user.daily_water_budget_litres is None:
        return {"field_id": f.id, "action": "unavailable", "reason": "Configure a daily water budget first."}
    budget_litres = float(current_user.daily_water_budget_litres)
    hyd_cfg = _load_hydraulics_cfg(db, current_user.id, f.id)
    hyd = compute_irrigation_hydraulics(
        area_acres=f.area_acres,
        irrigation_method=hyd_cfg["irrigation_method"],
        pipe_diameter_mm=float(hyd_cfg["pipe_diameter_mm"]),
        distance_from_motor_m=float(hyd_cfg["distance_from_motor_m"]),
        motor_hp=float(hyd_cfg["motor_hp"]),
        target_depth_mm=4.0,
    )

    try:
        async with httpx.AsyncClient(timeout=5) as client:
            resp = await client.post(
                f"{settings.ML_SERVICE_URL.rstrip('/')}/api/v1/irrigation/schedule",
                headers={"Authorization": f"Bearer {settings.ML_SERVICE_TOKEN}"},
                json={**inputs, "daily_water_budget_litres": budget_litres, "flow_rate_lpm": hyd["effective_flow_lpm"]},
            )
            if resp.status_code == 200:
                d = resp.json()
                if not registered_inference_model(d, inputs["crop_type"]):
                    return {"field_id": f.id, "action": "unavailable", "reason": "Serving model is unapproved or does not support this crop."}
                opt = d.get("optimized_schedule")
                if not opt:
                    raise HTTPException(status_code=502, detail="ML service returned no optimizer decision")
                if opt.get("action") == "irrigate" and opt.get("recommended_litres", 0) > 0:
                    save_optimizer_schedule(db, f, now, opt, inputs, d["model_version"])
                return {
                    "field_id": f.id,
                    "model_name": d["model_name"],
                    "model_version": d["model_version"],
                    "action": opt["action"],
                    "recommended_irrigation_mm": opt["recommended_irrigation_mm"],
                    "recommended_litres": opt["recommended_litres"],
                    "duration_minutes": opt["duration_minutes"],
                    "recommended_window": opt["recommended_window"],
                    "reason": opt.get("summary") or opt.get("reason", ""),
                    "constraints_applied": opt.get("constraints_applied", []),
                    "weather_context": w_ctx,
                    "sensor_age_hours": age_h,
                    "optimized_schedule": opt,
                }
    except HTTPException:
        raise
    except Exception:
        pass

    return {"field_id": f.id, "action": "unavailable", "reason": "An approved ML optimizer decision is unavailable.",
            "weather_context": w_ctx, "sensor_age_hours": age_h}


@parity_router.get("/irrigation/predictions/{field_id}/history")
def prediction_history(field_id: int, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    rows = db.query(IrrigationPrediction).filter(IrrigationPrediction.field_id == field_id).order_by(desc(IrrigationPrediction.predicted_at)).limit(20).all()
    return [{"id": r.id, "predicted_moisture_pct": r.predicted_moisture, "recommended_litres": r.estimated_volume_litres, "model_name": r.model_name, "predicted_at": r.predicted_at.isoformat()} for r in rows]


@parity_router.get("/irrigation/schedule")
def list_schedules(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    rows = db.query(IrrigationSchedule).filter(IrrigationSchedule.user_id == current_user.id).order_by(desc(IrrigationSchedule.scheduled_date)).limit(50).all()
    return [{"id": s.id, "field_id": s.field_id, "scheduled_date": s.scheduled_date.isoformat(), "status": s.status, "estimated_volume_litres": s.estimated_volume_litres, "reason": s.reason} for s in rows]


class SchedulePatchBody(BaseModel):
    status: Optional[str] = None
    estimated_volume_litres: Optional[float] = None


@parity_router.patch("/irrigation/schedule/{schedule_id}")
def patch_schedule(schedule_id: int, payload: SchedulePatchBody, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    s = db.query(IrrigationSchedule).filter(IrrigationSchedule.id == schedule_id, IrrigationSchedule.user_id == current_user.id).first()
    if not s:
        raise HTTPException(status_code=404, detail="Schedule not found")
    for k, v in payload.model_dump(exclude_none=True).items():
        setattr(s, k, v)
    db.commit()
    return {"id": s.id, "status": s.status}


class CompleteScheduleBody(BaseModel):
    actual_volume_litres: Optional[float] = None
    actual_duration_minutes: Optional[float] = None


@parity_router.post("/irrigation/schedule/{schedule_id}/complete")
def complete_schedule(schedule_id: int, payload: CompleteScheduleBody, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    s = db.query(IrrigationSchedule).filter(IrrigationSchedule.id == schedule_id, IrrigationSchedule.user_id == current_user.id).first()
    if not s:
        raise HTTPException(status_code=404, detail="Schedule not found")
    s.status = "completed"
    s.completed_at = datetime.now(timezone.utc)
    s.actual_volume_litres = payload.actual_volume_litres
    s.actual_duration_minutes = payload.actual_duration_minutes
    db.commit()
    return {"id": s.id, "status": s.status}


class FieldSettingsBody(BaseModel):
    application_method: str = "drip"
    application_rate_litres_per_min: Optional[float] = None
    efficiency_percent: float = 85.0
    water_source: str = "borewell"


@parity_router.get("/irrigation/fields/{field_id}/settings")
def get_field_settings(field_id: int, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    st = db.query(FieldIrrigationSettings).filter(FieldIrrigationSettings.field_id == field_id).first()
    if not st:
        return FieldSettingsBody().model_dump()
    return {"application_method": st.application_method, "application_rate_litres_per_min": st.application_rate_litres_per_min, "efficiency_percent": st.efficiency_percent, "water_source": st.water_source}


@parity_router.put("/irrigation/fields/{field_id}/settings")
def put_field_settings(field_id: int, payload: FieldSettingsBody, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    st = db.query(FieldIrrigationSettings).filter(FieldIrrigationSettings.field_id == field_id).first()
    if not st:
        st = FieldIrrigationSettings(field_id=field_id)
        db.add(st)
    for k, v in payload.model_dump().items():
        setattr(st, k, v)
    db.commit()
    return payload.model_dump()


class IrrigationPrefsBody(BaseModel):
    max_daily_litres: Optional[float] = None
    auto_schedule_enabled: bool = True


@parity_router.get("/irrigation/preferences")
def get_irrigation_prefs(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    try:
        from sqlalchemy import text
        row = db.execute(
            text("SELECT * FROM farmer_irrigation_preferences WHERE user_id = :uid LIMIT 1"),
            {"uid": str(current_user.id)},
        ).mappings().first()
        if row:
            return dict(row)
    except Exception:
        db.rollback()
    return IrrigationPrefsBody().model_dump()


@parity_router.put("/irrigation/preferences")
def put_irrigation_prefs(payload: IrrigationPrefsBody, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    p = db.query(FarmerIrrigationPreference).filter(FarmerIrrigationPreference.user_id == current_user.id).first()
    if not p:
        p = FarmerIrrigationPreference(user_id=current_user.id)
        db.add(p)
    p.max_daily_litres = payload.max_daily_litres
    p.auto_schedule_enabled = payload.auto_schedule_enabled
    db.commit()
    return payload.model_dump()


# --- Conversations, Memory, Knowledge, Tasks, Agent ---
class ConvCreate(BaseModel):
    title: str = "Farm conversation"
    language: str = "en"


@parity_router.post("/conversations/", status_code=status.HTTP_201_CREATED)
def create_conversation(payload: ConvCreate, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    c = Conversation(user_id=current_user.id, title=payload.title, language=payload.language)
    db.add(c)
    db.commit()
    db.refresh(c)
    return {"id": str(c.id), "title": c.title, "language": c.language}


@parity_router.get("/conversations/{conv_id}")
def get_conversation(conv_id: UUID, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    c = db.query(Conversation).filter(Conversation.id == conv_id, Conversation.user_id == current_user.id).first()
    if not c:
        raise HTTPException(status_code=404, detail="Conversation not found")
    msgs = db.query(Message).filter(Message.conversation_id == c.id).order_by(Message.created_at.asc()).all()
    return {"id": str(c.id), "title": c.title, "messages": [{"id": str(m.id), "role": m.role, "content": m.content} for m in msgs]}


@parity_router.delete("/conversations/{conv_id}", status_code=status.HTTP_204_NO_CONTENT)
def delete_conversation(conv_id: UUID, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    c = db.query(Conversation).filter(Conversation.id == conv_id, Conversation.user_id == current_user.id).first()
    if not c:
        raise HTTPException(status_code=404, detail="Conversation not found")
    db.delete(c)
    db.commit()


@parity_router.get("/memory/")
def list_memory(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    rows = db.query(FarmerMemory).filter(FarmerMemory.user_id == current_user.id).all()
    return [{"id": str(m.id), "memory_key": m.memory_key, "memory_value": m.memory_value} for m in rows]


class MemoryBody(BaseModel):
    memory_key: str
    memory_value: str
    field_id: Optional[int] = None


@parity_router.post("/memory/")
def upsert_memory(payload: MemoryBody, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    m = FarmerMemory(user_id=current_user.id, **payload.model_dump())
    db.add(m)
    db.commit()
    return {"id": str(m.id), "memory_key": m.memory_key, "memory_value": m.memory_value}


class KnowledgeSearch(BaseModel):
    query: str
    limit: int = 5


@parity_router.post("/knowledge/search")
def search_knowledge(payload: KnowledgeSearch, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    term = f"%{payload.query}%"
    rows = db.query(KnowledgeRecord).filter((KnowledgeRecord.title.ilike(term)) | (KnowledgeRecord.summary.ilike(term))).limit(payload.limit).all()
    return [{"id": str(r.id), "title": r.title, "summary": r.summary, "crop": r.crop} for r in rows]


@parity_router.get("/knowledge/sources")
def knowledge_sources(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    rows = db.query(KnowledgeSource).filter(KnowledgeSource.active == True).all()  # noqa: E712
    return [{"id": str(s.id), "source_org": s.source_org, "title": s.title} for s in rows]


class TaskBody(BaseModel):
    title: str
    description: str = ""
    field_id: Optional[int] = None
    priority: str = "medium"


@parity_router.get("/tasks/")
@parity_router.get("/tasks", include_in_schema=False)
def list_tasks(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    rows = db.query(FarmTask).filter(FarmTask.user_id == current_user.id).order_by(desc(FarmTask.created_at)).all()
    return [{"id": str(t.id), "title": t.title, "status": t.status, "priority": t.priority} for t in rows]


@parity_router.post("/tasks/", status_code=status.HTTP_201_CREATED)
@parity_router.post("/tasks", status_code=status.HTTP_201_CREATED, include_in_schema=False)
def create_task(payload: TaskBody, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    if payload.field_id is not None and not db.query(Field.id).filter(
        Field.id == payload.field_id, Field.user_id == current_user.id
    ).first():
        raise HTTPException(status_code=404, detail="Field not found")
    t = FarmTask(user_id=current_user.id, **payload.model_dump())
    db.add(t)
    db.commit()
    return {"id": str(t.id), "title": t.title, "status": t.status}


@parity_router.get("/agent/confirmations")
def agent_confirmations(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    try:
        from sqlalchemy import text
        rows = db.execute(
            text("SELECT id::text, tool_name, status FROM tool_confirmations WHERE user_id = :uid ORDER BY created_at DESC LIMIT 50"),
            {"uid": str(current_user.id)},
        ).mappings().all()
        return [dict(r) for r in rows]
    except Exception:
        db.rollback()
        return []


@parity_router.get("/agent/audit")
def agent_audit(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    rows = db.query(AIAuditLog).filter(AIAuditLog.user_id == current_user.id).order_by(desc(AIAuditLog.created_at)).limit(50).all()
    return [{"id": r.id, "action_type": r.action_type, "provider": r.provider, "created_at": r.created_at.isoformat()} for r in rows]


# --- Soil Lab, Crop Cycles, Agronomy Planner, Vision Diagnose, Ops, Voice ---
class SoilBody(BaseModel):
    ph: Optional[float] = None
    ec_ds_m: Optional[float] = None
    nitrogen_kg_ha: Optional[float] = None
    phosphorus_kg_ha: Optional[float] = None
    potassium_kg_ha: Optional[float] = None


@parity_router.get("/fields/{field_id}/soil-analyses")
def list_soil(field_id: int, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    if not db.query(Field.id).filter(Field.id == field_id, Field.user_id == current_user.id).first():
        raise HTTPException(status_code=404, detail="Field not found")
    rows = db.query(SoilAnalysis).filter(SoilAnalysis.field_id == field_id, SoilAnalysis.user_id == current_user.id).all()
    return [{"id": str(r.id), "ph": r.ph, "nitrogen_kg_ha": r.n_kg_ha} for r in rows]


@parity_router.post("/fields/{field_id}/soil-analyses", status_code=status.HTTP_201_CREATED)
def create_soil(field_id: int, payload: SoilBody, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    if not db.query(Field.id).filter(Field.id == field_id, Field.user_id == current_user.id).first():
        raise HTTPException(status_code=404, detail="Field not found")
    r = SoilAnalysis(
        user_id=current_user.id,
        field_id=field_id,
        ph=payload.ph,
        ec_ds_m=payload.ec_ds_m,
        n_kg_ha=payload.nitrogen_kg_ha,
        p_kg_ha=payload.phosphorus_kg_ha,
        k_kg_ha=payload.potassium_kg_ha,
    )
    db.add(r)
    db.commit()
    return {"id": str(r.id), "ph": r.ph}


class CropCycleBody(BaseModel):
    crop_type: str = InputField(min_length=1, max_length=64)
    variety: str = InputField(default="", max_length=64)
    season: str = InputField(default="kharif", max_length=32)
    sowing_date: date
    current_stage: str = InputField(default="initial", min_length=1, max_length=32)


def _crop_cycle_data(cycle: CropCycle, field: Field) -> dict:
    return {"id": str(cycle.id), "crop_type": cycle.crop_type, "variety": cycle.variety,
            "season": cycle.season, "sowing_date": cycle.sowing_date, "current_stage": cycle.current_stage,
            "status": cycle.status, "estimate": crop_financial_estimate(cycle, field.area_acres)}


@parity_router.get("/fields/{field_id}/crop-cycles")
def list_cycles(field_id: int, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    field = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if field is None:
        raise HTTPException(status_code=404, detail="Field not found")
    rows = db.query(CropCycle).filter(CropCycle.field_id == field_id, CropCycle.user_id == current_user.id).order_by(
        CropCycle.sowing_date.desc(), CropCycle.created_at.desc()
    ).all()
    return [_crop_cycle_data(row, field) for row in rows]


@parity_router.post("/fields/{field_id}/crop-cycles", status_code=status.HTTP_201_CREATED)
def create_cycle(field_id: int, payload: CropCycleBody, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    field = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).with_for_update().first()
    if field is None:
        raise HTTPException(status_code=404, detail="Field not found")
    if db.query(CropCycle.id).filter(CropCycle.field_id == field_id, CropCycle.user_id == current_user.id,
                                     CropCycle.status == "active").first():
        raise HTTPException(status_code=409, detail="Close the active crop cycle before recording a new one.")
    cycle = CropCycle(user_id=current_user.id, field_id=field_id, **payload.model_dump())
    db.add(cycle)
    db.commit()
    return _crop_cycle_data(cycle, field)


class CropCyclePatch(BaseModel):
    current_stage: str | None = InputField(default=None, min_length=1, max_length=32)
    status: Literal["completed", "harvested"] | None = None


@parity_router.patch("/fields/{field_id}/crop-cycles/{cycle_id}")
def update_cycle(field_id: int, cycle_id: UUID, payload: CropCyclePatch, db: Session = Depends(get_db),
                 current_user: Profile = Depends(get_current_user)):
    row = db.query(CropCycle, Field).join(Field, Field.id == CropCycle.field_id).filter(
        Field.id == field_id, Field.user_id == current_user.id,
        CropCycle.id == cycle_id, CropCycle.user_id == current_user.id,
    ).with_for_update().first()
    if row is None:
        raise HTTPException(status_code=404, detail="Crop cycle not found")
    cycle, field = row
    if payload.current_stage is not None:
        cycle.current_stage = payload.current_stage
    if payload.status is not None:
        cycle.status = "harvested"
    db.commit()
    return _crop_cycle_data(cycle, field)


class CropEstimateBody(BaseModel):
    expected_harvest_date: date | None = None
    marketable_yield_kg_per_acre: float | None = InputField(None, ge=0, allow_inf_nan=False)
    selling_price_inr_per_kg: float | None = InputField(None, ge=0, allow_inf_nan=False)
    production_cost_inr: float | None = InputField(None, ge=0, allow_inf_nan=False)
    estimate_source: str = InputField(min_length=1, max_length=256, pattern=r"\S")


@parity_router.put("/fields/{field_id}/crop-cycles/{cycle_id}/estimate")
def put_crop_estimate(field_id: int, cycle_id: UUID, payload: CropEstimateBody,
                      db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    row = db.query(CropCycle, Field).join(Field, Field.id == CropCycle.field_id).filter(
        Field.id == field_id, Field.user_id == current_user.id,
        CropCycle.id == cycle_id, CropCycle.user_id == current_user.id,
    ).first()
    if row is None:
        raise HTTPException(status_code=404, detail="Crop cycle not found")
    cycle, field = row
    if payload.expected_harvest_date and payload.expected_harvest_date < cycle.sowing_date:
        raise HTTPException(status_code=422, detail="Expected harvest date must be on or after sowing")
    for key, value in payload.model_dump().items():
        setattr(cycle, key, value)
    db.commit()
    return crop_financial_estimate(cycle, field.area_acres)


class VisionBody(BaseModel):
    field_id: Optional[int] = None
    crop_type: str = "Tomato"
    symptoms: str = ""


def _run_vision_analyzer(image_bytes: bytes, crop_type: str) -> dict:
    for candidate in [
        Path("/app/services/vision"),
        Path(__file__).resolve().parents[5] / "services" / "vision",
    ]:
        if not (candidate / "analyze.py").exists():
            continue
        if str(candidate) not in sys.path:
            sys.path.insert(0, str(candidate))
        try:
            from analyze import _load_trained_model, analyze_image
            if _load_trained_model() is None:
                break
            result = analyze_image(image_bytes, crop_hint=crop_type)
        except (ImportError, OSError, ValueError, RuntimeError):
            break
        if result.get("error") or result.get("insufficient_evidence", True):
            raise HTTPException(status_code=422, detail=result.get("advisory_summary") or result.get("error"))
        provider = result["assessment_source"]
        return {
            "label": result["primary_issue"], "confidence": result["confidence"] if provider == "efficientnet_b0" else None,
            "severity": result["severity"], "recommendations": [result["advisory_summary"]],
            "provider": provider, "quality": {"passed": result["quality_passed"], "issues": result["quality_issues"]},
            "morphology": result["telemetry"], "model_evaluated": result["model_evaluated"],
            "assessment_score": result["confidence"] if provider == "leaf_morphology" else None,
        }
    raise HTTPException(status_code=503, detail="Trained plant pathology inference is unavailable.")


@parity_router.post("/vision/diagnose")
def vision_diagnose(payload: VisionBody, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    if payload.field_id is not None and not db.query(Field.id).filter(
        Field.id == payload.field_id, Field.user_id == current_user.id
    ).first():
        raise HTTPException(status_code=404, detail="Field not found")
    return {
        "field_id": payload.field_id, "crop_type": payload.crop_type, "diagnosis_label": "Symptoms recorded for this request",
        "confidence": None, "severity": None, "provider": "symptom_guidance",
        "recommendations": ["Upload a clear photo of the affected leaves for plant pathology analysis."],
    }


@parity_router.post("/vision/diagnose-upload")
async def vision_diagnose_upload(
    file: UploadFile = File(...),
    field_id: Optional[int] = Form(None),
    crop_type: str = Form(""),
    symptoms: str = Form(""),
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    raw = await file.read(10 * 1024 * 1024 + 1)
    if len(raw) > 10 * 1024 * 1024:
        raise HTTPException(status_code=413, detail="Image exceeds 10 MB")
    if not raw:
        raise HTTPException(status_code=400, detail="Empty image upload")
    if field_id is not None:
        f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
        if f is None:
            raise HTTPException(status_code=404, detail="Field not found")
        crop_type = f.crop_type
    out = await run_in_threadpool(_run_vision_analyzer, raw, crop_type)
    d = VisionDiagnosis(
        user_id=current_user.id,
        field_id=field_id,
        crop_type=crop_type,
        diagnosis_label=out["label"],
        confidence=out["confidence"],
        severity=out["severity"],
        recommendations=out["recommendations"],
        provider=out["provider"],
    )
    db.add(d)
    db.commit()
    return {
        "id": str(d.id),
        "field_id": d.field_id,
        "crop_type": d.crop_type,
        "diagnosis_label": d.diagnosis_label,
        "confidence": d.confidence,
        "severity": d.severity,
        "recommendations": d.recommendations,
        "provider": d.provider,
        "quality": out.get("quality"),
        "morphology": out["morphology"],
        "assessment_score": out["assessment_score"],
        "model_evaluated": out["model_evaluated"],
    }


@parity_router.get("/agronomy/next-crop/{field_id}")
def agronomy_next_crop(field_id: int, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    soil_rec = db.query(SoilAnalysis).filter(SoilAnalysis.field_id == f.id).order_by(desc(SoilAnalysis.sampled_at)).first()
    ph_eval = evaluate_soil_ph(f.crop_type, soil_rec.ph if soil_rec else None, f.soil_type)
    latest_r = db.query(SensorReading).filter(SensorReading.field_id == f.id).order_by(desc(SensorReading.recorded_at)).first()
    cutoff_7d = datetime.now(timezone.utc) - timedelta(days=7)
    rain_values = [w.rainfall for w in db.query(WeatherRecord).filter(
        WeatherRecord.field_id == f.id, WeatherRecord.recorded_at >= cutoff_7d,
        WeatherRecord.rainfall.is_not(None),
    ).all()]
    recs = []
    if ph_eval["ph"] is not None and latest_r and rain_values:
        recs = predict_next_best_crops(
            current_crop=f.crop_type, soil_type=f.soil_type, soil_ph=ph_eval["ph"],
            avg_moisture=latest_r.moisture_percentage, area_acres=f.area_acres,
            water_budget_litres=current_user.daily_water_budget_litres, rainfall_7d_mm=sum(rain_values),
        )
    growth = compute_crop_growth_stage(f.crop_type, f.sowing_date, f.growth_stage)
    return {
        "field_id": f.id,
        "field_name": f.field_name,
        "current_crop": f.crop_type,
        "soil_type": f.soil_type,
        "soil_ph": ph_eval,
        "growth_stage": growth,
        "recommendations": recs,
        "limitation": None if recs else "Measured soil pH, moisture and rainfall history are required.",
    }


class HydraulicsBody(BaseModel):
    irrigation_method: str = "drip"
    pipe_diameter_mm: float = 50.0
    distance_from_motor_m: float = 120.0
    motor_hp: float = 3.0
    target_depth_mm: Optional[float] = None


def _load_hydraulics_cfg(db: Session, user_id, field_id: int) -> dict:
    import json
    cfg = {
        "irrigation_method": "drip",
        "pipe_diameter_mm": 50.0,
        "distance_from_motor_m": 120.0,
        "motor_hp": 3.0,
    }
    mem = (
        db.query(FarmerMemory)
        .filter(FarmerMemory.user_id == user_id, FarmerMemory.memory_key == f"hydraulics_f{field_id}")
        .first()
    )
    if mem and mem.memory_value:
        try:
            cfg.update(json.loads(mem.memory_value))
        except Exception:
            pass
    return cfg


@parity_router.get("/fields/{field_id}/hydraulics")
def get_field_hydraulics(field_id: int, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    cfg = _load_hydraulics_cfg(db, current_user.id, f.id)
    target_mm = float(cfg["target_depth_mm"])
    res = compute_irrigation_hydraulics(
        area_acres=f.area_acres,
        irrigation_method=cfg["irrigation_method"],
        pipe_diameter_mm=float(cfg["pipe_diameter_mm"]),
        distance_from_motor_m=float(cfg["distance_from_motor_m"]),
        motor_hp=float(cfg["motor_hp"]),
        target_depth_mm=target_mm,
    )
    return {"field_id": f.id, "field_name": f.field_name, **res}


@parity_router.put("/fields/{field_id}/hydraulics")
def update_field_hydraulics(
    field_id: int,
    payload: HydraulicsBody,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    import json
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")

    res = compute_irrigation_hydraulics(
        area_acres=f.area_acres,
        irrigation_method=payload.irrigation_method,
        pipe_diameter_mm=payload.pipe_diameter_mm,
        distance_from_motor_m=payload.distance_from_motor_m,
        motor_hp=payload.motor_hp,
        target_depth_mm=payload.target_depth_mm if payload.target_depth_mm is not None else 4.0,
    )

    mem_key = f"hydraulics_f{f.id}"
    mem = db.query(FarmerMemory).filter(FarmerMemory.user_id == current_user.id, FarmerMemory.memory_key == mem_key).first()
    val = json.dumps(payload.model_dump())
    if mem:
        mem.memory_value = val
    else:
        db.add(FarmerMemory(user_id=current_user.id, field_id=f.id, memory_key=mem_key, memory_value=val))
    db.commit()
    return {"field_id": f.id, "field_name": f.field_name, **res}


class MotorCommandBody(BaseModel):
    command: Literal["START", "STOP", "AUTO_THROTTLE"]
    throttle_pct: int = InputField(default=100, ge=0, le=100)
    runtime_minutes: float = InputField(default=0, ge=0, allow_inf_nan=False)
    target_depth_mm: float = InputField(default=4, ge=0, allow_inf_nan=False)


@parity_router.post("/fields/{field_id}/motor-command")
def send_motor_command(field_id: int, payload: MotorCommandBody, db: Session = Depends(get_db),
                       current_user: Profile = Depends(get_current_user)):
    if not db.query(Field.id).filter(Field.id == field_id, Field.user_id == current_user.id).first():
        raise HTTPException(status_code=404, detail="Field not found")
    raise HTTPException(status_code=503, detail="Motor controller integration is unavailable.")


@parity_router.get("/ops/summary")
def ops_summary(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    return {"telemetry_feedback_consent": current_user.telemetry_feedback_consent}


@parity_router.get("/voice/metrics")
def voice_metrics(current_user: Profile = Depends(get_current_user)):
    return {"active_sessions": None, "status": "unavailable"}
