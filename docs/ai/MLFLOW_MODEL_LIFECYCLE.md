# Model Registry & Lifecycle Tracking

**Registry Module:** [registry.py](file:///home/r1phun73r/Documents/College-year-3/internship/services/ml-irrigation/registry.py)  
**Stores:** `services/ml-irrigation/registry/registry.db` (SQLite) + `services/ml-irrigation/registry/registry.json`

## Tracked Lineage Per Training Run
Each model run logs:
- `run_id`, `model_name`, `model_family`, `version` (`2.0.0`)
- `stage`: `staging` → `production` → `archived`
- `dataset_hash` (`6f6a6ad000fa8299`), `feature_schema_version` (`v2.0`)
- Full observed metrics JSON (`moisture_mae_pp`, `irrigation_mae_mm`, `r2`, timing accuracy/F1, latency, artifact size)
- Artifact path under `services/ml-irrigation/artifacts/`

## Promotion & Rollback
Promoting a candidate via `ModelRegistry.promote(run_id, "production")` automatically archives the prior `production` run for that model name so rollback to any previous checkpoint takes a single `promote(previous_run_id, "production")` call and server reload.
