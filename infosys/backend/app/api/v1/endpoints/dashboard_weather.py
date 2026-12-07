"""1:1 Dashboard & Weather endpoints matching infosys/api/internal/api/dashboard.go and weather.go."""

from __future__ import annotations

from datetime import datetime, timedelta, timezone
from typing import Optional

import httpx
from fastapi import APIRouter, Depends, HTTPException, Query
from sqlalchemy import desc
from sqlalchemy.orm import Session

from app.api.deps import get_current_user
from app.core.config import settings
from app.core.database import get_db
from app.models import (
    Field,
    IrrigationSchedule,
    Profile,
    Sensor,
    SensorReading,
    SoilAnalysis,
    VisionDiagnosis,
    WeatherForecastSnapshot,
    WeatherRecord,
)
from app.services.agronomy import (
    compute_crop_growth_stage,
    crop_thresholds,
    evaluate_soil_ph,
)
from app.services.backfill import backfill_all_fields_128h

dashboard_router = APIRouter()
weather_router = APIRouter()


def _aware(dt: Optional[datetime]) -> Optional[datetime]:
    if dt is None:
        return None
    return dt if dt.tzinfo is not None else dt.replace(tzinfo=timezone.utc)


def build_field_summaries(db: Session, user_id) -> list[dict]:
    now = datetime.now(timezone.utc)
    cutoff_120h = now - timedelta(hours=120)
    fields = db.query(Field).filter(Field.user_id == user_id).order_by(Field.id.asc()).all()
    out = []
    for f in fields:
        latest = (
            db.query(SensorReading)
            .filter(SensorReading.field_id == f.id)
            .order_by(desc(SensorReading.recorded_at))
            .first()
        )
        sensors = db.query(Sensor).filter(Sensor.field_id == f.id).all()
        growth_info = compute_crop_growth_stage(f.crop_type, f.sowing_date, f.growth_stage)
        effective_stage = growth_info["current_stage"] if growth_info["auto_tracked"] else f.growth_stage
        thr = crop_thresholds(f.crop_type, f.soil_type, effective_stage)
        low, high = thr["threshold_low"], thr["threshold_high"]

        soil_rec = (
            db.query(SoilAnalysis)
            .filter(SoilAnalysis.field_id == f.id)
            .order_by(desc(SoilAnalysis.sampled_at))
            .first()
        )
        ph_eval = evaluate_soil_ph(f.crop_type, soil_rec.ph if soil_rec else None, f.soil_type)

        weather_120h = (
            db.query(WeatherRecord)
            .filter(WeatherRecord.field_id == f.id, WeatherRecord.recorded_at >= cutoff_120h)
            .all()
        )
        rain_120h_mm = round(sum(float(w.rainfall or 0.0) for w in weather_120h), 1)
        latest_w = (
            db.query(WeatherRecord)
            .filter(WeatherRecord.field_id == f.id)
            .order_by(desc(WeatherRecord.recorded_at))
            .first()
        )

        latest_diag = (
            db.query(VisionDiagnosis)
            .filter(VisionDiagnosis.field_id == f.id)
            .order_by(desc(VisionDiagnosis.created_at))
            .first()
        )
        latest_sched = (
            db.query(IrrigationSchedule)
            .filter(IrrigationSchedule.field_id == f.id)
            .order_by(desc(IrrigationSchedule.scheduled_date))
            .first()
        )

        moisture = round(float(latest.moisture_percentage), 1) if latest else None
        rec_at = _aware(latest.recorded_at) if latest else None
        age_hours = round((now - rec_at).total_seconds() / 3600.0, 1) if rec_at else None
        freshness = "missing"
        if age_hours is not None:
            freshness = "fresh" if age_hours <= 6 else ("delayed" if age_hours <= 24 else "stale")

        if moisture is None:
            status_val = "no_data"
            cond = "unknown"
            reason = "No sensor reading recorded yet"
            attn = False
        elif age_hours is not None and age_hours > 48:
            status_val = "stale"
            cond = "stale"
            reason = f"Last reading is {age_hours:.0f}h old"
            attn = True
        elif moisture < low - 4.0:
            status_val = "critical"
            cond = "critical"
            reason = f"Moisture {moisture:.1f}% is critically below {low:.0f}%"
            attn = True
        elif moisture < low:
            status_val = "needs_review"
            cond = "low"
            reason = f"Moisture {moisture:.1f}% is below target {low:.0f}%"
            attn = True
        elif moisture > high + 5.0:
            status_val = "needs_review"
            cond = "excess"
            reason = f"Moisture {moisture:.1f}% is above {high:.0f}%"
            attn = True
        else:
            status_val = "healthy"
            cond = "optimal"
            reason = f"Moisture {moisture:.1f}% is within {low:.0f}–{high:.0f}%"
            attn = False

        if ph_eval["status"] in {"acidic", "alkaline"} and not attn:
            attn = True
            status_val = "needs_review"
            reason = f"Soil pH {ph_eval['ph']:.1f} needs correction ({ph_eval['optimal_min']}–{ph_eval['optimal_max']})"

        if latest_diag and "healthy" not in (latest_diag.diagnosis_label or "").lower():
            attn = True
            if status_val == "healthy":
                status_val = "needs_review"
                reason = f"Disease noted: {latest_diag.diagnosis_label}"

        out.append({
            "id": f.id,
            "field_name": f.field_name,
            "crop_type": f.crop_type,
            "soil_type": f.soil_type,
            "growth_stage": effective_stage,
            "growth_stage_info": growth_info,
            "sowing_date": f.sowing_date.isoformat() if f.sowing_date else None,
            "area_acres": f.area_acres,
            "location": f.location,
            "latest_moisture": moisture,
            "soil_temperature": round(float(latest.soil_temperature), 1) if latest and latest.soil_temperature is not None else None,
            "moisture_condition": cond,
            "last_updated": rec_at.isoformat() if rec_at else None,
            "has_sensor": len(sensors) > 0,
            "sensor_identifier": sensors[0].sensor_identifier if sensors else None,
            "sensor_id": sensors[0].id if sensors else None,
            "source": latest.source if latest else None,
            "validation_status": latest.validation_status if latest else None,
            "ingested_at": latest.ingested_at.isoformat() if latest and latest.ingested_at else None,
            "freshness": freshness,
            "age_hours": age_hours,
            "status": status_val,
            "status_reason": reason,
            "requires_attention": attn,
            "threshold_low": low,
            "threshold_high": high,
            "crop_band": thr["crop_band"],
            "soil_adjusted": thr["soil_adjusted"],
            "soil_ph": ph_eval["ph"],
            "soil_ph_estimated": ph_eval["estimated"],
            "soil_ph_status": ph_eval["status"],
            "soil_ph_optimal_min": ph_eval["optimal_min"],
            "soil_ph_optimal_max": ph_eval["optimal_max"],
            "soil_ph_advice": ph_eval["advice"],
            "rain_128h_mm": rain_120h_mm,
            "rain_120h_mm": rain_120h_mm,
            "latest_temp_c": round(float(latest_w.temperature), 1) if latest_w else None,
            "latest_humidity": round(float(latest_w.humidity), 1) if latest_w else None,
            "latest_rain_prob": round(float(latest_w.rainfall_probability or 0.0), 1) if latest_w else None,
            "latest_disease": {
                "label": latest_diag.diagnosis_label,
                "confidence": round(float(latest_diag.confidence), 2),
                "severity": latest_diag.severity,
                "created_at": latest_diag.created_at.isoformat() if latest_diag.created_at else None,
            } if latest_diag else None,
            "latest_schedule": {
                "status": latest_sched.status,
                "estimated_volume_litres": latest_sched.estimated_volume_litres,
                "estimated_depth_mm": latest_sched.estimated_depth_mm,
                "scheduled_date": str(latest_sched.scheduled_date),
            } if latest_sched else None,
        })
    return out


@dashboard_router.get("/fields")
def dashboard_fields(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    return build_field_summaries(db, current_user.id)


@dashboard_router.get("/summary")
def dashboard_summary(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    summaries = build_field_summaries(db, current_user.id)
    moistures = [s["latest_moisture"] for s in summaries if s["latest_moisture"] is not None]
    avg_m = round(sum(moistures) / len(moistures), 1) if moistures else 0.0
    counts: dict[str, int] = {}
    latest_upd = None
    for s in summaries:
        counts[s["status"]] = counts.get(s["status"], 0) + 1
        if s["last_updated"] and (latest_upd is None or s["last_updated"] > latest_upd):
            latest_upd = s["last_updated"]
    return {
        "total_fields": len(summaries),
        "average_moisture": avg_m,
        "fields_requiring_attention": sum(1 for s in summaries if s["requires_attention"]),
        "fields_with_no_data": sum(1 for s in summaries if s["latest_moisture"] is None),
        "latest_sensor_update": latest_upd,
        "status_counts": counts,
    }


@dashboard_router.get("/alerts")
def dashboard_alerts(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    summaries = build_field_summaries(db, current_user.id)
    alerts = []
    for s in summaries:
        if s["requires_attention"]:
            alerts.append({
                "field_id": s["id"],
                "field_name": s["field_name"],
                "type": s["status"],
                "severity": "high" if s["status"] == "critical" else "medium",
                "message": s["status_reason"],
                "moisture": s["latest_moisture"],
                "threshold_low": s["threshold_low"],
                "threshold_high": s["threshold_high"],
                "age_hours": s["age_hours"],
            })
    return alerts


@dashboard_router.post("/backfill-128h")
def dashboard_backfill_128h(
    force: bool = Query(False),
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    results = backfill_all_fields_128h(db, user_id=current_user.id, force=force)
    return {"status": "ok", "fields_processed": len(results), "results": results}


@weather_router.get("/history/{field_id}")
def weather_and_moisture_history(
    field_id: int,
    hours: int = Query(120, ge=12, le=336),
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    cutoff = datetime.now(timezone.utc) - timedelta(hours=hours)
    readings = (
        db.query(SensorReading)
        .filter(SensorReading.field_id == f.id, SensorReading.recorded_at >= cutoff)
        .order_by(SensorReading.recorded_at.asc())
        .all()
    )
    weather = (
        db.query(WeatherRecord)
        .filter(WeatherRecord.field_id == f.id, WeatherRecord.recorded_at >= cutoff)
        .order_by(WeatherRecord.recorded_at.asc())
        .all()
    )
    return {
        "field_id": f.id,
        "field_name": f.field_name,
        "hours": hours,
        "readings": [
            {
                "recorded_at": r.recorded_at.isoformat(),
                "moisture_percentage": round(float(r.moisture_percentage), 1),
                "soil_temperature": round(float(r.soil_temperature), 1) if r.soil_temperature is not None else None,
                "source": r.source,
            }
            for r in readings
        ],
        "weather": [
            {
                "recorded_at": w.recorded_at.isoformat(),
                "temperature": round(float(w.temperature), 1),
                "humidity": round(float(w.humidity), 1),
                "rainfall_mm": round(float(w.rainfall or 0.0), 1),
                "rainfall_probability": round(float(w.rainfall_probability or 0.0), 1),
                "wind_speed": round(float(w.wind_speed), 1),
                "et0_mm": round(float(w.et0_mm), 2) if w.et0_mm is not None else None,
            }
            for w in weather
        ],
    }


@weather_router.get("/providers")
def weather_providers(current_user: Profile = Depends(get_current_user)):
    return {
        "primary": "openweathermap",
        "primary_configured": bool(settings.OPENWEATHERMAP_API_KEY),
        "secondary": "tomorrowio",
        "secondary_configured": bool(settings.TOMORROWIO_API_KEY),
    }


@weather_router.get("/current/{field_id}")
async def current_weather(field_id: int, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    if not f.latitude or not f.longitude:
        return {"field_id": f.id, "available": False, "source": "unavailable", "reason": "no_location"}

    if settings.OPENWEATHERMAP_API_KEY:
        try:
            async with httpx.AsyncClient(timeout=8) as client:
                resp = await client.get(
                    f"{settings.OPENWEATHERMAP_BASE_URL}/weather",
                    params={"lat": f.latitude, "lon": f.longitude, "appid": settings.OPENWEATHERMAP_API_KEY, "units": "metric"},
                )
            if resp.status_code == 200:
                d = resp.json()
                main = d.get("main", {})
                w = (d.get("weather") or [{}])[0]
                rec = WeatherRecord(
                    field_id=f.id,
                    provider="openweathermap",
                    temperature=round(float(main.get("temp", 0)), 1),
                    humidity=round(float(main.get("humidity", 0)), 1),
                    rainfall=round(float((d.get("rain") or {}).get("1h", 0.0)), 1),
                    rainfall_probability=0.0,
                    wind_speed=round(float((d.get("wind") or {}).get("speed", 0)), 1),
                    recorded_at=datetime.now(timezone.utc),
                )
                db.add(rec)
                db.commit()
                return {
                    "field_id": f.id,
                    "available": True,
                    "source": "openweathermap",
                    "temperature": rec.temperature,
                    "conditions": w.get("main", "Clear"),
                    "humidity": rec.humidity,
                    "rainfall": rec.rainfall,
                    "rainfall_probability": rec.rainfall_probability,
                    "wind_speed": rec.wind_speed,
                    "recorded_at": rec.recorded_at.isoformat(),
                    "cached": False,
                }
        except Exception:
            pass

    cached = db.query(WeatherRecord).filter(WeatherRecord.field_id == f.id).order_by(desc(WeatherRecord.recorded_at)).first()
    if cached:
        return {
            "field_id": f.id,
            "available": True,
            "source": cached.provider,
            "temperature": cached.temperature,
            "conditions": "Cached",
            "humidity": cached.humidity,
            "rainfall": cached.rainfall or 0.0,
            "rainfall_probability": cached.rainfall_probability or 0.0,
            "wind_speed": cached.wind_speed,
            "recorded_at": cached.recorded_at.isoformat(),
            "cached": True,
        }
    return {"field_id": f.id, "available": False, "source": "unavailable", "reason": "provider_unavailable"}


async def _http_get_with_retry(url: str, params: dict, *, max_attempts: int = 3) -> Optional[httpx.Response]:
    import asyncio
    for attempt in range(max_attempts):
        try:
            async with httpx.AsyncClient(timeout=8) as client:
                resp = await client.get(url, params=params)
            if resp.status_code == 200:
                return resp
            if resp.status_code not in {429, 500, 502, 503, 504}:
                return resp
        except Exception:
            pass
        if attempt + 1 < max_attempts:
            await asyncio.sleep(0.4 * (2 ** attempt))
    return None


@weather_router.get("/forecast/{field_id}")
async def forecast_weather(field_id: int, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    now = datetime.now(timezone.utc)

    # 1. Primary: OpenWeatherMap with bounded retry
    if f.latitude and f.longitude and settings.OPENWEATHERMAP_API_KEY:
        resp = await _http_get_with_retry(
            f"{settings.OPENWEATHERMAP_BASE_URL}/forecast",
            {"lat": f.latitude, "lon": f.longitude, "appid": settings.OPENWEATHERMAP_API_KEY, "units": "metric"},
        )
        if resp is not None and resp.status_code == 200:
            data = resp.json()
            days = []
            seen = set()
            for item in data.get("list", []):
                dt_str = datetime.fromtimestamp(item["dt"], tz=timezone.utc).strftime("%Y-%m-%d")
                if dt_str in seen:
                    continue
                seen.add(dt_str)
                m = item.get("main", {})
                w = (item.get("weather") or [{}])[0]
                rain_3h = float((item.get("rain") or {}).get("3h", 0.0))
                days.append({
                    "date": dt_str,
                    "temperature": round(float(m.get("temp", 0)), 1),
                    "min_temperature": round(float(m.get("temp_min", 0)), 1),
                    "max_temperature": round(float(m.get("temp_max", 0)), 1),
                    "humidity": round(float(m.get("humidity", 0)), 1),
                    "conditions": w.get("main", "Clear"),
                    "rainfall_probability": round(float(item.get("pop", 0) * 100), 1),
                    "rainfall_mm": round(rain_3h, 1),
                    "wind_speed": round(float((item.get("wind") or {}).get("speed", 0)), 1),
                })
                if len(days) >= 5:
                    break
            if days:
                db.add(WeatherForecastSnapshot(
                    field_id=f.id,
                    provider="openweathermap",
                    expected_rain_mm=days[0]["rainfall_mm"],
                    rain_probability_pct=days[0]["rainfall_probability"],
                    fetched_at=now,
                ))
                db.commit()
            return {"field_id": f.id, "available": True, "freshness": "fresh", "fetched_at": now.isoformat(), "source": "openweathermap", "forecast": days}

    # 2. Secondary: Tomorrow.io with bounded retry
    if f.latitude and f.longitude and settings.TOMORROWIO_API_KEY:
        resp = await _http_get_with_retry(
            f"{settings.TOMORROWIO_BASE_URL}/weather/forecast",
            {"location": f"{f.latitude},{f.longitude}", "timesteps": "1d", "apikey": settings.TOMORROWIO_API_KEY},
        )
        if resp is not None and resp.status_code == 200:
            data = resp.json()
            daily = (data.get("timelines") or {}).get("daily") or []
            days = []
            for item in daily[:5]:
                vals = item.get("values", {})
                days.append({
                    "date": str(item.get("time", ""))[:10],
                    "temperature": round(float(vals.get("temperatureAvg", 26.0)), 1),
                    "min_temperature": round(float(vals.get("temperatureMin", 21.0)), 1),
                    "max_temperature": round(float(vals.get("temperatureMax", 31.0)), 1),
                    "humidity": round(float(vals.get("humidityAvg", 60.0)), 1),
                    "conditions": "Rain" if float(vals.get("precipitationProbabilityAvg", 0)) >= 50 else "Clear",
                    "rainfall_probability": round(float(vals.get("precipitationProbabilityAvg", 0)), 1),
                    "rainfall_mm": round(float(vals.get("rainAccumulationSum", 0)), 1),
                    "wind_speed": round(float(vals.get("windSpeedAvg", 2.0)), 1),
                })
            if days:
                db.add(WeatherForecastSnapshot(
                    field_id=f.id,
                    provider="tomorrowio",
                    expected_rain_mm=days[0]["rainfall_mm"],
                    rain_probability_pct=days[0]["rainfall_probability"],
                    fetched_at=now,
                ))
                db.commit()
            return {"field_id": f.id, "available": True, "freshness": "fresh", "fetched_at": now.isoformat(), "source": "tomorrowio", "forecast": days}

    # 3. Cached snapshot if recent (< 24h), otherwise explicitly unavailable (never fabricate forecast)
    snap = None
    try:
        snap = db.query(WeatherForecastSnapshot).filter(WeatherForecastSnapshot.field_id == f.id).order_by(desc(WeatherForecastSnapshot.fetched_at)).first()
    except Exception:
        db.rollback()
        snap = None
    if snap:
        age_h = (now - _aware(snap.fetched_at)).total_seconds() / 3600.0
        freshness = "fresh" if age_h <= 6.0 else ("delayed" if age_h <= 24.0 else "stale")
        return {
            "field_id": f.id,
            "available": freshness != "stale",
            "freshness": freshness,
            "fetched_at": _aware(snap.fetched_at).isoformat(),
            "source": snap.provider,
            "forecast": [{
                "date": _aware(snap.fetched_at).strftime("%Y-%m-%d"),
                "temperature": None,
                "rainfall_probability": snap.rain_probability_pct or 0.0,
                "rainfall_mm": snap.expected_rain_mm or 0.0,
                "conditions": "Cached Snapshot",
            }],
        }
    return {
        "field_id": f.id,
        "available": False,
        "freshness": "unavailable",
        "source": "unavailable",
        "reason": "no_weather_provider_configured_or_no_coordinates",
        "forecast": [],
    }
