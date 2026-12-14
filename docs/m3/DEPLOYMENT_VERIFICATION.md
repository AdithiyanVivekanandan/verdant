# Verdant Phase 1 — Deployment & Live Verification Report

**Verification Date:** 2026-12-08  
**Stack:** `docker-compose.yml` (`timescaledb`, `ml-irrigation`, `api`, `web`)

---

## 1. Container & Database Verification

- **All 4 Docker Compose services running & healthy:** `internship-timescaledb-1`, `internship-ml-irrigation-1`, `internship-api-1`, `internship-web-1`.
- **PostgreSQL Migrations Applied:** Verified `m3_schema_migrations` contains:
  - `001_m3_notifications.sql`
  - `002_m1_m2_hardening.sql`
  - `003_weather_snapshot_columns.sql`
  - `004_notification_email_consent.sql`
  - `005_phase1_alert_engine_hardening.sql`
  - `006_irrigation_predictions_horizon_hours.sql`

## 2. Live Endpoint Verification

| Check | Endpoint / Target | Observed Result |
| --- | --- | --- |
| **API Detailed Health** | `GET /api/v1/health/detailed` | `200 OK`, `timescaledb: connected`, `sendgrid_validation.configured: False` |
| **ML Service Reachability** | `GET /api/v1/ml/models/status` | `200 OK`, `service_ready: True`, `model_name: GradientBoosting`, `model_version: 2.0.0`, `feature_count: 35` |
| **Field Alert Config** | `GET /api/v1/fields/1/alert-config` | `200 OK`, `6` configs returned with `is_override` & `default_values` |
| **Alert Evaluation** | `POST /api/v1/fields/1/alerts/evaluate` | `200 OK`, evaluated field 1 against live Supabase data |
| **Field PDF Report** | `GET /api/v1/reports/fields/1/export?format=pdf` | `200 OK`, `application/pdf`, `4,477 bytes`, valid `%PDF-` header |
| **Field CSV Report** | `GET /api/v1/reports/fields/1/export?format=csv` | `200 OK`, `text/csv; charset=utf-8`, `56,566 bytes` |
| **Farm PDF Report** | `GET /api/v1/reports/farm/export?format=pdf&start_date=2026-12-01T00:00:00Z` | `200 OK`, `application/pdf`, `17,607 bytes`, valid `%PDF-` header |
| **Frontend Alert Centre** | `GET http://localhost:3000/alerts` | `200 OK` |
| **Frontend Reports Page** | `GET http://localhost:3000/reports` | `200 OK` |

## 3. Live SendGrid Delivery Status

- **Status:** **BLOCKED / UNVERIFIED** — `.env` does not contain `SENDGRID_API_KEY`, `SENDGRID_FROM_EMAIL`, or `SENDGRID_WEBHOOK_VERIFICATION_KEY`.
- Mocked SendGrid API submission, retry/dead-letter, and ECDSA webhook verification all passed in automated tests.
