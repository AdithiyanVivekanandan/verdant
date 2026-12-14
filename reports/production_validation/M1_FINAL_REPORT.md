# M1 Final Production Validation Report — Sensor Ingestion & Weather Integration

**Milestone Status:** `PARTIAL` (Core ingestion, TimescaleDB durability/policies, and OWM primary weather are `COMPLETE`; live Tomorrow.io secondary fallback is `BLOCKED` on missing `TOMORROWIO_API_KEY`; MQTT broker is `MISSING` / not required for REST deployment).

## Requirement Matrix

| Requirement | Status | Evidence / Component |
|---|---|---|
| Sensor-to-field ownership validation | **COMPLETE** | [fields_sensors.py](file:///home/r1phun73r/Documents/College-year-3/internship/infosys/backend/app/api/v1/endpoints/fields_sensors.py) — Verified HTTP 403/404 on mismatched `sensor_id` / `field_id` in Phase 2 validation. |
| Sensor identifier resolution | **COMPLETE** | `fields_sensors.py` — Verified `sensor_identifier: "M1-DEV-01"` resolves to registered sensor ID in Phase 2 HMAC test. |
| Device API-key & HMAC-SHA256 auth | **COMPLETE** | `POST /api/v1/sensors/{id}/rotate-key` & `POST /api/v1/sensors/device-ingest` — Verified 401 on wrong key, 201 on valid `X-Device-Key` and `X-Device-Signature`. |
| Unit normalization (`%`, `ratio`, `cb`/`kPa`) | **COMPLETE** | `_normalize_moisture_unit` — Verified `moisture: 0.42, measurement_unit: "ratio"` normalized to `42.0%`. |
| Soil temperature validation (`-10°C` to `65°C`) | **COMPLETE** | Verified `soil_temperature: 99.0` rejected with HTTP `422`. |
| Invalid reading quarantine & audit | **COMPLETE** | `_quarantine_invalid_reading` writes to `sensor_readings_raw` (`data_quality_status='quarantined'`) and `notification_audit_logs`. |
| Duplicate/idempotent ingestion | **COMPLETE** | Verified repeated `idempotency_key` returns original reading ID without duplicating rows. |
| TimescaleDB dual-write, outbox & reconciliation | **COMPLETE** | [timescale.py](file:///home/r1phun73r/Documents/College-year-3/internship/infosys/backend/app/services/timescale.py) — Simulated DB outage created 1 `timescale_outbox` `pending` row; `reconcile_timescale_outbox` synced exactly 1 row to `sensor_telemetry` (0 duplicates on second run). |
| TimescaleDB compression & retention policies | **COMPLETE** | `timescaledb_information.jobs` confirmed `[('policy_compression', '12:00:00'), ('policy_retention', '1 day')]` on `sensor_telemetry`. |
| Versioned M1/M2 schema migrations | **COMPLETE** | [002_m1_m2_hardening.sql](file:///home/r1phun73r/Documents/College-year-3/internship/infosys/backend/app/db/migrations/002_m1_m2_hardening.sql) & [003_weather_snapshot_columns.sql](file:///home/r1phun73r/Documents/College-year-3/internship/infosys/backend/app/db/migrations/003_weather_snapshot_columns.sql) applied via `migrate.py`. |
| Weather HTTP retries & OWM integration | **COMPLETE** | `_http_get_with_retry` in [dashboard_weather.py](file:///home/r1phun73r/Documents/College-year-3/internship/infosys/backend/app/api/v1/endpoints/dashboard_weather.py); Field 1 live OWM weather recorded (`30.8°C`, `fresh`, `age_hours: 0.23`). |
| Weather unavailability / no-fabrication | **COMPLETE** | Scenario C verified field without coordinates/provider returns `available: false, freshness: "unavailable", forecast: []`. |
| Tomorrow.io secondary provider live test | **BLOCKED** | Implemented in `dashboard_weather.py`; live call blocked because `TOMORROWIO_API_KEY` is empty in `.env`. |
| MQTT Broker subscriber | **MISSING** | REST + device-authenticated `/sensors/device-ingest` is active; no MQTT broker is deployed. |
