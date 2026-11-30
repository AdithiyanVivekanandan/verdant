#!/usr/bin/env python
"""v3: retrain using ONLY inputs the Verdant app can actually provide, then (optionally) export.

Verdant has: soil moisture (+ its history), air temperature, humidity, rainfall, irrigation events
(start/end), time of day. It does NOT have ERA5 pressure, solar radiation, ERA5 soil temperatures,
or valve-level sensor data, and its wind units may differ. A model that needs those cannot run in
production, so they are removed here and the skill is re-measured.

    python experiment_v3_compat.py --data "$DS" > experiment_v3.txt
    python experiment_v3_compat.py --data "$DS" --export runs/arnesano_v3     # after reading results
"""
import argparse
import json
from pathlib import Path

import joblib
import numpy as np
import pandas as pd

from experiment_v2 import build
from train_arnesano import DOI, SECTORS, make_models

COMPAT = ["m_n", "d_1h", "d_3h", "d_6h", "d_12h", "d_24h", "std_6h", "mean_24h_rel",
          "weather_temp", "weather_humidity", "rain_6h", "rain_24h", "rain_72h", "temp_mean_24h",
          "irr_min_past_1h", "irr_min_past_4h", "irr_min_past_24h", "hours_since_irr",
          "hour_sin", "hour_cos"]
CUTOFFS = ("2025-05-15", "2025-06-15", "2025-07-15")


def mae(err):
    return float(np.mean(np.abs(err)))


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--data", required=True)
    ap.add_argument("--export", default=None)
    args = ap.parse_args()
    data = Path(args.data)
    pd.set_option("display.width", 200)
    rows, skill_summary = [], {}

    for horizon in (6, 12):
        df = pd.concat([build(data, s, horizon) for s in SECTORS], ignore_index=True)
        df = df[df["active"]]

        def evaluate(tag, train, test):
            if len(train) < 500 or len(test) < 300:
                return
            base = mae(0 - test["y_n"].to_numpy() * test["span"].to_numpy())
            rows.append(dict(horizon_h=horizon, test=tag, model="persistence", n=len(test), mae=base, skill=0.0))
            for name, model in make_models("cpu", 42).items():
                model.fit(train[COMPAT], train["y_n"])
                err = (model.predict(test[COMPAT]) - test["y_n"].to_numpy()) * test["span"].to_numpy()
                rows.append(dict(horizon_h=horizon, test=tag, model=name, n=len(test),
                                 mae=mae(err), skill=1 - mae(err) / base))

        for cutoff in CUTOFFS:                      # (a) later period, all sectors
            c = pd.Timestamp(cutoff)
            evaluate(f"time>={cutoff}", df[df["ts"] + pd.Timedelta(hours=horizon) < c],
                     df[(df["ts"] >= c) & (df["ts"] < c + pd.Timedelta(days=30))])
        for held in (1, 4, 5):                      # (b) a whole unseen crop/sector
            evaluate(f"unseen_sector_{held}", df[df["sector"] != held], df[df["sector"] == held])

        if args.export:
            out = Path(args.export)
            out.mkdir(parents=True, exist_ok=True)
            model = make_models("cpu", 42)["ridge"]
            model.fit(df[COMPAT], df["y_n"])
            joblib.dump({"model": model, "features": COMPAT, "horizon_hours": horizon,
                         "target": "change in relative available water, (m-PWP)/(FC-PWP), over the horizon",
                         "dataset_doi": DOI}, out / f"arnesano_ridge_{horizon}h.joblib")

    res = pd.DataFrame(rows)
    print(res.round(3).to_string(index=False))
    print("\nMean skill vs persistence (positive = better), by horizon and model:")
    print(res[res.model != "persistence"].groupby(["horizon_h", "model"])["skill"].agg(["mean", "min", "max"]).round(3).to_string())
    print("\nShare of tests where the model beat persistence:")
    print(res[res.model != "persistence"].assign(win=lambda d: d.skill > 0).groupby(["horizon_h", "model"])["win"].mean().round(2).to_string())

    if args.export:
        meta = {"dataset_doi": DOI, "features": COMPAT, "selection": "ridge, trained on all irrigation-season data",
                "evaluation_summary": res.round(4).to_dict(orient="records"),
                "limitations": ["One Italian farm, one season.", "Active-season filter chosen after viewing the first results.",
                                "Rain/temperature units and sensor calibration differ from Verdant's; unproven on Indian fields.",
                                "Status for any use in Verdant: EXPERIMENTAL."]}
        (Path(args.export) / "metadata.json").write_text(json.dumps(meta, indent=2))
        print(f"\nExported models and metadata.json to {args.export}")


if __name__ == "__main__":
    main()