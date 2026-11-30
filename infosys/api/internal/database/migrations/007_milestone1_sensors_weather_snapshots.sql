-- Phase 5B (Milestone 1): Sensor Raw/Cleaned Separation, Calibration & Weather Forecast Snapshots

ALTER TABLE sensors ADD COLUMN IF NOT EXISTS farmer_id UUID NULL;
ALTER TABLE sensors ADD COLUMN IF NOT EXISTS farm_id TEXT NOT NULL DEFAULT 'default_farm';
ALTER TABLE sensors ADD COLUMN IF NOT EXISTS calibration_offset DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE sensors ADD COLUMN IF NOT EXISTS calibration_scale DOUBLE PRECISION NOT NULL DEFAULT 1;
ALTER TABLE sensors ADD COLUMN IF NOT EXISTS calibrated_at TIMESTAMPTZ NULL;
ALTER TABLE sensors ADD COLUMN IF NOT EXISTS measurement_unit VARCHAR(24) NOT NULL DEFAULT '%';
ALTER TABLE sensors ADD COLUMN IF NOT EXISTS expected_interval_minutes INTEGER NOT NULL DEFAULT 60;
ALTER TABLE sensors ADD COLUMN IF NOT EXISTS offline_after_minutes INTEGER NOT NULL DEFAULT 180;
ALTER TABLE sensors ADD COLUMN IF NOT EXISTS last_seen_at TIMESTAMPTZ NULL;
ALTER TABLE sensors ADD COLUMN IF NOT EXISTS connection_status VARCHAR(24) NOT NULL DEFAULT 'unknown';

CREATE TABLE IF NOT EXISTS sensor_readings_raw (
    id SERIAL PRIMARY KEY,
    reading_id UUID NOT NULL DEFAULT gen_random_uuid() UNIQUE,
    farmer_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    farm_id TEXT NOT NULL DEFAULT 'default_farm',
    field_id INTEGER NOT NULL REFERENCES fields(id) ON DELETE CASCADE,
    sensor_id INTEGER NULL REFERENCES sensors(id) ON DELETE SET NULL,
    sensor_identifier TEXT NOT NULL DEFAULT '',
    raw_moisture DOUBLE PRECISION NULL,
    raw_temperature DOUBLE PRECISION NULL,
    raw_ec DOUBLE PRECISION NULL,
    measurement_unit VARCHAR(24) NOT NULL DEFAULT '%',
    data_quality_status VARCHAR(32) NOT NULL DEFAULT 'valid',
    ingestion_source VARCHAR(32) NOT NULL DEFAULT 'rest',
    idempotency_key TEXT NULL,
    device_timestamp TIMESTAMPTZ NULL,
    server_recorded_at TIMESTAMPTZ NOT NULL,
    ingested_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    raw_payload JSONB NOT NULL DEFAULT '{}'::jsonb
);

CREATE INDEX IF NOT EXISTS ix_sensor_raw_field_recorded
    ON sensor_readings_raw (field_id, server_recorded_at DESC);
CREATE INDEX IF NOT EXISTS ix_sensor_raw_idempotency
    ON sensor_readings_raw (idempotency_key) WHERE idempotency_key IS NOT NULL;
CREATE INDEX IF NOT EXISTS ix_sensor_raw_quality
    ON sensor_readings_raw (field_id, data_quality_status, ingested_at DESC);

ALTER TABLE sensor_readings ADD COLUMN IF NOT EXISTS reading_id UUID NOT NULL DEFAULT gen_random_uuid();
ALTER TABLE sensor_readings ADD COLUMN IF NOT EXISTS farmer_id UUID NULL;
ALTER TABLE sensor_readings ADD COLUMN IF NOT EXISTS farm_id TEXT NOT NULL DEFAULT 'default_farm';
ALTER TABLE sensor_readings ADD COLUMN IF NOT EXISTS electrical_conductivity DOUBLE PRECISION NULL;
ALTER TABLE sensor_readings ADD COLUMN IF NOT EXISTS measurement_unit VARCHAR(24) NOT NULL DEFAULT '%';
ALTER TABLE sensor_readings ADD COLUMN IF NOT EXISTS data_quality_status VARCHAR(32) NOT NULL DEFAULT 'valid';
ALTER TABLE sensor_readings ADD COLUMN IF NOT EXISTS ingestion_source VARCHAR(32) NOT NULL DEFAULT 'manual';
ALTER TABLE sensor_readings ADD COLUMN IF NOT EXISTS raw_reading_id INTEGER NULL REFERENCES sensor_readings_raw(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS ix_sensor_readings_brin_recorded
    ON sensor_readings USING BRIN (recorded_at);
CREATE INDEX IF NOT EXISTS ix_sensor_readings_sensor_time
    ON sensor_readings (sensor_id, recorded_at DESC);

CREATE TABLE IF NOT EXISTS weather_observations (
    id BIGSERIAL PRIMARY KEY,
    field_id INTEGER NOT NULL REFERENCES fields(id) ON DELETE CASCADE,
    provider VARCHAR(64) NOT NULL,
    observed_at TIMESTAMPTZ NOT NULL,
    temperature_c DOUBLE PRECISION NULL,
    temp_min_c DOUBLE PRECISION NULL,
    temp_max_c DOUBLE PRECISION NULL,
    humidity_pct DOUBLE PRECISION NULL,
    rainfall_mm DOUBLE PRECISION NULL,
    rainfall_prob DOUBLE PRECISION NULL,
    wind_speed_ms DOUBLE PRECISION NULL,
    wind_direction_deg DOUBLE PRECISION NULL,
    solar_radiation_wm2 DOUBLE PRECISION NULL,
    cloud_cover_pct DOUBLE PRECISION NULL,
    et0_mm DOUBLE PRECISION NULL,
    raw_payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS ix_weather_obs_field_time
    ON weather_observations (field_id, observed_at DESC);

-- Point-in-time forecast snapshot store: prevents future-weather leakage in ML training
CREATE TABLE IF NOT EXISTS weather_forecast_snapshots (
    id BIGSERIAL PRIMARY KEY,
    field_id INTEGER NOT NULL REFERENCES fields(id) ON DELETE CASCADE,
    provider VARCHAR(64) NOT NULL,
    issued_at TIMESTAMPTZ NOT NULL,
    target_timestamp TIMESTAMPTZ NOT NULL,
    horizon_hours INTEGER NOT NULL,
    temperature_c DOUBLE PRECISION NULL,
    temp_min_c DOUBLE PRECISION NULL,
    temp_max_c DOUBLE PRECISION NULL,
    humidity_pct DOUBLE PRECISION NULL,
    rainfall_mm DOUBLE PRECISION NULL,
    rainfall_prob DOUBLE PRECISION NULL,
    wind_speed_ms DOUBLE PRECISION NULL,
    wind_direction_deg DOUBLE PRECISION NULL,
    solar_radiation_wm2 DOUBLE PRECISION NULL,
    cloud_cover_pct DOUBLE PRECISION NULL,
    et0_mm DOUBLE PRECISION NULL,
    raw_payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS ix_weather_snapshots_lookup
    ON weather_forecast_snapshots (field_id, issued_at DESC, target_timestamp ASC);
CREATE INDEX IF NOT EXISTS ix_weather_snapshots_brin_issued
    ON weather_forecast_snapshots USING BRIN (issued_at);

ALTER TABLE sensor_readings_raw ENABLE ROW LEVEL SECURITY;
ALTER TABLE weather_observations ENABLE ROW LEVEL SECURITY;
ALTER TABLE weather_forecast_snapshots ENABLE ROW LEVEL SECURITY;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'sensor_readings_raw' AND policyname = 'own_sensor_readings_raw') THEN
        CREATE POLICY own_sensor_readings_raw ON sensor_readings_raw FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM profiles p WHERE p.id = farmer_id AND p.supabase_user_id = auth.uid()));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'weather_observations' AND policyname = 'own_weather_observations_via_field') THEN
        CREATE POLICY own_weather_observations_via_field ON weather_observations FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM fields f JOIN profiles p ON p.id = f.user_id WHERE f.id = weather_observations.field_id AND p.supabase_user_id = auth.uid()));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'weather_forecast_snapshots' AND policyname = 'own_weather_snapshots_via_field') THEN
        CREATE POLICY own_weather_snapshots_via_field ON weather_forecast_snapshots FOR ALL TO authenticated
            USING (EXISTS (SELECT 1 FROM fields f JOIN profiles p ON p.id = f.user_id WHERE f.id = weather_forecast_snapshots.field_id AND p.supabase_user_id = auth.uid()));
    END IF;
END $$;
