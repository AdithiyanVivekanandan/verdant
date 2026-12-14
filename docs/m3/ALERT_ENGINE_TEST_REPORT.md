# Verdant Phase 1 — Alert Engine, SendGrid, Report & Mutation Test Report

**Test Date:** 2026-12-08  
**Test Suite:** `infosys/backend/tests/test_phase1_alert_engine.py`  
**Frontend Typecheck:** `cd infosys/frontend && npx tsc --noEmit` -> Exit code `0` (0 errors)

---

## 1. Execution Summary

| Environment | Command | Result |
| --- | --- | --- |
| **SQLite (in-memory)** | `docker compose exec -T -e PYTHONPATH=/app api pytest tests/test_phase1_alert_engine.py -v` | **7 passed, 1 skipped** |
| **PostgreSQL / TimescaleDB (`timescaledb` pg16)** | `docker compose exec -T -e PYTHONPATH=/app -e TEST_DATABASE_URL=postgresql+psycopg2://verdant:verdant@timescaledb:5432/verdant_ts api pytest tests/test_phase1_alert_engine.py -v` | **7 passed, 1 skipped** |
| **Live SendGrid Integration** | `test_live_sendgrid_integration` | **SKIPPED** (requires `SENDGRID_API_KEY`, `SENDGRID_FROM_EMAIL`, `SENDGRID_TEST_RECIPIENT`) |

---

## 2. Test Coverage Breakdown

1. `test_drought_tiers_escalation_hysteresis_resolution_and_reopen`: Verified 4-tier drought escalation (`info` -> `critical`), deduplication, hysteresis retention, automatic resolution, cooldown enforcement, and reopening (`reopened_count=1`).
2. `test_over_watering_and_crop_specific_thresholds`: Verified crop-specific threshold differences (tomato vs rice) and combined moisture + heavy rainfall over-watering alerts.
3. `test_sensor_failure_modes_and_suppression`: Verified deterministic telemetry-health detection for out-of-range values and stuck/repeated identical readings, plus automatic suppression of active moisture alerts (`status="suppressed"`).
4. `test_ml_safety_gates`: Verified rejection of unapproved model versions, stale predictions (>12h), and unsupported crops (`wheat`), and verified safe execution when all gates pass.
5. `test_data_mutation_mandatory_suite`: Verified all 5 mandatory mutations:
   - Moisture mutation (38% -> 20%) triggers alert.
   - Threshold mutation (46% -> 40%) changes evaluation result.
   - Weather mutation (0mm -> 40mm rainfall) triggers alert.
   - Sensor staleness mutation (36h old) triggers telemetry alert.
   - Disabled model status (`status="disabled"`) is rejected by the safety gate.
6. `test_sendgrid_templates_config_mock_delivery_and_webhook`: Verified all 7 responsive email templates, unconfigured key handling, mocked SendGrid 202 acceptance & 429 retryability, fail-closed webhook (`503` when key missing, `403` on invalid signature), and signed `delivered` event persistence + duplicate idempotency.
7. `test_worker_claim_recovery_and_pdf_csv_reports`: Verified `claim_due_jobs`, abandoned lock recovery (`recover_abandoned_jobs`), retry persistence on 503 failure, UTF-8 CSV generation, and valid `%PDF-` ReportLab PDF generation.
