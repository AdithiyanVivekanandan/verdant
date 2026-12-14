"""Field recommendations share one evidence gate and water balance."""
from datetime import time, timedelta
from zoneinfo import ZoneInfo

from app.models import Field, IrrigationSchedule
from app.services.agronomy import compute_fao56_balance, crop_thresholds
from app.services.weather_context import has_inference_weather


IRRIGATION_ZONE = ZoneInfo("Asia/Kolkata")


def field_water_balance(summary: dict) -> tuple[dict | None, str | None]:
    if summary["latest_moisture"] is None or summary["freshness"] not in {"fresh", "delayed"}:
        return None, "A recent soil moisture reading is needed for irrigation guidance."
    weather = summary["irrigation_weather"]
    if not has_inference_weather(weather):
        return None, weather["limitation"] or "Current weather and rainfall forecast are needed for irrigation guidance."
    thresholds = crop_thresholds(summary["crop_type"], summary["soil_type"], summary["growth_stage"])
    return compute_fao56_balance(
        current_moisture=summary["latest_moisture"],
        threshold_low=summary["threshold_low"],
        threshold_high=summary["threshold_high"],
        area_acres=summary["area_acres"],
        kc=thresholds["kc"],
        temp_c=weather["temperature_c"],
        rainfall_mm=weather["rainfall_24h_mm"],
    ), None


def save_optimizer_schedule(db, field, now, decision, inputs, model_version):
    """Persist actionable optimizer changes for the schedule and email worker."""
    window = decision["recommended_window"]
    local_now = now.astimezone(IRRIGATION_ZONE)
    scheduled_date = local_now.date()
    if window == "immediate":
        start, end = None, None
    else:
        start, end = {
            "morning_06_08": (time(6), time(8)),
            "evening_17_19": (time(17), time(19)),
        }[window]
        if local_now.time() >= end:
            scheduled_date += timedelta(days=1)

    if db.get_bind().dialect.name == "postgresql":
        db.query(Field.id).filter(Field.id == field.id).with_for_update().one()
    schedule = db.query(IrrigationSchedule).filter_by(
        field_id=field.id, user_id=field.user_id, scheduled_date=scheduled_date,
    ).order_by(IrrigationSchedule.id.desc()).first()
    if schedule and schedule.status != "pending":
        return
    if schedule is None:
        schedule = IrrigationSchedule(field_id=field.id, user_id=field.user_id, scheduled_date=scheduled_date)
        db.add(schedule)
    schedule.recommended_start_time = start
    schedule.recommended_window_end = end
    schedule.estimated_volume_litres = decision["recommended_litres"]
    schedule.estimated_depth_mm = decision["recommended_irrigation_mm"]
    schedule.estimated_duration_minutes = decision["duration_minutes"]
    schedule.priority = "high" if window == "immediate" else "medium"
    schedule.reason = decision.get("summary") or decision.get("reason")
    schedule.model_version = model_version
    schedule.input_snapshot = {
        "window": window,
        "crop_type": inputs.get("crop_type"),
        "growth_stage": inputs.get("growth_stage"),
        "current_moisture": inputs.get("moisture_now"),
        "predicted_moisture": decision.get("ml_predicted_moisture_24h"),
        "expected_rain_mm": inputs.get("rain_forecast_24h_mm"),
    }
    db.commit()
