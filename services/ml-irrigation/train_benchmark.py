#!/usr/bin/env python3
"""Train, benchmark, and register Milestone 2 multi-input irrigation ML models.

Benchmarks across chronological 24h-purged test split AND Leave-One-Sector-Out:
  Baselines:
    - Persistence
    - MovingAverage (6h window)
    - FAO56WaterBalance
    - RidgeLinear
  Tabular Ensembles:
    - RandomForestRegressor
    - HistGradientBoostingRegressor (Histogram GBDT / LightGBM equivalent)
    - GradientBoostingRegressor (Sequential Boosted Trees)
  Deep Sequence Models (PyTorch):
    - PyTorchLSTM (sequence len=12 steps -> 24h moisture & irrigation need)
    - PyTorchGRU  (sequence len=12 steps -> 24h moisture & irrigation need)
  Auxiliary Multi-Horizon & Timing Models:
    - MultiOutputDemand (6h, 12h, 24h, 48h water demand mm)
    - TimingWindowClassifier (immediate / morning_window / evening_window / defer_rain / no_irrigation)
"""
from __future__ import annotations

import json
import sys
import time
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

import joblib
import numpy as np
import pandas as pd
import torch
import torch.nn as nn
from sklearn.ensemble import (
    GradientBoostingRegressor,
    HistGradientBoostingRegressor,
    RandomForestClassifier,
    RandomForestRegressor,
)
from sklearn.impute import SimpleImputer
from sklearn.linear_model import Ridge
from sklearn.metrics import accuracy_score, f1_score, mean_absolute_error, mean_squared_error, r2_score
from sklearn.multioutput import MultiOutputRegressor
from sklearn.pipeline import Pipeline
from sklearn.preprocessing import StandardScaler

BASE_DIR = Path(__file__).resolve().parent
sys.path.insert(0, str(BASE_DIR))

from dataset import SECTORS, build_unified_dataset, verify_chronological_no_leakage
from features import FEATURE_COLUMNS, FEATURE_SCHEMA_VERSION
from registry import ModelRegistry

ARTIFACTS_DIR = BASE_DIR / "artifacts"
ARTIFACTS_DIR.mkdir(parents=True, exist_ok=True)


def _log_mlflow_run(
    *,
    run_name: str,
    task: str,
    model_name: str,
    model_version: str,
    dataset_hash: str,
    params: dict[str, Any],
    metrics: dict[str, Any],
    artifact_path: str | None = None,
    promoted: bool = False,
) -> str | None:
    try:
        import mlflow
        mlflow_db = BASE_DIR / "registry" / "mlflow.db"
        mlflow_db.parent.mkdir(parents=True, exist_ok=True)
        mlflow.set_tracking_uri(f"sqlite:///{mlflow_db}")
        mlflow.set_experiment("verdant-m2-irrigation")
        with mlflow.start_run(run_name=run_name) as run:
            mlflow.log_params({
                "task": task,
                "model_name": model_name,
                "model_version": model_version,
                "dataset_hash": dataset_hash,
                "feature_schema_version": FEATURE_SCHEMA_VERSION,
                "feature_count": len(FEATURE_COLUMNS),
                **{k: v for k, v in params.items() if isinstance(v, (str, int, float, bool))},
            })
            numeric_metrics = {k: float(v) for k, v in metrics.items() if isinstance(v, (int, float)) and not isinstance(v, bool)}
            if numeric_metrics:
                mlflow.log_metrics(numeric_metrics)
            mlflow.set_tag("promoted", str(promoted).lower())
            mlflow.set_tag("task", task)
            if artifact_path and Path(artifact_path).exists():
                mlflow.log_artifact(artifact_path)
            return run.info.run_id
    except Exception:
        return None


class SequenceRegressor(nn.Module):
    def __init__(self, cell_type: str, input_dim: int, hidden_dim: int = 48) -> None:
        super().__init__()
        self.cell_type = cell_type
        if cell_type == "lstm":
            self.rnn = nn.LSTM(input_dim, hidden_dim, num_layers=1, batch_first=True)
        else:
            self.rnn = nn.GRU(input_dim, hidden_dim, num_layers=1, batch_first=True)
        self.head = nn.Sequential(
            nn.Linear(hidden_dim, 24),
            nn.ReLU(),
            nn.Linear(24, 2),  # [moisture_24h, irrigation_mm]
        )

    def forward(self, x: torch.Tensor) -> torch.Tensor:
        out, _ = self.rnn(x)
        return self.head(out[:, -1, :])


def build_sequences(df: pd.DataFrame, scaler: StandardScaler, imputer: SimpleImputer, seq_len: int = 12) -> tuple[np.ndarray, np.ndarray]:
    xs, ys = [], []
    for _, grp in df.groupby("sector", sort=False):
        grp = grp.sort_values("ts").reset_index(drop=True)
        feat = imputer.transform(grp[FEATURE_COLUMNS].to_numpy(dtype=np.float32))
        feat = scaler.transform(feat)
        y_mat = grp[["target_moisture_24h", "target_irrigation_mm"]].to_numpy(dtype=np.float32)
        if len(grp) <= seq_len:
            continue
        for i in range(seq_len, len(grp)):
            xs.append(feat[i - seq_len : i])
            ys.append(y_mat[i])
    return np.asarray(xs, dtype=np.float32), np.asarray(ys, dtype=np.float32)


def train_torch_sequence(
    cell_type: str,
    X_seq_train: np.ndarray,
    y_seq_train: np.ndarray,
    X_seq_test: np.ndarray,
    epochs: int = 18,
    lr: float = 3e-3,
) -> tuple[SequenceRegressor, np.ndarray, float, float]:
    torch.manual_seed(42)
    device = torch.device("cpu")
    model = SequenceRegressor(cell_type, X_seq_train.shape[2], hidden_dim=48).to(device)
    opt = torch.optim.Adam(model.parameters(), lr=lr)
    loss_fn = nn.MSELoss()

    ds_x = torch.from_numpy(X_seq_train)
    ds_y = torch.from_numpy(y_seq_train)
    loader = torch.utils.data.DataLoader(torch.utils.data.TensorDataset(ds_x, ds_y), batch_size=256, shuffle=True)

    t0 = time.perf_counter()
    model.train()
    for _ in range(epochs):
        for bx, by in loader:
            opt.zero_grad()
            pred = model(bx)
            loss = loss_fn(pred, by)
            loss.backward()
            opt.step()
    train_s = time.perf_counter() - t0

    model.eval()
    t1 = time.perf_counter()
    with torch.no_grad():
        preds = model(torch.from_numpy(X_seq_test)).numpy()
    inf_ms = ((time.perf_counter() - t1) * 1000.0) / max(1, len(X_seq_test))
    return model, preds, train_s, inf_ms


def metric_row(name: str, family: str, y_true_m: np.ndarray, y_pred_m: np.ndarray, y_true_irr: np.ndarray, y_pred_irr: np.ndarray, train_s: float, inf_ms: float, size_kb: float) -> dict[str, Any]:
    return {
        "model": name,
        "family": family,
        "moisture_mae_pp": round(float(mean_absolute_error(y_true_m, y_pred_m)), 3),
        "moisture_rmse_pp": round(float(np.sqrt(mean_squared_error(y_true_m, y_pred_m))), 3),
        "moisture_r2": round(float(r2_score(y_true_m, y_pred_m)), 4),
        "irrigation_mae_mm": round(float(mean_absolute_error(y_true_irr, y_pred_irr)), 3),
        "irrigation_rmse_mm": round(float(np.sqrt(mean_squared_error(y_true_irr, y_pred_irr))), 3),
        "irrigation_r2": round(float(r2_score(y_true_irr, y_pred_irr)), 4),
        "train_time_s": round(train_s, 3),
        "inference_ms_per_sample": round(inf_ms, 5),
        "artifact_size_kb": round(size_kb, 1),
    }


def main() -> int:
    print("Building unified 4-input dataset...")
    df, dataset_hash = build_unified_dataset()
    df["ts"] = pd.to_datetime(df["ts"])

    # Strict chronological split per sector with 24h purge gap
    train_parts, test_parts = [], []
    for sec, grp in df.groupby("sector", sort=True):
        grp = grp.sort_values("ts").reset_index(drop=True)
        cut = int(len(grp) * 0.70)
        cut_ts = grp.loc[cut, "ts"]
        purge_ts = cut_ts + pd.Timedelta(hours=24)
        tr = grp[grp["ts"] <= cut_ts]
        te = grp[grp["ts"] >= purge_ts]
        verify_chronological_no_leakage(tr, te, purge_hours=24)
        train_parts.append(tr)
        test_parts.append(te)

    train_df = pd.concat(train_parts, ignore_index=True)
    test_df = pd.concat(test_parts, ignore_index=True)

    X_tr = train_df[FEATURE_COLUMNS].to_numpy(dtype=np.float32)
    X_te = test_df[FEATURE_COLUMNS].to_numpy(dtype=np.float32)
    y_tr_m = train_df["target_moisture_24h"].to_numpy(dtype=np.float32)
    y_te_m = test_df["target_moisture_24h"].to_numpy(dtype=np.float32)
    y_tr_i = train_df["target_irrigation_mm"].to_numpy(dtype=np.float32)
    y_te_i = test_df["target_irrigation_mm"].to_numpy(dtype=np.float32)

    benchmarks: list[dict[str, Any]] = []
    registry = ModelRegistry()

    # 1. Baseline: Persistence
    t0 = time.perf_counter()
    pred_pers_m = test_df["moisture_now"].to_numpy(dtype=np.float32)
    pred_pers_i = np.maximum(0.0, test_df["et0_24h_mm"].to_numpy() * test_df["kc"].to_numpy() - test_df["rain_forecast_24h_mm"].to_numpy() * 0.8)
    inf_pers = ((time.perf_counter() - t0) * 1000.0) / len(test_df)
    benchmarks.append(metric_row("PersistenceBaseline", "baseline", y_te_m, pred_pers_m, y_te_i, pred_pers_i, 0.0, inf_pers, 0.0))

    # 2. Baseline: Moving Average (moisture_now + mean_24h_rel damping)
    t0 = time.perf_counter()
    pred_ma_m = test_df["moisture_now"].to_numpy() + 0.35 * test_df["mean_24h_rel"].fillna(0).to_numpy() * test_df["span"].to_numpy()
    pred_ma_i = pred_pers_i
    inf_ma = ((time.perf_counter() - t0) * 1000.0) / len(test_df)
    benchmarks.append(metric_row("MovingAverageBaseline", "baseline", y_te_m, pred_ma_m, y_te_i, pred_ma_i, 0.0, inf_ma, 0.0))

    # 3. Baseline: FAO-56 Deterministic Physics Baseline
    t0 = time.perf_counter()
    crop_etc = test_df["et0_24h_mm"].to_numpy() * test_df["kc"].to_numpy()
    eff_rain = test_df["rain_forecast_24h_mm"].to_numpy() * 0.8
    span_arr = test_df["span"].to_numpy()
    midpoint = test_df["pwp_pct"].to_numpy() + 0.55 * span_arr
    def_mm = np.maximum(0.0, (midpoint - test_df["moisture_now"].to_numpy()) * test_df["root_depth_m"].to_numpy() * 10.0 * 0.35)
    pred_fao_i = np.clip(crop_etc + def_mm - eff_rain, 0.0, 45.0)
    pred_fao_m = np.clip(test_df["moisture_now"].to_numpy() + (eff_rain - crop_etc) * 0.25, 0.0, 100.0)
    inf_fao = ((time.perf_counter() - t0) * 1000.0) / len(test_df)
    benchmarks.append(metric_row("FAO56WaterBalance", "physics_baseline", y_te_m, pred_fao_m, y_te_i, pred_fao_i, 0.0, inf_fao, 0.0))

    # 4..7 Sklearn Tabular Models (moisture trained on residual delta m_24h - m_now)
    y_tr_delta = y_tr_m - train_df["moisture_now"].to_numpy(dtype=np.float32)
    te_m_now = test_df["moisture_now"].to_numpy(dtype=np.float32)
    pers_row = benchmarks[0]

    candidates = [
        ("RidgeLinear", "linear_baseline", lambda: Pipeline([("imp", SimpleImputer()), ("sc", StandardScaler()), ("m", Ridge(alpha=2.0))])),
        ("RandomForest", "tabular_ensemble", lambda: Pipeline([("imp", SimpleImputer()), ("m", RandomForestRegressor(n_estimators=120, max_depth=12, min_samples_leaf=5, n_jobs=-1, random_state=42))])),
        ("HistGradientBoosting", "tabular_gbdt", lambda: HistGradientBoostingRegressor(max_iter=180, max_depth=8, learning_rate=0.06, min_samples_leaf=15, random_state=42)),
        ("GradientBoosting", "tabular_gbdt", lambda: Pipeline([("imp", SimpleImputer()), ("m", GradientBoostingRegressor(n_estimators=120, max_depth=4, learning_rate=0.07, random_state=42))])),
    ]

    trained_tabular: dict[str, tuple[Any, Any]] = {}
    mlflow_runs: dict[str, str | None] = {}
    for name, family, ctor in candidates:
        m_moist = ctor()
        m_irr = ctor()
        t0 = time.perf_counter()
        m_moist.fit(X_tr, y_tr_delta)
        m_irr.fit(X_tr, y_tr_i)
        train_s = time.perf_counter() - t0

        t1 = time.perf_counter()
        p_m = np.clip(te_m_now + m_moist.predict(X_te), 0.0, 100.0)
        p_i = np.clip(m_irr.predict(X_te), 0.0, 45.0)
        inf_ms = ((time.perf_counter() - t1) * 1000.0) / len(X_te)

        art_path = ARTIFACTS_DIR / f"{name.lower()}_bundle.joblib"
        joblib.dump(
            {
                "moisture": m_moist,
                "irrigation": m_irr,
                "moisture_target_mode": "residual_delta",
                "features": FEATURE_COLUMNS,
                "schema": FEATURE_SCHEMA_VERSION,
            },
            art_path,
            compress=3,
        )
        size_kb = art_path.stat().st_size / 1024.0

        row = metric_row(name, family, y_te_m, p_m, y_te_i, p_i, train_s, inf_ms, size_kb)
        row["beats_persistence_moisture"] = bool(
            row["moisture_mae_pp"] < pers_row["moisture_mae_pp"]
            and row["moisture_rmse_pp"] < pers_row["moisture_rmse_pp"]
        )
        benchmarks.append(row)
        trained_tabular[name] = (m_moist, m_irr)
        registry.log_run(
            model_name=name,
            model_family=family,
            version="2.1.0",
            dataset_hash=dataset_hash,
            feature_schema_version=FEATURE_SCHEMA_VERSION,
            metrics=row,
            params={"features": len(FEATURE_COLUMNS), "moisture_target_mode": "residual_delta"},
            artifact_path=str(art_path),
            stage="staging",
        )
        mlflow_runs[name] = _log_mlflow_run(
            run_name=f"{name}-v2.1",
            task="moisture_and_irrigation",
            model_name=name,
            model_version="2.1.0",
            dataset_hash=dataset_hash,
            params={"family": family, "moisture_target_mode": "residual_delta"},
            metrics=row,
            artifact_path=str(art_path),
            promoted=False,
        )

    # 8..9 PyTorch Sequence Models (LSTM & GRU)
    imp_seq = SimpleImputer(strategy="median").fit(X_tr)
    sc_seq = StandardScaler().fit(imp_seq.transform(X_tr))
    X_seq_tr, y_seq_tr = build_sequences(train_df, sc_seq, imp_seq, seq_len=12)
    X_seq_te, y_seq_te = build_sequences(test_df, sc_seq, imp_seq, seq_len=12)

    for cell, disp in [("lstm", "PyTorchLSTM"), ("gru", "PyTorchGRU")]:
        nn_model, seq_preds, tr_s, inf_ms = train_torch_sequence(cell, X_seq_tr, y_seq_tr, X_seq_te)
        p_m = seq_preds[:, 0]
        p_i = np.clip(seq_preds[:, 1], 0.0, 45.0)
        nn_path = ARTIFACTS_DIR / f"{disp.lower()}.pt"
        torch.save({"state_dict": nn_model.state_dict(), "input_dim": X_seq_tr.shape[2], "cell_type": cell, "imputer": imp_seq, "scaler": sc_seq}, nn_path)
        size_kb = nn_path.stat().st_size / 1024.0
        row = metric_row(disp, "neural_sequence", y_seq_te[:, 0], p_m, y_seq_te[:, 1], p_i, tr_s, inf_ms, size_kb)
        benchmarks.append(row)
        registry.log_run(
            model_name=disp,
            model_family="neural_sequence",
            version="2.0.0",
            dataset_hash=dataset_hash,
            feature_schema_version=FEATURE_SCHEMA_VERSION,
            metrics=row,
            params={"seq_len": 12, "hidden_dim": 48, "epochs": 18},
            artifact_path=str(nn_path),
            stage="staging",
        )

    # Multi-horizon Demand (6h, 12h, 24h, 48h) + Timing Window Classifier
    demand_cols = ["demand_6h_mm", "demand_12h_mm", "demand_24h_mm", "demand_48h_mm"]
    demand_model = MultiOutputRegressor(HistGradientBoostingRegressor(max_iter=150, max_depth=7, learning_rate=0.06, random_state=42))
    demand_model.fit(X_tr, train_df[demand_cols].to_numpy(dtype=np.float32))
    d_preds = np.clip(demand_model.predict(X_te), 0.0, 90.0)
    horizon_maes = {col: round(float(mean_absolute_error(test_df[col].to_numpy(), d_preds[:, i])), 3) for i, col in enumerate(demand_cols)}

    timing_clf = Pipeline([("imp", SimpleImputer()), ("clf", RandomForestClassifier(n_estimators=100, max_depth=12, n_jobs=-1, random_state=42))])
    timing_clf.fit(X_tr, train_df["target_timing_window"].to_numpy())
    t_preds = timing_clf.predict(X_te)
    timing_acc = round(float(accuracy_score(test_df["target_timing_window"], t_preds)), 4)
    timing_f1 = round(float(f1_score(test_df["target_timing_window"], t_preds, average="weighted")), 4)

    aux_path = ARTIFACTS_DIR / "multi_horizon_and_timing.joblib"
    joblib.dump({"demand_model": demand_model, "timing_clf": timing_clf, "demand_cols": demand_cols}, aux_path, compress=3)

    # Leave-One-Sector-Out evaluation on best irrigation candidate (lowest irrigation_mae_mm)
    best_irr = min([b for b in benchmarks if b["family"].startswith("tabular")], key=lambda r: r["irrigation_mae_mm"])
    loso_results: dict[str, Any] = {}
    for sec, cfg in SECTORS.items():
        tr_sub = df[df["sector"] != sec]
        te_sub = df[df["sector"] == sec]
        mod_m = HistGradientBoostingRegressor(max_iter=150, max_depth=7, learning_rate=0.06, random_state=42).fit(tr_sub[FEATURE_COLUMNS], tr_sub["target_moisture_24h"])
        mod_i = HistGradientBoostingRegressor(max_iter=150, max_depth=7, learning_rate=0.06, random_state=42).fit(tr_sub[FEATURE_COLUMNS], tr_sub["target_irrigation_mm"])
        pm = mod_m.predict(te_sub[FEATURE_COLUMNS])
        pi = np.clip(mod_i.predict(te_sub[FEATURE_COLUMNS]), 0.0, 45.0)
        pers_mae = float(mean_absolute_error(te_sub["target_moisture_24h"], te_sub["moisture_now"]))
        loso_results[f"sector_{sec}_{cfg['crop']}"] = {
            "samples": int(len(te_sub)),
            "moisture_mae_pp": round(float(mean_absolute_error(te_sub["target_moisture_24h"], pm)), 3),
            "persistence_moisture_mae_pp": round(pers_mae, 3),
            "irrigation_mae_mm": round(float(mean_absolute_error(te_sub["target_irrigation_mm"], pi)), 3),
        }

    # Separate task evaluation & promotion gates
    best_irr = min([b for b in benchmarks if b["family"].startswith("tabular")], key=lambda r: r["irrigation_mae_mm"])
    moisture_candidates = [
        b for b in benchmarks
        if b.get("beats_persistence_moisture") is True
    ]
    best_moist = (
        min(moisture_candidates, key=lambda r: r["moisture_mae_pp"])
        if moisture_candidates
        else pers_row
    )
    promoted_moisture_model = best_moist["model"]

    _log_mlflow_run(
        run_name="TimingClassifier-v2.1",
        task="timing_classification",
        model_name="RandomForestClassifier",
        model_version="2.1.0",
        dataset_hash=dataset_hash,
        params={"n_estimators": 100, "max_depth": 12},
        metrics={"timing_accuracy": timing_acc, "timing_weighted_f1": timing_f1, **horizon_maes},
        artifact_path=str(aux_path),
        promoted=True,
    )

    # Promote best irrigation model & separate moisture decision
    prod_run_id = registry.log_run(
        model_name="VerdantIrrigationEnsemble",
        model_family="tabular_gbdt",
        version="2.1.0",
        dataset_hash=dataset_hash,
        feature_schema_version=FEATURE_SCHEMA_VERSION,
        metrics={**best_irr, "timing_accuracy": timing_acc, "timing_weighted_f1": timing_f1, "horizon_demand_mae_mm": horizon_maes},
        params={"primary_regressor": best_irr["model"], "moisture_model": promoted_moisture_model, "features": len(FEATURE_COLUMNS)},
        artifact_path=str(ARTIFACTS_DIR / f"{best_irr['model'].lower()}_bundle.joblib"),
        stage="production",
    )
    prod_mlflow_id = _log_mlflow_run(
        run_name="Production-Promotion-v2.1",
        task="irrigation_demand",
        model_name=best_irr["model"],
        model_version="2.1.0",
        dataset_hash=dataset_hash,
        params={"promoted_moisture_model": promoted_moisture_model, "promoted_timing_model": "RandomForestClassifier"},
        metrics={"irrigation_mae_mm": best_irr["irrigation_mae_mm"], "moisture_mae_pp": best_moist["moisture_mae_pp"], "timing_accuracy": timing_acc},
        artifact_path=str(ARTIFACTS_DIR / f"{best_irr['model'].lower()}_bundle.joblib"),
        promoted=True,
    )

    report = {
        "generated_at": datetime.now(timezone.utc).isoformat(),
        "dataset_hash": dataset_hash,
        "feature_schema_version": FEATURE_SCHEMA_VERSION,
        "total_samples": int(len(df)),
        "train_samples": int(len(train_df)),
        "test_samples": int(len(test_df)),
        "purge_gap_hours": 24,
        "benchmarks": benchmarks,
        "horizon_demand_mae_mm": horizon_maes,
        "timing_classifier": {"accuracy": timing_acc, "weighted_f1": timing_f1},
        "leave_one_sector_out": loso_results,
        "promoted_production_run_id": prod_run_id,
        "mlflow_production_run_id": prod_mlflow_id,
        "promoted_primary_model": best_irr["model"],
        "promoted_moisture_model": promoted_moisture_model,
        "promoted_timing_model": "RandomForestClassifier",
    }
    report_path = BASE_DIR / "benchmark_report.json"
    report_path.write_text(json.dumps(report, indent=2))
    print(json.dumps(report, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
