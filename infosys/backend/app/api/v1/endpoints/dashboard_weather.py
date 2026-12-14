"""1:1 Dashboard & Weather endpoints matching infosys/api/internal/api/dashboard.go and weather.go."""

from __future__ import annotations

from collections import defaultdict
from datetime import datetime, timedelta, timezone
from statistics import mean
from typing import Optional

import httpx
from fastapi import APIRouter, Depends, HTTPException, Query
from sqlalchemy import and_, desc, func, select
from sqlalchemy.orm import Session

from app.api.deps import get_current_user
from app.core.config import settings
from app.core.database import get_db
from app.models import (
    AlertEvent,
    CropCycle,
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

from app.services.weather_context import weather_context_from_records

dashboard_router = APIRouter()
weather_router = APIRouter()


def _aware(dt: Optional[datetime]) -> Optional[datetime]:
    if dt is None:
        return None
    return dt if dt.tzinfo is not None else dt.replace(tzinfo=timezone.utc)


def build_field_summaries(
    db: Session, user_id, field_id: int | None = None, *, include_irrigation_weather: bool = False,
) -> list[dict]:
    now = datetime.now(timezone.utc)
    cutoff_120h = now - timedelta(hours=120)

    def latest_id(model, *ordering, filters=()):
        return (
            select(model.id)
            .where(model.field_id == Field.id, *filters)
            .order_by(*ordering, model.id.desc())
            .limit(1)
            .correlate(Field)
            .scalar_subquery()
        )

    active_crop_filters = (CropCycle.user_id == user_id, CropCycle.status == "active")
    active_crop_count = (
        select(func.count(CropCycle.id))
        .where(CropCycle.field_id == Field.id, *active_crop_filters)
        .correlate(Field)
        .scalar_subquery()
    )
    recorded_rain = (
        select(func.sum(WeatherRecord.rainfall))
        .where(WeatherRecord.field_id == Field.id, WeatherRecord.recorded_at >= cutoff_120h)
        .correlate(Field)
        .scalar_subquery()
    )
    query = (
        select(Field, SensorReading, Sensor, CropCycle, SoilAnalysis, WeatherRecord, VisionDiagnosis,
               IrrigationSchedule, recorded_rain)
        .outerjoin(SensorReading, SensorReading.id == latest_id(SensorReading, SensorReading.recorded_at.desc()))
        .outerjoin(Sensor, Sensor.id == latest_id(Sensor, Sensor.id.asc()))
        .outerjoin(CropCycle, and_(CropCycle.id == latest_id(CropCycle, filters=active_crop_filters),
                                  active_crop_count == 1))
        .outerjoin(SoilAnalysis, SoilAnalysis.id == latest_id(SoilAnalysis, SoilAnalysis.sampled_at.desc()))
        .outerjoin(WeatherRecord, WeatherRecord.id == latest_id(WeatherRecord, WeatherRecord.recorded_at.desc()))
        .outerjoin(VisionDiagnosis, VisionDiagnosis.id == latest_id(VisionDiagnosis, VisionDiagnosis.created_at.desc()))
        .outerjoin(IrrigationSchedule, IrrigationSchedule.id == latest_id(
            IrrigationSchedule, IrrigationSchedule.scheduled_date.desc()))
        .where(Field.user_id == user_id)
        .order_by(Field.id)
    )
    if field_id is not None:
        query = query.where(Field.id == field_id)
    if include_irrigation_weather:
        query = query.add_columns(WeatherForecastSnapshot).outerjoin(
            WeatherForecastSnapshot,
            WeatherForecastSnapshot.id == latest_id(
                WeatherForecastSnapshot,
                WeatherForecastSnapshot.fetched_at.desc(),
                filters=(WeatherForecastSnapshot.forecast_horizon_hours == 24,
                         WeatherForecastSnapshot.fetched_at <= now),
            ),
        )

    out = []
    for f, latest, sensor, active_cycle, soil_rec, latest_w, latest_diag, latest_sched, rain_sum, *forecast in db.execute(query):
        crop = active_cycle.crop_type if active_cycle else f.crop_type
        sowing = active_cycle.sowing_date if active_cycle else f.sowing_date
        if sowing is not None and not isinstance(sowing, datetime):
            sowing = datetime.combine(sowing, datetime.min.time(), tzinfo=timezone.utc)
        stage = active_cycle.current_stage if active_cycle else f.growth_stage
        growth_info = compute_crop_growth_stage(crop, sowing, stage)
        effective_stage = stage if active_cycle else growth_info["current_stage"]
        thr = crop_thresholds(crop, f.soil_type, effective_stage)
        low, high = thr["threshold_low"], thr["threshold_high"]

        ph_eval = evaluate_soil_ph(crop, soil_rec.ph if soil_rec else None, f.soil_type)
        rain_120h_mm = round(rain_sum, 1) if rain_sum is not None else None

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
        elif freshness == "stale":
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
            "crop_type": crop,
            "soil_type": f.soil_type,
            "growth_stage": effective_stage,
            "growth_stage_info": growth_info,
            "sowing_date": sowing.date().isoformat() if sowing else None,
            "area_acres": f.area_acres,
            "location": f.location,
            "latest_moisture": moisture,
            "soil_temperature": round(float(latest.soil_temperature), 1) if latest and latest.soil_temperature is not None else None,
            "moisture_condition": cond,
            "last_updated": rec_at.isoformat() if rec_at else None,
            "has_sensor": sensor is not None,
            "sensor_identifier": sensor.sensor_identifier if sensor else None,
            "sensor_id": sensor.id if sensor else None,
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
            "latest_rain_prob": round(latest_w.rainfall_probability, 1) if latest_w and latest_w.rainfall_probability is not None else None,
            "latest_disease": {
                "label": latest_diag.diagnosis_label,
                "confidence": round(latest_diag.confidence, 2) if latest_diag.confidence is not None else None,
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
        if include_irrigation_weather:
            out[-1]["irrigation_weather"] = weather_context_from_records(latest_w, forecast[0], now=now)
    return out


@dashboard_router.get("/fields")
def dashboard_fields(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    return build_field_summaries(db, current_user.id)


@dashboard_router.get("/summary")
def dashboard_summary(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    summaries = build_field_summaries(db, current_user.id)
    moistures = [s["latest_moisture"] for s in summaries
                 if s["latest_moisture"] is not None and s["freshness"] in {"fresh", "delayed"}]
    rain = [s["rain_120h_mm"] for s in summaries if s["rain_120h_mm"] is not None]
    avg_m = round(sum(moistures) / len(moistures), 1) if moistures else None
    counts: dict[str, int] = {}
    latest_upd = None
    for s in summaries:
        counts[s["status"]] = counts.get(s["status"], 0) + 1
        if s["last_updated"] and (latest_upd is None or s["last_updated"] > latest_upd):
            latest_upd = s["last_updated"]
    return {
        "total_fields": len(summaries),
        "average_moisture": avg_m,
        "average_rain_120h_mm": round(sum(rain) / len(rain), 1) if rain else None,
        "fields_requiring_attention": sum(1 for s in summaries if s["requires_attention"]),
        "fields_with_no_data": sum(1 for s in summaries if s["latest_moisture"] is None),
        "latest_sensor_update": latest_upd,
        "status_counts": counts,
    }


@dashboard_router.get("/alerts")
def dashboard_alerts(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    rows = db.query(AlertEvent, Field).join(Field, Field.id == AlertEvent.field_id).filter(
        Field.user_id == current_user.id, AlertEvent.farmer_id == current_user.id,
        AlertEvent.status.in_(["active", "acknowledged"]),
    ).order_by(AlertEvent.created_at.desc()).limit(100).all()
    return [{"id": str(alert.id), "field_id": field.id, "field_name": field.field_name,
             "type": alert.alert_type, "severity": alert.severity, "message": alert.description,
             "status": alert.status, "created_at": alert.created_at}
            for alert, field in rows]


@dashboard_router.post("/backfill-128h")
def dashboard_backfill_128h(
    force: bool = Query(False),
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    raise HTTPException(status_code=410, detail="Synthetic backfills have been retired. Import measured readings instead.")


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
    measured_weather = [row for row in weather if row.rainfall is not None]
    counts = {"rainy": 0, "humid": 0, "dry": 0}
    for row in measured_weather:
        key = "rainy" if row.rainfall > 0.2 else "humid" if row.humidity >= 75 else "dry"
        counts[key] += 1
    return {
        "field_id": f.id,
        "field_name": f.field_name,
        "hours": hours,
        "rainfall_total_mm": round(sum(row.rainfall for row in measured_weather), 1) if measured_weather else None,
        "weather_counts": counts,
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
                "rainfall_mm": round(w.rainfall, 1) if w.rainfall is not None else None,
                "rainfall_probability": round(w.rainfall_probability, 1) if w.rainfall_probability is not None else None,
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
    now = datetime.now(timezone.utc)
    cached = db.query(WeatherRecord).filter(
        WeatherRecord.field_id == f.id, WeatherRecord.recorded_at <= now,
    ).order_by(desc(WeatherRecord.recorded_at)).first()
    recent = cached and now - _aware(cached.recorded_at) < timedelta(hours=1)
    if not recent and f.latitude is not None and f.longitude is not None and settings.OPENWEATHERMAP_API_KEY:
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
                    temperature=round(float(main["temp"]), 1),
                    humidity=round(float(main["humidity"]), 1),
                    rainfall=round(float((d.get("rain") or {}).get("1h", 0.0)), 1),
                    rainfall_probability=None,
                    wind_speed=round(float(d["wind"]["speed"]), 1),
                    recorded_at=datetime.fromtimestamp(d["dt"], tz=timezone.utc),
                )
                if not cached or _aware(rec.recorded_at) > _aware(cached.recorded_at):
                    db.add(rec)
                    db.commit()
                return {
                    "field_id": f.id,
                    "available": True,
                    "source": "openweathermap",
                    "temperature": rec.temperature,
                    "conditions": w.get("main"),
                    "humidity": rec.humidity,
                    "rainfall": rec.rainfall,
                    "rainfall_probability": rec.rainfall_probability,
                    "wind_speed": rec.wind_speed,
                    "recorded_at": rec.recorded_at.isoformat(),
                    "cached": False,
                }
        except Exception:
            pass

    if cached:
        return {
            "field_id": f.id,
            "available": True,
            "source": cached.provider,
            "temperature": cached.temperature,
            "conditions": "Cached",
            "humidity": cached.humidity,
            "rainfall": cached.rainfall,
            "rainfall_probability": cached.rainfall_probability,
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
    if f.latitude is not None and f.longitude is not None and settings.OPENWEATHERMAP_API_KEY:
        resp = await _http_get_with_retry(
            f"{settings.OPENWEATHERMAP_BASE_URL}/forecast",
            {"lat": f.latitude, "lon": f.longitude, "appid": settings.OPENWEATHERMAP_API_KEY, "units": "metric"},
        )
        if resp is not None and resp.status_code == 200:
            try:
                intervals = sorted(
                    ((datetime.fromtimestamp(item["dt"], tz=timezone.utc), item)
                     for item in resp.json()["list"]), key=lambda pair: pair[0],
                )
                intervals = [(at, item) for at, item in intervals if at > now]
                by_day = defaultdict(list)
                unique_intervals = {}
                for at, item in intervals:
                    unique_intervals[at] = item
                for at, item in unique_intervals.items():
                    by_day[at.date()].append(item)
                days = []
                for forecast_date, items in list(by_day.items())[:5]:
                    temps = [item["main"]["temp"] for item in items]
                    rain = [float((item.get("rain") or {}).get("3h", 0.0)) for item in items]
                    probabilities = [item["pop"] for item in items if item.get("pop") is not None]
                    days.append({
                        "date": forecast_date.isoformat(), "temperature": round(mean(temps), 1),
                        "min_temperature": round(min(temps), 1), "max_temperature": round(max(temps), 1),
                        "humidity": round(mean(item["main"]["humidity"] for item in items), 1),
                        "conditions": (items[0].get("weather") or [{}])[0].get("main"),
                        "rainfall_probability": round(max(probabilities) * 100, 1) if probabilities else None,
                        "rainfall_mm": round(sum(rain), 1),
                        "wind_speed": round(mean(item["wind"]["speed"] for item in items), 1),
                    })
                next_day = [item for at, item in unique_intervals.items() if at <= now + timedelta(hours=24)]
                if len(next_day) == 8:
                    probability = [item["pop"] for item in next_day if item.get("pop") is not None]
                    db.add(WeatherForecastSnapshot(
                        field_id=f.id, provider="openweathermap",
                        expected_rain_mm=round(sum(float((item.get("rain") or {}).get("3h", 0.0)) for item in next_day), 2),
                        rain_probability_pct=round(max(probability) * 100, 1) if probability else None,
                        fetched_at=now, target_timestamp=now + timedelta(hours=24),
                        horizon_hours=24, forecast_horizon_hours=24,
                    ))
                    db.commit()
                if days:
                    return {"field_id": f.id, "available": True, "freshness": "fresh", "fetched_at": now.isoformat(),
                            "source": "openweathermap", "forecast": days}
            except (TypeError, ValueError, KeyError, OverflowError):
                pass

    # 2. Secondary: Tomorrow.io with bounded retry
    if f.latitude is not None and f.longitude is not None and settings.TOMORROWIO_API_KEY:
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
                    "temperature": round(float(vals["temperatureAvg"]), 1) if vals.get("temperatureAvg") is not None else None,
                    "min_temperature": round(float(vals["temperatureMin"]), 1) if vals.get("temperatureMin") is not None else None,
                    "max_temperature": round(float(vals["temperatureMax"]), 1) if vals.get("temperatureMax") is not None else None,
                    "humidity": round(float(vals["humidityAvg"]), 1) if vals.get("humidityAvg") is not None else None,
                    "conditions": None,
                    "rainfall_probability": round(float(vals["precipitationProbabilityAvg"]), 1) if vals.get("precipitationProbabilityAvg") is not None else None,
                    "rainfall_mm": round(float(vals["rainAccumulationSum"]), 1) if vals.get("rainAccumulationSum") is not None else None,
                    "wind_speed": round(float(vals["windSpeedAvg"]), 1) if vals.get("windSpeedAvg") is not None else None,
                })
            if days:
                return {"field_id": f.id, "available": True, "freshness": "fresh", "fetched_at": now.isoformat(),
                        "source": "tomorrowio", "forecast": days}

    # 3. Cached snapshot if recent (< 24h), otherwise explicitly unavailable (never fabricate forecast)
    snap = None
    try:
        snap = db.query(WeatherForecastSnapshot).filter(WeatherForecastSnapshot.field_id == f.id, WeatherForecastSnapshot.forecast_horizon_hours == 24).order_by(desc(WeatherForecastSnapshot.fetched_at)).first()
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
                "rainfall_probability": snap.rain_probability_pct,
                "rainfall_mm": snap.expected_rain_mm,
                "conditions": "24-hour cached forecast",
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
