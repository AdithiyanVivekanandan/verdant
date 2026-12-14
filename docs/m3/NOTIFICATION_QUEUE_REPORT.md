# Verdant Phase 1 — Persistent Notification Queue Report

## 1. Queue Architecture

Verdant uses a PostgreSQL-backed durable transactional outbox and job queue (`notification_jobs`, `notification_delivery_events`, `notification_audit_logs`) processed by `infosys/backend/app/services/notification_worker.py`.

- **Transactional Separation:** `evaluate_field_alerts` creates `AlertEvent` and `NotificationJob` rows in the same PostgreSQL transaction. Provider outages never delete or lose the underlying alert.
- **Atomic Job Claiming:** `claim_due_jobs` uses `SELECT ... FOR UPDATE SKIP LOCKED` on PostgreSQL so concurrent workers never claim the same job.
- **Idempotency:** Unique `idempotency_key` on `notification_jobs` prevents duplicate job creation per `(alert_id, channel, recipient)`.
- **Retry Policy:** Exponential backoff with jitter (`compute_backoff_seconds`), configurable via `NOTIFICATION_MAX_ATTEMPTS` (default 5), `NOTIFICATION_RETRY_BASE_SECONDS` (15s), `NOTIFICATION_RETRY_MAX_SECONDS` (900s).
- **Dead-Letter Handling:** Jobs exhausting `NOTIFICATION_MAX_ATTEMPTS` transition to `dead_letter` with `failed_at` and `last_error` persisted.
- **Crash Recovery:** `recover_abandoned_jobs` resets jobs stuck in `processing` longer than 5 minutes back to `retrying`.
- **Delivery Distinction:** Provider HTTP 202 acceptance sets `status='submitted'`; only verified SendGrid webhook `delivered` events transition the job to `status='delivered'`.
