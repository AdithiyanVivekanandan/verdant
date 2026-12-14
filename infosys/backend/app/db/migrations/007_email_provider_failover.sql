-- Verdant Email Provider Failover (SendGrid Primary + Resend Fallback)
-- Idempotent PostgreSQL migration; preserves all existing tables and data.

ALTER TABLE notification_jobs ADD COLUMN IF NOT EXISTS provider_name VARCHAR(32) NOT NULL DEFAULT '';
ALTER TABLE notification_jobs ADD COLUMN IF NOT EXISTS submission_status VARCHAR(32) NOT NULL DEFAULT 'queued';
ALTER TABLE notification_jobs ADD COLUMN IF NOT EXISTS delivery_status VARCHAR(32) NOT NULL DEFAULT 'pending';
ALTER TABLE notification_jobs ADD COLUMN IF NOT EXISTS error_category VARCHAR(48) NOT NULL DEFAULT '';
ALTER TABLE notification_jobs ADD COLUMN IF NOT EXISTS failover_reason TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS notification_provider_attempts (
    id UUID PRIMARY KEY,
    notification_job_id UUID NOT NULL REFERENCES notification_jobs(id) ON DELETE CASCADE,
    logical_notification_id UUID NOT NULL,
    provider_name VARCHAR(32) NOT NULL,
    provider_message_id VARCHAR(160) NOT NULL DEFAULT '',
    attempt_number INTEGER NOT NULL DEFAULT 1,
    submission_status VARCHAR(32) NOT NULL DEFAULT '',
    delivery_status VARCHAR(32) NOT NULL DEFAULT 'pending',
    error_category VARCHAR(48) NOT NULL DEFAULT '',
    error_details TEXT NOT NULL DEFAULT '',
    failover_reason TEXT NOT NULL DEFAULT '',
    attempt_timestamp TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    next_retry_timestamp TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS ix_provider_attempts_job ON notification_provider_attempts(notification_job_id, attempt_number);
CREATE INDEX IF NOT EXISTS ix_provider_attempts_logical ON notification_provider_attempts(logical_notification_id);
