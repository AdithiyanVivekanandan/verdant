CREATE TABLE IF NOT EXISTS farmer_brief_preferences (
    user_id UUID PRIMARY KEY REFERENCES profiles(id) ON DELETE CASCADE,
    timezone VARCHAR(64) NOT NULL DEFAULT 'Asia/Kolkata',
    morning_brief_time VARCHAR(5) NOT NULL DEFAULT '06:30',
    evening_brief_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    evening_brief_time VARCHAR(5) NOT NULL DEFAULT '18:30',
    preferred_field_ids INTEGER[] NOT NULL DEFAULT '{}',
    event_updates_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    voice_readout_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    detail_level VARCHAR(16) NOT NULL DEFAULT 'concise',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS farm_timeline_events (
    id BIGSERIAL PRIMARY KEY,
    event_key VARCHAR(180) NOT NULL UNIQUE,
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    field_id INTEGER NULL REFERENCES fields(id) ON DELETE CASCADE,
    event_type VARCHAR(48) NOT NULL,
    title_en TEXT NOT NULL,
    title_hi TEXT NOT NULL,
    title_kn TEXT NOT NULL,
    desc_en TEXT NOT NULL,
    desc_hi TEXT NOT NULL,
    desc_kn TEXT NOT NULL,
    source VARCHAR(64) NOT NULL,
    supporting_data JSONB NOT NULL DEFAULT '{}'::jsonb,
    relevance_score INTEGER NOT NULL DEFAULT 50,
    action_href VARCHAR(160),
    occurred_at TIMESTAMPTZ NOT NULL,
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NULL,
    status VARCHAR(24) NOT NULL DEFAULT 'active'
);

CREATE INDEX IF NOT EXISTS idx_farm_timeline_user_time
    ON farm_timeline_events (user_id, occurred_at DESC);

CREATE INDEX IF NOT EXISTS idx_farm_timeline_user_field_status
    ON farm_timeline_events (user_id, field_id, status);

CREATE TABLE IF NOT EXISTS farm_brief_snapshots (
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    brief_date DATE NOT NULL,
    language VARCHAR(8) NOT NULL,
    fingerprint VARCHAR(64) NOT NULL,
    payload JSONB NOT NULL,
    generated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (user_id, brief_date, language)
);
