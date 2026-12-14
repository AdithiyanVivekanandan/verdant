# Verdant dynamic data integration

## Deployment

Rebuilt and restarted FastAPI, Next.js, and irrigation ML in the existing Docker Compose project on December 8, 2026. TimescaleDB retained its running container and volume. The API connected to configured Supabase PostgreSQL and applied migrations `008_crop_cycle_estimate_inputs.sql`, `009_vision_diagnosis_severity.sql`, `010_forecast_snapshot_horizon.sql`, and `011_vision_confidence_nullable.sql`. All four services reached healthy. The running ML service reported `model_loaded=true`. The configured OpenWeather observation request returned 200 with temperature and humidity.

Authenticated mutations ran with the same images in an isolated Compose-network fixture database. No existing farmer's records were used for mutation testing.

## Source ownership and status

API paths below use the `/api/v1` prefix.

| Feature | Source path and endpoint | Authoritative record | Status |
| --- | --- | --- | --- |
| Field CRUD and selection | `fields_sensors.py` and `app/fields`, `GET/POST /fields/` | `fields`, related owner profile | VERIFIED for list and create. Edits and deletes retain existing routes |
| Crop cycle and crop estimates | `full_parity.py`, `farm_evidence.py`, `CropCycleCard.tsx`, `/fields/{id}/crop-cycles` and `/{cycle_id}/estimate` | `crop_cycles`, `fields.area_acres` | VERIFIED for persisted create and estimate updates. Historical actuals and accounting inputs are MISSING |
| Dashboard and Daily Brief | `dashboard_weather.py`, `brief_decision_copilot.py`, `app/page.tsx`, `GET /dashboard/summary`, `/dashboard/fields`, `/brief/today` | `fields`, `sensor_readings`, `soil_analyses`, `crop_cycles`, `weather_records`, `vision_diagnoses` | VERIFIED for latest readings, missing values, field chart, and scopes. Legacy provenance is PARTIAL |
| Telemetry | `fields_sensors.py`, `timescale.py`, `POST /sensors/ingest`, `GET /weather/history/{id}` | Primary `sensor_readings` and Timescale `sensor_telemetry` mirror, `timescale_outbox` for failed writes | VERIFIED write and mirror. Partial source telemetry can leave a chart gap |
| Weather | `dashboard_weather.py`, `weather_context.py`, `app/weather/page.tsx`, `GET /weather/current/{id}`, `/forecast/{id}`, `/history/{id}` | OpenWeather or Tomorrow.io, `weather_records`, `weather_forecast_snapshots` | VERIFIED for OpenWeather observation connectivity, scoped history, and range queries. Tomorrow.io and continuous weather refresh are UNVERIFIED |
| Irrigation guidance and planning | `irrigation_guidance.py`, `irrigation_analytics_ml.py`, `full_parity.py`, `GET /guidance/{id}`, `GET /irrigation/schedule/today`, `POST /irrigation/ml/schedule/{id}` | Actual weather, validated sensor readings, crop/soil targets, `irrigation_schedules`, optimizer | VERIFIED for explicit ML optimizer response. Daily schedule acceptance, concurrency, and the device path are PARTIAL |
| Irrigation history | `irrigation_analytics_ml.py`, `farm_evidence.py`, `GET/POST /irrigation/events`, report summary | `irrigation_events` with owner, time, and recorded volume | VERIFIED for writing a volume and refreshing selected-field totals |
| Field and farm alerts | `alert_engine.py`, `notifications.py`, `GET /alerts`, `POST /fields/{id}/alerts/evaluate`, `/alerts/evaluate-farm` | `field_alert_configs`, `alert_events`, validated telemetry and forecast snapshots | VERIFIED in PostgreSQL for threshold override, hysteresis, cooldown, resolution, sensor failure, and forecast changes. ML with no calibrated confidence is gated |
| Reports and file export | `reports.py`, `field_reports.py`, `app/reports/page.tsx`, `GET /reports/summary`, `/reports/farm/export`, `/reports/fields/{id}/export` | Owner-scoped sensor, lab, weather, irrigation, alert, crop, and prediction records | VERIFIED in the browser and by reading generated files. Export record-detail caps remain disclosed |
| Notifications and supervisor dashboard | `notification_orchestrator.py`, `notification_worker.py`, `notifications.py`, `/notifications`, `/supervisor/notification-summary` | Preferences, subscriptions, assignments, jobs, attempts and delivery events | PARTIAL. Local queue and routing exercised. Browser supervisor flow and provider delivery remain unverified |
| Plant pathology and motor control | `full_parity.py`, `services/vision/analyze.py`, `/vision/diagnose-upload`, `/fields/{id}/motor-command` | Vision inference artifact or controller acknowledgment and flow meter | VERIFIED classifier execution and owned diagnosis persistence with a controlled image. Accuracy on real field photos is UNVERIFIED. Controller integration is MISSING |

The weather-history chart endpoint takes a scope-specific field ID and hours. The report comparison uses a farm or field scope and UTC timestamps. The browser check selected the second field, read 350 L, wrote another 55 L, refreshed the same selection, and read 405 L. The Farm Copilot starts at the entire farm and can switch to a specific database field ID.

## Related reports

- [Hardcoded content audit](HARDCODED_CONTENT_AUDIT.md)
- [Chatbot evidence and financial calculations](CHATBOT_DATA_INTEGRATION_REPORT.md)
- [ML verification](ML_INTEGRATION_VERIFICATION.md)
- [Email provider failover](../m3/EMAIL_PROVIDER_FAILOVER_REPORT.md)
- [Security and authorization audit](SECURITY_AND_AUTHORIZATION_AUDIT.md)
- [Regression and deployment evidence](FULL_REGRESSION_TEST_REPORT.md)
