from fastapi import APIRouter, Depends, HTTPException, Query
from sqlalchemy.orm import Session
from typing import Optional, List
from datetime import datetime, timezone, timedelta
from uuid import UUID
import httpx

from app.core.database import get_db
from app.api.deps import get_current_user
from app.core.config import settings
from app.models.base import Profile, Field, WeatherRecord
from app.models.platform import WeatherForecastSnapshot
from app.crud import get_field_by_id

router = APIRouter()


def classify_condition(code: int) -> str:
    if 200 <= code < 300:
        return "Thunderstorm"
    if 300 <= code < 400:
        return "Drizzle"
    if 500 <= code < 600:
        return "Rain"
    if 600 <= code < 700:
        return "Snow"
    if 700 <= code < 800:
        return "Atmosphere"
    if code == 800:
        return "Clear"
    if 801 <= code < 805:
        return "Clouds"
    return "Clear"


async def fetch_openweather(lat: float, lon: float) -> Optional[dict]:
    if not settings.OPENWEATHERMAP_API_KEY:
        return None
    url = f"{settings.OPENWEATHERMAP_BASE_URL}/weather"
    params = {"lat": lat, "lon": lon, "appid": settings.OPENWEATHERMAP_API_KEY, "units": "metric"}
    async with httpx.AsyncClient(timeout=10) as client:
        resp = await client.get(url, params=params)
        if resp.status_code != 200:
            return None
        return resp.json()


async def fetch_forecast_openweather(lat: float, lon: float) -> Optional[dict]:
    if not settings.OPENWEATHERMAP_API_KEY:
        return None
    url = f"{settings.OPENWEATHERMAP_BASE_URL}/forecast"
    params = {"lat": lat, "lon": lon, "appid": settings.OPENWEATHERMAP_API_KEY, "units": "metric"}
    async with httpx.AsyncClient(timeout=10) as client:
        resp = await client.get(url, params=params)
        if resp.status_code != 200:
            return None
        return resp.json()


async def fetch_tomorrowio_forecast(lat: float, lon: float) -> Optional[dict]:
    if not settings.TOMORROWIO_API_KEY:
        return None
    url = f"{settings.TOMORROWIO_BASE_URL.rstrip('/')}/weather/forecast"
    params = {
        "location": f"{lat},{lon}",
        "timesteps": "1d",
        "apikey": settings.TOMORROWIO_API_KEY,
        "units": "metric",
    }
    async with httpx.AsyncClient(timeout=10) as client:
        resp = await client.get(url, params=params)
        if resp.status_code != 200:
            return None
        return resp.json()


@router.get("/providers")
def weather_providers():
    return {
        "primary": "openweathermap",
        "primary_configured": bool(settings.OPENWEATHERMAP_API_KEY),
        "secondary": "tomorrowio",
        "secondary_configured": bool(settings.TOMORROWIO_API_KEY),
        "policy": "observed_and_forecast_separated_never_zero_fill_unavailable",
    }


@router.get("/snapshots/{field_id}")
def forecast_snapshots(
    field_id: int,
    limit: int = 10,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    field = get_field_by_id(db, field_id, current_user.id)
    if not field:
        raise HTTPException(status_code=404, detail="Field not found")
    rows = (
        db.query(WeatherForecastSnapshot)
        .filter(WeatherForecastSnapshot.field_id == field_id)
        .order_by(WeatherForecastSnapshot.fetched_at.desc())
        .limit(min(limit, 50))
        .all()
    )
    return [
        {
            "id": r.id,
            "field_id": r.field_id,
            "provider": r.provider,
            "horizon_hours": r.horizon_hours,
            "expected_rain_mm": r.expected_rain_mm,
            "rain_probability_pct": r.rain_probability_pct,
            "temp_min_c": r.temp_min_c,
            "temp_max_c": r.temp_max_c,
            "humidity_pct": r.humidity_pct,
            "wind_speed_kmh": r.wind_speed_kmh,
            "fetched_at": r.fetched_at.isoformat() if r.fetched_at else None,
        }
        for r in rows
    ]


def _latest_live_weather(db: Session, field_id: int, max_age_hours: int = 24):
    cutoff = datetime.now(timezone.utc) - timedelta(hours=max_age_hours)
    return (
        db.query(WeatherRecord)
        .filter(
            WeatherRecord.field_id == field_id,
            WeatherRecord.provider == "openweathermap",
            WeatherRecord.recorded_at >= cutoff,
        )
        .order_by(WeatherRecord.recorded_at.desc())
        .first()
    )


@router.get("/current/{field_id}")
async def current_weather(
    field_id: int,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    field = get_field_by_id(db, field_id, current_user.id)
    if not field:
        raise HTTPException(status_code=404, detail="Field not found")

    if not field.latitude or not field.longitude:
        return {
            "field_id": field.id,
            "available": False,
            "source": "unavailable",
            "reason": "no_location",
            "message": "Add latitude and longitude to this field to fetch live weather.",
            "recorded_at": None,
        }

    data = None
    try:
        data = await fetch_openweather(field.latitude, field.longitude)
    except Exception:
        data = None

    if data:
        main = data.get("main", {})
        weather = (data.get("weather") or [{}])[0]
        wind = data.get("wind", {})
        temperature = round(float(main.get("temp", 0.0)), 1)
        conditions = classify_condition(int(weather.get("id", 800)))
        humidity = round(float(main.get("humidity", 0.0)), 1)
        rainfall = round(float((data.get("rain") or {}).get("1h", 0.0)), 1)
        rainfall_probability = round(float(data.get("pop", 0.0) * 100), 1)
        wind_speed = round(float(wind.get("speed", 0.0)), 1)
        recorded_at = datetime.now(timezone.utc)

        record = WeatherRecord(
            field_id=field.id,
            provider="openweathermap",
            temperature=temperature,
            humidity=humidity,
            rainfall_probability=rainfall_probability,
            rainfall=rainfall,
            wind_speed=wind_speed,
            recorded_at=recorded_at,
        )
        db.add(record)
        db.commit()

        return {
            "field_id": field.id,
            "available": True,
            "source": "openweathermap",
            "reason": "live",
            "temperature": temperature,
            "conditions": conditions,
            "humidity": humidity,
            "rainfall_probability": rainfall_probability,
            "rainfall": rainfall,
            "wind_speed": wind_speed,
            "recorded_at": recorded_at,
            "cached": False,
        }

    cached = _latest_live_weather(db, field.id, max_age_hours=24)
    if cached:
        return {
            "field_id": field.id,
            "available": True,
            "source": "openweathermap",
            "reason": "cached",
            "temperature": cached.temperature,
            "conditions": None,
            "humidity": cached.humidity,
            "rainfall_probability": cached.rainfall_probability or 0,
            "rainfall": cached.rainfall or 0,
            "wind_speed": cached.wind_speed,
            "recorded_at": cached.recorded_at,
            "cached": True,
        }

    return {
        "field_id": field.id,
        "available": False,
        "source": "unavailable",
        "reason": "provider_unavailable",
        "message": "Live weather is unavailable. No measurements are shown rather than estimated values.",
        "recorded_at": None,
    }


@router.get("/forecast/{field_id}")
async def forecast_weather(
    field_id: int,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    field = get_field_by_id(db, field_id, current_user.id)
    if not field:
        raise HTTPException(status_code=404, detail="Field not found")

    if not field.latitude or not field.longitude:
        return {
            "field_id": field.id,
            "available": False,
            "source": "unavailable",
            "reason": "no_location",
            "message": "Add latitude and longitude to this field to fetch a forecast.",
            "forecast": [],
        }

    data = None
    provider_used = "openweathermap"
    try:
        data = await fetch_forecast_openweather(field.latitude, field.longitude)
    except Exception:
        data = None

    if not data:
        try:
            t_data = await fetch_tomorrowio_forecast(field.latitude, field.longitude)
            if t_data and t_data.get("timelines", {}).get("daily"):
                provider_used = "tomorrowio"
                forecast = []
                for day in t_data["timelines"]["daily"][:5]:
                    vals = day.get("values", {})
                    forecast.append({
                        "date": str(day.get("time", ""))[:10],
                        "temperature": round(float(vals.get("temperatureAvg", 0.0)), 1),
                        "min_temperature": round(float(vals.get("temperatureMin", 0.0)), 1),
                        "max_temperature": round(float(vals.get("temperatureMax", 0.0)), 1),
                        "conditions": "Rain" if float(vals.get("precipitationProbabilityAvg", 0.0)) > 45 else "Clear",
                        "humidity": round(float(vals.get("humidityAvg", 0.0)), 1),
                        "rainfall_probability": round(float(vals.get("precipitationProbabilityAvg", 0.0)), 1),
                        "expected_rain_mm": round(float(vals.get("rainAccumulationSum", 0.0)), 1),
                        "wind_speed": round(float(vals.get("windSpeedAvg", 0.0)), 1),
                    })
                if forecast:
                    snap = WeatherForecastSnapshot(
                        field_id=field.id,
                        provider="tomorrowio",
                        horizon_hours=24,
                        expected_rain_mm=forecast[0].get("expected_rain_mm"),
                        rain_probability_pct=forecast[0].get("rainfall_probability"),
                        temp_min_c=forecast[0].get("min_temperature"),
                        temp_max_c=forecast[0].get("max_temperature"),
                        humidity_pct=forecast[0].get("humidity"),
                        wind_speed_kmh=forecast[0].get("wind_speed"),
                        raw_payload={"forecast": forecast},
                    )
                    db.add(snap)
                    db.commit()
                    return {
                        "field_id": field.id,
                        "available": True,
                        "source": "tomorrowio",
                        "reason": "live_fallback",
                        "freshness": "fresh",
                        "fetched_at": datetime.now(timezone.utc).isoformat(),
                        "forecast": forecast,
                    }
        except Exception:
            pass

    if not data:
        cached_snap = (
            db.query(WeatherForecastSnapshot)
            .filter(WeatherForecastSnapshot.field_id == field.id)
            .order_by(WeatherForecastSnapshot.fetched_at.desc())
            .first()
        )
        if cached_snap and cached_snap.raw_payload and cached_snap.raw_payload.get("forecast"):
            return {
                "field_id": field.id,
                "available": True,
                "source": cached_snap.provider,
                "reason": "cached_snapshot",
                "freshness": "delayed",
                "fetched_at": cached_snap.fetched_at.isoformat() if cached_snap.fetched_at else None,
                "forecast": cached_snap.raw_payload.get("forecast", []),
            }
        return {
            "field_id": field.id,
            "available": False,
            "source": "unavailable",
            "reason": "provider_unavailable",
            "freshness": "unavailable",
            "expected_rain_mm": None,
            "message": "Live forecast is unavailable. No forecast values are invented.",
            "forecast": [],
        }

    forecast = []
    seen_dates = set()
    for entry in data.get("list", []):
        dt = datetime.fromtimestamp(entry["dt"], tz=timezone.utc)
        date_str = dt.strftime("%Y-%m-%d")
        if date_str in seen_dates:
            continue
        seen_dates.add(date_str)
        if len(forecast) >= 5:
            break
        main = entry.get("main", {})
        weather = (entry.get("weather") or [{}])[0]
        wind = entry.get("wind", {})
        rain_3h = float((entry.get("rain") or {}).get("3h", 0.0))
        forecast.append({
            "date": date_str,
            "temperature": round(float(main.get("temp", 0.0)), 1),
            "min_temperature": round(float(main.get("temp_min", 0.0)), 1),
            "max_temperature": round(float(main.get("temp_max", 0.0)), 1),
            "conditions": classify_condition(int(weather.get("id", 800))),
            "humidity": round(float(main.get("humidity", 0.0)), 1),
            "rainfall_probability": round(float(entry.get("pop", 0.0) * 100), 1),
            "expected_rain_mm": round(rain_3h, 1),
            "wind_speed": round(float(wind.get("speed", 0.0)), 1),
        })

    if forecast:
        snap = WeatherForecastSnapshot(
            field_id=field.id,
            provider=provider_used,
            horizon_hours=24,
            expected_rain_mm=forecast[0].get("expected_rain_mm"),
            rain_probability_pct=forecast[0].get("rainfall_probability"),
            temp_min_c=forecast[0].get("min_temperature"),
            temp_max_c=forecast[0].get("max_temperature"),
            humidity_pct=forecast[0].get("humidity"),
            wind_speed_kmh=forecast[0].get("wind_speed"),
            raw_payload={"forecast": forecast},
        )
        db.add(snap)
        db.commit()

    return {
        "field_id": field.id,
        "available": True,
        "source": provider_used,
        "reason": "live",
        "freshness": "fresh",
        "fetched_at": datetime.now(timezone.utc).isoformat(),
        "forecast": forecast,
    }
