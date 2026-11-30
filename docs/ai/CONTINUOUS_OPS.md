# Continuous Operations & Model Governance — Phase 7

**Service:** [continuous_ops.go](file:///home/r1phun73r/Documents/College-year-3/internship/infosys/api/internal/services/continuous_ops.go)  
**Handlers:** [continuous_ops.go](file:///home/r1phun73r/Documents/College-year-3/internship/infosys/api/internal/api/continuous_ops.go)  
**Diagnostics UI:** [settings/diagnostics/+page.svelte](file:///home/r1phun73r/Documents/College-year-3/internship/infosys/web/src/routes/settings/diagnostics/+page.svelte)

## 1. Opt-In Consented Feedback Loop
- Controlled explicitly by `profiles.telemetry_feedback_consent` (defaults to `FALSE`, toggled via `/settings` or `PUT /api/v1/ops/consent`).
- Farmer outcome signals (`POST /api/v1/ops/feedback`) record `rating_helpful`, `outcome_status` (`improved`, `no_change`, `worsened`, `rejected`), optional post-action moisture reading, and `consented_for_retraining` guarded by explicit opt-in consent.

## 2. Live Telemetry & Prediction Drift Monitoring
- `GET /api/v1/ops/drift` computes two complementary signals:
  1. **Paired 24h Prediction Residual MAE**: Compares stored `irrigation_predictions` against subsequent actual `sensor_readings` recorded `18h–30h` later; alerts when `MAE > 7.5 pp` (`>= 5` paired observations).
  2. **Distribution Shift Z-Score**: Compares 7-day rolling mean moisture against 30-day baseline mean/std; alerts when `|Z| > 2.2`.

## 3. Knowledge Source Freshness Audits & Periodic Re-Benchmarking
- `GET /api/v1/ops/knowledge-freshness` classifies active agronomic sources into `fresh` (`<= 120d`), `aging` (`121–180d`), `stale` (`> 180d`), and `unverified`.
- `POST /api/v1/ops/audit-run` snapshots drift, knowledge freshness, and consented feedback counts into `model_ops_audits` alongside `GET /api/v1/ml/benchmark`.
