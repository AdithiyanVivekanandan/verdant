# Milestone 1 — Sensor Data Ingestion and Weather Integration

**Project:** Verdant — AI-Powered Agricultural Intelligence Platform  
**Status:** Implemented & Verified  
**Schema Migration:** [007_milestone1_sensors_weather_snapshots.sql](file:///home/r1phun73r/Documents/College-year-3/internship/infosys/api/internal/database/migrations/007_milestone1_sensors_weather_snapshots.sql)  

---

## 1. Sensor Ingestion Architecture

Verdant supports four multi-source telemetry paths routed through one canonical validation and calibration pipeline in [sensor_ingestion.go](file:///home/r1phun73r/Documents/College-year-3/internship/infosys/api/internal/services/sensor_ingestion.go) and [sensors.go](file:///home/r1phun73r/Documents/College-year-3/internship/infosys/api/internal/api/sensors.go):

| Source | Endpoint / Worker | Details |
| :--- | :--- | :--- |
| **MQTT IoT** | [mqtt_worker.go](file:///home/r1phun73r/Documents/College-year-3/internship/infosys/api/internal/services/mqtt_worker.go) + `POST /api/v1/sensors/mqtt` | Pure-Go MQTT 3.1.1 subscriber (`MQTT_BROKER_URL`) and authenticated webhook bridge parsing `verdant/farms/{farm_id}/fields/{field_id}/sensors/{sensor_identifier}/telemetry` |
| **REST IoT / Batch** | `POST /api/v1/sensors/ingest` | Single or batch JSON ingestion supporting multi-sensor per field, EC (`electrical_conductivity`), calibration, and unit normalization |
| **Manual Reading** | `POST /api/v1/sensors/` | Farmer-recorded soil checks with `farmer_id`, `reading_id`, `ingestion_source = 'manual'`, idempotency, and brief cache invalidation |
| **Historical CSV** | `POST /api/v1/sensors/import-csv` | Multipart `.csv` or `text/csv` bulk importer supporting out-of-order timestamps, duplicate skipping, and per-row audit reporting |

Every ingested event carries `reading_id` (UUID), `farmer_id`, `farm_id`, `field_id`, `sensor_id`, server-validated UTC timestamp, `soil_moisture`, optional `temperature` and `electrical_conductivity`, `measurement_unit`, `data_quality_status`, and `ingestion_source`.

---

## 2. Raw-vs-Cleaned Storage & Anomaly Classification

Raw telemetry is persisted first in `sensor_readings_raw` (RLS-protected) before any normalization, calibration, or promotion into `sensor_readings`:

- **`missing_value`**: `soil_moisture IS NULL` — stored in `sensor_readings_raw` as `NULL`; **never coerced to `0`** in cleaned `sensor_readings`.
- **`invalid_measurement`**: Out-of-bounds moisture (`< 0%` or `> 100%`), bad soil temperature (`< -50°C` or `> 80°C`), bad EC (`< 0` or `> 30 dS/m`), unsupported units, or future clock skew (`> +10 min` ahead of server UTC). Quarantined in raw audit only.
- **`outlier_quarantined`**: Sudden impossible step jump (`> 35%` change within `±20 min` around neighboring valid readings). Quarantined in raw audit only.
- **`delayed_ingestion`**: Out-of-order arrivals older than `6 hours` at ingestion time; stored cleanly with `validation_status = 'delayed'` without clobbering newer state.
- **`duplicate_ignored`**: Exact `idempotency_key` or natural `(field_id, sensor_identifier, epoch_second)` replay returns `Duplicate: true` with zero duplicate writes.
- **`unmapped_sensor`**: Rejects `sensor_id` / `sensor_identifier` that does not belong to the target `field_id`.
- **Unit Normalization & Calibration**: Supports `%`, volumetric ratio (`v/v` / `fraction` / `0..1` → `val * 100`), and soil tension (`kPa` / `cb`). Calibration uses `calibration_scale * normalized + calibration_offset` (`PATCH /api/v1/sensors/:sensor_id/calibration`).
- **Sensor Offline / Stale Detection**: `GET /api/v1/fields/:field_id/sensors/health` classifies each sensor as `online`, `stale` (`> 1.5 × expected_interval_minutes`), `offline` (`> offline_after_minutes`), or `never_seen`.

---

## 3. Multi-Provider Weather Integration & Point-in-Time Snapshots

Evaluated providers and active failover chain in [weather.go](file:///home/r1phun73r/Documents/College-year-3/internship/infosys/api/internal/services/weather.go) and [tomorrowio.go](file:///home/r1phun73r/Documents/College-year-3/internship/infosys/api/internal/services/tomorrowio.go):

| Provider | Role | Retrieved Signals | Notes |
| :--- | :--- | :--- | :--- |
| **OpenWeatherMap** | Primary (`OPENWEATHERMAP_API_KEY`) | Temp (min/max), humidity, rain, PoP, wind speed | 5-day 3h forecast + Hargreaves ET₀ estimation; extended to 7 days with Open-Meteo |
| **Tomorrow.io v4** | Secondary failover (`TOMORROWIO_API_KEY`) | Temp (min/max), humidity, rain accumulation/probability, wind speed & direction, `solarGHI`, `cloudCover`, `evapotranspirationSum` | Automatically triggered on OWM failure or 5-minute 429 cooldown |
| **Open-Meteo** | Regional / Keyless Fallback | Temp (min/max), humidity, rain, PoP, wind speed & direction (`wind_direction_10m`), `shortwave_radiation`, `cloud_cover`, `et0_fao_evapotranspiration` | Ensures Indian & global agricultural coordinates always receive ET₀ and solar radiation without key dependency |

### Anti-Leakage Forecast Snapshots
Every live forecast retrieval archives immutable rows into `weather_forecast_snapshots` stamped with `issued_at` and `target_timestamp` (`horizon_hours`), while current observations write to `weather_observations`. Historical ML training and `GET /api/v1/weather/snapshots/:field_id?as_of=<RFC3339>` enforce `issued_at <= decision_timestamp`, preventing future-observed weather leakage.

---

## 4. Database Evaluation: PostgreSQL vs. TimescaleDB Benchmark

Executed on live Supabase PostgreSQL (`sensor_readings`: `1,011` rows, `608 kB`):
- **Available Extensions Observed**: `plpgsql`, `pg_stat_statements`, `uuid-ossp`, `pgcrypto`, `supabase_vault`, `vector`, `pg_trgm`, `unaccent` (`timescaledb` is not installed on Supabase managed Postgres).
- **Indexed Time-Series Mitigation**: Added composite B-tree indexes (`ix_sensor_readings_field_recorded`, `ix_sensor_readings_sensor_time`, `ix_weather_snapshots_lookup`) and compact BRIN indexes (`ix_sensor_readings_brin_recorded`, `ix_weather_snapshots_brin_issued`).
- **Observed `EXPLAIN ANALYZE` Timings**:
  - 30-day single-field latest readings (`LIMIT 200`, backward index scan on `ix_sensor_readings_field_recorded`): **0.788 ms** execution (`0.665 ms` planning).
  - 90-day multi-field daily aggregate (`date_trunc('day', recorded_at)` + `HashAggregate`): **1.151 ms** execution (`4.081 ms` planning).
- **Architectural Recommendation**: Standard PostgreSQL with composite B-tree + BRIN indexes provides sub-millisecond to ~1.2 ms response with native RLS compatibility on Supabase. Partitioning by month (`PARTITION BY RANGE (recorded_at)`) or self-hosted TimescaleDB hypertables becomes warranted only above ~10M+ sensor rows.

---

## 5. Milestone 1 Acceptance Matrix (Verified)

1. MQTT topic parse (`verdant/farms/{farm}/fields/{field}/sensors/{id}/telemetry`) + bridge ingestion → **Passed**
2. REST single & batch multi-sensor ingestion (`reading_id`, `farmer_id`, `farm_id`, `ec`) → **Passed**
3. Historical CSV import with out-of-order timestamps → **Passed**
4. Idempotent duplicate detection (`Duplicate: true`, no double write) → **Passed**
5. Missing moisture (`null`) preserved as `missing_value` in raw audit (never coerced to `0`) → **Passed**
6. Invalid range / bad unit / future timestamp & `>35%` outlier spike quarantined in `sensor_readings_raw` → **Passed**
7. Unit normalization (`v/v`, `kPa` → `%`) and sensor calibration (`scale * val + offset`) → **Passed**
8. Multi-sensor health (`online` / `stale` / `offline` / `never_seen`) & field mapping validation → **Passed**
9. Weather failover (`OWM` → `Tomorrow.io` → `Open-Meteo`) with solar/cloud/wind direction/ET₀ → **Passed**
10. Point-in-time `weather_forecast_snapshots` (`issued_at <= as_of`) zero-leakage query → **Passed**
