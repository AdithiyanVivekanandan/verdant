# Verdant — Email Provider Failover Test & Verification Report

**Test Date:** 2026-12-08  
**Test Suite:** `infosys/backend/tests/test_email_failover.py` + `infosys/backend/tests/test_phase1_alert_engine.py`

## 1. Automated Test Results

| Environment | Command | Result |
| --- | --- | --- |
| **SQLite (in-memory)** | `docker compose exec -T -e PYTHONPATH=/app api pytest tests/test_email_failover.py tests/test_phase1_alert_engine.py -v` | **15 passed, 2 skipped** |
| **PostgreSQL / TimescaleDB (`timescaledb` pg16)** | `docker compose exec -T -e PYTHONPATH=/app -e TEST_DATABASE_URL=postgresql+psycopg2://verdant:verdant@timescaledb:5432/verdant_ts api pytest tests/test_email_failover.py tests/test_phase1_alert_engine.py -v` | **15 passed, 2 skipped** |

Skipped tests: `test_live_sendgrid_integration` and `test_live_resend_integration` (require live API keys, verified sender emails, and explicitly authorized test recipients).

## 2. Live Deployment Verification

- `docker compose up -d --build api`: Built with `resend>=2.0.0` and started healthy (`internship-api-1`).
- Applied migrations verified in `m3_schema_migrations`: `001` through `007_email_provider_failover.sql`.
- `GET /api/v1/health/detailed` -> `200 OK`, returning:
  - `email_failover`: `{'primary_provider': 'sendgrid', 'fallback_provider': 'resend', 'failover_enabled': True}`
  - `sendgrid_validation`: `{'provider': 'sendgrid', 'configured': False, ...}`
  - `resend_validation`: `{'provider': 'resend', 'configured': False, ...}`
- Live inbox delivery for SendGrid and Resend is **BLOCKED / UNVERIFIED** due to absent `SENDGRID_*` and `RESEND_*` credentials in `.env`.
