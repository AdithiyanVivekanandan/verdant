# Dataset Specification — Verdant Milestone 2

**Module:** [dataset.py](file:///home/r1phun73r/Documents/College-year-3/internship/services/ml-irrigation/dataset.py)  
**Feature Schema Version:** `v2.0` · **Dataset Hash:** `6f6a6ad000fa8299`

## 1. Unified 4-Input Data Architecture
| Category | Source | Fields | Leakage Controls |
| :--- | :--- | :--- | :--- |
| **Soil Moisture Intelligence** | Adamo et al. field trial (`dataset_zone_1..5.csv`, DOI `10.17632/c837v6p8ph.2`) & Verdant `sensor_readings` | `moisture_now`, `normalized_moisture`, 1h/3h/6h/12h/24h deltas, rolling 6h std, 24h relative mean, `deficit_to_fc` | Strictly causal rolling/lag windows over `recorded_at <= t` |
| **Weather Forecast Snapshots** | `weather_forecast_snapshots`, OpenWeatherMap, Tomorrow.io, Open-Meteo | `weather_temp_c`, `weather_humidity_pct`, `vpd_kpa`, past 24h/72h rain, 6h/24h/48h forecast rain, `et0_24h_mm`, `temp_mean_24h_c` | Production joins enforce `issued_at <= decision_timestamp`; zero future observed weather used |
| **Crop Growth Stage & Hydraulics** | Verdant agronomic crop table (`CROP_PARAMS`, `SOIL_CODES`, `STAGE_CODES`) | `crop_code`, `growth_stage_code`, `soil_type_code`, `kc`, `root_depth_m`, `pwp_pct`, `fc_pct` | Stage-indexed `Kc` mapped deterministically |
| **Historical Irrigation Usage** | `irrigation_events` & actuator valve logs | `irr_min_past_1h`, `irr_min_past_4h`, `irr_min_past_24h`, `hours_since_irr` | Causal actuator history up to timestamp `t` |

## 2. Dataset Provenance & Separation
- Every row carries explicit `data_origin` (`field_trial_adamo` vs `synthetic_calibration`). Synthetic validation fixtures are never mixed into test evaluation splits.
- Total active aligned samples across 5 agricultural zones (`tomato_open_field`, `tomato_pots`, `zucchini`, `blueberry`): **13,815 samples** (`9,673` chronological train, `3,836` test after strict **24-hour purge gap** enforced by `verify_chronological_no_leakage()`).

## 3. Multi-Output Targets
- **Target A**: `target_moisture_24h` (and 6h, 12h, 48h moisture horizons).
- **Target B**: `target_irrigation_mm` (replenishment requirement bounded to `[0, 45] mm`).
- **Target C**: `target_timing_window` (`immediate`, `morning_window`, `evening_window`, `defer_rain`, `no_irrigation`).
- **Target D**: Multi-horizon water demand (`demand_6h_mm`, `demand_12h_mm`, `demand_24h_mm`, `demand_48h_mm`).
