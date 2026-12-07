# M2 Final Production Validation Report — ML Irrigation Scheduling Engine

**Milestone Status:** `COMPLETE` (with `PersistenceBaseline` intentionally retained as promoted moisture forecaster per baseline gate).

## Requirement Matrix

| Requirement | Status | Evidence / Component |
|---|---|---|
| End-to-end prediction & schedule pipeline | **COMPLETE** | [full_parity.py](file:///home/r1phun73r/Documents/College-year-3/internship/infosys/backend/app/api/v1/endpoints/full_parity.py) (`ml_schedule_field`) → `ml-irrigation:8005` → `optimize_irrigation_schedule` → API response. |
| No raw ML bypass of deterministic optimiser | **COMPLETE** | Verified `POST /api/v1/irrigation/ml/schedule/1` returns `optimized_schedule` with `constraints_applied: ["farm_budget_cap"]`, `budget_capped: true`, `recommended_irrigation_mm: 1.16`, `recommended_litres: 15000.0`, `duration_minutes: 90.5`. |
| Live field weather connected (no hardcoded defaults) | **COMPLETE** | [weather_context.py](file:///home/r1phun73r/Documents/College-year-3/internship/infosys/backend/app/services/weather_context.py) feeds `temperature_c`, `humidity_pct`, `wind_speed_ms`, `rainfall_24h_mm`, and `freshness` into predictions & scheduling. |
| Model-serving status via HTTP (no fragile path) | **COMPLETE** | `GET /api/v1/ml/models/status` queries `ml-irrigation:8005` over HTTP (`service_ready: true, model_name: "GradientBoosting", feature_schema_version: "v2.0", feature_count: 35`). |
| Separate 3-task evaluation & persistence gate | **COMPLETE** | [train_benchmark.py](file:///home/r1phun73r/Documents/College-year-3/internship/services/ml-irrigation/train_benchmark.py) evaluates moisture (`PersistenceBaseline` `3.067` MAE vs `GradientBoosting` residual-delta `3.159` MAE → `PersistenceBaseline` kept promoted), irrigation demand (`GradientBoosting` `0.331` mm MAE, `R²=0.9068` promoted), timing (`RandomForestClassifier` `90.95%` acc promoted). |
| Real MLflow experiment tracking & persistence | **COMPLETE** | `mlflow-skinny 3.18.0` backed by `sqlite:///services/ml-irrigation/registry/mlflow.db` (`1016 KB`); verified `verdant-m2-irrigation` has `6` persisted runs (`mlflow_production_run_id: 3413de3834cc45a88af7709186303073`). |
| Optimiser safety & ML unit tests | **COMPLETE** | `services/ml-irrigation/test_ml_irrigation.py` — **3/3 PASSED** (`2.91s`). |

## Investigation: 15,000 L Recommendation on Field 1
- **Inputs traced**: `Field 1 (North Tomato Field)`, `area_acres = 3.2` (`12,949.94 m²`), `crop = Tomato`, `growth_stage = Vegetative`, `weather = 30.8°C, 30.0% RH, 0.0 mm rain (fresh)`, `ml_predicted_irrigation_mm = 23.09 mm` (`~299,014 L` uncapped), `daily_water_budget_litres = 15,000.0 L`, `effective_flow_lpm = 165.8 L/min`.
- **Conclusion**: **Physically and agronomically plausible**. The deterministic optimiser capped the high uncapped ML demand at the farmer's `15,000 L` daily budget (`budget_capped: true`, `1.16 mm` depth, `90.5 min` runtime). During validation we fixed a mapping bug in `full_parity.py` where top-level `recommended_irrigation_mm` read `0.0` instead of `1.16`; this is now fixed and verified.
