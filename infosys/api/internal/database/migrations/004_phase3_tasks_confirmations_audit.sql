-- Phase 3 Migration: Farm Tasks, Tool Confirmations (Approval Engine) & AI Security Audit Logs
-- Safe, idempotent execution with strict RLS tenant isolation on every table.

CREATE TABLE IF NOT EXISTS farm_tasks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    field_id INTEGER NULL REFERENCES fields(id) ON DELETE SET NULL,
    conversation_id UUID NULL REFERENCES conversations(id) ON DELETE SET NULL,
    source_message_id UUID NULL REFERENCES messages(id) ON DELETE SET NULL,
    title TEXT NOT NULL,
    task_type VARCHAR(48) NOT NULL DEFAULT 'general' CHECK (task_type IN ('general', 'irrigation', 'scouting', 'fertilizer', 'reminder', 'observation', 'maintenance')),
    priority VARCHAR(16) NOT NULL DEFAULT 'normal' CHECK (priority IN ('low', 'normal', 'high', 'urgent')),
    due_at TIMESTAMPTZ NULL,
    status VARCHAR(24) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'completed', 'cancelled', 'snoozed')),
    notes TEXT NOT NULL DEFAULT '',
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    completed_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_farm_tasks_user_status_due
    ON farm_tasks (user_id, status, due_at ASC NULLS LAST, created_at DESC);

CREATE TABLE IF NOT EXISTS tool_confirmations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    conversation_id UUID NULL REFERENCES conversations(id) ON DELETE SET NULL,
    message_id UUID NULL,
    tool_name VARCHAR(64) NOT NULL,
    args_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    preview_summary TEXT NOT NULL,
    target_resource TEXT NOT NULL DEFAULT '',
    idempotency_key VARCHAR(96) NOT NULL,
    status VARCHAR(24) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'confirmed', 'rejected', 'expired', 'failed')),
    result_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    error_message TEXT NOT NULL DEFAULT '',
    expires_at TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '24 hours'),
    decided_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, idempotency_key)
);

CREATE INDEX IF NOT EXISTS idx_tool_confirmations_user_status
    ON tool_confirmations (user_id, status, created_at DESC);

CREATE TABLE IF NOT EXISTS ai_audit_logs (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    request_id TEXT NOT NULL,
    conversation_id UUID NULL REFERENCES conversations(id) ON DELETE SET NULL,
    route_tier VARCHAR(48) NOT NULL DEFAULT '',
    intent VARCHAR(64) NOT NULL DEFAULT '',
    action_type VARCHAR(64) NOT NULL DEFAULT '',
    target_resource TEXT NOT NULL DEFAULT '',
    provider_used VARCHAR(64) NOT NULL DEFAULT '',
    confirmation_id UUID NULL REFERENCES tool_confirmations(id) ON DELETE SET NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'ok',
    detail TEXT NOT NULL DEFAULT '',
    latency_ms INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ai_audit_logs_user_created
    ON ai_audit_logs (user_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_ai_audit_logs_request
    ON ai_audit_logs (request_id);

-- Complete RLS enforcement across Phase 3 tables
ALTER TABLE farm_tasks ENABLE ROW LEVEL SECURITY;
ALTER TABLE tool_confirmations ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai_audit_logs ENABLE ROW LEVEL SECURITY;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'farm_tasks' AND policyname = 'own_farm_tasks') THEN
        CREATE POLICY own_farm_tasks ON farm_tasks FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM profiles p WHERE p.id = user_id AND p.supabase_user_id = auth.uid()));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'tool_confirmations' AND policyname = 'own_tool_confirmations') THEN
        CREATE POLICY own_tool_confirmations ON tool_confirmations FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM profiles p WHERE p.id = user_id AND p.supabase_user_id = auth.uid()));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'ai_audit_logs' AND policyname = 'own_ai_audit_logs') THEN
        CREATE POLICY own_ai_audit_logs ON ai_audit_logs FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM profiles p WHERE p.id = user_id AND p.supabase_user_id = auth.uid()));
    END IF;
END $$;
