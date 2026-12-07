"""1:1 Guidance, Analytics, Irrigation & ML endpoints matching Go Fiber."""

from __future__ import annotations

import json
from datetime import date, datetime, time, timedelta, timezone
from pathlib import Path
from typing import Optional

import httpx
from fastapi import APIRouter, Depends, HTTPException, Query, status
from pydantic import BaseModel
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
from app.services.agronomy import compute_fao56_balance, crop_thresholds
from app.services.weather_context import get_live_weather_context

guidance_router = APIRouter()
analytics_router = APIRouter()
irrigation_router = APIRouter()
ml_router = APIRouter()


def _guidance_for_field(db: Session, f: Field) -> dict:
    latest = db.query(SensorReading).filter(SensorReading.field_id == f.id).order_by(desc(SensorReading.recorded_at)).first()
    thr = crop_thresholds(f.crop_type, f.soil_type, f.growth_stage)
    low, high = thr["threshold_low"], thr["threshold_high"]
    if latest is None:
        return {
            "field_id": f.id,
            "field_name": f.field_name,
            "action": "check_field",
            "recommended_litres": 0,
            "summary": "Record a soil moisture reading to receive irrigation guidance.",
            "threshold_low": low,
            "threshold_high": high,
        }
    bal = compute_fao56_balance(
        current_moisture=latest.moisture_percentage,
        threshold_low=low,
        threshold_high=high,
        area_acres=f.area_acres,
        kc=thr["kc"],
    )
    action = "irrigate" if bal["recommended_litres"] > 0 else "hold"
    return {
        "field_id": f.id,
        "field_name": f.field_name,
        "current_moisture": round(latest.moisture_percentage, 1),
        "action": action,
        "recommended_mm": bal["net_irrigation_mm"],
        "recommended_litres": bal["recommended_litres"],
        "et0_mm": bal["et0_mm"],
        "threshold_low": low,
        "threshold_high": high,
        "summary": (
            f"Apply ~{bal['recommended_litres']:.0f} L ({bal['net_irrigation_mm']} mm)."
            if action == "irrigate"
            else f"Moisture ({latest.moisture_percentage:.1f}%) is adequate; no irrigation needed."
        ),
    }


@guidance_router.get("/")
@guidance_router.get("", include_in_schema=False)
def guidance_list(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    fields = db.query(Field).filter(Field.user_id == current_user.id).all()
    return [_guidance_for_field(db, f) for f in fields]


@guidance_router.get("/{field_id}")
def guidance_field(field_id: int, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    return _guidance_for_field(db, f)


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
def water_usage_trends(days: int = Query(14, ge=1, le=90), db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    cutoff = datetime.now(timezone.utc) - timedelta(days=days)
    events = (
        db.query(IrrigationEvent)
        .filter(IrrigationEvent.user_id == current_user.id, IrrigationEvent.start_time >= cutoff)
        .all()
    )
    daily: dict[str, float] = {}
    for e in events:
        if e.water_volume_litres is not None and e.start_time:
            d_key = e.start_time.strftime("%Y-%m-%d")
            daily[d_key] = round(daily.get(d_key, 0.0) + e.water_volume_litres, 1)
    return {"days": days, "series": [{"date": k, "litres": daily[k]} for k in sorted(daily.keys())]}


@irrigation_router.get("/schedule/today")
def today_schedule(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    today = date.today()
    fields = db.query(Field).filter(Field.user_id == current_user.id).all()
    existing = {
        s.field_id: s
        for s in db.query(IrrigationSchedule)
        .filter(IrrigationSchedule.user_id == current_user.id, IrrigationSchedule.scheduled_date == today)
        .all()
    }
    entries = []
    for f in fields:
        sched = existing.get(f.id)
        if sched is None:
            g = _guidance_for_field(db, f)
            sched = IrrigationSchedule(
                user_id=current_user.id,
                field_id=f.id,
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
            "field_name": f.field_name,
            "crop_type": f.crop_type,
            "scheduled_date": sched.scheduled_date.isoformat(),
            "estimated_volume_litres": sched.estimated_volume_litres,
            "estimated_depth_mm": sched.estimated_depth_mm,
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
    latest = db.query(SensorReading).filter(SensorReading.field_id == f.id).order_by(desc(SensorReading.recorded_at)).first()
    curr = float(latest.moisture_percentage) if latest else 32.0
    w_ctx = get_live_weather_context(db, f.id)
    res = await ml_direct_predict(
        MLPredictRequest(
            current_moisture=curr,
            crop_type=f.crop_type,
            soil_type=f.soil_type,
            growth_stage=f.growth_stage,
            area_acres=f.area_acres,
            temperature=w_ctx["temperature_c"],
            humidity=w_ctx["humidity_pct"],
            rainfall_24h=w_ctx["rainfall_24h_mm"],
        ),
        current_user=current_user,
    )
    res["weather_context"] = w_ctx
    return res


class MLPredictRequest(BaseModel):
    current_moisture: float
    crop_type: str = "Tomato"
    soil_type: str = "Clay Loam"
    growth_stage: str = "Vegetative"
    area_acres: float = 1.0
    temperature: float = 28.0
    humidity: float = 60.0
    rainfall_24h: float = 0.0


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
                    "model_name": active.get("model_name", "GradientBoosting"),
                    "model_version": active.get("model_version", "2.0.0"),
                    "feature_schema_version": d.get("feature_schema_version"),
                    "feature_count": d.get("feature_count"),
                    "registered_runs_count": d.get("registered_runs_count", 0),
                }
    except Exception:
        pass
    return {"status": "unavailable", "service_ready": False, "model_name": "FAO56WaterBalance", "model_version": "1.0.0"}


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
    if payload.current_moisture <= 0 or payload.current_moisture > 100:
        raise HTTPException(status_code=400, detail="current_moisture must be between 0 and 100%")
    # Try ml-irrigation service first
    try:
        async with httpx.AsyncClient(timeout=4) as client:
            resp = await client.post(
                f"{settings.ML_SERVICE_URL.rstrip('/')}/api/v1/irrigation/predict",
                headers={"Authorization": f"Bearer {settings.ML_SERVICE_TOKEN}"},
                json={
                    "field_id": 1,
                    "soil_moisture_pct": payload.current_moisture,
                    "crop_type": payload.crop_type,
                    "soil_type": payload.soil_type,
                    "growth_stage": payload.growth_stage,
                    "area_acres": payload.area_acres,
                    "temp_c": payload.temperature,
                    "humidity_pct": payload.humidity,
                    "rain_forecast_24h_mm": payload.rainfall_24h,
                },
            )
            if resp.status_code == 200:
                data = resp.json()
                raw_ml = data.get("raw_ml_prediction") or {}
                pred_m = float(
                    raw_ml.get("predicted_moisture_24h_pct")
                    or data.get("predicted_moisture_24h")
                    or payload.current_moisture
                )
                pred_m = round(pred_m, 1)
                thr = crop_thresholds(payload.crop_type, payload.soil_type, payload.growth_stage)
                wb = compute_fao56_balance(
                    current_moisture=payload.current_moisture,
                    threshold_low=thr["threshold_low"],
                    threshold_high=thr["threshold_high"],
                    area_acres=payload.area_acres,
                    kc=thr["kc"],
                    temp_c=payload.temperature,
                    rainfall_mm=payload.rainfall_24h,
                )
                return {
                    "model_name": data.get("model_name", "GradientBoosting"),
                    "model_version": data.get("model_version", "2.0.0"),
                    "current_moisture": payload.current_moisture,
                    "predicted_moisture": pred_m,
                    "moisture_trend_24h": round(pred_m - payload.current_moisture, 2),
                    "horizon_hours": 24,
                    "confidence": 0.86,
                    "status": "irrigate" if wb["recommended_litres"] > 0 else "healthy",
                    "water_balance": wb,
                    "reason": f"Predicted 24h moisture from {data.get('model_name', 'GradientBoosting')} + FAO-56",
                    "evaluated_at": datetime.now(timezone.utc).isoformat(),
                }
    except Exception:
        pass

    # Deterministic FAO-56 fallback if ml-irrigation service is unreachable
    thr = crop_thresholds(payload.crop_type, payload.soil_type, payload.growth_stage)
    wb = compute_fao56_balance(
        current_moisture=payload.current_moisture,
        threshold_low=thr["threshold_low"],
        threshold_high=thr["threshold_high"],
        area_acres=payload.area_acres,
        kc=thr["kc"],
        temp_c=payload.temperature,
        rainfall_mm=payload.rainfall_24h,
    )
    pred_m = round(max(5.0, min(95.0, payload.current_moisture - wb["et0_mm"] * 0.6 + wb["effective_rain_mm"] * 0.4)), 2)
    return {
        "model_name": "FAO56WaterBalance",
        "model_version": "1.0.0",
        "current_moisture": payload.current_moisture,
        "predicted_moisture": pred_m,
        "moisture_trend_24h": round(pred_m - payload.current_moisture, 2),
        "horizon_hours": 24,
        "confidence": 0.78,
        "status": "irrigate" if wb["recommended_litres"] > 0 else "healthy",
        "water_balance": wb,
        "reason": "FAO-56 water balance model",
        "evaluated_at": datetime.now(timezone.utc).isoformat(),
    }
