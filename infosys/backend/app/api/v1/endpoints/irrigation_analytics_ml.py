"""1:1 Guidance, Analytics, Irrigation & ML endpoints matching Go Fiber."""

from __future__ import annotations

import math
from datetime import datetime, time, timedelta, timezone
from typing import Optional

import httpx
from fastapi import APIRouter, Depends, HTTPException, Query, status
from pydantic import BaseModel, Field as InputField
from sqlalchemy import desc
from sqlalchemy.orm import Session

from app.api.deps import get_current_user
from app.core.config import settings
from app.core.database import get_db
from app.models import (
    Field,
    FieldIrrigationSettings,
    IrrigationEvent,
    IrrigationSchedule,
    Profile,
    SensorReading,
)
from app.api.v1.endpoints.dashboard_weather import build_field_summaries
from app.services.irrigation_guidance import IRRIGATION_ZONE, field_water_balance
from app.services.ml_alert_bridge import generate_and_persist_field_prediction, registered_inference_model
from app.services.weather_context import get_live_weather_context

guidance_router = APIRouter()
analytics_router = APIRouter()
irrigation_router = APIRouter()
ml_router = APIRouter()


def _guidance_for_summary(summary: dict) -> dict:
    bal, limitation = field_water_balance(summary)
    litres = bal["recommended_litres"] if bal else None
    return {
        "field_id": summary["id"],
        "field_name": summary["field_name"],
        "current_moisture": summary["latest_moisture"],
        "action": "check_field" if bal is None else "irrigate" if litres else "hold",
        "recommended_mm": bal["net_irrigation_mm"] if bal else None,
        "recommended_litres": litres,
        "et0_mm": bal["et0_mm"] if bal else None,
        "threshold_low": summary["threshold_low"],
        "threshold_high": summary["threshold_high"],
        "summary": limitation or (
            f"Estimated irrigation need: {litres:,.0f} L ({bal['net_irrigation_mm']} mm)."
            if litres else "Recorded inputs indicate irrigation on hold."
        ),
    }


@guidance_router.get("/")
@guidance_router.get("", include_in_schema=False)
def guidance_list(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    return [_guidance_for_summary(row) for row in build_field_summaries(db, current_user.id, include_irrigation_weather=True)]


@guidance_router.get("/{field_id}")
def guidance_field(field_id: int, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    rows = build_field_summaries(db, current_user.id, field_id, include_irrigation_weather=True)
    if not rows:
        raise HTTPException(status_code=404, detail="Field not found")
    return _guidance_for_summary(rows[0])


@analytics_router.get("/dashboard")
def analytics_dashboard(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    fields = db.query(Field).filter(Field.user_id == current_user.id).all()
    events = db.query(IrrigationEvent).filter(IrrigationEvent.user_id == current_user.id).all()
    total_litres = sum(e.water_volume_litres for e in events if e.water_volume_litres is not None)
    return {
        "total_fields": len(fields),
        "total_irrigation_events": len(events),
        "total_water_litres": round(total_litres, 1),
    }


@analytics_router.get("/water-usage")
def water_usage(days: int = Query(30, ge=1, le=365), db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    cutoff = datetime.now(timezone.utc) - timedelta(days=days)
    fields = {f.id: f for f in db.query(Field).filter(Field.user_id == current_user.id).all()}
    events = (
        db.query(IrrigationEvent)
        .filter(IrrigationEvent.user_id == current_user.id, IrrigationEvent.start_time >= cutoff)
        .order_by(desc(IrrigationEvent.start_time))
        .all()
    )
    by_crop: dict[str, float] = {}
    by_field: dict[str, float] = {}
    total = 0.0
    for e in events:
        if e.water_volume_litres is None:
            continue
        total += e.water_volume_litres
        f = fields.get(e.field_id)
        if f:
            by_crop[f.crop_type] = round(by_crop.get(f.crop_type, 0.0) + e.water_volume_litres, 1)
            by_field[f.field_name] = round(by_field.get(f.field_name, 0.0) + e.water_volume_litres, 1)
    return {
        "days": days,
        "total_litres": round(total, 1),
        "measured_events": sum(1 for e in events if e.water_volume_litres is not None),
        "by_crop": [{"crop": k, "litres": v} for k, v in by_crop.items()],
        "by_field": [{"field_name": k, "litres": v} for k, v in by_field.items()],
    }


@analytics_router.get("/water-usage/trends")
def water_usage_trends(
    days: int = Query(14, ge=1, le=90),
    field_id: int | None = None,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    now = datetime.now(timezone.utc)
    cutoff = now - timedelta(days=days)
    events = db.query(IrrigationEvent).join(Field, Field.id == IrrigationEvent.field_id).filter(
        Field.user_id == current_user.id, IrrigationEvent.user_id == current_user.id,
        IrrigationEvent.start_time.between(cutoff, now),
    )
    if field_id is not None:
        owned = db.query(Field.id).filter(Field.id == field_id, Field.user_id == current_user.id).first()
        if not owned:
            raise HTTPException(status_code=404, detail="Field not found")
        events = events.filter(IrrigationEvent.field_id == field_id)
    daily: dict[str, float] = {}
    unknown: dict[str, int] = {}
    for started, litres in events.with_entities(IrrigationEvent.start_time, IrrigationEvent.water_volume_litres).yield_per(500):
        day = started.strftime("%Y-%m-%d")
        if litres is None:
            unknown[day] = unknown.get(day, 0) + 1
        else:
            daily[day] = daily.get(day, 0.0) + litres
    return {
        "days": days,
        "series": [{"date": key, "litres": round(daily[key], 1)} for key in sorted(daily)],
        "unmeasured": [{"date": key, "events": unknown[key]} for key in sorted(unknown)],
    }


@irrigation_router.get("/schedule/today")
def today_schedule(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    today = datetime.now(IRRIGATION_ZONE).date()
    fields = build_field_summaries(db, current_user.id, include_irrigation_weather=True)
    existing = {
        s.field_id: s
        for s in db.query(IrrigationSchedule)
        .filter(IrrigationSchedule.user_id == current_user.id, IrrigationSchedule.scheduled_date == today)
        .all()
    }
    entries = []
    for f in fields:
        sched = existing.get(f["id"])
        if sched is None:
            g = _guidance_for_summary(f)
            if g["action"] != "irrigate":
                continue
            if db.get_bind().dialect.name == "postgresql":
                db.query(Field.id).filter(Field.id == f["id"]).with_for_update().one()
            sched = db.query(IrrigationSchedule).filter_by(
                user_id=current_user.id, field_id=f["id"], scheduled_date=today,
            ).order_by(IrrigationSchedule.id.desc()).first()
            if sched is None:
                sched = IrrigationSchedule(
                    user_id=current_user.id,
                    field_id=f["id"],
                    scheduled_date=today,
                    recommended_start_time=time(6, 30),
                    recommended_window_end=time(8, 30),
                    estimated_volume_litres=g.get("recommended_litres", 0.0),
                    estimated_depth_mm=g.get("recommended_mm", 0.0),
                    priority="high" if g.get("recommended_litres", 0.0) > 0 else "low",
                    reason=g["summary"],
                    status="pending",
                )
                db.add(sched)
            db.commit()
            db.refresh(sched)
        entries.append({
            "id": sched.id,
            "field_id": sched.field_id,
            "field_name": f["field_name"],
            "crop_type": f["crop_type"],
            "scheduled_date": sched.scheduled_date.isoformat(),
            "estimated_volume_litres": sched.estimated_volume_litres,
            "estimated_depth_mm": sched.estimated_depth_mm,
            "estimated_duration_minutes": sched.estimated_duration_minutes,
            "recommended_start_time": sched.recommended_start_time.isoformat() if sched.recommended_start_time else None,
            "priority": sched.priority,
            "reason": sched.reason,
            "status": sched.status,
        })
    return {"date": today.isoformat(), "entries": entries}


@irrigation_router.post("/schedule/{schedule_id}/accept")
def accept_schedule(schedule_id: int, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    s = db.query(IrrigationSchedule).filter(IrrigationSchedule.id == schedule_id, IrrigationSchedule.user_id == current_user.id).first()
    if not s:
        raise HTTPException(status_code=404, detail="Schedule not found")
    s.status = "accepted"
    db.commit()
    return {"id": s.id, "status": s.status}


@irrigation_router.post("/schedule/{schedule_id}/skip")
def skip_schedule(schedule_id: int, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    s = db.query(IrrigationSchedule).filter(IrrigationSchedule.id == schedule_id, IrrigationSchedule.user_id == current_user.id).first()
    if not s:
        raise HTTPException(status_code=404, detail="Schedule not found")
    s.status = "skipped"
    db.commit()
    return {"id": s.id, "status": s.status}


class EventCreate(BaseModel):
    field_id: int
    start_time: Optional[datetime] = None
    end_time: Optional[datetime] = None
    duration_minutes: Optional[float] = None
    water_volume_litres: Optional[float] = None
    application_method: str = "drip"
    water_source: str = "borewell"
    notes: Optional[str] = None


@irrigation_router.post("/events", status_code=status.HTTP_201_CREATED)
def create_event(payload: EventCreate, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    f = db.query(Field).filter(Field.id == payload.field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    ev = IrrigationEvent(
        user_id=current_user.id,
        field_id=f.id,
        start_time=payload.start_time or datetime.now(timezone.utc),
        end_time=payload.end_time,
        duration_minutes=payload.duration_minutes,
        water_volume_litres=payload.water_volume_litres,
        application_method=payload.application_method,
        water_source=payload.water_source,
        notes=payload.notes,
    )
    db.add(ev)
    db.commit()
    db.refresh(ev)
    return {"id": ev.id, "field_id": ev.field_id, "water_volume_litres": ev.water_volume_litres}


@irrigation_router.get("/events")
def list_events(field_id: Optional[int] = None, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    q = db.query(IrrigationEvent).filter(IrrigationEvent.user_id == current_user.id)
    if field_id is not None:
        q = q.filter(IrrigationEvent.field_id == field_id)
    rows = q.order_by(desc(IrrigationEvent.start_time)).limit(100).all()
    return [
        {
            "id": e.id,
            "field_id": e.field_id,
            "start_time": e.start_time.isoformat(),
            "duration_minutes": e.duration_minutes,
            "water_volume_litres": e.water_volume_litres,
            "application_method": e.application_method,
        }
        for e in rows
    ]


@irrigation_router.get("/predictions/{field_id}")
async def get_field_prediction(field_id: int, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    prediction = await generate_and_persist_field_prediction(db, f)
    weather = get_live_weather_context(db, f.id)
    if prediction is None or prediction.status != "ok":
        return {"status": "unavailable", "predicted_moisture": None, "weather_context": weather,
                "reason": prediction.reason if prediction else "Fresh sensor and weather inputs and a supported crop are required."}
    return {
        "status": "ok", "field_id": f.id, "model_name": prediction.model_name,
        "model_version": prediction.model_version, "current_moisture": prediction.current_moisture,
        "predicted_moisture": prediction.predicted_moisture, "confidence": prediction.confidence,
        "horizon_hours": prediction.horizon_hours, "moisture_trend_24h": prediction.moisture_trend,
        "weather_context": weather, "evaluated_at": prediction.predicted_at,
    }


class MLPredictRequest(BaseModel):
    current_moisture: float = InputField(ge=0, le=100, allow_inf_nan=False)
    crop_type: str = InputField(min_length=1)
    soil_type: str = InputField(min_length=1)
    growth_stage: str = InputField(min_length=1)
    area_acres: float = InputField(gt=0, allow_inf_nan=False)
    temperature: float = InputField(ge=-60, le=65, allow_inf_nan=False)
    humidity: float = InputField(ge=0, le=100, allow_inf_nan=False)
    rainfall_24h: float = InputField(ge=0, allow_inf_nan=False)


@ml_router.get("/models/status")
async def ml_models_status(current_user: Profile = Depends(get_current_user)):
    """Query live ML inference service over HTTP rather than fragile filesystem paths."""
    try:
        async with httpx.AsyncClient(timeout=4) as client:
            resp = await client.get(
                f"{settings.ML_SERVICE_URL.rstrip('/')}/api/v1/models/status",
                headers={"Authorization": f"Bearer {settings.ML_SERVICE_TOKEN}"},
            )
            if resp.status_code == 200:
                d = resp.json()
                active = d.get("active_model") or {}
                return {
                    "status": "validated" if d.get("service_ready") else "degraded",
                    "service_ready": bool(d.get("service_ready")),
                    "model_name": active.get("model_name"),
                    "model_version": active.get("model_version"),
                    "feature_schema_version": d.get("feature_schema_version"),
                    "feature_count": d.get("feature_count"),
                    "registered_runs_count": d.get("registered_runs_count", 0),
                }
    except Exception:
        pass
    return {"status": "unavailable", "service_ready": False, "model_name": None, "model_version": None}


@ml_router.get("/benchmark")
async def ml_benchmark(current_user: Profile = Depends(get_current_user)):
    try:
        async with httpx.AsyncClient(timeout=4) as client:
            resp = await client.get(
                f"{settings.ML_SERVICE_URL.rstrip('/')}/api/v1/models/metrics",
                headers={"Authorization": f"Bearer {settings.ML_SERVICE_TOKEN}"},
            )
            if resp.status_code == 200:
                return resp.json()
    except Exception:
        pass
    return {"benchmarks": [], "service_available": False}


@ml_router.post("/predict")
async def ml_direct_predict(payload: MLPredictRequest, current_user: Profile = Depends(get_current_user)):
    try:
        async with httpx.AsyncClient(timeout=4) as client:
            response = await client.post(
                f"{settings.ML_SERVICE_URL.rstrip('/')}/api/v1/irrigation/predict",
                headers={"Authorization": f"Bearer {settings.ML_SERVICE_TOKEN}"},
                json={"moisture_now": payload.current_moisture, "crop_type": payload.crop_type,
                      "soil_type": payload.soil_type, "growth_stage": payload.growth_stage,
                      "area_acres": payload.area_acres, "weather_temp_c": payload.temperature,
                      "weather_humidity_pct": payload.humidity, "rain_forecast_24h_mm": payload.rainfall_24h},
            )
        response.raise_for_status()
        data = response.json()
        meta = registered_inference_model(data, payload.crop_type)
        if not meta:
            raise HTTPException(status_code=422, detail="Serving model is unapproved or does not support this crop")
        moisture = float(data["raw_ml_prediction"]["predicted_moisture_24h_pct"])
        if not math.isfinite(moisture) or not 0 <= moisture <= 100:
            raise ValueError("Invalid moisture")
    except (httpx.HTTPError, KeyError, TypeError, ValueError):
        raise HTTPException(status_code=503, detail="Approved ML forecast unavailable")
    return {
        "status": "ok", "model_name": data["model_name"], "model_version": data["model_version"],
        "current_moisture": payload.current_moisture, "predicted_moisture": moisture,
        "moisture_trend_24h": round(moisture - payload.current_moisture, 2),
        "horizon_hours": 24, "confidence": data.get("confidence"),
        "evaluated_at": data["generated_at"],
    }
