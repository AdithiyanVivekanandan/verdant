-- Ensure weather_forecast_snapshots has expected_rain_mm and rain_probability_pct
ALTER TABLE weather_forecast_snapshots ADD COLUMN IF NOT EXISTS expected_rain_mm DOUBLE PRECISION;
ALTER TABLE weather_forecast_snapshots ADD COLUMN IF NOT EXISTS rain_probability_pct DOUBLE PRECISION;
