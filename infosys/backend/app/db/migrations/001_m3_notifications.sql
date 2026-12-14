-- Verdant M3: Multi-Channel Alert & Notification Delivery Schema
-- Idempotent PostgreSQL migration; preserves all existing tables and data.

ALTER TABLE profiles ADD COLUMN IF NOT EXISTS role VARCHAR(24) NOT NULL DEFAULT 'farmer';
ALTER TABLE profiles ADD COLUMN IF NOT EXISTS phone_e164 VARCHAR(20);
ALTER TABLE profiles ADD COLUMN IF NOT EXISTS phone_verified BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE profiles ADD COLUMN IF NOT EXISTS sms_consent BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE profiles ADD COLUMN IF NOT EXISTS sms_opted_out_at TIMESTAMPTZ;
ALTER TABLE profiles ADD COLUMN IF NOT EXISTS email_unsubscribed BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE IF NOT EXISTS supervisor_assignments (
    id UUID PRIMARY KEY,
    supervisor_user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    farmer_user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    field_id INTEGER REFERENCES fields(id) ON DELETE CASCADE,
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS ix_supervisor_assignments_sup ON supervisor_assignments(supervisor_user_id, active);
CREATE INDEX IF NOT EXISTS ix_supervisor_assignments_farmer ON supervisor_assignments(farmer_user_id, active);

-- A. Field alert configurations
CREATE TABLE IF NOT EXISTS field_alert_configs (
    id UUID PRIMARY KEY,
    field_id INTEGER NOT NULL REFERENCES fields(id) ON DELETE CASCADE,
    farmer_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    alert_type VARCHAR(48) NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    threshold_min DOUBLE PRECISION,
    threshold_max DOUBLE PRECISION,
    threshold_unit VARCHAR(24) NOT NULL DEFAULT '%',
    severity VARCHAR(20) NOT NULL DEFAULT 'warning',
    confidence_min DOUBLE PRECISION NOT NULL DEFAULT 0.65,
    cooldown_minutes INTEGER NOT NULL DEFAULT 180,
    hysteresis DOUBLE PRECISION NOT NULL DEFAULT 2.0,
    configuration_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by UUID REFERENCES profiles(id) ON DELETE SET NULL,
    version INTEGER NOT NULL DEFAULT 1,
    CONSTRAINT uq_field_alert_type UNIQUE (field_id, alert_type)
);
CREATE INDEX IF NOT EXISTS ix_field_alert_configs_field ON field_alert_configs(field_id);
CREATE INDEX IF NOT EXISTS ix_field_alert_configs_farmer ON field_alert_configs(farmer_id);

-- B. Notification preferences (channel-level and alert-type-level)
CREATE TABLE IF NOT EXISTS notification_preferences (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    channel VARCHAR(24) NOT NULL,
    alert_type VARCHAR(48) NOT NULL DEFAULT '*',
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    severity_minimum VARCHAR(20) NOT NULL DEFAULT 'info',
    quiet_hours_start VARCHAR(5),
    quiet_hours_end VARCHAR(5),
    timezone VARCHAR(64) NOT NULL DEFAULT 'Asia/Kolkata',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_notif_pref_user_chan_type UNIQUE (user_id, channel, alert_type)
);
CREATE INDEX IF NOT EXISTS ix_notif_pref_user ON notification_preferences(user_id);

-- C. Push subscriptions
CREATE TABLE IF NOT EXISTS push_subscriptions (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    endpoint TEXT NOT NULL,
    p256dh TEXT NOT NULL,
    auth TEXT NOT NULL,
    expiration_time BIGINT,
    user_agent VARCHAR(255) NOT NULL DEFAULT '',
    device_label VARCHAR(120) NOT NULL DEFAULT '',
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_success_at TIMESTAMPTZ,
    last_failure_at TIMESTAMPTZ,
    CONSTRAINT uq_push_sub_user_endpoint UNIQUE (user_id, endpoint)
);
CREATE INDEX IF NOT EXISTS ix_push_sub_user_active ON push_subscriptions(user_id, active);

-- D. Alert events
CREATE TABLE IF NOT EXISTS alert_events (
    id UUID PRIMARY KEY,
    farmer_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    field_id INTEGER NOT NULL REFERENCES fields(id) ON DELETE CASCADE,
    alert_type VARCHAR(48) NOT NULL,
    severity VARCHAR(20) NOT NULL,
    title VARCHAR(200) NOT NULL,
    description TEXT NOT NULL,
    observed_value DOUBLE PRECISION,
    threshold_value DOUBLE PRECISION,
    unit VARCHAR(24) NOT NULL DEFAULT '%',
    prediction_horizon INTEGER,
    confidence DOUBLE PRECISION,
    source VARCHAR(32) NOT NULL DEFAULT 'sensor_rule',
    model_version VARCHAR(64) NOT NULL DEFAULT '',
    evidence_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    status VARCHAR(24) NOT NULL DEFAULT 'active',
    deduplication_key VARCHAR(160) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    acknowledged_at TIMESTAMPTZ,
    acknowledged_by UUID REFERENCES profiles(id) ON DELETE SET NULL,
    resolved_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS ix_alert_events_farmer_status ON alert_events(farmer_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS ix_alert_events_field ON alert_events(field_id, alert_type, created_at DESC);
CREATE INDEX IF NOT EXISTS ix_alert_events_dedup ON alert_events(deduplication_key, status);

-- E. Notification jobs (durable PostgreSQL outbox & queue)
CREATE TABLE IF NOT EXISTS notification_jobs (
    id UUID PRIMARY KEY,
    alert_id UUID NOT NULL REFERENCES alert_events(id) ON DELETE CASCADE,
    recipient_user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    channel VARCHAR(24) NOT NULL,
    destination TEXT NOT NULL,
    template_id VARCHAR(64) NOT NULL DEFAULT '',
    payload_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    status VARCHAR(24) NOT NULL DEFAULT 'queued',
    attempt_count INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    provider_message_id VARCHAR(160) NOT NULL DEFAULT '',
    provider_status VARCHAR(48) NOT NULL DEFAULT '',
    last_error TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    sent_at TIMESTAMPTZ,
    delivered_at TIMESTAMPTZ,
    failed_at TIMESTAMPTZ,
    idempotency_key VARCHAR(180) NOT NULL UNIQUE,
    locked_at TIMESTAMPTZ,
    locked_by VARCHAR(80) NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS ix_notif_jobs_queue ON notification_jobs(status, next_attempt_at);
CREATE INDEX IF NOT EXISTS ix_notif_jobs_alert ON notification_jobs(alert_id);
CREATE INDEX IF NOT EXISTS ix_notif_jobs_provider_msg ON notification_jobs(provider_message_id);

-- F. Notification delivery events (provider callbacks & history)
CREATE TABLE IF NOT EXISTS notification_delivery_events (
    id UUID PRIMARY KEY,
    notification_job_id UUID REFERENCES notification_jobs(id) ON DELETE CASCADE,
    provider VARCHAR(32) NOT NULL,
    provider_event_id VARCHAR(180) NOT NULL,
    provider_status VARCHAR(48) NOT NULL,
    event_timestamp TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    error_info TEXT NOT NULL DEFAULT '',
    callback_verified BOOLEAN NOT NULL DEFAULT FALSE,
    raw_payload_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_delivery_provider_event UNIQUE (provider, provider_event_id)
);
CREATE INDEX IF NOT EXISTS ix_delivery_events_job ON notification_delivery_events(notification_job_id);

-- G. Notification audit history
CREATE TABLE IF NOT EXISTS notification_audit_logs (
    id UUID PRIMARY KEY,
    actor_user_id UUID REFERENCES profiles(id) ON DELETE SET NULL,
    target_user_id UUID REFERENCES profiles(id) ON DELETE SET NULL,
    field_id INTEGER REFERENCES fields(id) ON DELETE SET NULL,
    alert_id UUID REFERENCES alert_events(id) ON DELETE SET NULL,
    notification_job_id UUID REFERENCES notification_jobs(id) ON DELETE SET NULL,
    action VARCHAR(64) NOT NULL,
    details_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS ix_notif_audit_created ON notification_audit_logs(created_at DESC);
CREATE INDEX IF NOT EXISTS ix_notif_audit_field ON notification_audit_logs(field_id, created_at DESC);
