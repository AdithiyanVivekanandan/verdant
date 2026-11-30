-- Phase 7: Continuous Evaluation, Consented Feedback Loop, Drift & Knowledge Freshness Audits

ALTER TABLE profiles ADD COLUMN IF NOT EXISTS telemetry_feedback_consent BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE IF NOT EXISTS farmer_feedback_outcomes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    field_id INTEGER NULL REFERENCES fields(id) ON DELETE SET NULL,
    target_type VARCHAR(32) NOT NULL, -- 'chat_reply' | 'irrigation_schedule' | 'vision_diagnosis' | 'fertilizer_plan'
    target_id TEXT NOT NULL DEFAULT '',
    rating_helpful BOOLEAN NOT NULL,
    outcome_status VARCHAR(32) NOT NULL DEFAULT 'unknown', -- 'improved' | 'no_change' | 'worsened' | 'rejected' | 'unknown'
    actual_moisture_after DOUBLE PRECISION NULL,
    comment TEXT NOT NULL DEFAULT '',
    consented_for_retraining BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS ix_feedback_user_created
    ON farmer_feedback_outcomes (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS ix_feedback_target
    ON farmer_feedback_outcomes (target_type, created_at DESC);

CREATE TABLE IF NOT EXISTS model_ops_audits (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NULL REFERENCES profiles(id) ON DELETE SET NULL,
    audit_kind VARCHAR(32) NOT NULL, -- 'drift_check' | 'knowledge_freshness' | 'full_ops_snapshot'
    status VARCHAR(32) NOT NULL DEFAULT 'healthy',
    summary_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS ix_model_ops_audits_kind_time
    ON model_ops_audits (audit_kind, created_at DESC);

ALTER TABLE farmer_feedback_outcomes ENABLE ROW LEVEL SECURITY;
ALTER TABLE model_ops_audits ENABLE ROW LEVEL SECURITY;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'farmer_feedback_outcomes' AND policyname = 'own_feedback_outcomes') THEN
        CREATE POLICY own_feedback_outcomes ON farmer_feedback_outcomes FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM profiles p WHERE p.id = user_id AND p.supabase_user_id = auth.uid()));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'model_ops_audits' AND policyname = 'own_or_global_ops_audits') THEN
        CREATE POLICY own_or_global_ops_audits ON model_ops_audits FOR ALL TO authenticated
            USING (user_id IS NULL OR EXISTS (SELECT 1 FROM profiles p WHERE p.id = user_id AND p.supabase_user_id = auth.uid()));
    END IF;
END $$;
