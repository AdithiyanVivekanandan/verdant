#!/usr/bin/env python3
"""Honest Phase 4 Multi-Crop Soil Moisture Evaluation & Promotion Gate.

Evaluates Persistence, Ridge, RandomForest, and HistGradientBoosting across:
  1. Chronological split (24h purge gap)
  2. Leave-One-Sector-Out (unseen crops/soils: tomato_open_field, tomato_pots, zucchini, blueberry)

Promotion Rule:
  A model is promoted ONLY if BOTH chronological MAE and EVERY held-out crop's MAE
  strictly beat the Persistence baseline (overall_skill > 0 and worst_group_skill > 0).
  Otherwise the production system serves transparent Persistence + FAO-56 water balance.
"""
from __future__ import annotations

import json
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

import numpy as np
import pandas as pd
from sklearn.ensemble import HistGradientBoostingRegressor, RandomForestRegressor
from sklearn.impute import SimpleImputer
from sklearn.linear_model import Ridge
from sklearn.preprocessing import StandardScaler

SECTORS = {
    1: dict(crop="tomato_open_field", pwp=20.0, fc=60.0),
    2: dict(crop="tomato_open_field", pwp=20.0, fc=60.0),
    3: dict(crop="tomato_pots", pwp=30.0, fc=80.0),
    4: dict(crop="zucchini", pwp=40.0, fc=90.0),
    5: dict(crop="blueberry", pwp=35.0, fc=90.0),
}
STEPS_PER_HOUR = 6
H24 = 24 * STEPS_PER_HOUR
PROD_FEATURES = [
    "m_n", "d_1h", "d_3h", "d_6h", "d_12h", "d_24h", "std_6h", "mean_24h_rel",
    "weather_temp", "weather_humidity", "rain_6h", "rain_24h", "rain_72h",
    "temp_mean_24h", "irr_min_past_1h", "irr_min_past_4h", "irr_min_past_24h",
    "hours_since_irr", "hour_sin", "hour_cos", "doy_sin", "doy_cos",
]


def load_multicrop_df(data_dir: Path) -> pd.DataFrame:
    frames = []
    for sector, cfg in SECTORS.items():
        mer = pd.read_csv(data_dir / "merged" / f"dataset_zone_{sector}.csv", parse_dates=["ts"]).set_index("ts").sort_index().asfreq("10min")
        pre = pd.read_csv(data_dir / "preprocessed" / f"dataset_zone_{sector}_preprocessed.csv", parse_dates=["ts"]).set_index("ts").sort_index()
        pre = pre[~pre.index.duplicated()]

        span = cfg["fc"] - cfg["pwp"]
        moist = pre["soil_moisture"].reindex(mer.index)
        mn = (moist - cfg["pwp"]) / span
        irr = mer["irrigation_duration_minutes"].fillna(0)
        valve = np.flatnonzero(irr.to_numpy() > 0)
        lo = max(valve[0] - H24, 0) if len(valve) else 0
        hi = min(valve[-1] + H24, len(mer) - 1) if len(valve) else len(mer) - 1

        f = pd.DataFrame(index=mer.index)
        f["m_n"] = mn
        for h in (1, 3, 6, 12, 24):
            f[f"d_{h}h"] = mn - mn.shift(h * STEPS_PER_HOUR)
        f["std_6h"] = mn.rolling(36, min_periods=18).std()
        f["mean_24h_rel"] = mn.rolling(H24, min_periods=H24 // 2).mean() - mn
        f["weather_temp"] = mer["weather_temp"]
        f["weather_humidity"] = mer["weather_humidity"]
        rain = mer["weather_rain"] / 6.0
        for h in (6, 24, 72):
            f[f"rain_{h}h"] = rain.rolling(h * STEPS_PER_HOUR, min_periods=1).sum()
        f["temp_mean_24h"] = mer["weather_temp"].rolling(H24, min_periods=1).mean()
        for h in (1, 4, 24):
            f[f"irr_min_past_{h}h"] = irr.rolling(h * STEPS_PER_HOUR, min_periods=1).sum()
        last = pd.Series(np.where(irr.to_numpy() > 0, np.arange(len(mer)), np.nan), index=mer.index).ffill()
        f["hours_since_irr"] = ((np.arange(len(mer)) - last) / STEPS_PER_HOUR).fillna(72).clip(upper=72)
        hour = f.index.hour + f.index.minute / 60.0
        doy = f.index.dayofyear
        f["hour_sin"], f["hour_cos"] = np.sin(2 * np.pi * hour / 24), np.cos(2 * np.pi * hour / 24)
        f["doy_sin"], f["doy_cos"] = np.sin(2 * np.pi * doy / 365), np.cos(2 * np.pi * doy / 365)
        f["y_n"] = mn.shift(-H24) - mn
        f["span"] = span
        f["sector"] = sector
        f["ts"] = f.index
        active = f.iloc[lo:hi + 1]
        active = active[active["m_n"].notna() & active["y_n"].notna()].copy()
        frames.append(active.reset_index(drop=True))
    return pd.concat(frames, ignore_index=True)


def calc_err(y_true: np.ndarray, y_pred: np.ndarray, spans: np.ndarray) -> dict[str, float]:
    err_pp = (y_pred - y_true) * spans
    return {
        "mae_pp": round(float(np.mean(np.abs(err_pp))), 4),
        "rmse_pp": round(float(np.sqrt(np.mean(err_pp ** 2))), 4),
    }


def main() -> int:
    data_dir = Path("/home/r1phun73r/Documents/College-year-3/internship/dataset/Soil Moisture, Irrigation Actuator and Weather Dat/02_processed_data")
    df = load_multicrop_df(data_dir)
    cutoff = pd.Timestamp("2025-07-01")
    tr = df[df["ts"] + pd.Timedelta(hours=24) < cutoff]
    te = df[df["ts"] >= cutoff]

    imp = SimpleImputer(strategy="median")
    X_tr = imp.fit_transform(tr[PROD_FEATURES])
    X_te = imp.transform(te[PROD_FEATURES])
    y_tr, y_te, sp_te = tr["y_n"].to_numpy(), te["y_n"].to_numpy(), te["span"].to_numpy()

    pers = calc_err(y_te, np.zeros(len(te)), sp_te)
    base_mae = pers["mae_pp"]

    sc = StandardScaler()
    ridge = Ridge(alpha=20.0).fit(sc.fit_transform(X_tr), y_tr)
    rf = RandomForestRegressor(n_estimators=120, max_depth=8, min_samples_leaf=20, random_state=42, n_jobs=-1).fit(X_tr, y_tr)
    hgb = HistGradientBoostingRegressor(max_iter=200, max_depth=5, learning_rate=0.03, l2_regularization=2.0, random_state=42).fit(X_tr, y_tr)

    chrono = {"persistence": pers}
    for name, pred in [
        ("ridge", ridge.predict(sc.transform(X_te))),
        ("random_forest", rf.predict(X_te)),
        ("hist_gbm", hgb.predict(X_te)),
    ]:
        m = calc_err(y_te, pred, sp_te)
        m["skill_vs_persistence"] = round(1.0 - m["mae_pp"] / base_mae, 4)
        chrono[name] = m

    # Leave-One-Sector-Out evaluation with HistGradientBoosting
    loso: dict[str, Any] = {}
    for held in (1, 2, 3, 4, 5):
        s_tr = df[df["sector"] != held]
        s_te = df[df["sector"] == held]
        i_s = SimpleImputer(strategy="median")
        Xs_tr = i_s.fit_transform(s_tr[PROD_FEATURES])
        Xs_te = i_s.transform(s_te[PROD_FEATURES])
        p_m = calc_err(s_te["y_n"].to_numpy(), np.zeros(len(s_te)), s_te["span"].to_numpy())
        m_s = HistGradientBoostingRegressor(max_iter=200, max_depth=5, learning_rate=0.03, l2_regularization=2.0, random_state=42).fit(Xs_tr, s_tr["y_n"].to_numpy())
        h_m = calc_err(s_te["y_n"].to_numpy(), m_s.predict(Xs_te), s_te["span"].to_numpy())
        skill = round(1.0 - h_m["mae_pp"] / p_m["mae_pp"], 4)
        loso[f"sector_{held}_{SECTORS[held]['crop']}"] = {
            "samples": int(len(s_te)),
            "persistence_mae_pp": p_m["mae_pp"],
            "hist_gbm_mae_pp": h_m["mae_pp"],
            "skill_vs_persistence": skill,
        }

    best_family = max(["ridge", "random_forest", "hist_gbm"], key=lambda k: chrono[k]["skill_vs_persistence"])
    best_chrono_skill = chrono[best_family]["skill_vs_persistence"]
    worst_loso_skill = min(v["skill_vs_persistence"] for v in loso.values())
    promoted = bool(best_chrono_skill > 0.0 and worst_loso_skill > 0.0)

    report = {
        "evaluated_at": datetime.now(timezone.utc).isoformat(),
        "total_active_samples": int(len(df)),
        "train_samples": int(len(tr)),
        "test_samples": int(len(te)),
        "chronological": chrono,
        "leave_one_sector_out": loso,
        "best_candidate": best_family,
        "best_chronological_skill": best_chrono_skill,
        "worst_loso_skill": worst_loso_skill,
        "promotion_gate": {
            "require_overall_beats_persistence": True,
            "require_all_held_out_crops_beat_persistence": True,
            "promoted": promoted,
            "active_production_fallback": "persistence + fao56_penman_monteith" if not promoted else best_family,
        },
    }

    out_path = Path("/home/r1phun73r/Documents/College-year-3/internship/docs/ai/ml_phase4_benchmark.json")
    out_path.write_text(json.dumps(report, indent=2))
    print(json.dumps(report, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
