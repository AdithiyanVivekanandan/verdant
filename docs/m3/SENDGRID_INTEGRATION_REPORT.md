# Verdant Phase 1 — SendGrid Email Integration Report

## 1. Configuration

Environment variables (loaded via `app/core/config.py` and `docker-compose.yml`, never exposed to browser bundles or logs):

- `SENDGRID_API_KEY`: SendGrid Web API v3 key.
- `SENDGRID_FROM_EMAIL`: Verified sender email address.
- `SENDGRID_FROM_NAME`: Sender display name (default: `Verdant Alerts`).
- `SENDGRID_TEMPLATE_ID`: Optional SendGrid dynamic template ID.
- `SENDGRID_WEBHOOK_VERIFICATION_KEY` (alias `SENDGRID_EVENT_WEBHOOK_SECRET`): ECDSA public verification key for Event Webhook signature verification.

Startup/runtime validation is exposed via `validate_sendgrid_config()` in `infosys/backend/app/services/providers.py` and surfaced in `/api/v1/ops/notification-health` and `/api/v1/health/detailed` without disclosing secrets.

## 2. Email Templates Implemented

`build_alert_email_bodies()` renders responsive HTML and plain-text emails for all 7 required notification types:
1. `drought_warning` — Early/moderate/high drought risk
2. `critical_drought` — Critical drought alert
3. `over_watering` — Observed/predicted excess moisture or heavy rain
4. `sensor_failure` — Deterministic telemetry failure
5. `daily_farm_summary` — Daily farm alert summary
6. `alert_resolution` — Alert cleared & resolved
7. `supervisor_farm_summary` — Supervisor farm-wide summary

Each email includes Verdant branding, field name, crop, severity badge, current measurement & target range, prediction details (when available), UTC timestamp, explanation, recommended action, and an authenticated link to `/alerts`.

## 3. Recipient Consent & Authorization

- Farmers and assigned supervisors (`supervisor_assignments`) receive email alerts only when `email_consent = True`, `email_unsubscribed = False`, and channel/severity preferences (`notification_preferences`) permit delivery.
- Worker re-validates consent, destination, preference, and active supervisor assignment at dispatch time (`_recipient_allows_dispatch`).

## 4. Webhook Security & Delivery Tracking

- Endpoint: `POST /api/v1/webhooks/sendgrid/events`
- **Fail-Closed Verification:** Returns HTTP `503` if `SENDGRID_WEBHOOK_VERIFICATION_KEY` is not configured and HTTP `403` if ECDSA signature verification (`verify_sendgrid_signature`) fails.
- **Event Correlation & Idempotency:** Deduplicates by `(provider='sendgrid', provider_event_id)` in `notification_delivery_events`. Correlates via `notification_job_id` custom arg or `sg_message_id` prefix.
- **Status Mapping:** `delivered` -> `delivered`; `bounce` -> `bounced`; `dropped`/`spamreport` -> `suppressed`; `blocked` -> `failed`; `unsubscribe`/`group_unsubscribe` -> `suppressed` + revokes `profile.email_consent` and sets `email_unsubscribed=True`; `deferred` -> updates `provider_status` without falsely marking delivered.

## 5. Deferred Channels

Twilio SMS and Web Push remain **explicitly deferred** for production rollout in Phase 1; existing adapter hooks in `notification_orchestrator.py` and `notification_worker.py` are preserved behind the channel adapter interface without claiming production completion.
