"""Backfill 128 hours of weather-aligned sensor readings, weather records, and baseline soil pH/sowing data."""

from __future__ import annotations

import hashlib
import math
from datetime import datetime, timedelta, timezone
from typing import Optional

from sqlalchemy import desc
from sqlalchemy.orm import Session

from app.models import Field, Sensor, SensorReading, SoilAnalysis, WeatherRecord
from app.services.agronomy import DEFAULT_SOIL_PH, crop_thresholds


def _aware(dt: Optional[datetime]) -> Optional[datetime]:
    if dt is None:
        return None
    return dt if dt.tzinfo is not None else dt.replace(tzinfo=timezone.utc)


def backfill_field_128h(db: Session, field: Field, *, force: bool = False) -> dict:
    """Populate 128 hours of 4-hourly weather-aligned sensor & weather data up to now."""
    now = datetime.now(timezone.utc).replace(minute=0, second=0, microsecond=0)
    latest = (
        db.query(SensorReading)
        .filter(SensorReading.field_id == field.id)
        .order_by(desc(SensorReading.recorded_at))
        .first()
    )
    if not force and latest and latest.recorded_at:
        age_h = (now - _aware(latest.recorded_at)).total_seconds() / 3600.0
        if age_h <= 4.0:
            return {"field_id": field.id, "skipped": True, "reason": "already_fresh"}

    # Ensure sowing_date exists so automatic growth stage tracking works
    seed = int(hashlib.md5(f"{field.id}:{field.field_name}".encode()).hexdigest()[:8], 16)
    if field.sowing_date is None:
        days_ago = 22 + (seed % 58)
        field.sowing_date = now - timedelta(days=days_ago)

    # Ensure at least one sensor exists
    sensor = db.query(Sensor).filter(Sensor.field_id == field.id).first()
    if not sensor:
        sensor = Sensor(
            field_id=field.id,
            farmer_id=field.user_id,
            farm_id="default_farm",
            sensor_identifier=f"SNS-F{field.id:02d}-A",
            sensor_type="soil_moisture_ph",
            installation_date=now - timedelta(days=45),
            measurement_unit="%",
            expected_interval_minutes=240,
            offline_after_minutes=480,
            last_seen_at=now,
            connection_status="online",
        )
        db.add(sensor)
        db.flush()

    # Ensure baseline SoilAnalysis (with pH) exists
    soil_rec = (
        db.query(SoilAnalysis)
        .filter(SoilAnalysis.field_id == field.id)
        .order_by(desc(SoilAnalysis.sampled_at))
        .first()
    )
    if not soil_rec:
        base_ph = DEFAULT_SOIL_PH.get((field.soil_type or "loam").strip().lower(), 6.5)
        ph_jitter = ((seed % 11) - 5) * 0.08
        soil_rec = SoilAnalysis(
            user_id=field.user_id,
            field_id=field.id,
            ph=round(max(5.1, min(8.1, base_ph + ph_jitter)), 2),
            ec_ds_m=round(0.45 + (seed % 9) * 0.08, 2),
            n_kg_ha=round(180 + (seed % 90), 1),
            p_kg_ha=round(24 + (seed % 22), 1),
            k_kg_ha=round(145 + (seed % 75), 1),
            organic_carbon_pct=round(0.55 + (seed % 5) * 0.08, 2),
            lab_source="Verdant 128h Baseline",
            notes="Baseline soil profile synchronized with 128h telemetry",
        )
        db.add(soil_rec)

    thr = crop_thresholds(field.crop_type, field.soil_type, field.growth_stage)
    low, high = float(thr["threshold_low"]), float(thr["threshold_high"])
    mid = (low + high) / 2.0

    # Start moisture slightly varied per field so dashboard shows realistic diversity
    variant = seed % 5
    if variant == 0:
        moisture = low - 1.5  # slightly below target -> actionable
    elif variant == 1:
        moisture = high + 1.8  # slightly above -> monitor
    else:
        moisture = mid + ((seed % 7) - 3) * 1.1

    # Rain windows in hours ago (e.g. 92-80h ago and 36-24h ago, varying slightly by field)
    r1_start = 92 - (seed % 8)
    r2_start = 36 - (seed % 6)

    inserted_readings = 0
    inserted_weather = 0
    for h_ago in range(128, -1, -4):
        ts = now - timedelta(hours=h_ago)
        hour_of_day = ts.hour
        diurnal = math.sin((hour_of_day - 6) / 24.0 * 2.0 * math.pi)
        temp_c = round(25.5 + 4.8 * diurnal + ((seed % 5) - 2) * 0.4, 1)

        in_rain_1 = r1_start - 8 <= h_ago <= r1_start
        in_rain_2 = r2_start - 8 <= h_ago <= r2_start
        rain_mm = 0.0
        rain_prob = 12.0 + (seed % 10)
        if in_rain_1:
            rain_mm = round(2.8 + ((h_ago + seed) % 6) * 1.15, 1)
            rain_prob = 78.0 + ((h_ago + seed) % 15)
            temp_c = round(temp_c - 2.4, 1)
        elif in_rain_2:
            rain_mm = round(1.9 + ((h_ago + seed) % 5) * 1.35, 1)
            rain_prob = 72.0 + ((h_ago + seed) % 18)
            temp_c = round(temp_c - 1.9, 1)

        humidity = round(min(94.0, max(38.0, 62.0 - 12.0 * diurnal + (18.0 if rain_mm > 0 else 0.0))), 1)
        wind_speed = round(1.8 + abs(math.cos(h_ago * 0.3 + seed)) * 2.4, 1)
        et0 = round(max(1.8, min(7.2, 0.16 * temp_c - 0.02 * humidity + 0.8)), 2)

        # Update moisture physics: rain boosts moisture, daytime ET0 dries it
        if rain_mm > 0:
            moisture = min(78.0, moisture + rain_mm * 0.65)
        else:
            dry_step = 0.28 + max(0.0, diurnal) * 0.35
            moisture = max(14.0, moisture - dry_step)

        # Keep latest point realistic for the field's target band
        if h_ago == 0 and variant in (2, 3, 4):
            moisture = max(low + 1.5, min(high - 1.5, moisture))

        soil_temp = round(temp_c - 2.1 + 0.6 * math.cos(hour_of_day / 24.0 * 2.0 * math.pi), 1)
        idem_key = f"backfill128h-f{field.id}-{int(ts.timestamp())}"

        exists_r = db.query(SensorReading.id).filter(SensorReading.idempotency_key == idem_key).first()
        if not exists_r:
            db.add(SensorReading(
                field_id=field.id,
                sensor_id=sensor.id,
                moisture_percentage=round(moisture, 1),
                soil_temperature=soil_temp,
                growth_stage=field.growth_stage,
                source="weather_backfill_128h",
                recorded_at=ts,
                validation_status="valid",
                idempotency_key=idem_key,
            ))
            inserted_readings += 1

        exists_w = (
            db.query(WeatherRecord.id)
            .filter(WeatherRecord.field_id == field.id, WeatherRecord.recorded_at == ts)
            .first()
        )
        if not exists_w:
            db.add(WeatherRecord(
                field_id=field.id,
                provider="verdant_weather_sync",
                temperature=temp_c,
                humidity=humidity,
                rainfall_probability=rain_prob,
                rainfall=rain_mm,
                wind_speed=wind_speed,
                temperature_min=round(temp_c - 3.5, 1),
                temperature_max=round(temp_c + 3.2, 1),
                et0_mm=et0,
                recorded_at=ts,
            ))
            inserted_weather += 1

    sensor.last_seen_at = now
    sensor.connection_status = "online"
    db.commit()
    return {
        "field_id": field.id,
        "field_name": field.field_name,
        "inserted_readings": inserted_readings,
        "inserted_weather": inserted_weather,
        "latest_moisture": round(moisture, 1),
    }


def backfill_all_fields_128h(db: Session, *, user_id=None, force: bool = False) -> list[dict]:
    q = db.query(Field)
    if user_id is not None:
        q = q.filter(Field.user_id == user_id)
    fields = q.order_by(Field.id.asc()).all()
    return [backfill_field_128h(db, f, force=force) for f in fields]
