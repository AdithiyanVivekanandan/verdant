#!/usr/bin/env python
"""Find out WHY the models lose to persistence. Run from the folder that has train_arnesano.py.

    python diagnose_arnesano.py --data "$DS" > diagnostics.txt
"""
import argparse
from pathlib import Path

import numpy as np
import pandas as pd

from train_arnesano import (PLAN_FEATURES, SECTORS, STATE_FEATURES, build_sector, make_models, score)

SEASONAL = ["doy_sin", "doy_cos"]
SETS = {"state_noseason": [c for c in STATE_FEATURES if c not in SEASONAL],
        "plan_noseason": [c for c in PLAN_FEATURES if c not in SEASONAL]}


def mae(err):
    return float(np.mean(np.abs(err))) if len(err) else float("nan")


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--data", required=True)
    args = ap.parse_args()
    data = Path(args.data)
    df = pd.concat([build_sector(data, s)[0] for s in SECTORS], ignore_index=True)
    df["move_pts"] = df["y_n"] * df["span"]           # real 24 h change in moisture points
    df["month"] = df["ts"].dt.to_period("M").astype(str)
    pd.set_option("display.width", 220)

    print("=== A. DATA CHECK per sector and month (is the target itself sensible?) ===")
    a = df.groupby(["sector", "month"]).agg(
        n=("y_n", "size"),
        moisture_mean=("m0_raw", "mean"),
        moisture_std=("m0_raw", "std"),
        mean_abs_24h_change=("move_pts", lambda s: s.abs().mean()),
        share_flat_under_0p5=("move_pts", lambda s: (s.abs() < 0.5).mean()),
        share_irrigation_next24h=("irr_min_next_24h", lambda s: (s > 0).mean()),
        share_rain_past24h=("rain_24h", lambda s: (s > 2).mean()),
    ).round(2)
    print(a.to_string())

    print("\n=== B. EXPANDING-WINDOW TEST, no day-of-year features (train < cutoff, test = next 30 days) ===")
    rows = []
    for cutoff in ("2025-06-01", "2025-07-01", "2025-08-01"):
        c = pd.Timestamp(cutoff)
        train = df[df["ts"] + pd.Timedelta(hours=24) < c]
        test = df[(df["ts"] >= c) & (df["ts"] < c + pd.Timedelta(days=30))]
        if len(train) < 500 or len(test) < 200:
            continue
        planned = (test["irr_min_next_24h"] > 0).to_numpy()
        big = (test["move_pts"].abs() >= 5).to_numpy()
        zero = np.zeros(len(test))
        def add(set_name, model_name, pred):
            err = (pred - test["y_n"].to_numpy()) * test["span"].to_numpy()
            rows.append(dict(cutoff=cutoff, feature_set=set_name, model=model_name, n=len(test),
                             mae_all=mae(err), bias=float(err.mean()),
                             mae_irrigation_planned=mae(err[planned]), n_planned=int(planned.sum()),
                             mae_no_irrigation=mae(err[~planned]),
                             mae_big_moves_posthoc=mae(err[big]), n_big=int(big.sum())))
        add("-", "persistence", zero)
        for set_name, cols in SETS.items():
            for name, model in make_models("cpu", 42).items():
                model.fit(train[cols], train["y_n"])
                add(set_name, name, model.predict(test[cols]))
    print(pd.DataFrame(rows).round(2).to_string(index=False))
    print("\nbias = mean(predicted - actual) in moisture points. 'big_moves_posthoc' uses the outcome to pick rows,")
    print("so it only shows whether the model can capture large changes at all.")


if __name__ == "__main__":
    main()
