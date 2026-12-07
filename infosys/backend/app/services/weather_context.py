"""Live field-specific Weather & Forecast context with explicit freshness and conservative fallback."""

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
    latest_fc = None
    try:
        latest_fc = (
            db.query(WeatherForecastSnapshot)
            .filter(WeatherForecastSnapshot.field_id == field_id)
            .order_by(desc(WeatherForecastSnapshot.fetched_at))
            .first()
        )
    except Exception:
        db.rollback()
        latest_fc = None

    if latest_w is None:
        return {
            "available": False,
            "freshness": "unavailable",
            "age_hours": None,
            "temperature_c": 26.0,
            "humidity_pct": 60.0,
            "wind_speed_ms": 2.0,
            "rainfall_24h_mm": 0.0,
            "rain_probability_pct": 0.0,
            "provider": "conservative_fallback",
            "limitation": "No field weather records available; using documented conservative dry-baseline fallback (26°C, 60% RH, 0mm rain).",
        }

    rec_at = _aware(latest_w.recorded_at)
    age_h = round((now - rec_at).total_seconds() / 3600.0, 2) if rec_at else None
    freshness = "fresh" if (age_h is not None and age_h <= 6.0) else ("delayed" if (age_h is not None and age_h <= 24.0) else "stale")

    rain_24h = float(latest_w.rainfall or 0.0)
    rain_prob = float(latest_w.rainfall_probability or 0.0)
    if latest_fc is not None:
        fc_at = _aware(latest_fc.fetched_at)
        fc_age_h = (now - fc_at).total_seconds() / 3600.0 if fc_at else 999.0
        if fc_age_h <= 24.0 and latest_fc.expected_rain_mm is not None:
            rain_24h = max(rain_24h, float(latest_fc.expected_rain_mm))
        if fc_age_h <= 24.0 and latest_fc.rain_probability_pct is not None:
            rain_prob = max(rain_prob, float(latest_fc.rain_probability_pct))

    limitation = None
    if freshness == "stale":
        # Conservative: do not assume upcoming rain from stale observations
        rain_24h = 0.0
        limitation = f"Weather observation is {age_h:.1f}h old (stale); conservative 0mm rain credit applied."

    return {
        "available": True,
        "freshness": freshness,
        "age_hours": age_h,
        "temperature_c": round(float(latest_w.temperature), 1),
        "humidity_pct": round(float(latest_w.humidity), 1),
        "wind_speed_ms": round(float(latest_w.wind_speed), 1),
        "rainfall_24h_mm": round(rain_24h, 1),
        "rain_probability_pct": round(rain_prob, 1),
        "provider": latest_w.provider,
        "recorded_at": rec_at.isoformat() if rec_at else None,
        "limitation": limitation,
    }
