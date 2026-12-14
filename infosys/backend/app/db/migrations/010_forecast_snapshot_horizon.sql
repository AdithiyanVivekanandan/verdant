-- Older daily/first-interval snapshots had no reliable rolling horizon.
ALTER TABLE weather_forecast_snapshots ADD COLUMN IF NOT EXISTS forecast_horizon_hours INTEGER;
