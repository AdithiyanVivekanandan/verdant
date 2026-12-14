-- Normalize databases originally initialized by FastAPI to the Supabase column names.
-- Existing Supabase tables already have crop_name, issued_at, horizon_hours and target_timestamp.
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT FROM pg_attribute
        WHERE attrelid = 'crop_cycles'::regclass AND attname = 'crop_name' AND NOT attisdropped
    ) THEN
        ALTER TABLE crop_cycles RENAME COLUMN crop_type TO crop_name;
    END IF;

    IF NOT EXISTS (
        SELECT FROM pg_attribute
        WHERE attrelid = 'weather_forecast_snapshots'::regclass AND attname = 'issued_at' AND NOT attisdropped
    ) THEN
        ALTER TABLE weather_forecast_snapshots RENAME COLUMN fetched_at TO issued_at;
        ALTER TABLE weather_forecast_snapshots
            ADD COLUMN IF NOT EXISTS horizon_hours INTEGER,
            ADD COLUMN IF NOT EXISTS target_timestamp TIMESTAMPTZ;

        UPDATE weather_forecast_snapshots
        SET horizon_hours = COALESCE(horizon_hours, forecast_horizon_hours),
            target_timestamp = COALESCE(target_timestamp, issued_at + make_interval(hours => forecast_horizon_hours))
        WHERE forecast_horizon_hours IS NOT NULL AND (horizon_hours IS NULL OR target_timestamp IS NULL);
    END IF;
END
$$;
