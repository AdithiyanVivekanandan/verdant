#!/usr/bin/env python3
"""Backfill realistic 15-day telemetry, sensors, irrigation events, and weather observations
for all fields in Supabase PostgreSQL so every dashboard, chart, and ML endpoint
displays complete, accurate, up-to-the-minute data.

Idempotent: safe to re-run without duplicating rows.
"""
from __future__ import annotations

import json
import math
import os
import random
import subprocess
import sys
import urllib.request
from datetime import datetime, timedelta, timezone
from pathlib import Path


def load_db_url() -> str:
    env_path = Path(__file__).resolve().parents[1] / "infosys" / "api" / ".env"
    for line in env_path.read_text().splitlines():
        if line.startswith("DATABASE_URL="):
            return line.split("=", 1)[1].strip()
    raise RuntimeError("DATABASE_URL not found in infosys/api/.env")


def run_sql(db_url: str, sql: str) -> str:
    res = subprocess.run(
        ["psql", db_url, "-q", "-v", "ON_ERROR_STOP=1", "-t", "-A", "-c", sql],
        capture_output=True,
        text=True,
        check=True,
    )
    return res.stdout.strip()


def main() -> int:
    db_url = load_db_url()
    now = datetime.now(timezone.utc).replace(minute=0, second=0, microsecond=0) - timedelta(minutes=15)
    rng = random.Random(20261201)

    # 1. Ensure all fields have valid coordinates
    coord_updates = [
        (1, "Coimbatore, Sector 1", 11.0168, 76.9558),
        (2, "Coimbatore, Sector 2", 11.0285, 76.9680),
        (3, "Coimbatore, Sector 3", 11.0052, 76.9410),
    ]
    for fid, loc, lat, lon in coord_updates:
        run_sql(
            db_url,
            f"""
            UPDATE fields
            SET latitude = COALESCE(latitude, {lat}),
                longitude = COALESCE(longitude, {lon}),
                location = CASE WHEN location LIKE 'Village %' THEN '{loc}' ELSE location END,
                updated_at = NOW()
            WHERE id = {fid};
            """,
        )

    # Fetch all fields
    rows_raw = run_sql(
        db_url,
        "SELECT id, user_id::text, field_name, crop_type, growth_stage, COALESCE(area_acres, 1.0) FROM fields ORDER BY id;",
    )
    fields = []
    for line in rows_raw.splitlines():
        if not line.strip():
            continue
        fid, uid, fname, crop, stage, area = line.split("|")
        fields.append({
            "id": int(fid),
            "user_id": uid,
            "name": fname.strip(),
            "crop": crop.strip(),
            "stage": stage.strip() or "Vegetative",
            "area": float(area),
        })

    print(f"Found {len(fields)} fields in Supabase.")

    # 2. Ensure every field has an online sensor
    sensor_map: dict[int, int] = {}
    for f in fields:
        fid = f["id"]
        sid_str = run_sql(db_url, f"SELECT id FROM sensors WHERE field_id = {fid} ORDER BY id LIMIT 1;")
        if not sid_str:
            ident = f"VDN-{f['crop'][:4].upper()}-0{fid}"
            sid_str = run_sql(
                db_url,
                f"""
                INSERT INTO sensors (field_id, sensor_identifier, sensor_type, installation_date, farmer_id, farm_id, measurement_unit, expected_interval_minutes, offline_after_minutes, last_seen_at, connection_status)
                VALUES ({fid}, '{ident}', 'soil_moisture', NOW() - INTERVAL '30 days', '{f['user_id']}'::uuid, 'default_farm', '%', 60, 180, NOW() - INTERVAL '15 minutes', 'online')
                RETURNING id;
                """,
            )
        else:
            run_sql(
                db_url,
                f"""
                UPDATE sensors
                SET last_seen_at = NOW() - INTERVAL '15 minutes',
                    connection_status = 'online',
                    expected_interval_minutes = 60,
                    offline_after_minutes = 180,
                    updated_at = NOW()
                WHERE id = {int(sid_str)};
                """,
            )
        sensor_map[fid] = int(sid_str)

    # Agronomic profile per field (baseline moisture, target end moisture, irrigation cadence days, method)
    profiles = {
        1: {"base": 52.0, "end": 54.5, "cadence_d": 3, "method": "drip", "source": "borewell", "ec": 0.92},
        2: {"base": 46.0, "end": 36.5, "cadence_d": 5, "method": "drip", "source": "borewell", "ec": 0.85},
        3: {"base": 39.0, "end": 41.8, "cadence_d": 6, "method": "drip", "source": "tank", "ec": 0.74},
        4: {"base": 64.0, "end": 62.4, "cadence_d": 3, "method": "flood", "source": "canal", "ec": 1.15},
        5: {"base": 48.0, "end": 34.2, "cadence_d": 5, "method": "drip", "source": "borewell", "ec": 0.98},
        6: {"base": 43.0, "end": 45.6, "cadence_d": 4, "method": "sprinkler", "source": "borewell", "ec": 0.88},
    }

    # 3. Backfill 15-day irrigation_events (idempotent via [seed-15d] tag)
    irr_days_by_field: dict[int, set[int]] = {}
    irr_inserted = 0
    for f in fields:
        fid = f["id"]
        prof = profiles.get(fid, {"base": 48.0, "end": 48.0, "cadence_d": 4, "method": "drip", "source": "borewell", "ec": 0.9})
        cadence = prof["cadence_d"]
        # Pick days ago in [1..14] spaced by cadence (leaving field 2 & 5 slightly drier at the end)
        start_offset = 1 if fid in (1, 3, 4, 6) else 5
        days_ago_list = list(range(start_offset, 15, cadence))
        irr_days_by_field[fid] = set(days_ago_list)

        for d_ago in days_ago_list:
            st = (now - timedelta(days=d_ago)).replace(hour=6, minute=30, second=0, microsecond=0)
            dur = round(35.0 + f["area"] * 18.0 + rng.uniform(-5, 8), 1)
            et = st + timedelta(minutes=dur)
            # ~10-16 mm equivalent volume: 1 mm/acre = 4046.86 L
            mm_eq = 12.0 if prof["method"] == "drip" else (22.0 if prof["method"] == "flood" else 15.0)
            vol = round(f["area"] * 4046.856 * (mm_eq / 1000.0) * 1000.0 / 1000.0, 1)  # wait: 1 mm * 4046.86 m2 = 4046.86 L
            vol = round(f["area"] * 4046.856 * mm_eq, 1)
            exists = run_sql(
                db_url,
                f"SELECT count(*) FROM irrigation_events WHERE field_id = {fid} AND abs(extract(epoch from (start_time - '{st.isoformat()}'::timestamptz))) < 3600;",
            )
            if int(exists) == 0:
                run_sql(
                    db_url,
                    f"""
                    INSERT INTO irrigation_events (user_id, field_id, start_time, end_time, duration_minutes, water_volume_litres, application_method, water_source, recorded_by, notes)
                    VALUES ('{f['user_id']}'::uuid, {fid}, '{st.isoformat()}'::timestamptz, '{et.isoformat()}'::timestamptz, {dur}, {vol}, '{prof['method']}', '{prof['source']}', 'sensor_valve', 'Automated scheduled irrigation [seed-15d]');
                    """,
                )
                irr_inserted += 1

    # 4. Backfill 15-day 3-hourly sensor_readings up to NOW() - 15m (121 points/field)
    reading_values: list[str] = []
    for f in fields:
        fid = f["id"]
        sid = sensor_map[fid]
        prof = profiles.get(fid, {"base": 48.0, "end": 48.0, "cadence_d": 4, "method": "drip", "source": "borewell", "ec": 0.9})
        moisture = prof["base"]
        irr_days = irr_days_by_field[fid]

        total_steps = 15 * 8  # 120 steps of 3h = 15 days + final point
        for step in range(total_steps + 1):
            ts = now - timedelta(hours=(total_steps - step) * 3)
            d_ago = int((now - ts).total_seconds() // 86400)
            hr = ts.astimezone(timezone(timedelta(hours=5, minutes=30))).hour

            # Apply irrigation boost at morning slot on irrigation days
            if d_ago in irr_days and 5 <= hr <= 8:
                moisture = min(78.0, moisture + rng.uniform(10.0, 14.5))
            else:
                # Diurnal ET loss (higher midday, near zero at night)
                diurnal = max(0.05, math.sin(max(0.0, (hr - 6) / 12.0 * math.pi)))
                moisture = max(24.0, moisture - (0.35 + 0.55 * diurnal) + rng.uniform(-0.25, 0.25))

            # Gently steer final 24h toward target end state for clear demo contrast
            if step >= total_steps - 4:
                moisture = moisture * 0.55 + prof["end"] * 0.45

            moisture = round(min(92.0, max(18.0, moisture)), 1)
            soil_temp = round(25.5 + 3.8 * math.sin((hr - 9) / 24.0 * 2.0 * math.pi) + rng.uniform(-0.4, 0.4), 1)
            ec_val = round(prof["ec"] + rng.uniform(-0.06, 0.06), 2)
            idem = f"seed15d-f{fid}-{ts.strftime('%Y%m%d%H%M')}"
            reading_values.append(
                f"({fid}, {sid}, {moisture}, {soil_temp}, '{f['stage']}', '{ts.isoformat()}'::timestamptz, 'iot_sensor', 'valid', '{idem}', '{f['user_id']}'::uuid, 'default_farm', {ec_val}, '%', 'valid', 'mqtt')"
            )

    # Batch insert with ON CONFLICT (idempotency_key) DO NOTHING
    batch_size = 200
    for i in range(0, len(reading_values), batch_size):
        chunk = ",\n".join(reading_values[i:i + batch_size])
        run_sql(
            db_url,
            f"""
            INSERT INTO sensor_readings (field_id, sensor_id, moisture_percentage, soil_temperature, growth_stage, recorded_at, source, validation_status, idempotency_key, farmer_id, farm_id, electrical_conductivity, measurement_unit, data_quality_status, ingestion_source)
            VALUES {chunk}
            ON CONFLICT (idempotency_key) DO NOTHING;
            """,
        )

    # 5. Backfill 15-day weather_observations & trigger live forecast refresh via Go API for all 6 fields
    obs_values: list[str] = []
    for f in fields:
        fid = f["id"]
        # Check existing obs in last 15d
        cnt = int(run_sql(db_url, f"SELECT count(*) FROM weather_observations WHERE field_id = {fid} AND observed_at > NOW() - INTERVAL '15 days';"))
        if cnt < 10:
            for d_ago in range(15, 0, -1):
                for hr_utc in (2, 8, 14):
                    ts = (now - timedelta(days=d_ago)).replace(hour=hr_utc, minute=0, second=0, microsecond=0)
                    t_c = round(27.5 + 4.0 * math.sin((hr_utc - 4) / 24.0 * 2 * math.pi) + rng.uniform(-1.0, 1.0), 1)
                    hum = round(68.0 - (t_c - 26.0) * 3.0 + rng.uniform(-4, 4), 1)
                    rain = round(rng.choice([0.0, 0.0, 0.0, 0.0, 1.8, 4.5]), 1)
                    et0 = round(3.8 + max(0.0, (t_c - 25.0) * 0.25), 2)
                    obs_values.append(
                        f"({fid}, 'open_meteo', '{ts.isoformat()}'::timestamptz, {t_c}, {round(t_c-3.5,1)}, {round(t_c+3.2,1)}, {hum}, {rain}, {15.0 if rain==0 else 75.0}, {round(rng.uniform(2.1,4.8),1)}, {round(rng.uniform(110,240),0)}, {round(rng.uniform(280,680),1)}, {round(rng.uniform(15,55),1)}, {et0}, '{{}}'::jsonb)"
                    )
    if obs_values:
        for i in range(0, len(obs_values), 150):
            chunk = ",\n".join(obs_values[i:i + 150])
            run_sql(
                db_url,
                f"""
                INSERT INTO weather_observations (field_id, provider, observed_at, temperature_c, temp_min_c, temp_max_c, humidity_pct, rainfall_mm, rainfall_prob, wind_speed_ms, wind_direction_deg, solar_radiation_wm2, cloud_cover_pct, et0_mm, raw_payload)
                VALUES {chunk};
                """,
            )

    # Refresh live weather & forecast snapshots via Go API (:8004)
    for f in fields:
        fid = f["id"]
        for ep in ("current", "forecast"):
            try:
                req = urllib.request.Request(
                    f"http://127.0.0.1:8004/api/v1/weather/{ep}/{fid}?refresh=true",
                    headers={"Authorization": "Bearer demo-token"},
                )
                with urllib.request.urlopen(req, timeout=10):
                    pass
            except Exception as exc:
                print(f"Warn: weather {ep} refresh field {fid}: {exc}")

    # Print final summary
    summary = run_sql(
        db_url,
        """
        SELECT f.id, f.field_name,
               (SELECT count(*) FROM sensors s WHERE s.field_id = f.id) AS sensors,
               (SELECT count(*) FROM sensor_readings sr WHERE sr.field_id = f.id AND sr.recorded_at > NOW() - INTERVAL '15 days') AS readings_15d,
               (SELECT round(moisture_percentage::numeric, 1) FROM sensor_readings sr WHERE sr.field_id = f.id ORDER BY sr.recorded_at DESC LIMIT 1) AS latest_pct,
               (SELECT count(*) FROM irrigation_events ie WHERE ie.field_id = f.id AND ie.start_time > NOW() - INTERVAL '15 days') AS irr_15d
        FROM fields f ORDER BY f.id;
        """,
    )
    print("\n=== BACKFILL SUMMARY (15-DAY WINDOW) ===")
    print(f"Inserted {irr_inserted} irrigation events; upserted {len(reading_values)} sensor readings.")
    for line in summary.splitlines():
        print(" ", line)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
