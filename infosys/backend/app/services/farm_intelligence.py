"""Central Farm-Wide Intelligence Engine.

Evaluates ALL fields belonging to the authenticated farmer using latest valid
sensor readings, weather forecasts, irrigation history, crop growth stages,
and validated ML + FAO-56 agronomic constraints.

All interfaces (Home / Daily Brief, Weather, Ask Verdant, Field Details)
consume this single source of truth so recommendations never conflict.
"""

from __future__ import annotations

from dataclasses import dataclass, asdict
from datetime import datetime, timedelta, timezone
from typing import Any, Optional
from uuid import UUID

from sqlalchemy import desc
from sqlalchemy.orm import Session

from app.ml.features.serving_features import resolve_crop_stage
from app.ml.optimizer import OptimizerRequest, optimize_irrigation_schedule
from app.ml.serving_engine import serving_engine
from app.models.base import Alert, Field, Profile, SensorReading, WeatherRecord
from app.models.irrigation import IrrigationEvent
from app.models.platform import (
    CropCycle,
    DecisionSnapshot,
    FarmTimelineEvent,
    SoilAnalysis,
    VisionDiagnosis,
    WeatherForecastSnapshot,
)


def _aware(dt: Optional[datetime]) -> Optional[datetime]:
    if dt is None:
        return None
    return dt if dt.tzinfo is not None else dt.replace(tzinfo=timezone.utc)


def recompute_field_intelligence(
    db: Session,
    field: Field,
    *,
    trigger_reason: str = "recomputed",
    daily_water_budget_litres: float = 15000.0,
) -> DecisionSnapshot:
    """Recompute intelligence for a single field and persist a DecisionSnapshot if changed."""
    now = datetime.now(timezone.utc)

    latest_reading = (
        db.query(SensorReading)
        .filter(SensorReading.field_id == field.id, SensorReading.validation_status == "valid")
        .order_by(desc(SensorReading.recorded_at))
        .first()
    )
    prev_reading = None
    if latest_reading is not None:
        prev_reading = (
            db.query(SensorReading)
            .filter(
                SensorReading.field_id == field.id,
                SensorReading.validation_status == "valid",
                SensorReading.id != latest_reading.id,
            )
            .order_by(desc(SensorReading.recorded_at))
            .first()
        )

    latest_weather = (
        db.query(WeatherRecord)
        .filter(WeatherRecord.field_id == field.id)
        .order_by(desc(WeatherRecord.recorded_at))
        .first()
    )
    latest_forecast = (
        db.query(WeatherForecastSnapshot)
        .filter(WeatherForecastSnapshot.field_id == field.id)
        .order_by(desc(WeatherForecastSnapshot.fetched_at))
        .first()
    )
    last_irrigation = (
        db.query(IrrigationEvent)
        .filter(IrrigationEvent.field_id == field.id)
        .order_by(desc(IrrigationEvent.start_time))
        .first()
    )

    moisture_pct: Optional[float] = None
    age_hours: Optional[float] = None
    freshness = "missing"
    if latest_reading is not None:
        moisture_pct = round(float(latest_reading.moisture_percentage), 1)
        rec_at = _aware(latest_reading.recorded_at)
        age_hours = round((now - rec_at).total_seconds() / 3600.0, 1) if rec_at else None
        if age_hours is not None:
            if age_hours <= 6:
                freshness = "fresh"
            elif age_hours <= 24:
                freshness = "delayed"
            else:
                freshness = "stale"

    crop_meta = resolve_crop_stage(field.crop_type, field.growth_stage, field.soil_type)
    target_low = float(crop_meta["target_low"])
    target_high = float(crop_meta["target_high"])

    rain_forecast_24h = 0.0
    forecast_available = False
    if latest_forecast is not None and latest_forecast.expected_rain_mm is not None:
        rain_forecast_24h = float(latest_forecast.expected_rain_mm)
        forecast_available = True
    elif latest_weather is not None and latest_weather.rainfall is not None:
        rain_forecast_24h = float(latest_weather.rainfall)
        forecast_available = True

    ml_pred = serving_engine.predict({
        "field_id": field.id,
        "current_moisture": moisture_pct,
        "crop_type": field.crop_type,
        "soil_type": field.soil_type,
        "growth_stage": field.growth_stage,
        "area_acres": field.area_acres,
        "temp_c": latest_weather.temperature if latest_weather else 28.0,
        "humidity_pct": latest_weather.humidity if latest_weather else 60.0,
        "wind_speed_kmh": latest_weather.wind_speed if latest_weather else 6.0,
        "rain_forecast_24h_mm": rain_forecast_24h,
        "et0_mm": latest_weather.et0_mm if latest_weather and latest_weather.et0_mm else 4.5,
    })

    opt = optimize_irrigation_schedule(
        OptimizerRequest(
            field_id=field.id,
            area_acres=field.area_acres,
            crop_type=field.crop_type,
            growth_stage=field.growth_stage,
            soil_moisture_pct=moisture_pct,
            data_age_hours=age_hours,
            ml_predicted_moisture_24h=ml_pred["horizons"]["24h_moisture_pct"],
            ml_predicted_irrigation_mm=ml_pred["irrigation_requirement"]["estimated_mm"],
            rain_forecast_24h_mm=rain_forecast_24h,
            target_low_pct=target_low,
            target_high_pct=target_high,
            daily_water_budget_litres=daily_water_budget_litres,
        )
    )

    # Determine canonical status_code
    if moisture_pct is None:
        status_code = "missing_data"
        decision_label = "Check field — no sensor reading recorded"
    elif age_hours is not None and age_hours > 48.0:
        status_code = "stale_sensor"
        decision_label = "Verify moisture — reading is over 48h old"
    elif moisture_pct < target_low - 4.0:
        status_code = "critical"
        decision_label = f"Irrigate soon ({opt.recommended_litres:.0f} L)" if opt.recommended_litres > 0 else "Critical low moisture"
    elif opt.action == "irrigate":
        status_code = "attention"
        decision_label = f"Schedule irrigation ({opt.recommended_litres:.0f} L)"
    elif opt.action == "defer_rain":
        status_code = "watch_rain"
        decision_label = "Hold irrigation — rain expected"
    elif moisture_pct > target_high + 5.0:
        status_code = "attention_excess"
        decision_label = "Drainage check — moisture above target"
    else:
        status_code = "healthy"
        decision_label = "Moisture in healthy range"

    prev_snap = (
        db.query(DecisionSnapshot)
        .filter(DecisionSnapshot.field_id == field.id)
        .order_by(desc(DecisionSnapshot.created_at))
        .first()
    )

    snap = DecisionSnapshot(
        user_id=field.user_id,
        field_id=field.id,
        status_code=status_code,
        decision_label=decision_label,
        awc_pct=round(((moisture_pct - target_low) / max(1.0, target_high - target_low)) * 100.0, 1)
        if moisture_pct is not None
        else None,
        current_moisture_pct=moisture_pct,
        recommended_mm=opt.recommended_irrigation_mm,
        recommended_litres=opt.recommended_litres,
        provenance_engine=ml_pred["model_name"],
        trigger_reason=trigger_reason,
        summary=opt.summary,
    )
    db.add(snap)

    # Record resolved-alert or new-warning timeline event when status transitions
    if prev_snap is not None and prev_snap.status_code != status_code:
        was_alert = prev_snap.status_code in {"critical", "attention", "stale_sensor", "missing_data"}
        is_healthy = status_code in {"healthy", "watch_rain"}
        if was_alert and is_healthy:
            ev_key = f"resolved:{field.id}:{int(now.timestamp())}"
            db.add(
                FarmTimelineEvent(
                    event_key=ev_key,
                    user_id=field.user_id,
                    field_id=field.id,
                    event_type="alert_resolved",
                    title_en=f"{field.field_name}: Condition resolved",
                    title_hi=f"{field.field_name}: स्थिति सामान्य हुई",
                    title_kn=f"{field.field_name}: ಪರಿಸ್ಥಿತಿ ಸುಧಾರಿಸಿದೆ",
                    desc_en=f"Field moved from {prev_snap.status_code} to {status_code}.",
                    desc_hi=f"खेत {prev_snap.status_code} से {status_code} पर आ गया है।",
                    desc_kn=f"ಹೊಲವು {prev_snap.status_code} ನಿಂದ {status_code} ಗೆ ಬದಲಾಗಿದೆ.",
                    source="farm_intelligence",
                    supporting_data={"from": prev_snap.status_code, "to": status_code},
                    relevance_score=80,
                    action_href=f"/fields/{field.id}",
                    occurred_at=now,
                )
            )
        elif not was_alert and status_code in {"critical", "attention"}:
            ev_key = f"warning:{field.id}:{int(now.timestamp())}"
            db.add(
                FarmTimelineEvent(
                    event_key=ev_key,
                    user_id=field.user_id,
                    field_id=field.id,
                    event_type="new_warning",
                    title_en=f"{field.field_name}: {decision_label}",
                    title_hi=f"{field.field_name}: सिंचाई पर ध्यान दें",
                    title_kn=f"{field.field_name}: ನೀರಾವರಿ ಗಮನಿಸಿ",
                    desc_en=opt.summary,
                    desc_hi=opt.summary,
                    desc_kn=opt.summary,
                    source="farm_intelligence",
                    supporting_data={"status": status_code, "recommended_litres": opt.recommended_litres},
                    relevance_score=90,
                    action_href=f"/fields/{field.id}",
                    occurred_at=now,
                )
            )

    db.commit()
    db.refresh(snap)
    return snap


def evaluate_farm_intelligence(db: Session, user: Profile) -> dict[str, Any]:
    """Evaluate ALL fields belonging to the farmer and build farm-wide intelligence."""
    now = datetime.now(timezone.utc)
    fields = db.query(Field).filter(Field.user_id == user.id).order_by(Field.id.asc()).all()
    budget = user.daily_water_budget_litres or 15000.0

    field_evals: list[dict[str, Any]] = []
    priority_actions: list[dict[str, Any]] = []
    what_changed: list[dict[str, Any]] = []
    resolved_alerts: list[dict[str, Any]] = []

    urgency_rank = {
        "critical": 0,
        "attention": 1,
        "attention_excess": 2,
        "stale_sensor": 3,
        "missing_data": 4,
        "watch_rain": 5,
        "healthy": 6,
    }

    for field in fields:
        latest_reading = (
            db.query(SensorReading)
            .filter(SensorReading.field_id == field.id, SensorReading.validation_status == "valid")
            .order_by(desc(SensorReading.recorded_at))
            .first()
        )
        prev_reading = None
        if latest_reading is not None:
            prev_reading = (
                db.query(SensorReading)
                .filter(
                    SensorReading.field_id == field.id,
                    SensorReading.validation_status == "valid",
                    SensorReading.id != latest_reading.id,
                )
                .order_by(desc(SensorReading.recorded_at))
                .first()
            )
        last_irrigation = (
            db.query(IrrigationEvent)
            .filter(IrrigationEvent.field_id == field.id)
            .order_by(desc(IrrigationEvent.start_time))
            .first()
        )
        latest_weather = (
            db.query(WeatherRecord)
            .filter(WeatherRecord.field_id == field.id)
            .order_by(desc(WeatherRecord.recorded_at))
            .first()
        )
        latest_forecast = (
            db.query(WeatherForecastSnapshot)
            .filter(WeatherForecastSnapshot.field_id == field.id)
            .order_by(desc(WeatherForecastSnapshot.fetched_at))
            .first()
        )
        latest_vision = (
            db.query(VisionDiagnosis)
            .filter(VisionDiagnosis.field_id == field.id)
            .order_by(desc(VisionDiagnosis.created_at))
            .first()
        )
        latest_soil = (
            db.query(SoilAnalysis)
            .filter(SoilAnalysis.field_id == field.id)
            .order_by(desc(SoilAnalysis.sampled_at))
            .first()
        )
        active_cycle = (
            db.query(CropCycle)
            .filter(CropCycle.field_id == field.id, CropCycle.status == "active")
            .order_by(desc(CropCycle.sowing_date))
            .first()
        )

        # Recompute or use recent snapshot (<15m old)
        recent_snaps = (
            db.query(DecisionSnapshot)
            .filter(DecisionSnapshot.field_id == field.id)
            .order_by(desc(DecisionSnapshot.created_at))
            .limit(2)
            .all()
        )
        recent_snap = recent_snaps[0] if recent_snaps else None
        prev_snap_hist = recent_snaps[1] if len(recent_snaps) > 1 else None
        snap_age_min = None
        if recent_snap and recent_snap.created_at:
            snap_age_min = (now - _aware(recent_snap.created_at)).total_seconds() / 60.0
        if recent_snap is None or snap_age_min is None or snap_age_min > 15.0:
            snap = recompute_field_intelligence(
                db, field, trigger_reason="farm_evaluation", daily_water_budget_litres=budget
            )
        else:
            snap = recent_snap

        crop_meta = resolve_crop_stage(field.crop_type, field.growth_stage, field.soil_type)
        moisture_pct = snap.current_moisture_pct
        age_hours = None
        freshness = "missing"
        if latest_reading is not None:
            age_hours = round((now - _aware(latest_reading.recorded_at)).total_seconds() / 3600.0, 1)
            freshness = "fresh" if age_hours <= 6 else ("delayed" if age_hours <= 24 else "stale")

        days_since_irr = None
        if last_irrigation is not None:
            days_since_irr = round((now - _aware(last_irrigation.start_time)).total_seconds() / 86400.0, 1)

        rain_mm = None
        forecast_freshness = "unavailable"
        if latest_forecast is not None and latest_forecast.expected_rain_mm is not None:
            rain_mm = float(latest_forecast.expected_rain_mm)
            f_age_h = (now - _aware(latest_forecast.fetched_at)).total_seconds() / 3600.0
            forecast_freshness = "fresh" if f_age_h <= 6 else "delayed"
        elif latest_weather is not None and latest_weather.rainfall is not None:
            rain_mm = float(latest_weather.rainfall)
            forecast_freshness = "observed_only"

        # 3-4 concise evidence-based bullet points
        points: list[str] = []
        if moisture_pct is None:
            points.append("No soil moisture measurement is recorded for this field yet.")
        elif moisture_pct < crop_meta["target_low"]:
            points.append(
                f"Soil moisture ({moisture_pct:.1f}%) is below the {field.crop_type} {field.growth_stage} target ({crop_meta['target_low']:.0f}–{crop_meta['target_high']:.0f}%)."
            )
        elif moisture_pct > crop_meta["target_high"]:
            points.append(
                f"Soil moisture ({moisture_pct:.1f}%) is above the target range ({crop_meta['target_low']:.0f}–{crop_meta['target_high']:.0f}%)."
            )
        else:
            points.append(
                f"Soil moisture ({moisture_pct:.1f}%) is within the suitable range ({crop_meta['target_low']:.0f}–{crop_meta['target_high']:.0f}%)."
            )

        if rain_mm is None:
            points.append("Live rainfall forecast is unavailable; do not assume rain without checking.")
        elif rain_mm >= 5.0:
            points.append(f"Expected rainfall ({rain_mm:.1f} mm) may reduce or defer irrigation need.")
        else:
            points.append("No meaningful rainfall is expected during the 24-hour forecast window.")

        if days_since_irr is not None:
            points.append(f"Last recorded irrigation was {days_since_irr:.1f} days ago.")
        else:
            points.append("No irrigation events have been logged for this field yet.")

        if snap.recommended_litres > 0:
            points.append(f"Recommended action: {snap.decision_label}.")

        field_eval = {
            "field_id": field.id,
            "field_name": field.field_name,
            "crop_type": field.crop_type,
            "growth_stage": field.growth_stage,
            "soil_type": field.soil_type,
            "area_acres": field.area_acres,
            "status_code": snap.status_code,
            "decision_label": snap.decision_label,
            "current_moisture_pct": moisture_pct,
            "target_low_pct": crop_meta["target_low"],
            "target_high_pct": crop_meta["target_high"],
            "evidence_freshness": freshness,
            "data_age_hours": age_hours,
            "recommended_mm": snap.recommended_mm,
            "recommended_litres": snap.recommended_litres,
            "rain_forecast_mm": rain_mm,
            "forecast_freshness": forecast_freshness,
            "days_since_last_irrigation": days_since_irr,
            "provenance_engine": snap.provenance_engine,
            "latest_vision_diagnosis": {
                "label": latest_vision.diagnosis_label,
                "confidence": latest_vision.confidence,
                "created_at": _aware(latest_vision.created_at).isoformat(),
            } if latest_vision else None,
            "latest_soil_ph": latest_soil.ph if latest_soil else None,
            "active_crop_variety": active_cycle.variety if active_cycle else None,
            "summary_points": points[:4],
            "urgency_rank": urgency_rank.get(snap.status_code, 9),
        }
        field_evals.append(field_eval)

        if prev_snap_hist is not None and abs((snap.recommended_litres or 0.0) - (prev_snap_hist.recommended_litres or 0.0)) >= 200.0:
            what_changed.append({
                "field_id": field.id,
                "field_name": field.field_name,
                "change_type": "prediction_change",
                "description": (
                    f"{field.field_name}: irrigation recommendation changed from "
                    f"{prev_snap_hist.recommended_litres:.0f} L to {snap.recommended_litres:.0f} L."
                ),
                "occurred_at": _aware(snap.created_at).isoformat(),
            })

        if last_irrigation is not None and _aware(last_irrigation.start_time) >= now - timedelta(hours=24):
            vol_str = f"{last_irrigation.water_volume_litres:.0f} L" if last_irrigation.water_volume_litres is not None else "unmeasured volume"
            what_changed.append({
                "field_id": field.id,
                "field_name": field.field_name,
                "change_type": "recent_irrigation",
                "description": f"{field.field_name}: irrigated ({vol_str}) in the last 24 hours.",
                "occurred_at": _aware(last_irrigation.start_time).isoformat(),
            })

        if snap.status_code in {"critical", "attention", "attention_excess", "stale_sensor", "missing_data"}:
            priority_actions.append({
                "field_id": field.id,
                "field_name": field.field_name,
                "crop_type": field.crop_type,
                "urgency": "high" if snap.status_code == "critical" else "medium",
                "status_code": snap.status_code,
                "main_issue": snap.decision_label,
                "why_it_matters": points[0],
                "recommended_next_step": snap.summary or snap.decision_label,
                "evidence_freshness": freshness,
                "confidence": "high" if freshness == "fresh" else "low",
                "action_href": f"/fields/{field.id}",
            })

        if latest_reading is not None and prev_reading is not None:
            delta = round(latest_reading.moisture_percentage - prev_reading.moisture_percentage, 1)
            if abs(delta) >= 2.0:
                what_changed.append({
                    "field_id": field.id,
                    "field_name": field.field_name,
                    "change_type": "moisture_change",
                    "delta_pct": delta,
                    "description": f"{field.field_name}: moisture {'increased' if delta > 0 else 'decreased'} by {abs(delta):.1f}% to {latest_reading.moisture_percentage:.1f}%.",
                    "occurred_at": _aware(latest_reading.recorded_at).isoformat(),
                })

    priority_actions.sort(key=lambda x: urgency_rank.get(x["status_code"], 9))
    field_evals.sort(key=lambda x: x["urgency_rank"])

    recent_resolved = (
        db.query(FarmTimelineEvent)
        .filter(
            FarmTimelineEvent.user_id == user.id,
            FarmTimelineEvent.event_type == "alert_resolved",
            FarmTimelineEvent.occurred_at >= now - timedelta(days=3),
        )
        .order_by(desc(FarmTimelineEvent.occurred_at))
        .limit(5)
        .all()
    )
    for ev in recent_resolved:
        resolved_alerts.append({
            "field_id": ev.field_id,
            "title": ev.title_en,
            "description": ev.desc_en,
            "occurred_at": _aware(ev.occurred_at).isoformat(),
        })

    attention_count = sum(1 for f in field_evals if f["status_code"] in {"critical", "attention", "attention_excess"})
    healthy_count = sum(1 for f in field_evals if f["status_code"] in {"healthy", "watch_rain"})
    stale_or_missing = sum(1 for f in field_evals if f["status_code"] in {"stale_sensor", "missing_data"})

    if len(fields) == 0:
        overall = "no_fields_registered"
    elif any(f["status_code"] == "critical" for f in field_evals):
        overall = "action_required"
    elif attention_count > 0 or stale_or_missing > 0:
        overall = "attention_needed"
    else:
        overall = "healthy"

    # Weather impact summary across farm
    rain_fields = [f for f in field_evals if (f["rain_forecast_mm"] or 0.0) >= 5.0]
    unavailable_weather_count = sum(1 for f in field_evals if f["forecast_freshness"] == "unavailable")
    weather_impact = {
        "fields_with_expected_rain": len(rain_fields),
        "unavailable_forecast_fields": unavailable_weather_count,
        "headline": (
            f"Meaningful rain expected across {len(rain_fields)} field(s); irrigation can be deferred where moisture is not critical."
            if rain_fields
            else (
                "Live weather forecast is currently unavailable for one or more fields; verify local conditions before skipping irrigation."
                if unavailable_weather_count > 0
                else "No significant rainfall expected in the next 24 hours; follow soil-moisture schedules."
            )
        ),
    }

    return {
        "generated_at": now.isoformat(),
        "farm_overview": {
            "total_fields": len(fields),
            "fields_requiring_attention": attention_count,
            "healthy_fields": healthy_count,
            "stale_or_missing_fields": stale_or_missing,
            "overall_condition": overall,
        },
        "priority_actions": priority_actions,
        "fields": field_evals,
        "weather_impact": weather_impact,
        "what_changed": what_changed[:8],
        "resolved_alerts": resolved_alerts,
    }
