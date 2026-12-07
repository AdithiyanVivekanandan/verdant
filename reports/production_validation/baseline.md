# Verdant Production Validation — Baseline

**Captured At:** `2026-12-07T15:39:00+05:30`  
**Git Branch:** `milestone2` (`HEAD` `4f6a6d7`)

## 1. Architecture & Running Services
| Service | Image | Port | Health Status |
|---|---|---|---|
| `api` | `internship-api` (FastAPI 0.115 / Uvicorn) | `8004` | `healthy` |
| `ml-irrigation` | `internship-ml-irrigation` (Starlette / Uvicorn) | `8005` | `healthy` |
| `timescaledb` | `timescale/timescaledb:latest-pg16` (TimescaleDB `2.32.2`) | `5433->5432` | `healthy` |
| `web` | `internship-web` (Next.js `14.2.15`) | `3000` | `healthy` |

## 2. Database & Migration State
- **Primary DB (Supabase PostgreSQL)**:
  - Applied migrations (`m3_schema_migrations`):
    - `001_m3_notifications.sql` (`2026-12-07T09:46:54Z`)
    - `002_m1_m2_hardening.sql` (`2026-12-07T10:00:24Z`)
  - Record counts preserved:
    - `profiles`: `4`
    - `fields`: `6`
    - `sensors`: `6`
    - `sensor_readings`: `1938`
    - `weather_records`: `716`
    - `field_alert_configs`: `6`
    - `alert_events`: `0`
    - `notification_jobs`: `0`
    - `timescale_outbox`: `0`
- **Time-Series DB (TimescaleDB `2.32.2`)**:
  - `sensor_telemetry` hypertable: `7` rows.
  - Applied migrations: `001_m3_notifications.sql`, `002_m1_m2_hardening.sql`.

## 3. Environment Configuration Status (Names Only)
- Configured: `DATABASE_URL`, `TIMESCALE_URL`, `SUPABASE_URL`, `SUPABASE_ANON_KEY`, `SUPABASE_JWT_SECRET`, `OPENWEATHERMAP_API_KEY`, `ML_SERVICE_URL`, `ML_SERVICE_TOKEN`, `NOTIFICATION_WORKER_ENABLED=true`.
- Unconfigured (Empty): `VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY`, `TWILIO_ACCOUNT_SID`, `TWILIO_AUTH_TOKEN`, `TWILIO_FROM_NUMBER`, `TWILIO_MESSAGING_SERVICE_SID`, `SENDGRID_API_KEY`, `SENDGRID_FROM_EMAIL`, `SENDGRID_EVENT_WEBHOOK_SECRET`, `TOMORROWIO_API_KEY`.
