"""ML Model Registry Metadata, Safety Gates & Prediction Persistence Bridge.

Connects the Verdant ML inference service (services/ml-irrigation) with PostgreSQL
irrigation_predictions and enforces strict validation gates before any ML output
can influence agricultural alerts.
"""

from __future__ import annotations

import math
from datetime import datetime, timedelta, timezone
from statistics import stdev
from zoneinfo import ZoneInfo
from typing import Any, Optional

import httpx
from sqlalchemy import desc
from sqlalchemy.orm import Session

from app.core.config import settings
from app.models import Field, IrrigationEvent, IrrigationPrediction, SensorReading, WeatherRecord
from app.services.agronomy import compute_crop_growth_stage, crop_thresholds
from app.services.farm_evidence import field_cycles
from app.services.weather_context import get_live_weather_context, has_inference_weather

# Documented model registry metadata derived from services/ml-irrigation/benchmark_report.json & registry.json
ML_MODEL_CATALOG: dict[str, dict[str, Any]] = {
    "GradientBoosting": {
        "model_name": "GradientBoosting",
        "approved_versions": {"2.0.0", "2.1.0"},
        "mlflow_run_id": "3413de3834cc45a88af7709186303073",
        "registry_run_id": "8b716a0e-3a2",
        "training_dataset": "Soil Moisture, Irrigation Actuator and Weather Dataset (hash 6f6a6ad000fa8299, 13,815 samples)",
        "feature_schema_version": "v2.0",
        "supported_horizons_hours": [6, 12, 24, 48],
        "supported_crops": {"tomato", "tomato_open_field", "tomato_pots", "zucchini", "blueberry"},
        "metrics": {
            "moisture_mae_pp": 3.159,
            "moisture_rmse_pp": 5.25,
            "moisture_r2": 0.7913,
            "irrigation_mae_mm": 0.331,
            "irrigation_r2": 0.9068,
            "beats_persistence_moisture": False,
        },
        "validation_status": "conditional",
        "known_limitations": (
            "Moisture 24h forecast MAE (3.159 pp) does not beat persistence baseline (3.067 pp). "
            "Trained on 5 sectors (tomato, zucchini, blueberry); other crops are out-of-distribution "
            "and must rely on deterministic FAO-56 rules. Never use alone for CRITICAL alerts."
        ),
    },
    "VerdantIrrigationEnsemble": {
        "model_name": "VerdantIrrigationEnsemble",
        "approved_versions": {"2.1.0"},
        "mlflow_run_id": "3413de3834cc45a88af7709186303073",
        "registry_run_id": "8b716a0e-3a2",
        "training_dataset": "Soil Moisture, Irrigation Actuator and Weather Dataset (hash 6f6a6ad000fa8299, 13,815 samples)",
        "feature_schema_version": "v2.0",
        "supported_horizons_hours": [6, 12, 24, 48],
        "supported_crops": {"tomato", "tomato_open_field", "tomato_pots", "zucchini", "blueberry"},
        "metrics": {
            "moisture_mae_pp": 3.159,
            "irrigation_mae_mm": 0.331,
            "irrigation_r2": 0.9068,
            "beats_persistence_moisture": False,
        },
        "validation_status": "conditional",
        "known_limitations": "Same sector coverage as GradientBoosting; irrigation demand validated (R2=0.9068), moisture forecast conditional.",
    },
    "FAO56WaterBalance": {
        "model_name": "FAO56WaterBalance",
        "approved_versions": {"1.0.0"},
        "mlflow_run_id": "deterministic-fao56",
        "registry_run_id": "deterministic-fao56",
        "training_dataset": "FAO-56 Penman-Monteith / Hargreaves reference ET0 physics",
        "feature_schema_version": "v2.0",
        "supported_horizons_hours": [24],
        "supported_crops": {"*"},
        "metrics": {"irrigation_mae_mm": 0.002, "irrigation_r2": 1.0},
        "validation_status": "validated",
        "known_limitations": "Deterministic water-balance baseline; assumes uniform soil moisture distribution.",
    },
}


def registered_inference_model(data: dict, crop_type: str) -> dict | None:
    name, version = data.get("model_name"), data.get("model_version")
    meta = ML_MODEL_CATALOG.get(name)
    if (not meta or name == "FAO56WaterBalance" or name not in settings.approved_ml_models
            or version not in settings.approved_ml_versions or version not in meta["approved_versions"]
            or crop_type.strip().lower() not in meta["supported_crops"]
            or data.get("feature_schema_version") != meta["feature_schema_version"]
            or data.get("registry_run_id") != meta["registry_run_id"]):
        return None
    return meta


def _aware(dt: Optional[datetime]) -> Optional[datetime]:
    if dt is None:
        return None
    return dt if dt.tzinfo is not None else dt.replace(tzinfo=timezone.utc)


def validate_prediction_for_alerts(
    *,
    model_name: str,
    model_version: str,
    crop_type: str,
    predicted_moisture: Optional[float],
    confidence: Optional[float],
    confidence_min: float,
    prediction_age_hours: Optional[float],
    horizon_hours: int,
    status: str = "ok",
    sensor_fresh_hours: Optional[float] = None,
    max_prediction_age_hours: float = 12.0,
    max_sensor_age_hours: float = 24.0,
) -> tuple[bool, str, dict[str, Any]]:
    """Enforce strict ML safety gates before using a prediction in alert evaluation."""
    if status != "ok":
        return False, f"prediction_status_{status}", {}
    if predicted_moisture is None or math.isnan(predicted_moisture) or math.isinf(predicted_moisture):
        return False, "missing_or_invalid_prediction", {}
    if predicted_moisture < 0.0 or predicted_moisture > 100.0:
        return False, "prediction_out_of_physical_bounds", {}
    if prediction_age_hours is None or not 0 <= prediction_age_hours <= max_prediction_age_hours:
        return False, "stale_prediction", {}
    if sensor_fresh_hours is not None and sensor_fresh_hours > max_sensor_age_hours:
        return False, "stale_sensor_input", {}
    if confidence is None or not confidence_min <= confidence <= 1.0:
        return False, "low_confidence_prediction", {}

    m_name = (model_name or "").strip()
    m_ver = (model_version or "").strip()
    if m_name not in settings.approved_ml_models:
        return False, "unapproved_model_name", {}
    if m_ver not in settings.approved_ml_versions:
        return False, "unapproved_model_version", {}

    meta = ML_MODEL_CATALOG.get(m_name)
    if meta:
        if m_ver not in meta["approved_versions"]:
            return False, "unapproved_model_version", {}
        if horizon_hours not in meta["supported_horizons_hours"]:
            return False, "unsupported_prediction_horizon", {}
        c_key = (crop_type or "").strip().lower()
        supported = meta["supported_crops"]
        if "*" not in supported and c_key not in supported:
            return False, "unsupported_crop_for_ml_model", {}

    return True, "ok", (meta or {})


def field_inference_inputs(db: Session, field: Field, now: datetime) -> tuple[dict, SensorReading] | None:
    readings = db.query(SensorReading).filter(
        SensorReading.field_id == field.id, SensorReading.recorded_at.between(now - timedelta(hours=26), now),
        SensorReading.validation_status.notin_(["invalid", "quarantined", "corrupt"]),
        SensorReading.moisture_percentage.between(0, 100),
    ).order_by(SensorReading.recorded_at.desc(), SensorReading.id.desc()).all()
    if not readings:
        return None
    latest = readings[0]
    observed = _aware(latest.recorded_at)
    age = (now - observed).total_seconds() / 3600
    weather = get_live_weather_context(db, field.id, now=now)
    if age > 24 or not has_inference_weather(weather):
        return None
    cycles = field_cycles(db, field.user_id, [field.id])
    if len(cycles) > 1:
        return None
    crop = cycles[0].crop_type if cycles else field.crop_type
    stage = (cycles[0].current_stage if cycles else
             compute_crop_growth_stage(crop, field.sowing_date, field.growth_stage)["current_stage"])
    if crop.strip().lower() not in ML_MODEL_CATALOG["VerdantIrrigationEnsemble"]["supported_crops"]:
        return None
    threshold = crop_thresholds(crop, field.soil_type, stage)
    local_time = now.astimezone(ZoneInfo("Asia/Kolkata"))
    payload = {
        "field_id": field.id, "crop_type": crop, "soil_type": field.soil_type, "growth_stage": stage,
        "area_acres": field.area_acres, "moisture_now": latest.moisture_percentage, "data_age_hours": age,
        "weather_temp_c": weather["temperature_c"], "weather_humidity_pct": weather["humidity_pct"],
        "rain_forecast_24h_mm": weather["rainfall_24h_mm"], "target_low_pct": threshold["threshold_low"],
        "target_high_pct": threshold["threshold_high"], "hour_of_day": local_time.hour,
        "day_of_year": local_time.timetuple().tm_yday,
    }
    for hours in (1, 3, 6, 12, 24):
        target = observed - timedelta(hours=hours)
        earlier = min(readings, key=lambda row: abs((_aware(row.recorded_at) - target).total_seconds()))
        if abs((_aware(earlier.recorded_at) - target).total_seconds()) <= 1800:
            payload[f"delta_{hours}h"] = latest.moisture_percentage - earlier.moisture_percentage
    recent_moistures = [row.moisture_percentage for row in readings if _aware(row.recorded_at) >= observed - timedelta(hours=6)]
    if len(recent_moistures) >= 3:
        payload["std_6h"] = stdev(recent_moistures)
    weather_rows = db.query(WeatherRecord).filter(
        WeatherRecord.field_id == field.id, WeatherRecord.recorded_at.between(now - timedelta(hours=72), now),
    ).all()
    for hours in (24, 72):
        observations = [row for row in weather_rows if _aware(row.recorded_at) >= now - timedelta(hours=hours)]
        if observations and all(row.rainfall is not None for row in observations):
            payload[f"rain_past_{hours}h_mm"] = sum(row.rainfall for row in observations)
        if hours == 24 and observations:
            payload["temp_mean_24h_c"] = sum(row.temperature for row in observations) / len(observations)
    events = db.query(IrrigationEvent).filter(
        IrrigationEvent.user_id == field.user_id, IrrigationEvent.field_id == field.id,
        IrrigationEvent.start_time.between(now - timedelta(hours=72), now),
    ).order_by(IrrigationEvent.start_time.desc()).all()
    if events:
        payload["hours_since_irr"] = (now - _aware(events[0].start_time)).total_seconds() / 3600
        for hours in (1, 4, 24):
            recent = [row for row in events if _aware(row.start_time) >= now - timedelta(hours=hours)]
            if all(row.duration_minutes is not None for row in recent):
                payload[f"irr_min_past_{hours}h"] = sum(row.duration_minutes for row in recent)
    return payload, latest


async def generate_and_persist_field_prediction(
    db: Session,
    field: Field,
    *,
    now: Optional[datetime] = None,
    horizon_hours: int = 24,
) -> Optional[IrrigationPrediction]:
    """Invoke the approved serving artifact and persist evidence without inventing confidence."""
    now = now or datetime.now(timezone.utc)
    prepared = field_inference_inputs(db, field, now) if horizon_hours == 24 else None
    if prepared is None:
        return None
    payload, latest = prepared
    moisture, age_h = payload["moisture_now"], payload["data_age_hours"]

    model_name = model_version = mlflow_run_id = ""
    pred_moisture: Optional[float] = None
    irr_mm: Optional[float] = None
    irr_litres: Optional[float] = None
    confidence = None
    status = "unavailable"
    reason = "ML service unavailable"

    try:
        async with httpx.AsyncClient(timeout=4.0) as client:
            resp = await client.post(
                f"{settings.ML_SERVICE_URL.rstrip('/')}/api/v1/irrigation/predict",
                headers={"Authorization": f"Bearer {settings.ML_SERVICE_TOKEN}"},
                json=payload,
            )
            if resp.status_code == 200:
                data = resp.json()
                meta = registered_inference_model(data, payload["crop_type"])
                if not meta:
                    return None
                raw_ml = data["raw_ml_prediction"]
                pred_moisture = float(raw_ml["predicted_moisture_24h_pct"])
                if not 0 <= pred_moisture <= 100:
                    return None
                confidence = data.get("confidence")
                if confidence is not None:
                    confidence = float(confidence)
                    if not 0 <= confidence <= 1:
                        confidence = None
                model_name = data["model_name"]
                model_version = data["model_version"]
                mlflow_run_id = meta["mlflow_run_id"]
                status = "ok"
                reason = f"Live ML prediction ({model_name} v{model_version})"
    except (httpx.HTTPError, ValueError, KeyError, TypeError):
        return None

    if status != "ok":
        return None

    approved, gate_reason, _ = validate_prediction_for_alerts(
        model_name=model_name,
        model_version=model_version,
        crop_type=payload["crop_type"],
        predicted_moisture=pred_moisture,
        confidence=confidence,
        confidence_min=0.65,
        prediction_age_hours=0.0,
        horizon_hours=horizon_hours,
        status=status,
        sensor_fresh_hours=age_h,
    )

    pred = IrrigationPrediction(
        user_id=field.user_id,
        field_id=field.id,
        predicted_at=now,
        target_time=now + timedelta(hours=horizon_hours),
        horizon_hours=horizon_hours,
        current_moisture=round(moisture, 2),
        predicted_moisture=round(pred_moisture, 2) if pred_moisture is not None else None,
        moisture_trend=round(pred_moisture - moisture, 2) if pred_moisture is not None else None,
        irrigation_requirement_mm=round(irr_mm, 2) if irr_mm is not None else None,
        estimated_volume_litres=round(irr_litres, 1) if irr_litres is not None else None,
        model_name=model_name,
        model_version=model_version,
        mlflow_run_id=mlflow_run_id,
        feature_schema_version="v2.0",
        approved_for_alerts=approved,
        confidence=confidence,
        status=status,
        data_freshness="fresh" if age_h <= 6.0 else "delayed",
        reason=reason if approved else f"{reason} [gate: {gate_reason}]",
        input_refs={
            "sensor_reading_id": latest.id,
            "sensor_age_hours": round(age_h, 2),
            "crop_type": payload["crop_type"],
            "growth_stage": payload["growth_stage"],
            "weather_temperature_c": payload["weather_temp_c"],
            "weather_humidity_pct": payload["weather_humidity_pct"],
            "rain_forecast_24h_mm": payload["rain_forecast_24h_mm"],
            "imputed_features": data.get("imputed_features", []),
            "registry_run_id": data["registry_run_id"],
            "gate_result": gate_reason,
        },
    )
    db.add(pred)
    db.commit()
    db.refresh(pred)
    return pred
