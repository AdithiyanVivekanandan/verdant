#!/usr/bin/env python
"""Backfill ~75 days of history so the Verdant model has enough data to train.

Run from the backend folder (venv active, database migrated, fields created):

    python -m scripts.backfill_history                 # all fields that have lat/lon
    python -m scripts.backfill_history --days 90
    python -m scripts.backfill_history --reset-only    # remove everything this script made

What it writes (per field):

  weather_records     REAL daily weather from the Open-Meteo archive API
                      (provider = "open-meteo-archive", includes ET0).
  sensor_readings     SIMULATED soil moisture every 3 h, source = "simulated".
                      Driven by the real weather and a soil water balance using the
                      crop / soil constants already in app/services/agronomy.py.
  irrigation_events   SIMULATED farmer irrigation, notes = "SIMULATED_BACKFILL".

IMPORTANT: the weather is real, the soil moisture and irrigation are simulated.
Report it that way. Never present accuracy on this data as field performance.
The script only ever deletes rows that it created itself.
"""

from __future__ import annotations

import argparse
import math
import random
import sys
import time
from dataclasses import dataclass
from datetime import date, datetime, timedelta, timezone
from pathlib import Path
from typing import Optional

BACKEND_ROOT = Path(__file__).resolve().parents[1]
if str(BACKEND_ROOT) not in sys.path:
    sys.path.insert(0, str(BACKEND_ROOT))

from app.services.agronomy import (  # noqa: E402
    crop_coefficient,
    crop_parameters,
    root_depth_m,
    scs_effective_rainfall,
    soil_parameters,
)

IST = timezone(timedelta(hours=5, minutes=30))
SIM_SOURCE = "simulated"
SIM_NOTE = "SIMULATED_BACKFILL"
WEATHER_PROVIDER = "open-meteo-archive"
ARCHIVE_URL = "https://archive-api.open-meteo.com/v1/archive"
ARCHIVE_LAG_DAYS = 6  # the archive trails real time by a few days

STEP_HOURS = 3
STEPS_PER_DAY = 24 // STEP_HOURS
DECISION_STEP = 2  # 06:00 local, when the simulated farmer decides
# Share of the day's crop water use that happens in each 3 h step (0,3,...,21 h).
ET_WEIGHTS = [0.0, 0.0, 0.12, 0.30, 0.30, 0.22, 0.06, 0.0]

#: Management allowed depletion (share of available water used before irrigating).
ALLOWED_DEPLETION = {
    "rice": 0.20, "tomato": 0.40, "maize": 0.50, "wheat": 0.50,
    "cotton": 0.55, "sugarcane": 0.45, "ragi": 0.60,
}
METHODS = ["flood", "sprinkler", "drip"]
APPLICATION_EFFICIENCY = {"flood": 0.60, "sprinkler": 0.75, "drip": 0.90}
FLOW_LITRES_PER_MIN = {"flood": 800.0, "sprinkler": 400.0, "drip": 150.0}


# ----------------------------------------------------------------------------
# Pure simulation (no database, easy to test)
# ----------------------------------------------------------------------------

@dataclass
class DayWeather:
    day: date
    t_mean: float
    t_min: Optional[float]
    t_max: Optional[float]
    humidity: float
    rain_mm: float
    wind_ms: float
    et0_mm: float


@dataclass
class SimReading:
    at: datetime
    moisture: float
    soil_temp: float


@dataclass
class SimEvent:
    start: datetime
    end: datetime
    litres: float
    depth_mm: float
    method: str


def simulate_field(
    *,
    crop_type: str,
    soil_type: str,
    growth_stage: str,
    area_acres: float,
    weather: list[DayWeather],
    seed: int,
) -> tuple[list[SimReading], list[SimEvent], dict]:
    rng = random.Random(seed)
    crop, _ = crop_parameters(crop_type)
    soil, _ = soil_parameters(soil_type)
    kc = crop_coefficient(crop, growth_stage)
    zr_m = min(root_depth_m(crop, growth_stage), soil.max_effective_depth_m)
    zr_mm = zr_m * 1000.0
    fc, wp = soil.field_capacity, soil.wilting_point
    mad = ALLOWED_DEPLETION.get(str(crop_type).strip().lower(), 0.50)
    trigger = fc - mad * (fc - wp)
    method = rng.choice(METHODS)
    eff = APPLICATION_EFFICIENCY[method]
    area_ha = float(area_acres) * 0.40468564224

    theta = fc * 0.85
    readings: list[SimReading] = []
    events: list[SimEvent] = []

    for w in weather:
        eff_rain = scs_effective_rainfall(w.rain_mm)
        rain_steps: dict[int, float] = {}
        if eff_rain > 0.2:
            n = rng.choice([1, 2, 3])
            first = rng.choice(range(4, 8 - n + 1))
            for s in range(first, first + n):
                rain_steps[s] = eff_rain / n
        etc_day = max(0.0, w.et0_mm) * kc

        for step in range(STEPS_PER_DAY):
            local = datetime(w.day.year, w.day.month, w.day.day, step * STEP_HOURS, tzinfo=IST)
            at = (local + timedelta(minutes=rng.randint(-10, 10))).astimezone(timezone.utc)

            # 1) the sensor reports the current state (before any irrigation this step)
            soil_temp = w.t_mean + 2.0 * math.sin(2 * math.pi * (step * STEP_HOURS - 9) / 24) + 1.0
            if rng.random() > 0.03:  # ~3 % dropouts
                reading = round(min(60.0, max(1.0, theta + rng.gauss(0, 0.8))), 2)
                readings.append(SimReading(at, reading, round(soil_temp, 2)))

            # 2) the simulated farmer decides at 06:00
            irrigation_mm = 0.0
            if step == DECISION_STEP:
                needs = theta <= trigger and w.rain_mm < 10.0
                if (needs and rng.random() < 0.85) or (not needs and rng.random() < 0.02):
                    net_mm = (fc - theta) * zr_mm / 100.0 if needs else 15.0
                    net_mm = max(5.0, min(60.0, net_mm)) * rng.uniform(0.9, 1.1)
                    gross_mm = net_mm / eff
                    litres = gross_mm * area_ha * 10_000.0
                    minutes = litres / FLOW_LITRES_PER_MIN[method]
                    start = at + timedelta(minutes=rng.randint(0, 20))
                    events.append(SimEvent(start, start + timedelta(minutes=minutes),
                                           round(litres, 1), round(net_mm, 2), method))
                    irrigation_mm = net_mm

            # 3) soil water balance for the next step
            stress = 1.0 if theta >= trigger else max(0.1, (theta - wp) / max(trigger - wp, 0.1))
            et_mm = etc_day * ET_WEIGHTS[step] * stress
            inflow = rain_steps.get(step, 0.0) + irrigation_mm
            theta += (inflow - et_mm) * 100.0 / zr_mm
            if theta > fc:  # fast drainage of the excess
                theta = fc + (theta - fc) * 0.4
            theta = max(wp * 0.8, min(fc + 6.0, theta))

    summary = {
        "method": method, "kc": kc, "root_zone_m": round(zr_m, 2),
        "field_capacity": fc, "wilting_point": wp, "trigger": round(trigger, 1),
        "readings": len(readings), "events": len(events),
        "moisture_min": round(min((r.moisture for r in readings), default=0), 1),
        "moisture_max": round(max((r.moisture for r in readings), default=0), 1),
    }
    return readings, events, summary


# ----------------------------------------------------------------------------
# Open-Meteo
# ----------------------------------------------------------------------------

def fetch_weather(lat: float, lon: float, start: date, end: date) -> list[DayWeather]:
    import httpx

    params = {
        "latitude": lat, "longitude": lon,
        "start_date": start.isoformat(), "end_date": end.isoformat(),
        "daily": "temperature_2m_max,temperature_2m_min,temperature_2m_mean,"
                 "precipitation_sum,wind_speed_10m_max,et0_fao_evapotranspiration",
        "hourly": "relative_humidity_2m",
        "wind_speed_unit": "ms",
        "timezone": "Asia/Kolkata",
    }
    data = None
    for attempt in range(4):
        try:
            resp = httpx.get(ARCHIVE_URL, params=params, timeout=60)
            if resp.status_code == 429:
                time.sleep(5 * (attempt + 1))
                continue
            resp.raise_for_status()
            data = resp.json()
            break
        except httpx.HTTPError as exc:
            if attempt == 3:
                raise RuntimeError(f"Open-Meteo request failed: {exc}") from exc
            time.sleep(3 * (attempt + 1))
    assert data is not None

    daily, hourly = data["daily"], data["hourly"]
    humidity_by_day: dict[str, list[float]] = {}
    for stamp, value in zip(hourly["time"], hourly["relative_humidity_2m"]):
        if value is not None:
            humidity_by_day.setdefault(stamp[:10], []).append(value)

    out: list[DayWeather] = []
    for i, day_str in enumerate(daily["time"]):
        t_mean = daily["temperature_2m_mean"][i]
        rain = daily["precipitation_sum"][i]
        wind = daily["wind_speed_10m_max"][i]
        et0 = daily["et0_fao_evapotranspiration"][i]
        hum_list = humidity_by_day.get(day_str)
        if None in (t_mean, rain, wind, et0) or not hum_list:
            continue  # skip incomplete days instead of inventing values
        out.append(DayWeather(
            day=date.fromisoformat(day_str), t_mean=t_mean,
            t_min=daily["temperature_2m_min"][i], t_max=daily["temperature_2m_max"][i],
            humidity=sum(hum_list) / len(hum_list), rain_mm=rain, wind_ms=wind, et0_mm=et0,
        ))
    return out


# ----------------------------------------------------------------------------
# Database
# ----------------------------------------------------------------------------

def reset_simulated(db, field_ids: list[int]) -> None:
    from sqlalchemy import delete
    from app.models.base import SensorReading, WeatherRecord
    from app.models.irrigation import IrrigationEvent

    if not field_ids:
        return
    db.execute(delete(SensorReading).where(
        SensorReading.field_id.in_(field_ids), SensorReading.source == SIM_SOURCE))
    db.execute(delete(WeatherRecord).where(
        WeatherRecord.field_id.in_(field_ids), WeatherRecord.provider == WEATHER_PROVIDER))
    db.execute(delete(IrrigationEvent).where(
        IrrigationEvent.field_id.in_(field_ids), IrrigationEvent.notes == SIM_NOTE))
    db.commit()


def main() -> int:
    parser = argparse.ArgumentParser(description="Backfill weather + simulated history.")
    parser.add_argument("--days", type=int, default=75)
    parser.add_argument("--seed", type=int, default=42)
    parser.add_argument("--user-id", default=None, help="Only fields of this profile id.")
    parser.add_argument("--reset-only", action="store_true",
                        help="Delete rows created by this script and stop.")
    args = parser.parse_args()

    from sqlalchemy import func, select
    from app.core.database import SessionLocal
    from app.models.base import Field, SensorReading, WeatherRecord
    from app.models.irrigation import IrrigationEvent

    db = SessionLocal()
    try:
        fields = db.execute(select(Field)).scalars().all()
        if args.user_id:
            fields = [f for f in fields if str(f.user_id) == args.user_id]
        if not fields:
            print("No fields found. Create fields in the app first.")
            return 1

        reset_simulated(db, [f.id for f in fields])
        if args.reset_only:
            print(f"Removed simulated rows for {len(fields)} field(s).")
            return 0

        latest_allowed = date.today() - timedelta(days=ARCHIVE_LAG_DAYS)
        for field in fields:
            label = f"[{field.id}] {field.field_name} ({field.crop_type}, {field.soil_type})"
            if field.latitude is None or field.longitude is None:
                print(f"{label}: SKIPPED - add latitude/longitude to this field.")
                continue

            # Stop before the earliest real (non-simulated) reading so the two never overlap.
            earliest_real = db.execute(
                select(func.min(SensorReading.recorded_at)).where(
                    SensorReading.field_id == field.id, SensorReading.source != SIM_SOURCE)
            ).scalar()
            end = latest_allowed
            if earliest_real is not None:
                end = min(end, earliest_real.astimezone(IST).date() - timedelta(days=1))
            start = end - timedelta(days=args.days - 1)

            try:
                weather = fetch_weather(field.latitude, field.longitude, start, end)
            except RuntimeError as exc:
                print(f"{label}: SKIPPED - {exc}")
                continue
            if len(weather) < 14:
                print(f"{label}: SKIPPED - only {len(weather)} usable weather days returned.")
                continue

            readings, events, summary = simulate_field(
                crop_type=field.crop_type, soil_type=field.soil_type,
                growth_stage=field.growth_stage, area_acres=field.area_acres,
                weather=weather, seed=args.seed + field.id,
            )

            for w in weather:
                recorded = datetime(w.day.year, w.day.month, w.day.day, 23, 30, tzinfo=IST)
                db.add(WeatherRecord(
                    field_id=field.id, provider=WEATHER_PROVIDER,
                    temperature=round(w.t_mean, 2), humidity=round(w.humidity, 1),
                    rainfall=round(w.rain_mm, 2), rainfall_probability=None,
                    wind_speed=round(w.wind_ms, 2),
                    temperature_min=w.t_min, temperature_max=w.t_max, et0_mm=round(w.et0_mm, 2),
                    recorded_at=recorded,
                ))
            for r in readings:
                db.add(SensorReading(
                    field_id=field.id, moisture_percentage=r.moisture,
                    soil_temperature=r.soil_temp, growth_stage=field.growth_stage,
                    source=SIM_SOURCE, recorded_at=r.at, validation_status="valid",
                    idempotency_key=f"sim-{field.id}-{int(r.at.timestamp())}",
                ))
            for e in events:
                db.add(IrrigationEvent(
                    user_id=field.user_id, field_id=field.id, start_time=e.start, end_time=e.end,
                    duration_minutes=round((e.end - e.start).total_seconds() / 60.0, 1),
                    water_volume_litres=e.litres, application_method=e.method,
                    water_source="borewell", recorded_by="device", notes=SIM_NOTE,
                ))
            db.commit()
            print(f"{label}\n    {start} -> {end} | weather days {len(weather)} | {summary}")

        # Final counts
        sims = db.execute(select(func.count()).select_from(SensorReading)
                          .where(SensorReading.source == SIM_SOURCE)).scalar()
        print(f"\nDone. Simulated sensor readings in DB: {sims}")
        print("Next: python -m scripts.train_irrigation_model --dry-run")
        return 0
    finally:
        db.close()


if __name__ == "__main__":
    raise SystemExit(main())