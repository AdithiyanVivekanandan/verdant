# Verdant email providers and failover

## 1. Architecture

Implemented in `infosys/backend/app/services/email_providers.py` and integrated with `infosys/backend/app/services/notification_worker.py` and `infosys/backend/app/api/v1/endpoints/notifications.py`.

- **Provider Abstraction (`EmailProvider`):** Common ABC implemented by `SendGridEmailProvider` and `ResendEmailProvider`. `alert_engine.py` has zero direct dependency on either provider.
- **Templates:** Both providers render supervisor messages with the shared Jinja2 email layout and a plain-text alternative.
- **Correlation:** The logical notification ID (`NotificationJob.id`) is preserved via SendGrid `custom_args` (`notification_job_id`, `alert_id`) and Resend `headers` (`X-Entity-Ref-ID`) + `tags` (`notification_job_id`, `alert_id`).

## 2. Configuration Variables

| Variable | Default | Purpose |
| --- | --- | --- |
| `EMAIL_PRIMARY_PROVIDER` | `resend` | Primary email provider |
| `EMAIL_FALLBACK_PROVIDER` | `sendgrid` | Secondary fallback provider |
| `EMAIL_FAILOVER_ENABLED` | `false` | Enable/disable automatic failover without code edits |
| `SENDGRID_API_KEY` | `""` | SendGrid Web API v3 key |
| `SENDGRID_FROM_EMAIL` | `""` | Verified SendGrid sender email |
| `SENDGRID_FROM_NAME` | `Verdant Alerts` | SendGrid sender display name |
| `SENDGRID_TEMPLATE_ID` | `""` | Optional SendGrid dynamic template ID |
| `SENDGRID_WEBHOOK_VERIFICATION_KEY` | `""` | SendGrid ECDSA public key (alias `SENDGRID_EVENT_WEBHOOK_SECRET`) |
| `RESEND_API_KEY` | `""` | Resend API key |
| `RESEND_FROM_EMAIL` | `""` | Verified Resend sender/domain email |
| `RESEND_FROM_NAME` | `Verdant Alerts` | Resend sender display name |
| `RESEND_WEBHOOK_SECRET` | `""` | Resend/Svix signing secret (`whsec_...`) |

## 3. Error Classification & Failover Rules

| Error Category | Failover Behaviour |
| --- | --- |
| `ACCEPTED` | Stop immediately; do not invoke fallback. |
| `DEFINITIVE_REJECTION` | Attempt fallback if configured & enabled (unless recipient address itself is malformed). |
| `AUTHENTICATION_ERROR` | Mark primary unhealthy for 300s circuit window and attempt fallback. |
| `CONFIGURATION_ERROR` | Attempt fallback if configured & enabled. |
| `PROVIDER_UNAVAILABLE` | Attempt fallback if configured & enabled; otherwise retry with exponential backoff + jitter. |
| `RATE_LIMITED` | Respect `Retry-After` header; fail over only when safe & enabled, else defer retry. |
| `NETWORK_TIMEOUT` | **Do NOT fail over immediately** (`ambiguous_submission=True`); preserve job as `unknown`/`retrying` to avoid blind duplicate sends. |
| `UNKNOWN_SUBMISSION_STATUS` | **Do NOT fail over**; preserve job for reconciliation. |

Ambiguous Resend submissions use bounded retries with the original job idempotency key and provider. The worker moves exhausted or older ambiguous submissions to reconciliation. Resend retains idempotency keys for 24 hours. [Resend idempotency keys](https://resend.com/docs/dashboard/emails/idempotency-keys)

## 4. Database Persistence & Webhooks

- Migration `007_email_provider_failover.sql` adds `provider_name`, `submission_status`, `delivery_status`, `error_category`, `failover_reason` to `notification_jobs` and creates `notification_provider_attempts`.
- **SendGrid Webhook:** `POST /api/v1/webhooks/sendgrid/events` (ECDSA verified, fail-closed `503`/`403`).
- **Resend Webhook:** `POST /api/v1/webhooks/resend/events` (Svix HMAC-SHA256 verified via `svix-id`, `svix-timestamp`, `svix-signature` with 300s replay window, fail-closed `503`/`403`).
- Both webhooks enforce idempotency via `notification_delivery_events` and preserve confirmed delivery against delayed callbacks. A later complaint records suppression and withdraws consent for the matching address.

## 5. Operational Recovery

1. Check `/api/v1/health/detailed` for `sendgrid_validation`, `resend_validation`, `email_failover`, and `dead_letter_count`.
2. Rotate/restore invalid credentials in `.env` and restart `api` (`docker compose up -d api`).
3. Inspect `notification_provider_attempts` for `NETWORK_TIMEOUT` or `dead_letter` jobs and retry eligible jobs via `POST /api/v1/notifications/{job_id}/retry`.
