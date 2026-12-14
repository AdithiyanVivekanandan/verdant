# Verdant Phase 1 — Alert Engine, Notification & Report Baseline Audit

**Audit Date:** 2026-12-08  
**Scope:** Existing repository audit of alert engine, ML inference & MLflow registry, weather & sensor ingestion, notification queue, SendGrid integration, frontend alert/settings/report pages, Docker Compose, and tests.

**Status Key:** `COMPLETE` | `PARTIAL` | `MISSING` | `BROKEN` | `BLOCKED` | `UNVERIFIED`

---

## 1. End-to-End Data Flow Trace

```
Sensor Ingestion (/api/v1/sensors/readings)
  ├─► PostgreSQL: sensor_readings (plus sensor.last_seen_at)
  ├─► TimescaleDB: sensor_telemetry hypertable (write_telemetry)
  └─► Alert Engine: evaluate_field_alerts(db, field, on_alert_created=route_alert_to_jobs)
        ├─► Reads latest SensorReading, SoilAnalysis, WeatherRecord, IrrigationPrediction
        ├─► MISSING: No automatic ML inference call + persistence to irrigation_predictions
        ├─► Evaluates rules -> AlertEvent + NotificationAuditLog
        └─► Transactional Outbox -> route_alert_to_jobs -> NotificationJob (PostgreSQL)
              └─► Async Worker (notification_worker_loop) -> FOR UPDATE SKIP LOCKED
                    └─► Providers (SendGrid / WebPush / Twilio) -> NotificationDeliveryEvent
```

---

## 2. Component & Capability Audit

| Area | Status | Findings & Evidence |
| --- | --- | --- |
| **Alert Engine — Drought Risk** | **PARTIAL** | `infosys/backend/app/services/alert_engine.py` implements `moisture_low` (single threshold with `critical` escalation at `-5%`) and `predicted_moisture_low_24h`. Missing 4-tier drought risk methodology (early warning / moderate / high / critical) incorporating moisture trend, expected rainfall, growth stage, irrigation history, and sensor freshness. |
| **Alert Engine — Over-watering** | **PARTIAL** | Implements `moisture_high` and `heavy_rain_forecast` independently. Missing combined over-watering detection (recent rainfall + recent irrigation + predicted moisture excess when model is validated). |
| **Alert Engine — Sensor Failure** | **PARTIAL** | Only `sensor_stale` (>24h) is implemented. Missing deterministic telemetry-health checks for: no recent readings, repeated identical (stuck) readings, invalid/out-of-range values, unexpected timestamp sequences (future/non-monotonic), sensor communication offline status, and missing sensor metadata. |
| **Alert Lifecycle & Deduplication** | **PARTIAL** | Implements `active`, `acknowledged`, `resolved`, deduplication keys (`f{field_id}:{alert_type}`), hysteresis, and cooldowns. Missing `suppressed` state, `last_evaluated_at` updates, severity escalation on existing active alerts, reopening of resolved alerts, and farm-wide evaluation endpoint. |
| **ML Inference & Persistence** | **BROKEN / PARTIAL** | `services/ml-irrigation/server.py` serves `GradientBoosting` (irrigation R²=0.9068, MAE=0.331mm) and `RandomForestClassifier` timing (90.95% acc). However, `benchmark_report.json` explicitly records `"beats_persistence_moisture": false` (GB moisture MAE 3.159pp vs Persistence 3.067pp) and `promoted_moisture_model: "PersistenceBaseline"`, and training data covers only 5 sectors (tomato open field, tomato pots, zucchini, blueberry). Meanwhile, `irrigation_analytics_ml.py` calls `/api/v1/irrigation/predict` **without persisting** to `irrigation_predictions`. `alert_engine.py` does not validate approved model versions or crop applicability. |
| **Per-Field Threshold Config** | **PARTIAL** | `field_alert_configs` table and `GET/PUT /api/v1/fields/{field_id}/alert-config` exist with crop-aware defaults (`agronomy.py`). Missing `crop_cycle_id` association, `prediction_horizon_hours`, explicit override vs default indicators in API/UI, and per-field recipient preferences. |
| **SendGrid Email Integration** | **PARTIAL / BROKEN** | `providers.py` implements `send_sendgrid_email` via SendGrid v3 API with custom args (`notification_job_id`, `alert_id`), and `notifications.py` exposes `/api/v1/webhooks/sendgrid/events`. **BROKEN:** Webhook verification fails open when `SENDGRID_EVENT_WEBHOOK_SECRET` is empty; only 1 generic email template exists (missing 7 required responsive templates); `SENDGRID_TEMPLATE_ID` and `SENDGRID_WEBHOOK_VERIFICATION_KEY` aliases are missing; startup config validation is absent. |
| **Persistent Notification Queue** | **PARTIAL** | `notification_worker.py` implements PostgreSQL `FOR UPDATE SKIP LOCKED`, exponential backoff + jitter, `max_attempts=5`, `dead_letter`, and 5-min stale-lock recovery. `main.py` runs `run_migrations(engine)` **before** `Base.metadata.create_all`, which breaks fresh empty DB bootstrap. |
| **Alert Management APIs** | **PARTIAL** | `GET /alerts`, `GET /alerts/{id}`, `POST /alerts/{id}/acknowledge`, `POST /alerts/{id}/resolve`, `POST /fields/{id}/alerts/evaluate` exist. Missing category filter, `suppressed` filter/action, farm-wide evaluation endpoint, and `last_evaluated_at` / `sensor_id` / `recommended_action` fields. |
| **Frontend Alert & Settings UI** | **PARTIAL** | `infosys/frontend/app/alerts/page.tsx`, `FieldAlertConfigCard.tsx`, and `settings/page.tsx` exist. Missing category filter, suppressed state, delivery status per alert, crop-default vs override badges, and full email preference controls. |
| **Downloadable Field Reports (PDF/CSV)** | **MISSING** | `infosys/frontend/app/reports/page.tsx` only displays charts. No backend PDF or CSV report generation endpoints or download UI exist. `reportlab` is not in `requirements.txt`. |
| **Automated & Mutation Tests** | **PARTIAL** | `test_m3_notifications.py` has 5 tests (using mocks/SQLite or PG). Missing comprehensive unit, integration, DB concurrency, and mandatory data-mutation tests. |
| **Live SendGrid Credentials** | **BLOCKED** | `.env` currently has no `SENDGRID_API_KEY`, `SENDGRID_FROM_EMAIL`, or `SENDGRID_WEBHOOK_VERIFICATION_KEY`. |

---

## 3. Existing Database Schema & Migrations

Applied migrations in `infosys/backend/app/db/migrations/`:
1. `001_m3_notifications.sql` — `supervisor_assignments`, `field_alert_configs`, `notification_preferences`, `push_subscriptions`, `alert_events`, `notification_jobs`, `notification_delivery_events`, `notification_audit_logs`, plus `profiles` columns.
2. `002_m1_m2_hardening.sql` — `irrigation_predictions` columns (`target_time`, `current_moisture`, `predicted_moisture`, `moisture_trend`, etc.), `sensors` columns, `sensor_readings` idempotency.
3. `003_weather_snapshot_columns.sql` — `weather_forecast_snapshots` columns.
4. `004_notification_email_consent.sql` — `profiles.email_consent`.

**Required New Migration (`005_phase1_alert_engine_hardening.sql`):**
- `alert_events`: add `sensor_id INTEGER REFERENCES sensors(id) ON DELETE SET NULL`, `model_name VARCHAR(64) DEFAULT ''`, `recommended_action TEXT DEFAULT ''`, `last_evaluated_at TIMESTAMPTZ`, `suppression_reason TEXT DEFAULT ''`.
- `field_alert_configs`: add `crop_cycle_id UUID REFERENCES crop_cycles(id) ON DELETE SET NULL`, `prediction_horizon_hours INTEGER NOT NULL DEFAULT 24`, `drought_warning_level DOUBLE PRECISION`, `drought_critical_level DOUBLE PRECISION`.
- `irrigation_predictions`: add `mlflow_run_id VARCHAR(64) DEFAULT ''`, `feature_schema_version VARCHAR(24) DEFAULT 'v2.0'`, `approved_for_alerts BOOLEAN NOT NULL DEFAULT FALSE`.
- `profiles`: add `email_verified BOOLEAN NOT NULL DEFAULT FALSE`, `email_verification_token VARCHAR(128)`.

---

## 4. Existing ML Model Inventory (`services/ml-irrigation/`)

- **Registry:** `services/ml-irrigation/registry/registry.json` & `mlflow.db`
- **Production Run:** `8b716a0e-3a2` (MLflow run `3413de3834cc45a88af7709186303073`)
- **Primary Irrigation Demand Model:** `GradientBoosting` v2.1.0 (`irrigation_mae_mm: 0.331`, `irrigation_r2: 0.9068`) — **APPROVED** for irrigation demand.
- **Moisture Forecasting Model:** `GradientBoosting` (`moisture_mae_pp: 3.159`, `moisture_r2: 0.7913`, `beats_persistence_moisture: false` vs `PersistenceBaseline` `3.067`). `promoted_moisture_model: "PersistenceBaseline"`. **LIMITATION:** Moisture 24h forecast does not beat persistence and was trained only on 5 sectors (`tomato_open_field`, `tomato_pots`, `zucchini`, `blueberry`). Therefore, ML predictions must be gated by crop/feature validity, freshness, and explicit disclosure when falling back to deterministic FAO-56 water-balance rules.
- **Timing Classifier:** `RandomForestClassifier` (`accuracy: 0.9095`, `weighted_f1: 0.9065`).
