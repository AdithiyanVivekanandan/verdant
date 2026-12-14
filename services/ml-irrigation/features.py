"""Shared versioned feature engineering for Verdant multi-input irrigation prediction.

Single source of truth imported by BOTH offline training/benchmarking and live API serving
to eliminate training-serving skew across all 4 input categories:
  1. Soil Moisture & Sensor Intelligence
  2. Point-in-Time Weather Forecast Snapshots
  3. Crop Growth Stage & Soil Hydraulic Parameters
  4. Historical Irrigation Usage
"""
from __future__ import annotations

import math
from typing import Any

import numpy as np

FEATURE_SCHEMA_VERSION = "v2.0"

CROP_PARAMS: dict[str, dict[str, Any]] = {
    "rice": {"code": 1, "kc": {"initial": 1.05, "vegetative": 1.15, "flowering": 1.20, "harvest": 0.90}, "root_depth_m": 0.35, "pwp": 35.0, "fc": 80.0},
    "paddy": {"code": 1, "kc": {"initial": 1.05, "vegetative": 1.15, "flowering": 1.20, "harvest": 0.90}, "root_depth_m": 0.35, "pwp": 35.0, "fc": 80.0},
    "tomato": {"code": 2, "kc": {"initial": 0.60, "vegetative": 0.90, "flowering": 1.15, "harvest": 0.85}, "root_depth_m": 0.60, "pwp": 22.0, "fc": 62.0},
    "tomato_open_field": {"code": 2, "kc": {"initial": 0.60, "vegetative": 0.90, "flowering": 1.15, "harvest": 0.85}, "root_depth_m": 0.60, "pwp": 20.0, "fc": 60.0},
    "tomato_pots": {"code": 3, "kc": {"initial": 0.65, "vegetative": 0.95, "flowering": 1.15, "harvest": 0.85}, "root_depth_m": 0.30, "pwp": 30.0, "fc": 80.0},
    "zucchini": {"code": 4, "kc": {"initial": 0.50, "vegetative": 0.80, "flowering": 0.95, "harvest": 0.75}, "root_depth_m": 0.50, "pwp": 40.0, "fc": 90.0},
    "blueberry": {"code": 5, "kc": {"initial": 0.55, "vegetative": 0.85, "flowering": 1.05, "harvest": 0.80}, "root_depth_m": 0.45, "pwp": 35.0, "fc": 90.0},
    "cotton": {"code": 6, "kc": {"initial": 0.35, "vegetative": 0.75, "flowering": 1.15, "harvest": 0.65}, "root_depth_m": 1.00, "pwp": 18.0, "fc": 54.0},
    "sugarcane": {"code": 7, "kc": {"initial": 0.45, "vegetative": 0.85, "flowering": 1.25, "harvest": 0.75}, "root_depth_m": 1.10, "pwp": 25.0, "fc": 65.0},
    "maize": {"code": 8, "kc": {"initial": 0.40, "vegetative": 0.85, "flowering": 1.20, "harvest": 0.60}, "root_depth_m": 0.80, "pwp": 20.0, "fc": 58.0},
    "wheat": {"code": 9, "kc": {"initial": 0.40, "vegetative": 0.85, "flowering": 1.15, "harvest": 0.40}, "root_depth_m": 0.85, "pwp": 18.0, "fc": 55.0},
    "banana": {"code": 10, "kc": {"initial": 0.55, "vegetative": 0.95, "flowering": 1.15, "harvest": 1.00}, "root_depth_m": 0.65, "pwp": 30.0, "fc": 72.0},
    "groundnut": {"code": 11, "kc": {"initial": 0.40, "vegetative": 0.75, "flowering": 1.15, "harvest": 0.60}, "root_depth_m": 0.60, "pwp": 18.0, "fc": 52.0},
}

SOIL_CODES: dict[str, int] = {
    "sandy": 1,
    "sandy loam": 2,
    "loamy": 3,
    "loam": 3,
    "red loam": 4,
    "clay loam": 5,
    "clay": 6,
    "black cotton": 7,
    "alluvial": 8,
}

STAGE_CODES: dict[str, int] = {
    "initial": 1,
    "seedling": 1,
    "vegetative": 2,
    "flowering": 3,
    "fruiting": 3,
    "maturity": 4,
    "harvest": 4,
}

FEATURE_COLUMNS: list[str] = [
    # 1. Soil Moisture Intelligence
    "moisture_now",
    "normalized_moisture",
    "delta_1h",
    "delta_3h",
    "delta_6h",
    "delta_12h",
    "delta_24h",
    "std_6h",
    "mean_24h_rel",
    "deficit_to_fc",
    # 2. Weather & ET0 Forecast Snapshots
    "weather_temp_c",
    "weather_humidity_pct",
    "vpd_kpa",
    "rain_past_24h_mm",
    "rain_past_72h_mm",
    "rain_forecast_6h_mm",
    "rain_forecast_24h_mm",
    "rain_forecast_48h_mm",
    "et0_24h_mm",
    "temp_mean_24h_c",
    # 3. Crop Growth Stage & Hydraulics
    "crop_code",
    "growth_stage_code",
    "soil_type_code",
    "kc",
    "root_depth_m",
    "pwp_pct",
    "fc_pct",
    # 4. Historical Irrigation Usage
    "irr_min_past_1h",
    "irr_min_past_4h",
    "irr_min_past_24h",
    "hours_since_irr",
    # 5. Cyclical Time
    "hour_sin",
    "hour_cos",
    "doy_sin",
    "doy_cos",
]


def compute_vpd_kpa(temp_c: float, rh_pct: float) -> float:
    """Tetens equation for saturation vapour pressure deficit (kPa)."""
    rh = max(5.0, min(100.0, float(rh_pct)))
    es = 0.6108 * math.exp((17.27 * float(temp_c)) / (float(temp_c) + 237.3))
    return round(max(0.0, es * (1.0 - rh / 100.0)), 4)


def estimate_hargreaves_et0(temp_c: float, rh_pct: float, temp_span: float = 8.5) -> float:
    """Approximate daily reference evapotranspiration ET0 (mm/day)."""
    tmin = float(temp_c) - temp_span * 0.5
    tmax = float(temp_c) + temp_span * 0.5
    ra_proxy = 15.2  # Tropical / subtropical growing season extraterrestrial radiation proxy (mm/day eq)
    et0 = 0.0023 * (float(temp_c) + 17.8) * math.sqrt(max(1.0, tmax - tmin)) * ra_proxy
    hum_adj = 1.0 - 0.18 * max(0.0, (float(rh_pct) - 65.0) / 35.0)
    return round(max(1.0, min(10.5, et0 * hum_adj)), 3)


def resolve_crop_stage(crop: str, stage: str, soil_type: str = "loamy") -> dict[str, Any]:
    c_key = (crop or "tomato").strip().lower()
    spec = CROP_PARAMS.get(c_key, CROP_PARAMS["tomato"])
    s_raw = (stage or "vegetative").strip().lower()
    if "flower" in s_raw or "fruit" in s_raw or "pod" in s_raw or "tiller" in s_raw:
        s_key = "flowering"
    elif "harvest" in s_raw or "matur" in s_raw or "ripen" in s_raw:
        s_key = "harvest"
    elif "seed" in s_raw or "init" in s_raw or "germ" in s_raw:
        s_key = "initial"
    else:
        s_key = "vegetative"
    soil_code = SOIL_CODES.get((soil_type or "loamy").strip().lower(), 3)
    return {
        "crop_code": spec["code"],
        "growth_stage_code": STAGE_CODES[s_key],
        "soil_type_code": soil_code,
        "kc": spec["kc"][s_key],
        "root_depth_m": spec["root_depth_m"],
        "pwp_pct": spec["pwp"],
        "fc_pct": spec["fc"],
    }


def build_feature_vector(payload: dict[str, Any], *, impute_missing: bool = False) -> np.ndarray:
    """Build exact 1D numpy float32 feature array matching FEATURE_COLUMNS."""
    crop_meta = resolve_crop_stage(
        str(payload.get("crop_type", "tomato")),
        str(payload.get("growth_stage", "vegetative")),
        str(payload.get("soil_type", "loamy")),
    )
    pwp = float(payload.get("pwp_pct") or crop_meta["pwp_pct"])
    fc = float(payload.get("fc_pct") or crop_meta["fc_pct"])
    span = max(5.0, fc - pwp)
    m_now = float(payload.get("moisture_now", 40.0))
    norm_m = (m_now - pwp) / span
    temp = float(payload.get("weather_temp_c", 28.0))
    hum = float(payload.get("weather_humidity_pct", 62.0))
    vpd = float(payload.get("vpd_kpa") or compute_vpd_kpa(temp, hum))
    et0 = float(payload.get("et0_24h_mm") or estimate_hargreaves_et0(temp, hum))
    hour = float(payload.get("hour_of_day", 9.0))
    doy = float(payload.get("day_of_year", 200.0))

    def history_value(key: str, legacy_default: float) -> float:
        value = payload.get(key)
        if value is None:
            return float("nan") if impute_missing else legacy_default
        return float(value)

    vals = [
        m_now,
        norm_m,
        history_value("delta_1h", 0.0),
        history_value("delta_3h", 0.0),
        history_value("delta_6h", 0.0),
        history_value("delta_12h", 0.0),
        history_value("delta_24h", 0.0),
        history_value("std_6h", 0.01),
        history_value("mean_24h_rel", 0.0),
        max(0.0, fc - m_now),
        temp,
        hum,
        vpd,
        history_value("rain_past_24h_mm", 0.0),
        history_value("rain_past_72h_mm", 0.0),
        history_value("rain_forecast_6h_mm", 0.0),
        float(payload.get("rain_forecast_24h_mm", 0.0)),
        history_value("rain_forecast_48h_mm", 0.0),
        et0,
        history_value("temp_mean_24h_c", temp),
        float(crop_meta["crop_code"]),
        float(crop_meta["growth_stage_code"]),
        float(crop_meta["soil_type_code"]),
        float(crop_meta["kc"]),
        float(crop_meta["root_depth_m"]),
        pwp,
        fc,
        history_value("irr_min_past_1h", 0.0),
        history_value("irr_min_past_4h", 0.0),
        history_value("irr_min_past_24h", 0.0),
        history_value("hours_since_irr", 24.0),
        math.sin(2.0 * math.pi * hour / 24.0),
        math.cos(2.0 * math.pi * hour / 24.0),
        math.sin(2.0 * math.pi * doy / 365.0),
        math.cos(2.0 * math.pi * doy / 365.0),
    ]
    return np.asarray(vals, dtype=np.float32)
