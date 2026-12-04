-- 009_decision_history.sql: Persisted irrigation decision snapshots for explainable recommendation history.

CREATE TABLE IF NOT EXISTS decision_snapshots (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    field_id INTEGER NOT NULL REFERENCES fields(id) ON DELETE CASCADE,
    status_code VARCHAR(48) NOT NULL,
    decision_label VARCHAR(120) NOT NULL,
    awc_pct DOUBLE PRECISION,
    current_moisture_pct DOUBLE PRECISION,
    recommended_mm DOUBLE PRECISION NOT NULL DEFAULT 0,
    recommended_litres DOUBLE PRECISION NOT NULL DEFAULT 0,
    provenance_engine VARCHAR(48) NOT NULL DEFAULT 'fao56_rule_based',
    trigger_reason VARCHAR(64) NOT NULL DEFAULT 'recomputed',
    summary TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS ix_decision_snapshots_field_time
    ON decision_snapshots (field_id, created_at DESC);

ALTER TABLE decision_snapshots ENABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS own_decision_snapshots ON decision_snapshots;
CREATE POLICY own_decision_snapshots ON decision_snapshots
    FOR ALL
    USING (
        EXISTS (
            SELECT 1 FROM profiles p
            WHERE p.id = decision_snapshots.user_id
              AND p.supabase_user_id = auth.uid()
        )
    )
    WITH CHECK (
        EXISTS (
            SELECT 1 FROM profiles p
            WHERE p.id = decision_snapshots.user_id
              AND p.supabase_user_id = auth.uid()
        )
    );
