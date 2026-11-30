# Feature Engineering Specification (`v2.0`)

**Single Source of Truth:** [features.py](file:///home/r1phun73r/Documents/College-year-3/internship/services/ml-irrigation/features.py)

Both offline model training ([train_benchmark.py](file:///home/r1phun73r/Documents/College-year-3/internship/services/ml-irrigation/train_benchmark.py)) and online ASGI inference ([server.py](file:///home/r1phun73r/Documents/College-year-3/internship/services/ml-irrigation/server.py)) call `build_feature_vector()` using identical `FEATURE_COLUMNS` (`35` features) and identical crop/soil encoding lookup tables, eliminating training-serving skew.

## Feature Groups (`35` Numeric Inputs)
1. **Soil Moisture Intelligence (10)**: `moisture_now`, `normalized_moisture = (m - pwp)/(fc - pwp)`, `delta_1h`, `delta_3h`, `delta_6h`, `delta_12h`, `delta_24h`, `std_6h`, `mean_24h_rel`, `deficit_to_fc`.
2. **Weather & Evapotranspiration (10)**: `weather_temp_c`, `weather_humidity_pct`, `vpd_kpa` (Tetens saturation deficit), `rain_past_24h_mm`, `rain_past_72h_mm`, `rain_forecast_6h_mm`, `rain_forecast_24h_mm`, `rain_forecast_48h_mm`, `et0_24h_mm` (Hargreaves-Samani proxy), `temp_mean_24h_c`.
3. **Crop & Soil Hydraulics (7)**: `crop_code`, `growth_stage_code`, `soil_type_code`, stage crop coefficient `kc`, `root_depth_m`, `pwp_pct`, `fc_pct`.
4. **Historical Water Delivery (4)**: `irr_min_past_1h`, `irr_min_past_4h`, `irr_min_past_24h`, `hours_since_irr`.
5. **Cyclical Time Encoding (4)**: `hour_sin`, `hour_cos`, `doy_sin`, `doy_cos`.
