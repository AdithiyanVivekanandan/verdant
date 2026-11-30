# Irrigation Schedule Optimizer Specification

**Implementation:** [optimizer.py](file:///home/r1phun73r/Documents/College-year-3/internship/services/ml-irrigation/optimizer.py)

## Separation of Raw ML vs. Final Schedule Recommendation
Raw model estimates (`ml_predicted_moisture_24h`, `ml_predicted_irrigation_mm`) are never overwritten. The optimizer returns an explicit `OptimizerDecision` preserving raw estimates alongside `recommended_irrigation_mm`, `recommended_litres`, `duration_minutes`, `recommended_window`, `reason_codes`, and `constraints_applied`.

## Enforced Deterministic Rules
1. **Stale / Missing Sensor Guardrail**: Missing moisture or age `> 48 h` yields `action = "verify_soil_reading"`, `0 L` scheduled.
2. **Excess Moisture Lockout**: Soil moisture `>= target_high_pct` yields `action = "no_irrigation"`.
3. **Rainfall Deferral**: `rain_forecast_24h_mm >= 5.0 mm` (unless below `target_low_pct - urgent_rain_override_margin`) yields `action = "defer_rain"`.
4. **Evaporation Window Shift**: Midday (`11:00–15:59`) requests shift to `evening_17_19` unless critical wilting stress requires `immediate`.
5. **Minimum Effective Dose Floor & Daily Budget Cap**: Requests `< 2.0 mm` return `no_irrigation`; volumes exceeding `daily_water_budget_litres` cap cleanly (`budget_capped = true`) and compute `duration_minutes = recommended_litres / flow_rate_lpm` when `flow_rate_lpm` is known.
