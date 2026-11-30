#!/usr/bin/env python
"""v2 experiment: evaluate ONLY while each sector is under irrigation management, try 3 horizons.

Why: diagnostics showed that 82-89% of the late-season windows in sectors 1, 2 are flat at/below
the wilting point with no irrigation, and sector 5 collapses in September. On those rows
"moisture stays the same" is unbeatable, so including them hides everything else.

Active season (per sector) = from 1 day before the first valve opening to 1 day after the last
one. This uses the valve record, applied identically to every model and to the persistence
baseline, and is written to the output. It is a documented choice, not a hidden filter.

    python experiment_v2.py --data "$DS" > experiment_v2.txt
"""
import argparse
from pathlib import Path

import numpy as np
import pandas as pd

from train_arnesano import SECTORS, WEATHER, make_models

STEPS_PER_HOUR = 6


def build(data: Path, sector: int, horizon_h: int) -> pd.DataFrame:
    H = horizon_h * STEPS_PER_HOUR
    mer = pd.read_csv(data / "merged" / f"dataset_zone_{sector}.csv", parse_dates=["ts"]).set_index("ts").sort_index().asfreq("10min")
    pre = pd.read_csv(data / "preprocessed" / f"dataset_zone_{sector}_preprocessed.csv", parse_dates=["ts"]).set_index("ts").sort_index()
    pre = pre[~pre.index.duplicated()]
    cfg = SECTORS[sector]
    span = cfg["fc"] - cfg["pwp"]
    moist = pre["soil_moisture"].reindex(mer.index)
    mn = (moist - cfg["pwp"]) / span
    irr = mer["irrigation_duration_minutes"].fillna(0)
    n = len(mer)

    f = pd.DataFrame(index=mer.index)
    f["m_n"] = mn
    f["dist_madp_n"] = (moist - cfg["madp"]) / span
    for h in (1, 3, 6, 12, 24):
        f[f"d_{h}h"] = mn - mn.shift(h * STEPS_PER_HOUR)
    f["std_6h"] = mn.rolling(36, min_periods=18).std()
    f["mean_24h_rel"] = mn.rolling(144, min_periods=72).mean() - mn
    for c in WEATHER:
        f[c] = mer[c]
    f["soil_t_0_7"], f["soil_t_7_18"] = mer["soil_temperature_0-7cm"], mer["soil_temperature_7-18cm"]
    rain = mer["weather_rain"] / 6.0
    for h in (6, 24, 72):
        f[f"rain_{h}h"] = rain.rolling(h * STEPS_PER_HOUR, min_periods=1).sum()
    f["temp_mean_24h"] = mer["weather_temp"].rolling(144, min_periods=1).mean()
    f["rad_mean_24h"] = mer["weather_radiation"].rolling(144, min_periods=1).mean()
    for h in (1, 4, 24):
        f[f"irr_min_past_{h}h"] = irr.rolling(h * STEPS_PER_HOUR, min_periods=1).sum()
    last = pd.Series(np.where(irr.to_numpy() > 0, np.arange(n), np.nan), index=mer.index).ffill()
    f["hours_since_irr"] = ((np.arange(n) - last) / STEPS_PER_HOUR).fillna(72).clip(upper=72)
    hour = f.index.hour + f.index.minute / 60
    f["hour_sin"], f["hour_cos"] = np.sin(2 * np.pi * hour / 24), np.cos(2 * np.pi * hour / 24)
    for k in sorted({3, 6, 12, horizon_h}):
        if k <= horizon_h:
            f[f"irr_next_{k}h"] = irr.rolling(k * STEPS_PER_HOUR, min_periods=k * STEPS_PER_HOUR).sum().shift(-k * STEPS_PER_HOUR)

    f["y_n"] = mn.shift(-H) - mn
    f["span"], f["sector"], f["m0_raw"] = span, sector, moist
    on = np.flatnonzero(irr.to_numpy() > 0)
    f["active"] = False
    if len(on):
        lo, hi = max(on[0] - 144, 0), min(on[-1] + 144, n - 1)
        f.iloc[lo:hi + 1, f.columns.get_loc("active")] = True
    f = f[f["m_n"].notna() & f["y_n"].notna()].copy()
    f["ts"] = f.index
    return f.reset_index(drop=True)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--data", required=True)
    ap.add_argument("--device", default="cpu")
    args = ap.parse_args()
    data = Path(args.data)
    pd.set_option("display.width", 220)

    rows = []
    for horizon in (6, 12, 24):
        df = pd.concat([build(data, s, horizon) for s in SECTORS], ignore_index=True)
        if horizon == 24:
            print("Samples inside the active season per sector (all / active):")
            print(df.groupby("sector")["active"].agg(["size", "sum"]).rename(columns={"size": "all", "sum": "active"}).to_string())
        df = df[df["active"]]
        state = [c for c in df.columns if c not in ("y_n", "span", "sector", "m0_raw", "active", "ts")
                 and not c.startswith("irr_next")]
        plan = state + [c for c in df.columns if c.startswith("irr_next")]
        for cutoff in ("2025-05-15", "2025-06-15", "2025-07-15"):
            c = pd.Timestamp(cutoff)
            train = df[df["ts"] + pd.Timedelta(hours=horizon) < c]
            test = df[(df["ts"] >= c) & (df["ts"] < c + pd.Timedelta(days=30))]
            if len(train) < 500 or len(test) < 300:
                continue
            planned = (test[f"irr_next_{horizon}h"] > 0).to_numpy()

            def add(set_name, model, pred):
                err = (pred - test["y_n"].to_numpy()) * test["span"].to_numpy()
                rows.append(dict(horizon_h=horizon, cutoff=cutoff, feature_set=set_name, model=model, n=len(test),
                                 mae=np.abs(err).mean(), bias=err.mean(),
                                 mae_planned=np.abs(err[planned]).mean() if planned.any() else np.nan,
                                 mae_unplanned=np.abs(err[~planned]).mean() if (~planned).any() else np.nan))
            add("-", "persistence", np.zeros(len(test)))
            for set_name, cols in (("state", state), ("plan", plan)):
                for name, model in make_models(args.device, 42).items():
                    model.fit(train[cols], train["y_n"])
                    add(set_name, name, model.predict(test[cols]))
    res = pd.DataFrame(rows)
    print("\nMAE in moisture points; lower is better. Compare each model with 'persistence' in the same horizon/cutoff.")
    print(res.round(2).to_string(index=False))
    base = res[res.model == "persistence"].set_index(["horizon_h", "cutoff"])["mae"]
    res["skill"] = 1 - res["mae"] / res.set_index(["horizon_h", "cutoff"]).index.map(base)
    best = res[res.model != "persistence"].groupby(["horizon_h", "feature_set", "model"])["skill"].mean().round(3)
    print("\nAverage skill vs persistence (positive = model better; negative = worse):")
    print(best.to_string())


if __name__ == "__main__":
    main()
