#!/usr/bin/env python3
"""
Seed ONE Verdant user with a time-shifted replay of the Arnesano dataset
(Mendeley Data V2, doi:10.17632/c837v6p8ph.2, CC BY 4.0).

What it writes for the chosen user (all other users are untouched):
  fields, sensors, sensor_readings, weather_records, irrigation_events,
  field_irrigation_settings (+ farmer_irrigation_preferences only if the user has none),
  completed irrigation_schedules built from the replayed events
It does NOT write irrigation_predictions / alerts or any pending schedule: let your own
backend generate those from the seeded readings.

Every replayed row is marked (source / provider / notes / idempotency_key) so
--reset removes exactly what this script created.

Default is a DRY RUN: nothing touches the database, previews go to ./replay_preview/.
Add --apply to write.

Example (dry run, zone 3):
  python seed_replay.py --zone-file merged/dataset_zone_3.csv --events-file irrigation_events/final_irrigation_events.csv --zone 3 --user-id 40da4658-eb37-4761-8908-d2fea0d9f38e \
      --crop tomato --soil-type loam --area-acres 0.25
"""
import argparse, json, math, os, sys, uuid
from datetime import datetime, timedelta, timezone
from pathlib import Path

import numpy as np
import pandas as pd

LAT, LON = 40.349, 18.082          # Arnesano, Lecce (from the dataset metadata)
MARK = "replay_arnesano"           # marker used for source/provider/notes/idempotency prefix
CITE = "Adamo et al., Mendeley Data V2, doi:10.17632/c837v6p8ph.2 (CC BY 4.0)"


# ----------------------------------------------------------------------------- transform
def ra_mm_day(lat_deg, doy):
    """FAO-56 extraterrestrial radiation, expressed as mm/day of evaporation."""
    phi = math.radians(lat_deg)
    dr = 1 + 0.033 * math.cos(2 * math.pi * doy / 365)
    dec = 0.409 * math.sin(2 * math.pi * doy / 365 - 1.39)
    ws = math.acos(max(-1, min(1, -math.tan(phi) * math.tan(dec))))
    ra = (24 * 60 / math.pi) * 0.0820 * dr * (
        ws * math.sin(phi) * math.sin(dec) + math.cos(phi) * math.cos(dec) * math.sin(ws))
    return 0.408 * ra


def hargreaves_et0(tmin, tmax, tmean, doy):
    return max(0.0, 0.0023 * ra_mm_day(LAT, doy) * (tmean + 17.8) * math.sqrt(max(tmax - tmin, 0)))


def load_zone(zone_file, events_file, zone):
    raw = pd.read_csv(zone_file, parse_dates=["ts"])
    ev = pd.read_csv(events_file, parse_dates=["start", "end"])
    return raw, ev[ev.sector == zone].copy()


def resolve_files(a):
    """Explicit --zone-file/--events-file win; else look inside --processed-dir (02_processed_data)."""
    zf, ef = a.zone_file, a.events_file
    if a.processed_dir:
        base = Path(a.processed_dir)
        zf = zf or str(base / "merged" / f"dataset_zone_{a.zone}.csv")
        ef = ef or str(base / "irrigation_events" / "final_irrigation_events.csv")
    if not zf or not ef:
        sys.exit("Give either --processed-dir, or both --zone-file and --events-file.")
    for f in (zf, ef):
        if not Path(f).is_file():
            sys.exit(f"File not found: {f}")
    return zf, ef


def build(raw, ev, days, src_end, now, forecast_days):
    # --- cleaning rule (documented in notes): keep 0 < moisture <= 100, hourly median
    v = raw[(raw.soil_moisture > 0) & (raw.soil_moisture <= 100)].copy()
    if v.empty:
        sys.exit("No valid moisture rows (0 < value <= 100) in this zone file.")
    last_valid = v.ts.max()
    src_end = pd.Timestamp(src_end) if src_end else last_valid
    src_start = src_end - pd.Timedelta(days=days)

    # --- whole-day offset so hour-of-day is preserved; last source instant lands <= now
    offset = pd.Timedelta(days=math.floor((now.replace(tzinfo=None) - src_end) / pd.Timedelta(days=1)))
    shift = lambda t: (t + offset).tz_localize("UTC") if getattr(t, "tzinfo", None) is None else t + offset

    w = v[(v.ts > src_start) & (v.ts <= src_end)].set_index("ts")
    hourly = w.resample("1h").agg({"soil_moisture": "median", "soil_temperature_7-18cm": "mean"}).dropna(subset=["soil_moisture"])
    readings = pd.DataFrame({
        "orig_ts": hourly.index,
        "recorded_at": [shift(t) for t in hourly.index],
        "moisture_percentage": hourly.soil_moisture.round(2).values,
        "soil_temperature": hourly["soil_temperature_7-18cm"].round(2).values,
    })

    # --- daily weather (observed window + forecast days after src_end), real ERA5 columns
    wd = raw[(raw.ts > src_start) & (raw.ts <= src_end + pd.Timedelta(days=forecast_days))].copy()
    wd["day"] = wd.ts.dt.floor("D")
    g = wd.groupby("day").agg(t=("weather_temp", "mean"), tmin=("weather_temp", "min"),
                              tmax=("weather_temp", "max"), rh=("weather_humidity", "mean"),
                              rain=("weather_rain", "sum"), wind=("weather_wind_speed", "mean")).reset_index()
    g["et0"] = [hargreaves_et0(r.tmin, r.tmax, r.t, r.day.day_of_year) for r in g.itertuples()]
    last_obs_day = src_end.floor("D")
    g["is_forecast"] = g.day > last_obs_day
    g["day_shifted"] = [shift(d) for d in g.day]

    # --- events: litres summed from the 10-min flow grid inside each event
    e = ev[(ev.end > src_start) & (ev.start <= src_end)].copy()
    lit = []
    for r in e.itertuples():
        m = raw[(raw.ts >= r.start.floor("10min")) & (raw.ts <= r.end)]
        lit.append(float(m.liters_total.sum()))
    e["litres"] = lit
    e["start_s"] = [shift(t) for t in e.start]
    e["end_s"] = [shift(t) for t in e.end]
    e["minutes"] = ((e.end - e.start).dt.total_seconds() / 60).round().astype(int)

    # --- drip rate measured by the dataset (L per hour while valve open)
    open_ = raw[raw.irrigation_duration_minutes > 0]
    rate = float(open_.liters_total.sum() / open_.irrigation_duration_minutes.sum() * 60) if len(open_) else None
    return dict(readings=readings, weather=g, events=e, offset=offset, src_start=src_start,
                src_end=src_end, rate_lph=rate, last_valid=last_valid)


# ----------------------------------------------------------------------------- database
class DB:
    def __init__(self, url):
        import psycopg2
        from psycopg2.extras import Json
        self.Json = Json
        url = url.replace("postgresql+psycopg2://", "postgresql://").replace("postgresql+asyncpg://", "postgresql://")
        self.conn = psycopg2.connect(url)
        self.cur = self.conn.cursor()
        self._cols = {}

    def cols(self, table):
        if table not in self._cols:
            self.cur.execute("""select column_name, data_type, is_nullable, column_default
                                from information_schema.columns where table_schema='public' and table_name=%s""", (table,))
            self._cols[table] = {r[0]: r[1:] for r in self.cur.fetchall()}
            if not self._cols[table]:
                sys.exit(f"Table public.{table} not found. Check DATABASE_URL points at the right database.")
        return self._cols[table]

    def insert(self, table, row, returning="id"):
        cols = self.cols(table)
        row = {k: v for k, v in row.items() if k in cols and v is not None}
        if "id" in cols and "id" not in row and cols["id"][2] is None:        # no default -> generate
            row["id"] = str(uuid.uuid4()) if cols["id"][0] == "uuid" else None
            if row["id"] is None: del row["id"]
        for k, v in list(row.items()):
            dt = cols[k][0]
            if isinstance(v, (dict, list)) and dt in ("json", "jsonb"): row[k] = self.Json(v)
            elif isinstance(v, list) and dt != "ARRAY": row[k] = ",".join(map(str, v))
        missing = [c for c, (dt, nul, dflt) in cols.items() if nul == "NO" and dflt is None and c not in row]
        if missing:
            sys.exit(f"{table}: NOT NULL columns without a value or default: {missing}. Add them to the script.")
        names = ", ".join(f'"{k}"' for k in row)
        ph = ", ".join(["%s"] * len(row))
        sql = f'insert into public."{table}" ({names}) values ({ph})'
        if "idempotency_key" in row: sql += " on conflict do nothing"
        sql += f' returning "{returning}"' if returning in cols else ""
        self.cur.execute(sql, list(row.values()))
        r = self.cur.fetchone() if returning in cols else None
        return r[0] if r else None

    def one(self, sql, args=()):
        self.cur.execute(sql, args); r = self.cur.fetchone(); return r[0] if r else None

    def distinct(self, table, col, n=8):
        try:
            self.cur.execute(f'select distinct "{col}" from public."{table}" where "{col}" is not null limit {n}')
            return [r[0] for r in self.cur.fetchall()]
        except Exception:
            self.conn.rollback(); return "n/a"


def resolve_profile(db, given):
    """fields.user_id etc. reference profiles.id, which is NOT the Supabase auth id."""
    pid = db.one("select id::text from public.profiles where id::text=%s or supabase_user_id::text=%s", (given, given))
    if not pid:
        sys.exit(f"No row in public.profiles matches {given} (as id or supabase_user_id). "
                 "Log in to the app once as that user so the profile exists, or check the id.")
    return pid


def preflight(db):
    print("\nExisting values in your DB (use compatible ones for --source/--status/--recorded-by etc.):")
    for t, c in [("sensor_readings", "source"), ("sensor_readings", "validation_status"),
                 ("irrigation_events", "recorded_by"), ("irrigation_events", "application_method"),
                 ("irrigation_events", "water_source"), ("fields", "crop_type"), ("fields", "soil_type"),
                 ("fields", "growth_stage"), ("sensors", "sensor_type"), ("weather_records", "provider"),
                 ("irrigation_schedules", "status"), ("irrigation_schedules", "priority"),
                 ("alerts", "alert_type"), ("alerts", "severity"), ("alerts", "message_key")]:
        print(f"  {t}.{c}: {db.distinct(t, c)}")


def reset(db, user_id, field_name):
    fid = db.one('select id from public.fields where user_id=%s and field_name=%s', (user_id, field_name))
    if not fid:
        print("Nothing to reset (field not found)."); return None
    db.cur.execute("delete from public.sensor_readings where field_id=%s and idempotency_key like %s", (fid, MARK + "%"))
    db.cur.execute("delete from public.weather_records where field_id=%s and provider=%s", (fid, MARK))
    db.cur.execute("delete from public.irrigation_events where field_id=%s and notes like %s", (fid, MARK + "%"))
    db.cur.execute("delete from public.irrigation_schedules where field_id=%s and reason_code=%s", (fid, MARK))
    print(f"Removed replay rows for field {fid}.")
    return fid


# ----------------------------------------------------------------------------- main
def main():
    a = argparse.ArgumentParser()
    a.add_argument("--processed-dir", help="the 02_processed_data folder (contains merged/ and irrigation_events/)")
    a.add_argument("--zone-file", help="path to dataset_zone_N.csv (from the merged/ folder)")
    a.add_argument("--events-file", help="path to final_irrigation_events.csv (from the irrigation_events/ folder)")
    a.add_argument("--zone", type=int, required=True)
    a.add_argument("--user-id", required=True, help="profiles.id OR the Supabase auth user id; the script resolves it")
    a.add_argument("--crop", required=True, help="crop_type value; check README/DATA_DICTIONARY for this zone's crop")
    a.add_argument("--soil-type", required=True)
    a.add_argument("--area-acres", type=float, required=True, help="field area; not in the dataset, you must decide")
    a.add_argument("--growth-stage", default="Vegetative", help="fields.growth_stage is NOT NULL; use a value your app knows")
    a.add_argument("--days", type=int, default=60, help="days of source history to replay")
    a.add_argument("--src-end", default=None, help="end of replayed window in source dates (default: last valid reading)")
    a.add_argument("--forecast-days", type=int, default=3)
    a.add_argument("--source", default=MARK)
    a.add_argument("--status", default="valid", help="sensor_readings.validation_status value")
    a.add_argument("--recorded-by", default="device", help="irrigation_events.recorded_by (NOT NULL; valves are automatic)")
    a.add_argument("--application-method", default="drip")
    a.add_argument("--water-source", default=None)
    a.add_argument("--efficiency", type=float, default=0.9, help="ASSUMPTION for drip; not in the dataset")
    a.add_argument("--no-history-schedules", action="store_true", help="skip completed schedule rows built from the replayed events")
    a.add_argument("--schedule-status", default="completed", help="irrigation_schedules.status for replayed history")
    a.add_argument("--apply", action="store_true")
    a.add_argument("--reset", action="store_true", help="delete this script's rows for the field, then exit")
    a.add_argument("--now", default=None, help="override 'now' (UTC, ISO) for testing")
    a = a.parse_args()

    field_name = f"Demo Zone {a.zone} (Arnesano replay)"
    now = datetime.fromisoformat(a.now) if a.now else datetime.now(timezone.utc)
    if now.tzinfo is None: now = now.replace(tzinfo=timezone.utc)

    if a.reset:
        db = DB(os.environ["DATABASE_URL"]); reset(db, resolve_profile(db, a.user_id), field_name); db.conn.commit(); return

    zf, ef = resolve_files(a)
    print(f"Using zone file:   {zf}\nUsing events file: {ef}")
    raw, ev = load_zone(zf, ef, a.zone)
    r = build(raw, ev, a.days, a.src_end, now, a.forecast_days)
    rd, wd, ed = r["readings"], r["weather"], r["events"]

    print(f"Zone {a.zone}: valid moisture ends {r['last_valid']}; replaying {r['src_start'].date()} -> {r['src_end'].date()}")
    print(f"Time shift: +{r['offset'].days} days (hour-of-day preserved)")
    print(f"Hourly readings: {len(rd)}   weather days: {len(wd)} ({int(wd.is_forecast.sum())} forecast)   events: {len(ed)}")
    print(f"Moisture range: {rd.moisture_percentage.min():.1f} - {rd.moisture_percentage.max():.1f}")
    print(f"Litres applied in events: {ed.litres.sum():.0f} L   measured drip rate: {r['rate_lph']} L/h")
    wk = rd.set_index("orig_ts").moisture_percentage.resample("W").count()
    print("Readings per source week:\n" + wk.to_string())
    if len(rd) < 200:
        print("WARNING: few readings in this window. Pick another zone/--src-end; zone 4 is usually richest.")

    out = Path("replay_preview"); out.mkdir(exist_ok=True)
    rd.to_csv(out / f"z{a.zone}_readings.csv", index=False)
    wd.to_csv(out / f"z{a.zone}_weather.csv", index=False)
    ed.to_csv(out / f"z{a.zone}_events.csv", index=False)
    print(f"Previews written to {out}/")
    if not a.apply:
        print("\nDRY RUN only. Add --apply to write to the database."); return

    db = DB(os.environ["DATABASE_URL"])
    uid = resolve_profile(db, a.user_id)
    print(f"Profile id used for user_id columns: {uid}")
    preflight(db)
    try:
        fid = reset(db, uid, field_name)          # idempotent re-run
        if not fid:
            fid = db.insert("fields", dict(
                user_id=uid, field_name=field_name, farmer_name="Demo Farmer",
                location="Arnesano, Lecce, Italy", village="Arnesano", district="Lecce", state="Apulia",
                latitude=LAT, longitude=LON, area_acres=a.area_acres, crop_type=a.crop, soil_type=a.soil_type,
                growth_stage=a.growth_stage))
        sid = db.one("select id from public.sensors where field_id=%s and sensor_identifier=%s", (fid, f"ARN-Z{a.zone}-MOISTURE"))
        if not sid:
            sid = db.insert("sensors", dict(field_id=fid, sensor_identifier=f"ARN-Z{a.zone}-MOISTURE",
                                            sensor_type="soil_moisture", installation_date=rd.recorded_at.min().date()))
        for x in rd.itertuples():
            db.insert("sensor_readings", dict(
                field_id=fid, sensor_id=sid, moisture_percentage=float(x.moisture_percentage),
                soil_temperature=None if pd.isna(x.soil_temperature) else float(x.soil_temperature),
                growth_stage=a.growth_stage, recorded_at=x.recorded_at, ingested_at=x.recorded_at,
                source=a.source, validation_status=a.status,
                idempotency_key=f"{MARK}-z{a.zone}-{x.orig_ts:%Y%m%d%H}"), returning="idempotency_key")
        for x in wd.itertuples():
            db.insert("weather_records", dict(
                field_id=fid, temperature=round(x.t, 2), temperature_min=round(x.tmin, 2),
                temperature_max=round(x.tmax, 2), humidity=round(x.rh, 1), rainfall=round(x.rain, 2),
                wind_speed=round(x.wind, 2), et0_mm=round(x.et0, 2), provider=MARK,
                forecast_for=x.day_shifted if x.is_forecast else None,
                recorded_at=now if x.is_forecast else x.day_shifted + timedelta(hours=12)))
        for x in ed.itertuples():
            db.insert("irrigation_events", dict(
                user_id=uid, field_id=fid, start_time=x.start_s, end_time=x.end_s,
                duration_minutes=int(x.minutes), water_volume_litres=round(x.litres, 1),
                application_method=a.application_method, water_source=a.water_source, recorded_by=a.recorded_by,
                notes=f"{MARK} zone {a.zone} | {x.type} | stop={x.stop_reason} | original start {x.start:%Y-%m-%d %H:%M} | {CITE}"))
        n_sched = 0
        if not a.no_history_schedules and len(ed):
            ed2 = ed.assign(day=[t.date() for t in ed.start_s])
            for day, grp in ed2.groupby("day"):
                first, last = grp.iloc[0], grp.iloc[-1]
                db.insert("irrigation_schedules", dict(
                    user_id=uid, field_id=fid, scheduled_date=day,
                    recommended_start_time=first.start_s.time(), recommended_window_end=last.end_s.time(),
                    estimated_volume_litres=round(float(grp.litres.sum()), 1),
                    estimated_duration_minutes=float(grp.minutes.sum()),
                    priority="medium", status=a.schedule_status, completed_at=last.end_s,
                    actual_volume_litres=round(float(grp.litres.sum()), 1),
                    actual_duration_minutes=float(grp.minutes.sum()),
                    actual_start_time=first.start_s, actual_end_time=last.end_s,
                    reason=f"Replayed history: valve events from the Arnesano controller, not a Verdant recommendation. {CITE}",
                    reason_code=MARK, input_snapshot={"source": MARK, "zone": a.zone}))
                n_sched += 1
        if not db.one("select 1 from public.field_irrigation_settings where field_id=%s", (fid,)):
            db.insert("field_irrigation_settings", dict(
                field_id=fid, application_method=a.application_method,
                application_rate_litres_per_hour=round(r["rate_lph"], 1) if r["rate_lph"] else None,
                application_efficiency=a.efficiency, water_source=a.water_source,
                notes=f"{MARK}: rate measured from dataset flow; efficiency {a.efficiency} is an assumption"))
        if not db.one("select 1 from public.farmer_irrigation_preferences where user_id=%s", (uid,)):
            db.insert("farmer_irrigation_preferences", dict(
                user_id=uid, preferred_start_time="06:00", preferred_end_time="09:00",
                max_daily_volume_litres=500, irrigation_days="all",
                notes=f"{MARK} demo defaults"))
        db.conn.commit()
        print(f"\nDONE. field_id={fid}; history schedules: {n_sched}. Now call your prediction endpoint for this field.")
    except SystemExit:
        db.conn.rollback(); raise
    except Exception:
        db.conn.rollback(); raise


if __name__ == "__main__":
    main()
