"""ML model status and training endpoints.

The status endpoint reports the *real* state of the model registry: what is
trained, on how much data, with which metrics, and whether the production
data requirement is met. It never claims accuracy that was not measured.
"""

from __future__ import annotations

from typing import Optional

from fastapi import APIRouter, Depends, HTTPException, Query
from pydantic import BaseModel
from sqlalchemy.orm import Session

from app.api.deps import get_current_user
from app.core.database import get_db
from app.crud import get_field_by_id, get_latest_reading_for_field
from app.ml.models.registry import list_versions, load_selected_artifact
from app.ml.optimizer import OptimizerRequest
from app.ml.serving_engine import serving_engine
from app.ml.training.dataset import build_dataset
from app.ml.training.trainer import train_model
from app.models.base import Profile, WeatherRecord
from app.schemas.irrigation import ModelStatusResponse

router = APIRouter()


@router.get("/models/status", response_model=ModelStatusResponse)
def get_model_status(
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    """Report the active predictor, its metrics and its limitations."""
    artifact = load_selected_artifact()
    bundle = build_dataset(db)

    if artifact is None:
        versions = list_versions()
        return ModelStatusResponse(
            model_name=None,
            model_version=None,
            status="baseline_only",
            active_predictor="baseline",
            provisional=True,
            note=(
                "No model has been promoted for this deployment. Verdant is using the "
                "transparent baseline (recent soil moisture trend plus the soil water "
                "balance). Train a model with the training script to evaluate one."
            ),
            available_versions=versions,
            minimum_production_requirements=bundle.requirement_report(),
            data_limitations=bundle.limitations,
        )

    metadata = artifact.metadata
    requirements = metadata.minimum_production_requirements or {}
    meets = bool(requirements.get("meets_requirements"))
    provisional = not meets

    return ModelStatusResponse(
        model_name=metadata.model_name,
        model_version=metadata.model_version,
        status="validated" if meets else "provisional",
        trained_at=metadata.trained_at,
        training_samples=metadata.training_samples,
        validation_samples=metadata.validation_samples,
        training_period_start=metadata.training_period_start,
        training_period_end=metadata.training_period_end,
        validation_period_start=metadata.validation_period_start,
        validation_period_end=metadata.validation_period_end,
        features=metadata.features,
        metrics=metadata.metrics,
        baseline_metrics=metadata.baseline_metrics,
        comparison=metadata.comparison,
        data_limitations=metadata.data_limitations,
        minimum_production_requirements=requirements,
        active_predictor=metadata.model_name if metadata.selected else "baseline",
        provisional=provisional,
        note=(
            "The model beat the transparent baseline on the time-aware validation split, "
            "but the available data set is still below the production requirement, so its "
            "predictions are reported as provisional."
            if provisional
            else "The model beat the transparent baseline on the time-aware validation split "
            "and the data set meets the production requirement."
        ),
        available_versions=list_versions(),
    )


@router.post("/models/train", response_model=ModelStatusResponse)
def train(
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    """Train a model from the recorded data and report the outcome.

    The training uses the same code path as the reproducible script
    ``python -m scripts.train_irrigation_model``.
    """
    bundle = build_dataset(db)
    if bundle.sample_count == 0:
        raise ValueError("No training samples could be built from the recorded data.")

    artifact = train_model(bundle)
    if artifact is None:
        raise ValueError("No model could be trained from the available data.")

    metadata = artifact.metadata
    requirements = metadata.minimum_production_requirements or {}
    meets = bool(requirements.get("meets_requirements"))
    return ModelStatusResponse(
        model_name=metadata.model_name,
        model_version=metadata.model_version,
        status="validated" if meets else "provisional",
        trained_at=metadata.trained_at,
        training_samples=metadata.training_samples,
        validation_samples=metadata.validation_samples,
        training_period_start=metadata.training_period_start,
        training_period_end=metadata.training_period_end,
        validation_period_start=metadata.validation_period_start,
        validation_period_end=metadata.validation_period_end,
        features=metadata.features,
        metrics=metadata.metrics,
        baseline_metrics=metadata.baseline_metrics,
        comparison=metadata.comparison,
        data_limitations=metadata.data_limitations,
        minimum_production_requirements=requirements,
        active_predictor=metadata.model_name if metadata.selected else "baseline",
        provisional=not meets,
        note=metadata.selection_reason,
        available_versions=list_versions(),
    )


class DirectPredictRequest(BaseModel):
    field_id: Optional[int] = None
    current_moisture: Optional[float] = None
    crop_type: str = "tomato"
    soil_type: str = "clay loam"
    growth_stage: str = "vegetative"
    area_acres: float = 1.0
    temp_c: Optional[float] = 28.0
    humidity_pct: Optional[float] = 60.0
    wind_speed_kmh: Optional[float] = 6.0
    rain_forecast_24h_mm: Optional[float] = 0.0
    et0_mm: Optional[float] = 4.5


@router.post("/predict")
def predict_direct(
    payload: DirectPredictRequest,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    """Run multi-horizon soil moisture and irrigation requirement prediction."""
    req_data = payload.model_dump()
    if payload.field_id is not None:
        field = get_field_by_id(db, payload.field_id, current_user.id)
        if not field:
            raise HTTPException(status_code=404, detail="Field not found")
        req_data["crop_type"] = field.crop_type
        req_data["soil_type"] = field.soil_type
        req_data["growth_stage"] = field.growth_stage
        req_data["area_acres"] = field.area_acres
        if req_data.get("current_moisture") is None:
            latest = get_latest_reading_for_field(db, field.id)
            if latest:
                req_data["current_moisture"] = latest.moisture_percentage
    return serving_engine.predict(req_data)


@router.get("/benchmark")
def get_benchmark(current_user: Profile = Depends(get_current_user)):
    """Return chronological & leave-one-sector-out model benchmark results."""
    return serving_engine.get_benchmark_report()


@router.get("/promotion-criteria")
def get_promotion_criteria(current_user: Profile = Depends(get_current_user)):
    """Return explicit model promotion gate evaluation for the active benchmark."""
    from app.ml.models.registry import evaluate_promotion_gate

    rep = serving_engine.get_benchmark_report()
    benchmarks = {b["model"]: b for b in rep.get("benchmarks", [])}
    pers = benchmarks.get("PersistenceBaseline", {})
    gb = benchmarks.get(serving_engine.model_name, {})
    gate = evaluate_promotion_gate(
        moisture_mae=float(gb.get("moisture_mae_pp", 99.0)),
        persistence_moisture_mae=float(pers.get("moisture_mae_pp", 3.067)),
        irrigation_mae_mm=float(gb.get("irrigation_mae_mm", 99.0)),
        irrigation_r2=float(gb.get("irrigation_r2", 0.0)),
        training_samples=int(rep.get("train_samples", 0)),
    )
    return {
        "primary_model": serving_engine.model_name,
        "gate": gate,
    }


@router.post("/schedule/{field_id}")
def generate_ml_optimized_schedule(
    field_id: int,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    """Combine ML multi-horizon prediction with deterministic agronomic optimizer."""
    from datetime import datetime, timezone

    field = get_field_by_id(db, field_id, current_user.id)
    if not field:
        raise HTTPException(status_code=404, detail="Field not found")

    latest = get_latest_reading_for_field(db, field.id)
    weather = (
        db.query(WeatherRecord)
        .filter(WeatherRecord.field_id == field.id)
        .order_by(WeatherRecord.recorded_at.desc())
        .first()
    )
    now = datetime.now(timezone.utc)
    age_hours = None
    moisture_pct = None
    if latest is not None:
        rec = latest.recorded_at
        if rec.tzinfo is None:
            rec = rec.replace(tzinfo=timezone.utc)
        age_hours = round((now - rec).total_seconds() / 3600.0, 2)
        moisture_pct = latest.moisture_percentage

    rain_24h = float(weather.rainfall or 0.0) if weather else 0.0
    ml_out = serving_engine.predict({
        "field_id": field.id,
        "current_moisture": moisture_pct,
        "crop_type": field.crop_type,
        "soil_type": field.soil_type,
        "growth_stage": field.growth_stage,
        "area_acres": field.area_acres,
        "temp_c": weather.temperature if weather else 28.0,
        "humidity_pct": weather.humidity if weather else 60.0,
        "wind_speed_kmh": weather.wind_speed if weather else 6.0,
        "rain_forecast_24h_mm": rain_24h,
        "et0_mm": weather.et0_mm if weather and weather.et0_mm else 4.5,
    })

    band = ml_out["crop_target_band"]
    decision = serving_engine.optimize_schedule(
        OptimizerRequest(
            field_id=field.id,
            area_acres=field.area_acres,
            crop_type=field.crop_type,
            growth_stage=field.growth_stage,
            soil_moisture_pct=moisture_pct,
            data_age_hours=age_hours,
            ml_predicted_moisture_24h=ml_out["horizons"]["24h_moisture_pct"],
            ml_predicted_irrigation_mm=ml_out["irrigation_requirement"]["estimated_mm"],
            rain_forecast_24h_mm=rain_24h,
            target_low_pct=band["low_pct"],
            target_high_pct=band["high_pct"],
            daily_water_budget_litres=current_user.daily_water_budget_litres or 15000.0,
        )
    )
    return {
        "field_id": field.id,
        "field_name": field.field_name,
        "ml_prediction": ml_out,
        "schedule_decision": decision.to_dict(),
    }
