"""In-process FastAPI ML Serving & Irrigation Optimization Engine.

Combines the trained multi-horizon ML models (GradientBoosting / RandomForest /
HistGradientBoosting) with FAO-56 agronomic constraints and the deterministic
irrigation schedule optimizer.
"""

from __future__ import annotations

import json
import uuid
from datetime import datetime, timezone
from pathlib import Path
from typing import Any, Optional

import joblib
import numpy as np

from app.ml.features.serving_features import (
    FEATURE_COLUMNS,
    FEATURE_SCHEMA_VERSION,
    build_feature_vector,
    resolve_crop_stage,
)
from app.ml.optimizer import OptimizerDecision, OptimizerRequest, optimize_irrigation_schedule

ARTIFACTS_DIR = Path(__file__).resolve().parent / "artifacts"
REPORT_PATH = ARTIFACTS_DIR / "benchmark_report.json"


class ServingEngine:
    def __init__(self) -> None:
        self.loaded = False
        self.bundle: Optional[dict[str, Any]] = None
        self.aux: Optional[dict[str, Any]] = None
        self.benchmark_report: Optional[dict[str, Any]] = None
        self.model_name = "GradientBoosting"
        self.model_version = "2.0.0"

    def ensure_loaded(self) -> bool:
        if self.loaded and self.bundle is not None:
            return True
        if REPORT_PATH.exists():
            try:
                self.benchmark_report = json.loads(REPORT_PATH.read_text())
                if self.benchmark_report.get("promoted_primary_model"):
                    self.model_name = str(self.benchmark_report["promoted_primary_model"])
            except Exception:
                pass
        bundle_path = ARTIFACTS_DIR / f"{self.model_name.lower()}_bundle.joblib"
        if not bundle_path.exists():
            bundle_path = ARTIFACTS_DIR / "gradientboosting_bundle.joblib"
        if bundle_path.exists():
            try:
                self.bundle = joblib.load(bundle_path)
                self.loaded = True
            except Exception:
                self.loaded = False
        aux_path = ARTIFACTS_DIR / "multi_horizon_and_timing.joblib"
        if aux_path.exists():
            try:
                self.aux = joblib.load(aux_path)
            except Exception:
                self.aux = None
        return self.loaded

    def predict(self, payload: dict[str, Any]) -> dict[str, Any]:
        loaded = self.ensure_loaded()
        current_m = payload.get("current_moisture")
        if current_m is None:
            current_m = payload.get("soil_moisture_pct")
        missing_sensor = current_m is None
        effective_m = float(current_m) if current_m is not None else 32.0

        crop_meta = resolve_crop_stage(
            str(payload.get("crop_type", "tomato")),
            str(payload.get("growth_stage", "vegetative")),
            str(payload.get("soil_type", "loamy")),
        )

        if loaded and self.bundle is not None:
            norm_payload = {**payload, "soil_moisture_pct": effective_m}
            vec = build_feature_vector(norm_payload).reshape(1, -1)
            m24 = float(np.clip(self.bundle["moisture"].predict(vec)[0], 0.0, 100.0))
            irr_mm = float(np.clip(self.bundle["irrigation"].predict(vec)[0], 0.0, 45.0))
            if self.aux is not None:
                d_raw = np.clip(self.aux["demand_model"].predict(vec)[0], 0.0, 90.0)
                demands = {
                    "6h_mm": round(float(d_raw[0]), 2),
                    "12h_mm": round(float(d_raw[1]), 2),
                    "24h_mm": round(float(d_raw[2]), 2),
                    "48h_mm": round(float(d_raw[3]), 2),
                }
                timing_clf = self.aux.get("timing_clf") or self.aux.get("timing_model")
                if timing_clf is not None:
                    raw_timing = timing_clf.predict(vec)[0]
                    if isinstance(raw_timing, str):
                        timing = raw_timing
                    else:
                        timing_idx = int(raw_timing)
                        timing_classes = list(self.aux.get("timing_classes", ["morning_window", "evening_window", "defer_rain", "none"]))
                        timing = timing_classes[timing_idx] if 0 <= timing_idx < len(timing_classes) else "morning_window"
                else:
                    timing = "morning_window" if irr_mm > 1.5 else "none"
            else:
                demands = {
                    "6h_mm": round(irr_mm * 0.25, 2),
                    "12h_mm": round(irr_mm * 0.5, 2),
                    "24h_mm": round(irr_mm, 2),
                    "48h_mm": round(irr_mm * 1.85, 2),
                }
                timing = "morning_window" if irr_mm > 1.5 else "none"
            engine_used = self.model_name
        else:
            # Transparent deterministic fallback
            et0 = float(payload.get("et0_mm", 4.5) or 4.5)
            rain = float(payload.get("rain_forecast_24h_mm", 0.0) or 0.0)
            m24 = round(max(5.0, min(95.0, effective_m - (et0 * 0.65) + (rain * 0.45))), 2)
            deficit = max(0.0, crop_meta["target_low"] - m24)
            irr_mm = round(deficit * 1.4, 2)
            demands = {
                "6h_mm": round(irr_mm * 0.25, 2),
                "12h_mm": round(irr_mm * 0.5, 2),
                "24h_mm": round(irr_mm, 2),
                "48h_mm": round(irr_mm * 1.8, 2),
            }
            timing = "defer_rain" if rain >= 5.0 else ("morning_window" if irr_mm > 1.5 else "none")
            engine_used = "fao56_deterministic_fallback"

        # Multi-horizon moisture trajectory (1h, 6h, 12h, 24h)
        m1 = round(effective_m + (m24 - effective_m) * 0.06, 2)
        m6 = round(effective_m + (m24 - effective_m) * 0.30, 2)
        m12 = round(effective_m + (m24 - effective_m) * 0.58, 2)

        uncertainty_pp = 3.41 if not missing_sensor else 8.5
        factors = []
        if missing_sensor:
            factors.append("missing_live_sensor_reading")
        if effective_m < crop_meta["target_low"]:
            factors.append("below_crop_target_moisture")
        if float(payload.get("rain_forecast_24h_mm", 0.0) or 0.0) >= 5.0:
            factors.append("meaningful_rain_forecast")
        if float(payload.get("temp_c", 28.0) or 28.0) >= 34.0:
            factors.append("high_evapotranspiration_temperature")

        return {
            "prediction_id": str(uuid.uuid4()),
            "predicted_at": datetime.now(timezone.utc).isoformat(),
            "is_prediction": True,
            "missing_sensor_input": missing_sensor,
            "model_name": engine_used,
            "model_version": self.model_version,
            "feature_schema_version": FEATURE_SCHEMA_VERSION,
            "horizons": {
                "1h_moisture_pct": m1,
                "6h_moisture_pct": m6,
                "12h_moisture_pct": m12,
                "24h_moisture_pct": round(m24, 2),
            },
            "uncertainty_pp": uncertainty_pp,
            "irrigation_requirement": {
                "necessary": bool(irr_mm >= 1.5 and not missing_sensor),
                "estimated_mm": round(irr_mm, 2),
                "demands_by_horizon": demands,
                "recommended_timing": timing,
            },
            "crop_target_band": {
                "low_pct": crop_meta["target_low"],
                "high_pct": crop_meta["target_high"],
                "kc": crop_meta["kc"],
            },
            "top_factors": factors or ["nominal_soil_moisture_balance"],
        }

    def optimize_schedule(self, req: OptimizerRequest) -> OptimizerDecision:
        return optimize_irrigation_schedule(req)

    def get_benchmark_report(self) -> dict[str, Any]:
        self.ensure_loaded()
        if self.benchmark_report is not None:
            return self.benchmark_report
        return {"status": "unavailable", "benchmarks": []}


serving_engine = ServingEngine()
