-- Phase 4 Migration: Soil Lab Analyses & Crop Lifecycle Cycles with Strict RLS

CREATE TABLE IF NOT EXISTS soil_analyses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    field_id INTEGER NOT NULL REFERENCES fields(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    sampled_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ph DOUBLE PRECISION NULL CHECK (ph IS NULL OR (ph >= 2.5 AND ph <= 10.5)),
    ec_ds_m DOUBLE PRECISION NULL CHECK (ec_ds_m IS NULL OR (ec_ds_m >= 0 AND ec_ds_m <= 25)),
    organic_carbon_pct DOUBLE PRECISION NULL CHECK (organic_carbon_pct IS NULL OR (organic_carbon_pct >= 0 AND organic_carbon_pct <= 15)),
    n_kg_ha DOUBLE PRECISION NULL CHECK (n_kg_ha IS NULL OR (n_kg_ha >= 0 AND n_kg_ha <= 1500)),
    p_kg_ha DOUBLE PRECISION NULL CHECK (p_kg_ha IS NULL OR (p_kg_ha >= 0 AND p_kg_ha <= 600)),
    k_kg_ha DOUBLE PRECISION NULL CHECK (k_kg_ha IS NULL OR (k_kg_ha >= 0 AND k_kg_ha <= 1500)),
    lab_source TEXT NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_soil_analyses_field_sampled
    ON soil_analyses (field_id, sampled_at DESC);

CREATE TABLE IF NOT EXISTS crop_cycles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    field_id INTEGER NOT NULL REFERENCES fields(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    crop_name TEXT NOT NULL,
    variety TEXT NOT NULL DEFAULT '',
    season VARCHAR(32) NOT NULL DEFAULT '',
    rotation_family VARCHAR(48) NOT NULL DEFAULT '',
    sowing_date DATE NOT NULL,
    expected_harvest_date DATE NULL,
    current_stage VARCHAR(48) NOT NULL DEFAULT 'Initial',
    target_yield_t_ha DOUBLE PRECISION NULL,
    status VARCHAR(24) NOT NULL DEFAULT 'active' CHECK (status IN ('planned', 'active', 'harvested', 'cancelled')),
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_crop_cycles_field_active
    ON crop_cycles (field_id, status, sowing_date DESC);

ALTER TABLE soil_analyses ENABLE ROW LEVEL SECURITY;
ALTER TABLE crop_cycles ENABLE ROW LEVEL SECURITY;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'soil_analyses' AND policyname = 'own_soil_analyses') THEN
        CREATE POLICY own_soil_analyses ON soil_analyses FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM profiles p WHERE p.id = user_id AND p.supabase_user_id = auth.uid()));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'crop_cycles' AND policyname = 'own_crop_cycles') THEN
        CREATE POLICY own_crop_cycles ON crop_cycles FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM profiles p WHERE p.id = user_id AND p.supabase_user_id = auth.uid()));
    END IF;
END $$;
