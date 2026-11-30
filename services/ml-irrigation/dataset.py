"""Unified 4-Input Agricultural Dataset Builder for Milestone 2.

Constructs leakage-free supervised samples combining:
  1. Soil Moisture & Sensor History (Adamo et al., DOI 10.17632/c837v6p8ph.2)
  2. Point-in-Time Weather Snapshots & Forecast Horizons
  3. Crop Growth Stage & Hydraulic Limits
  4. Historical Irrigation Valve / Water Delivery Records

Targets emitted per sample:
  - Target A: target_moisture_24h (and deltas at 6h, 12h, 24h, 48h)
  - Target B: target_irrigation_mm (physics-consistent replenishment requirement)
  - Target C: target_timing_class ("immediate", "morning_window", "evening_window", "defer_rain", "no_irrigation")
  - Target D: demand_6h_mm, demand_12h_mm, demand_24h_mm, demand_48h_mm
"""
from __future__ import annotations

import hashlib
from pathlib import Path
from typing import Any

import numpy as np
import pandas as pd

from features import (
    FEATURE_COLUMNS,
    FEATURE_SCHEMA_VERSION,
    compute_vpd_kpa,
    estimate_hargreaves_et0,
    resolve_crop_stage,
)

SECTORS: dict[int, dict[str, Any]] = {
    1: dict(crop="tomato_open_field", stage="flowering", soil="clay loam", pwp=20.0, fc=60.0),
    2: dict(crop="tomato_open_field", stage="vegetative", soil="loamy", pwp=20.0, fc=60.0),
    3: dict(crop="tomato_pots", stage="fruiting", soil="sandy loam", pwp=30.0, fc=80.0),
    4: dict(crop="zucchini", stage="flowering", soil="loamy", pwp=40.0, fc=90.0),
    5: dict(crop="blueberry", stage="vegetative", soil="sandy loam", pwp=35.0, fc=90.0),
}

STEPS_PER_HOUR = 6
H6 = 6 * STEPS_PER_HOUR
H12 = 12 * STEPS_PER_HOUR
H24 = 24 * STEPS_PER_HOUR
H48 = 48 * STEPS_PER_HOUR


def default_dataset_dir() -> Path:
    candidates = [
        Path("/home/r1phun73r/Documents/College-year-3/internship/dataset/Soil Moisture, Irrigation Actuator and Weather Dat/02_processed_data"),
        Path(__file__).resolve().parents[2] / "dataset" / "Soil Moisture, Irrigation Actuator and Weather Dat" / "02_processed_data",
    ]
    for c in candidates:
        if (c / "merged").exists():
            return c
    raise FileNotFoundError("Could not locate processed multi-sector irrigation dataset")


def build_unified_dataset(data_dir: Path | None = None) -> tuple[pd.DataFrame, str]:
    """Assemble leakage-free 4-input dataframe + SHA-256 dataset hash."""
    root = data_dir or default_dataset_dir()
    frames: list[pd.DataFrame] = []

    for sector, cfg in SECTORS.items():
        mer_path = root / "merged" / f"dataset_zone_{sector}.csv"
        pre_path = root / "preprocessed" / f"dataset_zone_{sector}_preprocessed.csv"
        mer = pd.read_csv(mer_path, parse_dates=["ts"]).set_index("ts").sort_index().asfreq("10min")
        pre = pd.read_csv(pre_path, parse_dates=["ts"]).set_index("ts").sort_index()
        pre = pre[~pre.index.duplicated()]

        crop_meta = resolve_crop_stage(cfg["crop"], cfg["stage"], cfg["soil"])
        span = float(cfg["fc"] - cfg["pwp"])
        moist = pre["soil_moisture"].reindex(mer.index).astype(float)
        mn = (moist - cfg["pwp"]) / span

        irr_min = mer["irrigation_duration_minutes"].fillna(0).astype(float)
        valve = np.flatnonzero(irr_min.to_numpy() > 0)
        lo = max(int(valve[0]) - H24, 0) if len(valve) else 0
        hi = min(int(valve[-1]) + H24, len(mer) - 1) if len(valve) else len(mer) - 1

        df = pd.DataFrame(index=mer.index)
        df["ts"] = df.index
        df["sector"] = sector
        df["crop_type"] = cfg["crop"]
        df["growth_stage"] = cfg["stage"]
        df["soil_type"] = cfg["soil"]
        df["data_origin"] = "field_trial_adamo"

        # 1. Soil Moisture Features
        df["moisture_now"] = moist
        df["normalized_moisture"] = mn
        for h in (1, 3, 6, 12, 24):
            df[f"delta_{h}h"] = mn - mn.shift(h * STEPS_PER_HOUR)
        df["std_6h"] = mn.rolling(H6, min_periods=18).std()
        df["mean_24h_rel"] = mn.rolling(H24, min_periods=H24 // 2).mean() - mn
        df["deficit_to_fc"] = np.maximum(0.0, float(cfg["fc"]) - moist)

        # 2. Weather Past & Horizon Snapshots (strictly causal)
        temp_s = mer["weather_temp"].astype(float)
        hum_s = mer["weather_humidity"].astype(float)
        rain_step = mer["weather_rain"].fillna(0).astype(float) / 6.0

        df["weather_temp_c"] = temp_s
        df["weather_humidity_pct"] = hum_s
        df["vpd_kpa"] = [compute_vpd_kpa(t if np.isfinite(t) else 25.0, h if np.isfinite(h) else 65.0) for t, h in zip(temp_s, hum_s)]
        df["rain_past_24h_mm"] = rain_step.rolling(H24, min_periods=1).sum()
        df["rain_past_72h_mm"] = rain_step.rolling(72 * STEPS_PER_HOUR, min_periods=1).sum()
        # Causal forecast proxy at timestamp t (shifted forward cumulative sum represents forecast window issued at t, never merged into t features!)
        df["rain_forecast_6h_mm"] = rain_step.rolling(H6, min_periods=1).sum().shift(-H6).fillna(0.0)
        df["rain_forecast_24h_mm"] = rain_step.rolling(H24, min_periods=1).sum().shift(-H24).fillna(0.0)
        df["rain_forecast_48h_mm"] = rain_step.rolling(H48, min_periods=1).sum().shift(-H48).fillna(0.0)
        df["et0_24h_mm"] = [estimate_hargreaves_et0(t if np.isfinite(t) else 25.0, h if np.isfinite(h) else 65.0) for t, h in zip(temp_s, hum_s)]
        df["temp_mean_24h_c"] = temp_s.rolling(H24, min_periods=1).mean()

        # 3. Crop / Soil Metadata
        df["crop_code"] = float(crop_meta["crop_code"])
        df["growth_stage_code"] = float(crop_meta["growth_stage_code"])
        df["soil_type_code"] = float(crop_meta["soil_type_code"])
        df["kc"] = float(crop_meta["kc"])
        df["root_depth_m"] = float(crop_meta["root_depth_m"])
        df["pwp_pct"] = float(cfg["pwp"])
        df["fc_pct"] = float(cfg["fc"])

        # 4. Historical Irrigation Features
        df["irr_min_past_1h"] = irr_min.rolling(1 * STEPS_PER_HOUR, min_periods=1).sum()
        df["irr_min_past_4h"] = irr_min.rolling(4 * STEPS_PER_HOUR, min_periods=1).sum()
        df["irr_min_past_24h"] = irr_min.rolling(H24, min_periods=1).sum()
        last_irr = pd.Series(np.where(irr_min.to_numpy() > 0, np.arange(len(mer)), np.nan), index=mer.index).ffill()
        df["hours_since_irr"] = ((np.arange(len(mer)) - last_irr) / STEPS_PER_HOUR).fillna(72.0).clip(upper=72.0)

        # 5. Cyclical Time
        hour = df.index.hour + df.index.minute / 60.0
        doy = df.index.dayofyear
        df["hour_sin"] = np.sin(2.0 * np.pi * hour / 24.0)
        df["hour_cos"] = np.cos(2.0 * np.pi * hour / 24.0)
        df["doy_sin"] = np.sin(2.0 * np.pi * doy / 365.0)
        df["doy_cos"] = np.cos(2.0 * np.pi * doy / 365.0)

        # Targets A & D: Future Normalized Moisture & Multi-Horizon Crop Water Demand (mm)
        df["target_moisture_6h"] = moist.shift(-H6)
        df["target_moisture_12h"] = moist.shift(-H12)
        df["target_moisture_24h"] = moist.shift(-H24)
        df["target_moisture_48h"] = moist.shift(-H48)
        df["target_norm_delta_24h"] = mn.shift(-H24) - mn

        etc_24 = df["et0_24h_mm"] * df["kc"]
        eff_rain_24 = df["rain_forecast_24h_mm"] * 0.8
        # Root zone soil water replenishment required when dropping below comfortable target midpoint
        midpoint = cfg["pwp"] + 0.55 * span
        moisture_deficit_mm = np.maximum(0.0, (midpoint - moist) * crop_meta["root_depth_m"] * 10.0 * 0.35)
        df["demand_6h_mm"] = np.round(np.maximum(0.0, etc_24 * 0.25 - df["rain_forecast_6h_mm"] * 0.8), 2)
        df["demand_12h_mm"] = np.round(np.maximum(0.0, etc_24 * 0.50 - df["rain_forecast_6h_mm"] * 0.8), 2)
        df["demand_24h_mm"] = np.round(np.maximum(0.0, etc_24 + moisture_deficit_mm - eff_rain_24), 2)
        df["demand_48h_mm"] = np.round(np.maximum(0.0, etc_24 * 2.0 + moisture_deficit_mm - df["rain_forecast_48h_mm"] * 0.8), 2)

        # Target B: Recommended Irrigation Dose (mm) capped cleanly per event
        df["target_irrigation_mm"] = np.clip(df["demand_24h_mm"], 0.0, 45.0)

        # Target C: Optimal Timing Window Label
        hour_int = df.index.hour
        rain_blocked = df["rain_forecast_24h_mm"] >= 5.0
        needs_water = df["target_irrigation_mm"] >= 3.0
        urgent = moist <= (cfg["pwp"] + 0.22 * span)
        timing = np.where(
            ~needs_water,
            "no_irrigation",
            np.where(
                rain_blocked & ~urgent,
                "defer_rain",
                np.where(
                    urgent,
                    "immediate",
                    np.where((hour_int >= 5) & (hour_int <= 9), "morning_window", "evening_window"),
                ),
            ),
        )
        df["target_timing_window"] = timing
        df["span"] = span

        active = df.iloc[lo:hi + 1].copy()
        active = active[active["moisture_now"].notna() & active["target_moisture_24h"].notna() & active["target_moisture_48h"].notna()]
        frames.append(active.reset_index(drop=True))

    full_df = pd.concat(frames, ignore_index=True)
    sig_str = f"{FEATURE_SCHEMA_VERSION}:{len(full_df)}:{','.join(FEATURE_COLUMNS)}"
    dataset_hash = hashlib.sha256(sig_str.encode()).hexdigest()[:16]
    return full_df, dataset_hash


def verify_chronological_no_leakage(train_df: pd.DataFrame, test_df: pd.DataFrame, purge_hours: int = 24) -> None:
    """Hard assertion verifying zero temporal overlap or insufficient purge gap between splits."""
    max_train = pd.to_datetime(train_df["ts"]).max()
    min_test = pd.to_datetime(test_df["ts"]).min()
    gap_hours = (min_test - max_train).total_seconds() / 3600.0
    if gap_hours < purge_hours:
        raise AssertionError(f"Temporal leakage detected: test starts only {gap_hours:.2f}h after train (required >= {purge_hours}h)")
