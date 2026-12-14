"""Live field-specific Weather & Forecast context with explicit freshness and missing data."""

from __future__ import annotations

from datetime import datetime, timezone
from typing import Any, Optional

from sqlalchemy import desc
from sqlalchemy.orm import Session

from app.models import WeatherForecastSnapshot, WeatherRecord


def _aware(dt: Optional[datetime]) -> Optional[datetime]:
    if dt is None:
        return None
    return dt if dt.tzinfo is not None else dt.replace(tzinfo=timezone.utc)


def get_live_weather_context(db: Session, field_id: int, *, now: Optional[datetime] = None) -> dict[str, Any]:
    """Fetch latest field WeatherRecord and WeatherForecastSnapshot; never fabricate forecasts."""
    now = now or datetime.now(timezone.utc)
    latest_w = (
        db.query(WeatherRecord)
        .filter(WeatherRecord.field_id == field_id)
        .order_by(desc(WeatherRecord.recorded_at))
        .first()
    )
    latest_fc = (
        db.query(WeatherForecastSnapshot)
        .filter(WeatherForecastSnapshot.field_id == field_id, WeatherForecastSnapshot.forecast_horizon_hours == 24, WeatherForecastSnapshot.fetched_at <= now)
        .order_by(desc(WeatherForecastSnapshot.fetched_at))
        .first()
    )
    return weather_context_from_records(latest_w, latest_fc, now=now)


def weather_context_from_records(
    latest_w: WeatherRecord | None, latest_fc: WeatherForecastSnapshot | None, *, now: datetime,
) -> dict[str, Any]:
    fetched_at = _aware(latest_fc.fetched_at) if latest_fc else None
    fresh_forecast = fetched_at is not None and (now - fetched_at).total_seconds() <= 24 * 3600
    rec_at = _aware(latest_w.recorded_at) if latest_w else None
    age_h = round((now - rec_at).total_seconds() / 3600.0, 2) if rec_at else None
    freshness = ("unavailable" if age_h is None else "fresh" if 0 <= age_h <= 6
                 else "delayed" if 6 < age_h <= 24 else "stale")
    return {
        "available": latest_w is not None,
        "freshness": freshness,
        "age_hours": age_h,
        "temperature_c": latest_w.temperature if latest_w else None,
        "humidity_pct": latest_w.humidity if latest_w else None,
        "wind_speed_ms": latest_w.wind_speed if latest_w else None,
        "rainfall_24h_mm": latest_fc.expected_rain_mm if fresh_forecast else None,
        "rain_probability_pct": latest_fc.rain_probability_pct if fresh_forecast else None,
        "provider": latest_w.provider if latest_w else None,
        "recorded_at": rec_at.isoformat() if rec_at else None,
        "forecast_fetched_at": fetched_at.isoformat() if fresh_forecast else None,
        "limitation": ("Current weather observations are missing or stale." if freshness in {"unavailable", "stale"}
                       else "Recent rainfall forecast is unavailable." if not fresh_forecast else None),
    }


def has_inference_weather(context: dict) -> bool:
    return context["freshness"] in {"fresh", "delayed"} and all(
        context[key] is not None for key in ("temperature_c", "humidity_pct", "wind_speed_ms", "rainfall_24h_mm")
    )
