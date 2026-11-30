#!/usr/bin/env python
"""Train and honestly evaluate a 24 h soil-moisture forecaster on the REAL Arnesano dataset.

Dataset: Adamo, Colizzi, Dimauro, Guerriero, Lomonte - "Soil Moisture, Irrigation Actuator and
Weather Dataset from a Multi-Sector Precision-Irrigation", Mendeley Data, V2,
DOI 10.17632/c837v6p8ph.2, CC BY 4.0.  (Weather inside it: Open-Meteo / ERA5.)

Usage (inside the venv):
    pip install pandas numpy scikit-learn xgboost joblib
    python train_arnesano.py --data "/path/to/Soil Moisture.../02_processed_data" --out runs/arnesano_v1
    python train_arnesano.py --data ... --out ... --device cuda      # xgboost on the GPU

Design decisions (all written to run_metadata.json):
  * Only 'merged/' (complete 10-min grid: weather + valve minutes) and the cleaned soil_moisture
    column of 'preprocessed/' are used. The dataset's own target / water_vol_to_24h /
    real_moisture_delta columns are NOT used: they are counted in rows, not hours, and are
    forward-looking. The 24 h target is rebuilt here on the complete grid, so 144 steps = 24 h.
  * ec and ph are NOT used: zones 3 and 5 still contain impossible values (README section 5.3).
  * Moisture is normalised per sector to relative available water (m - PWP) / (FC - PWP) so the
    five crop/substrate configurations are comparable. The model predicts the 24 h CHANGE.
  * Two feature sets:  state = only what is known at time t;
                       plan  = state + minutes of irrigation planned for the next 24 h
                               (legitimate only when the schedule is a decision variable).
  * Validation: leave-one-sector-out (generalisation to an unseen sector) and a chronological
    split with a 24 h purge gap. Everything is compared with persistence ("stays the same").
"""
from __future__ import annotations

import argparse
import hashlib
import json
import platform
import sys
from pathlib import Path

import joblib
import numpy as np
import pandas as pd
from sklearn.impute import SimpleImputer
from sklearn.linear_model import Ridge
from sklearn.pipeline import make_pipeline
from sklearn.preprocessing import StandardScaler

DOI = "10.17632/c837v6p8ph.2"
STEPS_PER_HOUR = 6
H24 = 24 * STEPS_PER_HOUR  # 144 steps on the complete 10-minute grid

# README section 3 (relative volumetric water content, 0-100 probe scale)
SECTORS = {
    1: dict(crop="tomato_open_field", pwp=20, madp=40, fc=60, sp=80),
    2: dict(crop="tomato_open_field", pwp=20, madp=40, fc=60, sp=80),
    3: dict(crop="tomato_pots",       pwp=30, madp=60, fc=80, sp=90),
    4: dict(crop="zucchini",          pwp=40, madp=80, fc=90, sp=95),
    5: dict(crop="blueberry",         pwp=35, madp=70, fc=90, sp=95),
}
WEATHER = ["weather_temp", "weather_humidity", "weather_pressure",
           "weather_wind_speed", "weather_radiation"]


def sha256(path: Path) -> str:
    h = hashlib.sha256()
    with open(path, "rb") as fh:
        for block in iter(lambda: fh.read(1 << 20), b""):
            h.update(block)
    return h.hexdigest()


def build_sector(data: Path, sector: int) -> tuple[pd.DataFrame, list[Path]]:
    mer_p = data / "merged" / f"dataset_zone_{sector}.csv"
    pre_p = data / "preprocessed" / f"dataset_zone_{sector}_preprocessed.csv"
    mer = pd.read_csv(mer_p, parse_dates=["ts"]).set_index("ts").sort_index().asfreq("10min")
    pre = pd.read_csv(pre_p, parse_dates=["ts"]).set_index("ts").sort_index()
    pre = pre[~pre.index.duplicated()]

    cfg = SECTORS[sector]
    span = cfg["fc"] - cfg["pwp"]
    moist = pre["soil_moisture"].reindex(mer.index)       # NaN where the dataset dropped rows
    mn = (moist - cfg["pwp"]) / span

    f = pd.DataFrame(index=mer.index)
    f["m_n"] = mn
    for h in (1, 3, 6, 12, 24):
        f[f"d_{h}h"] = mn - mn.shift(h * STEPS_PER_HOUR)
    f["std_6h"] = mn.rolling(36, min_periods=18).std()
    f["mean_24h_rel"] = mn.rolling(H24, min_periods=H24 // 2).mean() - mn

    for c in WEATHER:
        f[c] = mer[c]
    f["soil_t_0_7"] = mer["soil_temperature_0-7cm"]
    f["soil_t_7_18"] = mer["soil_temperature_7-18cm"]
    rain = mer["weather_rain"] / 6.0                       # ~mm per 10-min step
    for h in (6, 24, 72):
        f[f"rain_{h}h"] = rain.rolling(h * STEPS_PER_HOUR, min_periods=1).sum()
    f["temp_mean_24h"] = mer["weather_temp"].rolling(H24, min_periods=1).mean()
    f["temp_max_24h"] = mer["weather_temp"].rolling(H24, min_periods=1).max()
    f["rad_mean_24h"] = mer["weather_radiation"].rolling(H24, min_periods=1).mean()

    irr = mer["irrigation_duration_minutes"].fillna(0)     # minutes the valve was open
    for h in (1, 4, 24):
        f[f"irr_min_past_{h}h"] = irr.rolling(h * STEPS_PER_HOUR, min_periods=1).sum()
    f["irr_min_next_24h"] = irr.rolling(H24, min_periods=H24).sum().shift(-H24)   # plan only

    hour = f.index.hour + f.index.minute / 60
    doy = f.index.dayofyear
    f["hour_sin"], f["hour_cos"] = np.sin(2 * np.pi * hour / 24), np.cos(2 * np.pi * hour / 24)
    f["doy_sin"], f["doy_cos"] = np.sin(2 * np.pi * doy / 365), np.cos(2 * np.pi * doy / 365)

    f["y_n"] = mn.shift(-H24) - mn                         # target: 24 h change, normalised
    f["span"] = span
    f["m0_raw"] = moist
    f["sector"] = sector
    f = f[f["m_n"].notna() & f["y_n"].notna()].copy()
    f["ts"] = f.index
    return f.reset_index(drop=True), [mer_p, pre_p]


STATE_FEATURES = ["m_n", "d_1h", "d_3h", "d_6h", "d_12h", "d_24h", "std_6h", "mean_24h_rel",
                  *WEATHER, "soil_t_0_7", "soil_t_7_18", "rain_6h", "rain_24h", "rain_72h",
                  "temp_mean_24h", "temp_max_24h", "rad_mean_24h",
                  "irr_min_past_1h", "irr_min_past_4h", "irr_min_past_24h",
                  "hour_sin", "hour_cos", "doy_sin", "doy_cos"]
PLAN_FEATURES = STATE_FEATURES + ["irr_min_next_24h"]
FEATURE_SETS = {"state": STATE_FEATURES, "plan": PLAN_FEATURES}


def make_models(device: str, seed: int) -> dict:
    models = {"ridge": make_pipeline(SimpleImputer(strategy="median"), StandardScaler(), Ridge(alpha=1.0))}
    try:
        from xgboost import XGBRegressor
        models["xgboost"] = XGBRegressor(
            n_estimators=500, learning_rate=0.03, max_depth=5, subsample=0.8,
            colsample_bytree=0.8, min_child_weight=10, reg_lambda=5.0,
            tree_method="hist", device=device, random_state=seed, n_jobs=4)
    except ImportError:
        from sklearn.ensemble import HistGradientBoostingRegressor
        models["hist_gb"] = HistGradientBoostingRegressor(max_iter=400, learning_rate=0.05, random_state=seed)
    return models


def score(test: pd.DataFrame, pred_n: np.ndarray) -> dict:
    err = (pred_n - test["y_n"].to_numpy()) * test["span"].to_numpy()   # % points of moisture
    return {"n": int(len(test)), "mae_pct_points": float(np.abs(err).mean()),
            "rmse_pct_points": float(np.sqrt((err ** 2).mean()))}


def evaluate(df: pd.DataFrame, device: str, seed: int) -> tuple[pd.DataFrame, pd.DataFrame]:
    loso_rows, chrono_rows = [], []
    cutoff = pd.Timestamp("2025-07-01")
    for set_name, cols in FEATURE_SETS.items():
        # ---- leave-one-sector-out ----
        # 'sector_only' shares the same weather timeline with the training sectors, so it is the
        # optimistic view. 'sector_and_time' also hides the later period: THE HEADLINE NUMBER.
        for mode in ("sector_only", "sector_and_time"):
            for held in sorted(df["sector"].unique()):
                other, mine = df[df["sector"] != held], df[df["sector"] == held]
                if mode == "sector_only":
                    train, test = other, mine
                else:
                    train = other[other["ts"] + pd.Timedelta(hours=24) < cutoff]
                    test = mine[mine["ts"] >= cutoff]
                if len(test) < 200 or len(train) < 500:
                    continue
                base = score(test, np.zeros(len(test)))
                loso_rows.append(dict(feature_set=set_name, mode=mode, held_out_sector=held,
                                      model="persistence", **base))
                for name, model in make_models(device, seed).items():
                    model.fit(train[cols], train["y_n"])
                    res = score(test, model.predict(test[cols]))
                    res["skill_vs_persistence"] = 1 - res["mae_pct_points"] / base["mae_pct_points"]
                    loso_rows.append(dict(feature_set=set_name, mode=mode, held_out_sector=held,
                                          model=name, **res))
        # ---- chronological, 24 h purge gap ----
        train = df[df["ts"] + pd.Timedelta(hours=24) < cutoff]
        test = df[df["ts"] >= cutoff]
        if len(train) > 500 and len(test) > 200:
            base = score(test, np.zeros(len(test)))
            chrono_rows.append(dict(feature_set=set_name, model="persistence", **base))
            for name, model in make_models(device, seed).items():
                model.fit(train[cols], train["y_n"])
                res = score(test, model.predict(test[cols]))
                res["skill_vs_persistence"] = 1 - res["mae_pct_points"] / base["mae_pct_points"]
                chrono_rows.append(dict(feature_set=set_name, model=name, **res))
    return pd.DataFrame(loso_rows), pd.DataFrame(chrono_rows)


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--data", required=True, help="path to the unzipped 02_processed_data folder")
    ap.add_argument("--out", default="runs/arnesano_v1")
    ap.add_argument("--device", default="cpu", choices=["cpu", "cuda"])
    ap.add_argument("--seed", type=int, default=42)
    args = ap.parse_args()

    data, out = Path(args.data), Path(args.out)
    out.mkdir(parents=True, exist_ok=True)

    frames, used_files = [], []
    for s in SECTORS:
        f, files = build_sector(data, s)
        frames.append(f)
        used_files += files
        print(f"sector {s}: {len(f):6d} usable samples  ({f['ts'].min():%Y-%m-%d} -> {f['ts'].max():%Y-%m-%d})")
    df = pd.concat(frames, ignore_index=True)

    loso, chrono = evaluate(df, args.device, args.seed)
    loso.to_csv(out / "results_leave_one_sector_out.csv", index=False)
    chrono.to_csv(out / "results_chronological.csv", index=False)
    pd.set_option("display.width", 200)
    print("\nLEAVE-ONE-SECTOR-OUT (MAE in moisture % points, lower is better; use mode=sector_and_time as the headline)")
    print(loso.round(3).to_string(index=False))
    print("\nCHRONOLOGICAL (train before 2025-07-01, test after)")
    print(chrono.round(3).to_string(index=False))

    # Final models on all sectors (for the demo / later integration)
    for set_name, cols in FEATURE_SETS.items():
        name, model = next((k, v) for k, v in make_models(args.device, args.seed).items() if k != "ridge")
        model.fit(df[cols], df["y_n"])
        joblib.dump({"model": model, "features": cols, "target": "24h change in relative available water",
                     "normalisation": "(moisture - PWP) / (FC - PWP)", "dataset_doi": DOI},
                    out / f"final_model_{set_name}.joblib")

    meta = {
        "dataset": {"doi": DOI, "licence": "CC BY 4.0", "site": "Arnesano, Lecce, Italy (40.349N, 18.082E)",
                    "period": "2025-02-09 to 2025-09-27",
                    "crops": sorted({c["crop"] for c in SECTORS.values()}),
                    "cite": "Adamo, Colizzi, Dimauro, Guerriero, Lomonte. Mendeley Data V2. doi:" + DOI},
        "files_used_sha256": {str(p.name): sha256(p) for p in used_files},
        "samples_per_sector": df.groupby("sector").size().to_dict(),
        "total_samples": int(len(df)),
        "excluded_columns": ["ec", "ph (impossible values survive in zones 3 and 5)",
                             "target_point_24h / target_mean_24h / water_vol_to_24h / real_moisture_delta (row-counted or forward-looking)"],
        "target": "moisture(t+24h) - moisture(t), per-sector normalised, rebuilt on the complete 10-min grid",
        "seed": args.seed, "device": args.device,
        "python": platform.python_version(),
        "packages": {m: sys.modules[m].__version__ for m in ("pandas", "numpy", "sklearn") if m in sys.modules},
        "limitations": [
            "One farm in Italy, one season, drip irrigation; transfer to Indian conditions is unproven.",
            "Irrigation timing follows a threshold controller, so irrigation-decision labels reflect the controller's rule.",
            "Weather is ERA5 reanalysis, not on-site measurement; no forecast error is represented.",
            "Sector 3 probe failed in late June; it has far fewer samples."],
    }
    (out / "run_metadata.json").write_text(json.dumps(meta, indent=2))
    print(f"\nWrote results, models and run_metadata.json to {out}/")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
