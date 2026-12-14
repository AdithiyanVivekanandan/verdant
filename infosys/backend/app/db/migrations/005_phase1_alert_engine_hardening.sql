-- Verdant Phase 1: Alert Engine, ML Safety & SendGrid Hardening
-- Idempotent PostgreSQL migration; preserves all existing tables and data.

ALTER TABLE profiles ADD COLUMN IF NOT EXISTS email_verified BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE alert_events ADD COLUMN IF NOT EXISTS sensor_id INTEGER REFERENCES sensors(id) ON DELETE SET NULL;
ALTER TABLE alert_events ADD COLUMN IF NOT EXISTS model_name VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE alert_events ADD COLUMN IF NOT EXISTS recommended_action TEXT NOT NULL DEFAULT '';
ALTER TABLE alert_events ADD COLUMN IF NOT EXISTS last_evaluated_at TIMESTAMPTZ;
ALTER TABLE alert_events ADD COLUMN IF NOT EXISTS suppression_reason TEXT NOT NULL DEFAULT '';
ALTER TABLE alert_events ADD COLUMN IF NOT EXISTS reopened_count INTEGER NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS ix_alert_events_sensor ON alert_events(sensor_id);

ALTER TABLE field_alert_configs ADD COLUMN IF NOT EXISTS crop_cycle_id UUID REFERENCES crop_cycles(id) ON DELETE SET NULL;
ALTER TABLE field_alert_configs ADD COLUMN IF NOT EXISTS prediction_horizon_hours INTEGER NOT NULL DEFAULT 24;
ALTER TABLE field_alert_configs ADD COLUMN IF NOT EXISTS drought_warning_level DOUBLE PRECISION;
ALTER TABLE field_alert_configs ADD COLUMN IF NOT EXISTS drought_critical_level DOUBLE PRECISION;

ALTER TABLE irrigation_predictions ADD COLUMN IF NOT EXISTS horizon_hours INTEGER NOT NULL DEFAULT 24;
ALTER TABLE irrigation_predictions ADD COLUMN IF NOT EXISTS mlflow_run_id VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE irrigation_predictions ADD COLUMN IF NOT EXISTS feature_schema_version VARCHAR(24) NOT NULL DEFAULT 'v2.0';
ALTER TABLE irrigation_predictions ADD COLUMN IF NOT EXISTS approved_for_alerts BOOLEAN NOT NULL DEFAULT FALSE;
