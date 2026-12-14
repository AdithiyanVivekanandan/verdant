ALTER TABLE notification_jobs ALTER COLUMN alert_id DROP NOT NULL;
ALTER TABLE notification_jobs ADD COLUMN IF NOT EXISTS field_id INTEGER REFERENCES fields(id) ON DELETE CASCADE;
ALTER TABLE notification_jobs ADD COLUMN IF NOT EXISTS event_type VARCHAR(48) NOT NULL DEFAULT '';
ALTER TABLE notification_jobs ADD COLUMN IF NOT EXISTS subject TEXT NOT NULL DEFAULT '';

UPDATE notification_jobs AS job
SET field_id = alert.field_id
FROM alert_events AS alert
WHERE job.alert_id = alert.id AND job.field_id IS NULL;

CREATE INDEX IF NOT EXISTS ix_notification_jobs_field_id ON notification_jobs (field_id);
