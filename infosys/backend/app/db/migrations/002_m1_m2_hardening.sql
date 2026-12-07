-- Verdant M1/M2 Hardening Migration
-- Adds device API key hash for sensor authentication and durable TimescaleDB sync outbox.

ALTER TABLE sensors ADD COLUMN IF NOT EXISTS device_api_key_hash VARCHAR(128);

ALTER TABLE irrigation_predictions ADD COLUMN IF NOT EXISTS target_time TIMESTAMPTZ;
ALTER TABLE irrigation_predictions ADD COLUMN IF NOT EXISTS current_moisture DOUBLE PRECISION;
ALTER TABLE irrigation_predictions ADD COLUMN IF NOT EXISTS predicted_moisture DOUBLE PRECISION;
ALTER TABLE irrigation_predictions ADD COLUMN IF NOT EXISTS moisture_trend DOUBLE PRECISION;
ALTER TABLE irrigation_predictions ADD COLUMN IF NOT EXISTS irrigation_requirement_mm DOUBLE PRECISION;
ALTER TABLE irrigation_predictions ADD COLUMN IF NOT EXISTS estimated_volume_litres DOUBLE PRECISION;
ALTER TABLE irrigation_predictions ADD COLUMN IF NOT EXISTS status VARCHAR(32) DEFAULT 'ok';
ALTER TABLE irrigation_predictions ADD COLUMN IF NOT EXISTS data_freshness VARCHAR(32) DEFAULT 'fresh';
ALTER TABLE irrigation_predictions ADD COLUMN IF NOT EXISTS input_refs JSONB DEFAULT '{}'::jsonb;
ALTER TABLE irrigation_predictions ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ DEFAULT NOW();

ALTER TABLE weather_forecast_snapshots ADD COLUMN IF NOT EXISTS expected_rain_mm DOUBLE PRECISION;
ALTER TABLE weather_forecast_snapshots ADD COLUMN IF NOT EXISTS rain_probability_pct DOUBLE PRECISION;

CREATE TABLE IF NOT EXISTS timescale_outbox (
    id SERIAL PRIMARY KEY,
    event_id VARCHAR(96) NOT NULL UNIQUE,
    field_id INTEGER NOT NULL REFERENCES fields(id) ON DELETE CASCADE,
    sensor_id INTEGER REFERENCES sensors(id) ON DELETE SET NULL,
    moisture_percentage DOUBLE PRECISION NOT NULL,
    soil_temperature DOUBLE PRECISION,
    recorded_at TIMESTAMPTZ NOT NULL,
    source VARCHAR(32) NOT NULL DEFAULT 'rest',
    status VARCHAR(24) NOT NULL DEFAULT 'pending',
    attempt_count INTEGER NOT NULL DEFAULT 0,
    last_error TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    synced_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS ix_timescale_outbox_status ON timescale_outbox(status, created_at);
