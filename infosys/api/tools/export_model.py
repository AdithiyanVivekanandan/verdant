"""Export the promoted scikit-learn artifact to a portable JSON forest.

This is a build-time tool: the Go API never runs Python or scikit-learn.
Run it whenever a new model version is promoted, then commit the output next
to the Go inference code.

Usage: python3 api/tools/export_model.py
"""

from __future__ import annotations

import json
import pickle
import random
from pathlib import Path

import numpy as np

REPO = Path(__file__).resolve().parents[2]
ARTIFACT_ROOT = REPO / "backend/app/ml/artifacts/soil_moisture_horizon"
OUT_DIR = REPO / "api/internal/ml/artifacts"


def latest_selected() -> Path:
    candidates = sorted(
        (p for p in ARTIFACT_ROOT.iterdir() if (p / "metadata.json").exists()),
        key=lambda p: p.name,
        reverse=True,
    )
    for version_dir in candidates:
        metadata = json.loads((version_dir / "metadata.json").read_text())
        if metadata.get("selected"):
            return version_dir
    raise SystemExit("no selected artifact found")


def main() -> None:
    version_dir = latest_selected()
    metadata = json.loads((version_dir / "metadata.json").read_text())
    medians = json.loads((version_dir / "imputer.json").read_text())
    with (version_dir / "model.pkl").open("rb") as handle:
        model = pickle.load(handle)

    if type(model).__name__ != "RandomForestRegressor":
        raise SystemExit(f"unsupported estimator {type(model).__name__}")

    features = list(metadata["features"])
    if len(features) != int(model.n_features_in_):
        raise SystemExit("feature order does not match the estimator")

    trees = []
    for estimator in model.estimators_:
        tree = estimator.tree_
        trees.append(
            {
                "feature": tree.feature.tolist(),
                "threshold": [round(float(value), 9) for value in tree.threshold],
                "left": tree.children_left.tolist(),
                "right": tree.children_right.tolist(),
                "value": [float(np.ravel(value)[0]) for value in tree.value],
            }
        )

    # Deterministic parity fixtures: full feature vectors (already in training
    # order) with missing values and the estimator's own predictions.
    rng = random.Random(20261119)
    fixtures = []
    for _ in range(40):
        row = {}
        for name in features:
            if name.startswith(("crop_type=", "soil_type=", "growth_stage=")):
                row[name] = rng.choice([0.0, 1.0])
            elif rng.random() < 0.08:
                row[name] = None
            else:
                row[name] = round(rng.uniform(-5.0, 120.0), 4)
        vector = [
            float(medians.get(name, 0.0)) if row[name] is None else float(row[name])
            for name in features
        ]
        prediction = float(model.predict(np.asarray([vector], dtype=float))[0])
        fixtures.append({"features": row, "prediction": prediction})

    payload = {
        "estimator": type(model).__name__,
        "features": features,
        "medians": medians,
        "trees": trees,
        "metadata": {
            key: metadata.get(key)
            for key in (
                "model_name",
                "model_version",
                "trained_at",
                "target",
                "horizon_hours",
                "training_samples",
                "validation_samples",
                "training_period_start",
                "training_period_end",
                "validation_period_start",
                "validation_period_end",
                "fields_in_training",
                "metrics",
                "baseline_metrics",
                "comparison",
                "data_limitations",
                "minimum_production_requirements",
                "selected",
                "selection_reason",
                "hyperparameters",
            )
        },
        "fixtures": fixtures,
    }

    OUT_DIR.mkdir(parents=True, exist_ok=True)
    destination = OUT_DIR / "soil_moisture_horizon.json"
    destination.write_text(json.dumps(payload, separators=(",", ":")))
    print(f"wrote {destination} ({destination.stat().st_size} bytes, {len(trees)} trees)")


if __name__ == "__main__":
    main()
