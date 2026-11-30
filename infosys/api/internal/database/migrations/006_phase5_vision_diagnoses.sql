-- Phase 5 Migration: Multimodal Crop Vision Diagnoses & Strict RLS

CREATE TABLE IF NOT EXISTS diagnoses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    field_id INTEGER NULL REFERENCES fields(id) ON DELETE SET NULL,
    message_id UUID NULL,
    storage_path TEXT NOT NULL DEFAULT '',
    original_filename TEXT NOT NULL DEFAULT '',
    mime_type VARCHAR(64) NOT NULL,
    file_bytes INTEGER NOT NULL,
    width_px INTEGER NOT NULL DEFAULT 0,
    height_px INTEGER NOT NULL DEFAULT 0,
    blur_score DOUBLE PRECISION NOT NULL DEFAULT 0,
    brightness_score DOUBLE PRECISION NOT NULL DEFAULT 0,
    quality_passed BOOLEAN NOT NULL DEFAULT FALSE,
    quality_issues JSONB NOT NULL DEFAULT '[]'::jsonb,
    detected_crop TEXT NOT NULL DEFAULT '',
    primary_issue TEXT NOT NULL DEFAULT '',
    alternatives JSONB NOT NULL DEFAULT '[]'::jsonb,
    confidence DOUBLE PRECISION NOT NULL DEFAULT 0,
    severity VARCHAR(24) NOT NULL DEFAULT 'unknown',
    insufficient_evidence BOOLEAN NOT NULL DEFAULT TRUE,
    advisory_summary TEXT NOT NULL DEFAULT '',
    citations JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_diagnoses_user_created
    ON diagnoses (user_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_diagnoses_field_created
    ON diagnoses (field_id, created_at DESC);

ALTER TABLE diagnoses ENABLE ROW LEVEL SECURITY;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'diagnoses' AND policyname = 'own_diagnoses') THEN
        CREATE POLICY own_diagnoses ON diagnoses FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM profiles p WHERE p.id = user_id AND p.supabase_user_id = auth.uid()));
    END IF;
END $$;
