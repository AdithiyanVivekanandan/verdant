# Verdant Phase 1 — Remaining Blockers & Deferred Items

**Date:** 2026-12-08

## 1. Credential Blockers (Live Email Delivery)

- **SendGrid Live Credentials (`BLOCKED`):** `SENDGRID_API_KEY`, `SENDGRID_FROM_EMAIL`, and `SENDGRID_WEBHOOK_VERIFICATION_KEY` are not provisioned in `.env`. Once provisioned with a verified sender identity and an authorized test recipient (`SENDGRID_TEST_RECIPIENT`), run:
  ```bash
  docker compose exec -T -e PYTHONPATH=/app api pytest tests/test_phase1_alert_engine.py -k test_live_sendgrid_integration -v
  ```

## 2. Explicitly Deferred in Phase 1

- **Twilio SMS Production Delivery:** Explicitly deferred per Phase 1 scope. Existing adapter interface is preserved for future phase integration without claiming production completion.
- **Web Push Production Delivery:** Explicitly deferred per Phase 1 scope. Existing adapter interface is preserved for future phase integration without claiming production completion.

## 3. Known Technical Limitations

- **ML Moisture Forecast Accuracy:** As documented in `services/ml-irrigation/benchmark_report.json`, `GradientBoosting` moisture MAE (3.159 pp) does not beat `PersistenceBaseline` (3.067 pp), and training data covers 5 sectors (`tomato_open_field`, `tomato_pots`, `zucchini`, `blueberry`). Out-of-distribution crops fall back to deterministic FAO-56 and agronomy rules.
- **Remote Supabase Latency on Farm-Wide Reports:** Generating a 30-day farm-wide PDF across 6+ fields over remote Supabase PostgreSQL performs per-field queries synchronously and can take >30s on high-latency links; batching or background report jobs can be added if field counts grow.
