# ML Serving API Specification — Milestone 2

**Service:** [server.py](file:///home/r1phun73r/Documents/College-year-3/internship/services/ml-irrigation/server.py) (`127.0.0.1:8005`)  
**Go Integration:** [ml_predict.go](file:///home/r1phun73r/Documents/College-year-3/internship/infosys/api/internal/api/ml_predict.go) & [router.go](file:///home/r1phun73r/Documents/College-year-3/internship/infosys/api/internal/api/router.go)

## Endpoints (Authenticated via Bearer / `X-Internal-Token`)
- `GET /health`: Readiness, `model_loaded`, and `feature_schema_version`.
- `POST /api/v1/irrigation/predict`: Runs `build_feature_vector()`, predicts `predicted_moisture_24h_pct`, `predicted_irrigation_mm`, `predicted_timing_window`, and 6h/12h/24h/48h `horizon_water_demand`; persists record by `prediction_id`.
- `POST /api/v1/irrigation/schedule`: Executes prediction + `optimize_irrigation_schedule()`, returning both `raw_ml_prediction` and `optimized_schedule`. Also bridged by Go `POST /api/v1/irrigation/ml/schedule/:field_id` with full Supabase farmer ownership verification.
- `POST /api/v1/irrigation/forecast`: Returns multi-horizon 6h/12h/24h/48h crop water demand.
- `GET /api/v1/models/status` & `GET /api/v1/models/metrics`: Returns promoted registry metadata and full `benchmark_report.json` (also exposed via Go `GET /api/v1/ml/benchmark`).
- `GET /api/v1/irrigation/predictions/{prediction_id}`: Retrieves persisted prediction audit payload.
