ALTER TABLE profiles
    ADD COLUMN IF NOT EXISTS location_label TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS water_source TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS daily_water_budget_litres DOUBLE PRECISION NULL,
    ADD COLUMN IF NOT EXISTS farming_practice VARCHAR(32) NOT NULL DEFAULT 'conventional',
    ADD COLUMN IF NOT EXISTS budget_tier VARCHAR(32) NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS conversations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    primary_field_id INTEGER NULL REFERENCES fields(id) ON DELETE SET NULL,
    title TEXT NOT NULL DEFAULT 'Farm conversation',
    language VARCHAR(8) NOT NULL DEFAULT 'en',
    pinned BOOLEAN NOT NULL DEFAULT FALSE,
    archived BOOLEAN NOT NULL DEFAULT FALSE,
    last_message_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_conversations_user_updated
    ON conversations (user_id, archived, pinned DESC, last_message_at DESC);

CREATE TABLE IF NOT EXISTS messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id UUID NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    client_idempotency_key VARCHAR(96) NULL,
    parent_message_id UUID NULL REFERENCES messages(id) ON DELETE SET NULL,
    role VARCHAR(16) NOT NULL CHECK (role IN ('user', 'assistant', 'system', 'tool')),
    content TEXT NOT NULL,
    structured_payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    intent VARCHAR(64) NOT NULL DEFAULT '',
    provider_used VARCHAR(64) NOT NULL DEFAULT '',
    model_name VARCHAR(96) NOT NULL DEFAULT '',
    citations JSONB NOT NULL DEFAULT '[]'::jsonb,
    tool_traces JSONB NOT NULL DEFAULT '[]'::jsonb,
    is_regenerated BOOLEAN NOT NULL DEFAULT FALSE,
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_messages_idempotency
    ON messages (conversation_id, client_idempotency_key)
    WHERE client_idempotency_key IS NOT NULL AND client_idempotency_key <> '';

CREATE INDEX IF NOT EXISTS idx_messages_conv_created
    ON messages (conversation_id, created_at ASC);

CREATE INDEX IF NOT EXISTS idx_messages_content_tsv
    ON messages USING GIN (to_tsvector('english', content));

CREATE TABLE IF NOT EXISTS message_attachments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    message_id UUID NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    storage_bucket TEXT NOT NULL DEFAULT 'verdant-attachments',
    storage_path TEXT NOT NULL DEFAULT '',
    mime_type TEXT NOT NULL DEFAULT '',
    width INTEGER NULL,
    height INTEGER NULL,
    sha256 TEXT NOT NULL DEFAULT '',
    quality_report JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_message_attachments_msg
    ON message_attachments (message_id);

CREATE TABLE IF NOT EXISTS conversation_context (
    conversation_id UUID PRIMARY KEY REFERENCES conversations(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    active_field_ids INTEGER[] NOT NULL DEFAULT '{}',
    active_intent VARCHAR(64) NOT NULL DEFAULT '',
    last_field_id INTEGER NULL,
    last_field_name TEXT NOT NULL DEFAULT '',
    pending_confirmation TEXT NOT NULL DEFAULT '',
    state_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS conversation_summaries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id UUID NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    up_to_message_id UUID NULL REFERENCES messages(id) ON DELETE SET NULL,
    summary_text TEXT NOT NULL,
    token_count INTEGER NOT NULL DEFAULT 0,
    message_count INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_conversation_summaries_conv
    ON conversation_summaries (conversation_id, created_at DESC);

CREATE TABLE IF NOT EXISTS conversation_events (
    id BIGSERIAL PRIMARY KEY,
    conversation_id UUID NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    event_type VARCHAR(48) NOT NULL,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_conversation_events_conv
    ON conversation_events (conversation_id, created_at DESC);

CREATE TABLE IF NOT EXISTS farmer_memory_facts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    field_id INTEGER NULL REFERENCES fields(id) ON DELETE CASCADE,
    fact_key VARCHAR(96) NOT NULL,
    fact_label TEXT NOT NULL DEFAULT '',
    fact_value JSONB NOT NULL,
    provenance VARCHAR(32) NOT NULL CHECK (provenance IN ('user_entered', 'sensor_verified', 'soil_lab', 'confirmed_ai')),
    confidence DOUBLE PRECISION NOT NULL DEFAULT 1.0,
    verified_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    superseded_by UUID NULL REFERENCES farmer_memory_facts(id) ON DELETE SET NULL,
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_farmer_memory_user_active
    ON farmer_memory_facts (user_id, active, field_id, updated_at DESC);

-- Enable RLS and establish complete tenant isolation policies across all Phase 2 & legacy user-scoped tables
ALTER TABLE conversations ENABLE ROW LEVEL SECURITY;
ALTER TABLE messages ENABLE ROW LEVEL SECURITY;
ALTER TABLE message_attachments ENABLE ROW LEVEL SECURITY;
ALTER TABLE conversation_context ENABLE ROW LEVEL SECURITY;
ALTER TABLE conversation_summaries ENABLE ROW LEVEL SECURITY;
ALTER TABLE conversation_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE farmer_memory_facts ENABLE ROW LEVEL SECURITY;

DO $$
BEGIN
    -- Phase 2 tables
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'conversations' AND policyname = 'own_conversations') THEN
        CREATE POLICY own_conversations ON conversations FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM profiles p WHERE p.id = user_id AND p.supabase_user_id = auth.uid()));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'messages' AND policyname = 'own_messages') THEN
        CREATE POLICY own_messages ON messages FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM profiles p WHERE p.id = user_id AND p.supabase_user_id = auth.uid()));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'message_attachments' AND policyname = 'own_message_attachments') THEN
        CREATE POLICY own_message_attachments ON message_attachments FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM profiles p WHERE p.id = user_id AND p.supabase_user_id = auth.uid()));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'conversation_context' AND policyname = 'own_conversation_context') THEN
        CREATE POLICY own_conversation_context ON conversation_context FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM profiles p WHERE p.id = user_id AND p.supabase_user_id = auth.uid()));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'conversation_summaries' AND policyname = 'own_conversation_summaries') THEN
        CREATE POLICY own_conversation_summaries ON conversation_summaries FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM conversations c JOIN profiles p ON p.id = c.user_id WHERE c.id = conversation_id AND p.supabase_user_id = auth.uid()));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'conversation_events' AND policyname = 'own_conversation_events') THEN
        CREATE POLICY own_conversation_events ON conversation_events FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM profiles p WHERE p.id = user_id AND p.supabase_user_id = auth.uid()));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'farmer_memory_facts' AND policyname = 'own_farmer_memory_facts') THEN
        CREATE POLICY own_farmer_memory_facts ON farmer_memory_facts FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM profiles p WHERE p.id = user_id AND p.supabase_user_id = auth.uid()));
    END IF;

    -- Close RLS gaps on existing user-scoped tables discovered in Phase 0
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'alerts' AND policyname = 'own_alerts') THEN
        CREATE POLICY own_alerts ON alerts FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM profiles p WHERE p.id = user_id AND p.supabase_user_id = auth.uid()));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'farm_brief_snapshots' AND policyname = 'own_farm_brief_snapshots') THEN
        CREATE POLICY own_farm_brief_snapshots ON farm_brief_snapshots FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM profiles p WHERE p.id = user_id AND p.supabase_user_id = auth.uid()));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'farm_timeline_events' AND policyname = 'own_farm_timeline_events') THEN
        CREATE POLICY own_farm_timeline_events ON farm_timeline_events FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM profiles p WHERE p.id = user_id AND p.supabase_user_id = auth.uid()));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'farmer_brief_preferences' AND policyname = 'own_farmer_brief_preferences') THEN
        CREATE POLICY own_farmer_brief_preferences ON farmer_brief_preferences FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM profiles p WHERE p.id = user_id AND p.supabase_user_id = auth.uid()));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'farmer_irrigation_preferences' AND policyname = 'own_farmer_irrigation_preferences') THEN
        CREATE POLICY own_farmer_irrigation_preferences ON farmer_irrigation_preferences FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM profiles p WHERE p.id = user_id AND p.supabase_user_id = auth.uid()));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'irrigation_events' AND policyname = 'own_irrigation_events') THEN
        CREATE POLICY own_irrigation_events ON irrigation_events FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM profiles p WHERE p.id = user_id AND p.supabase_user_id = auth.uid()));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'irrigation_predictions' AND policyname = 'own_irrigation_predictions') THEN
        CREATE POLICY own_irrigation_predictions ON irrigation_predictions FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM profiles p WHERE p.id = user_id AND p.supabase_user_id = auth.uid()));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'irrigation_schedules' AND policyname = 'own_irrigation_schedules') THEN
        CREATE POLICY own_irrigation_schedules ON irrigation_schedules FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM profiles p WHERE p.id = user_id AND p.supabase_user_id = auth.uid()));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'sensors' AND policyname = 'own_sensors_via_field') THEN
        CREATE POLICY own_sensors_via_field ON sensors FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM fields f JOIN profiles p ON p.id = f.user_id WHERE f.id = field_id AND p.supabase_user_id = auth.uid()));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'field_irrigation_settings' AND policyname = 'own_field_irrigation_settings') THEN
        CREATE POLICY own_field_irrigation_settings ON field_irrigation_settings FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM fields f JOIN profiles p ON p.id = f.user_id WHERE f.id = field_id AND p.supabase_user_id = auth.uid()));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'weather_records' AND policyname = 'own_weather_records_via_field') THEN
        CREATE POLICY own_weather_records_via_field ON weather_records FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM fields f JOIN profiles p ON p.id = f.user_id WHERE f.id = field_id AND p.supabase_user_id = auth.uid()));
    END IF;
END $$;
