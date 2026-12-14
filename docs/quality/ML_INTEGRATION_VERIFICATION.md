# ML integration verification

## Irrigation

The Compose ML service loads the production registry entry from `services/ml-irrigation/registry/registry.json` on a cold image. The live run served **VerdantIrrigationEnsemble 2.1.0**, registry run `8b716a0e-3a2`, feature schema `v2.0`. The entry points to the GradientBoosting bundle. `ml_alert_bridge.py` maps that registry run to recorded MLflow run `3413de3834cc45a88af7709186303073`. The model bundle and local run metadata are present. A live MLflow tracking server and remote alias promotion were not exercised.

| Layer | Code and data | Verification |
| --- | --- | --- |
| Field features | `ml_alert_bridge.field_inference_inputs` uses `sensor_readings`, `weather_records`, recent `weather_forecast_snapshots`, `crop_cycles`, `fields`, and `irrigation_events` | VERIFIED from controlled records. Core moisture, actual temperature and humidity, and fresh forecast rainfall are required. Trained imputation handles optional missing history and is disclosed |
| Serving | `services/ml-irrigation/server.py`, `/api/v1/irrigation/predict`, `/forecast`, `/schedule` | VERIFIED actual artifact inference. Changing inputs produced 50.68% and 50.10% predicted moisture in two runs |
| Field forecast | FastAPI `GET /api/v1/irrigation/predictions/{field_id}`, `irrigation_predictions` | VERIFIED persisted a 24-hour record, with actual model/version, null confidence, registry reference, and input provenance |
| Optimizer | FastAPI `POST /api/v1/irrigation/ml/schedule/{field_id}`, then `optimizer.py` in the ML service | VERIFIED the response included an optimizer decision distinct from raw inference and honored the fixture water budget cap |
| Eligibility | `registered_inference_model`, `validate_prediction_for_alerts` | VERIFIED supported fixture tomato and rejected fixture rice. Catalog covers tomato, tomato field/pots, zucchini, and blueberry. Moisture forecasts lack calibrated per-prediction confidence and are ineligible for alert promotion without that evidence |
| Optional horizons | Auxiliary bundle in `services/ml-irrigation/artifacts` | PARTIAL. Service can return trained 6/12/24/48-hour irrigation demand when that artifact loads. The tested FastAPI field prediction persisted the 24-hour moisture horizon |
| Vision | `Dockerfile.api`, `services/vision/analyze.py`, `plant_pathology_model.pt`, API `POST /api/v1/vision/diagnose-upload`, and `vision_diagnoses` | VERIFIED on CPU with the 22-class checkpoint and a controlled upload. The model ran, and the fixture's morphology assessment was labeled separately with null model confidence and persisted. Invalid image returned 422. Accuracy on real field photos remains UNVERIFIED |

Historical prediction rows may predate the approved artifact and input gates. The catalog records that the promoted moisture forecast did not beat persistence MAE on the documented benchmark. Alert evaluation uses deterministic sensor and weather evidence when the ML gate cannot establish eligibility.

CPU inference uses the matched PyTorch 2.12.0 and TorchVision 0.27.0 wheels. The checkpoint is loaded as weights and packaged metadata without fetching pretrained weights at request time. [PyTorch CPU package instructions](https://pytorch.org/get-started/previous-versions/)
