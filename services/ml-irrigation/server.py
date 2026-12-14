#!/usr/bin/env python3
"""Verdant Milestone 2 Irrigation ML & Schedule Optimizer Serving Service.

ASGI microservice (Starlette + Uvicorn) exposing:
  - GET  /health
  - POST /api/v1/irrigation/predict
  - POST /api/v1/irrigation/schedule
  - POST /api/v1/irrigation/forecast
  - GET  /api/v1/models/status
  - GET  /api/v1/models/metrics
  - GET  /api/v1/irrigation/predictions/{prediction_id}

Protected by bearer / X-Internal-Token authentication (or dev demo-token when APP_ENV=development).
"""
from __future__ import annotations

import json
import math
import os
import sqlite3
import sys
import uuid
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

import joblib
import numpy as np
from starlette.applications import Starlette
from starlette.requests import Request
from starlette.responses import JSONResponse
from starlette.routing import Route

BASE_DIR = Path(__file__).resolve().parent
sys.path.insert(0, str(BASE_DIR))

from features import FEATURE_COLUMNS, FEATURE_SCHEMA_VERSION, build_feature_vector, resolve_crop_stage
from optimizer import OptimizerRequest, optimize_irrigation_schedule
from registry import ModelRegistry

ARTIFACTS_DIR = BASE_DIR / "artifacts"
PRED_DB_PATH = Path(os.environ["ML_PREDICTION_DB_PATH"]) if "ML_PREDICTION_DB_PATH" in os.environ else BASE_DIR / "registry" / "predictions.db"
REPORT_PATH = BASE_DIR / "benchmark_report.json"


def _init_pred_db() -> None:
    PRED_DB_PATH.parent.mkdir(parents=True, exist_ok=True)
    with sqlite3.connect(PRED_DB_PATH) as conn:
        conn.execute("""
            CREATE TABLE IF NOT EXISTS predictions (
                prediction_id TEXT PRIMARY KEY,
                field_id INTEGER NOT NULL,
                model_name TEXT NOT NULL,
                model_version TEXT NOT NULL,
                feature_schema_version TEXT NOT NULL,
                payload_json TEXT NOT NULL,
                response_json TEXT NOT NULL,
                created_at TEXT NOT NULL
            )
        """)
        conn.commit()


class InferenceEngine:
    def __init__(self) -> None:
        self.loaded = False
        self.bundle: dict[str, Any] | None = None
        self.aux: dict[str, Any] | None = None
        self.model_name = None
        self.model_version = None
        self.registry_run = None
        self.registry = ModelRegistry()
        _init_pred_db()
        self.load()

    def load(self) -> None:
        production = next((run for run in self.registry.list_runs() if run.get("stage") == "production"
                           and run.get("feature_schema_version") == FEATURE_SCHEMA_VERSION), None)
        if production is None:
            return
        bundle_path = ARTIFACTS_DIR / Path(production["artifact_path"]).name
        if not bundle_path.is_file():
            return
        self.bundle = joblib.load(bundle_path)
        self.model_name = production["model_name"]
        self.model_version = production["version"]
        self.registry_run = production
        self.loaded = True
        aux_path = ARTIFACTS_DIR / "multi_horizon_and_timing.joblib"
        if aux_path.is_file():
            self.aux = joblib.load(aux_path)

    def predict(self, payload: dict[str, Any]) -> dict[str, Any]:
        if not self.loaded:
            self.load()
        if not self.loaded or self.bundle is None:
            raise RuntimeError("Trained irrigation models not found; run train_benchmark.py first")

        payload = dict(payload)
        now = datetime.now(timezone.utc)
        required = {
            "moisture_now": ("soil_moisture_pct", 0, 100),
            "weather_temp_c": ("temp_c", -60, 65),
            "weather_humidity_pct": ("humidity_pct", 0, 100),
            "rain_forecast_24h_mm": ("rain_forecast_24h_mm", 0, 1000),
            "area_acres": ("area_acres", 0.001, 1000000),
        }
        for key, (alias, lower, upper) in required.items():
            value = payload.get(key, payload.get(alias))
            if isinstance(value, bool) or not isinstance(value, (int, float)) or not lower <= value <= upper:
                raise ValueError(f"{key} is required and must be within {lower}–{upper}")
            payload[key] = float(value)
        for key in ("crop_type", "soil_type", "growth_stage"):
            if not isinstance(payload.get(key), str) or not payload[key].strip():
                raise ValueError(f"{key} is required")
        payload.setdefault("hour_of_day", now.hour)
        payload.setdefault("day_of_year", now.timetuple().tm_yday)
        vec = build_feature_vector(payload, impute_missing=True).reshape(1, -1)
        imputed_features = [col for col, missing in zip(FEATURE_COLUMNS, np.isnan(vec[0])) if missing]
        m_raw = float(self.bundle["moisture"].predict(vec)[0])
        if self.bundle.get("moisture_target_mode") == "residual_delta":
            m_now = payload["moisture_now"]
            m24 = float(np.clip(m_now + m_raw, 0.0, 100.0))
        else:
            m24 = float(np.clip(m_raw, 0.0, 100.0))
        irr_mm = float(np.clip(self.bundle["irrigation"].predict(vec)[0], 0.0, 45.0))

        crop_meta = resolve_crop_stage(
            str(payload.get("crop_type", "tomato")),
            str(payload.get("growth_stage", "vegetative")),
            str(payload.get("soil_type", "loamy")),
        )
        demands = {"24h_mm": round(irr_mm, 2)}
        timing = None
        if self.aux is not None:
            d_raw = np.clip(self.aux["demand_model"].predict(vec)[0], 0.0, 90.0)
            demands = {
                "6h_mm": round(float(d_raw[0]), 2),
                "12h_mm": round(float(d_raw[1]), 2),
                "24h_mm": round(float(d_raw[2]), 2),
                "48h_mm": round(float(d_raw[3]), 2),
            }
            timing = str(self.aux["timing_clf"].predict(vec)[0])

        pred_id = "pred-" + str(uuid.uuid4())[:12]
        field_id = int(payload.get("field_id", 0))
        area_acres = float(payload["area_acres"])
        area_m2 = max(0.05, area_acres) * 4046.8564

        if not math.isfinite(m24) or not math.isfinite(irr_mm):
            raise ValueError("Model did not return finite outputs")
        out = {
            "prediction_id": pred_id,
            "field_id": field_id,
            "model_name": self.model_name,
            "model_version": self.model_version,
            "registry_run_id": self.registry_run["run_id"],
            "imputed_features": imputed_features,
            "feature_schema_version": FEATURE_SCHEMA_VERSION,
            "raw_ml_prediction": {
                "predicted_moisture_24h_pct": round(m24, 2),
                "predicted_irrigation_mm": round(irr_mm, 2),
                "predicted_irrigation_litres": round(irr_mm * area_m2, 1),
                "predicted_timing_window": timing,
                "horizon_water_demand": demands,
            },
            "crop_hydraulics": crop_meta,
            "generated_at": datetime.now(timezone.utc).isoformat(),
        }
        self._save_prediction(pred_id, field_id, payload, out)
        return out

    def _save_prediction(self, pred_id: str, field_id: int, req_payload: dict[str, Any], resp_payload: dict[str, Any]) -> None:
        with sqlite3.connect(PRED_DB_PATH) as conn:
            conn.execute(
                """
                INSERT INTO predictions (prediction_id, field_id, model_name, model_version, feature_schema_version, payload_json, response_json, created_at)
                VALUES (?, ?, ?, ?, ?, ?, ?, ?)
                """,
                (pred_id, field_id, self.model_name, self.model_version, FEATURE_SCHEMA_VERSION, json.dumps(req_payload), json.dumps(resp_payload), resp_payload["generated_at"]),
            )
            conn.commit()

    def get_prediction(self, pred_id: str) -> dict[str, Any] | None:
        with sqlite3.connect(PRED_DB_PATH) as conn:
            row = conn.execute("SELECT response_json FROM predictions WHERE prediction_id = ?", (pred_id,)).fetchone()
        return json.loads(row[0]) if row else None


ENGINE = InferenceEngine()


def _authorized(request: Request) -> bool:
    env_mode = os.getenv("APP_ENV", "development").lower()
    expected_internal = os.getenv("ML_SERVICE_TOKEN", "").strip()
    auth_hdr = request.headers.get("authorization", "")
    internal_hdr = request.headers.get("x-internal-token", "")
    if expected_internal and internal_hdr == expected_internal:
        return True
    if auth_hdr.startswith("Bearer "):
        tok = auth_hdr[7:].strip()
        if expected_internal and tok == expected_internal:
            return True
        if env_mode == "development" and tok:
            return True
    return False


async def health(request: Request) -> JSONResponse:
    return JSONResponse({"status": "ok", "model_loaded": ENGINE.loaded, "feature_schema_version": FEATURE_SCHEMA_VERSION})


async def predict_endpoint(request: Request) -> JSONResponse:
    if not _authorized(request):
        return JSONResponse({"detail": "Unauthorized"}, status_code=401)
    try:
        payload = await request.json()
        res = ENGINE.predict(payload)
        return JSONResponse(res)
    except Exception as exc:
        return JSONResponse({"detail": str(exc)}, status_code=400)


async def schedule_endpoint(request: Request) -> JSONResponse:
    if not _authorized(request):
        return JSONResponse({"detail": "Unauthorized"}, status_code=401)
    try:
        payload = await request.json()
        ml_res = ENGINE.predict(payload)
        raw = ml_res["raw_ml_prediction"]
        hy = ml_res["crop_hydraulics"]

        raw_moist = payload.get("moisture_now")
        moist_val = float(raw_moist) if raw_moist is not None else None
        age_raw = payload.get("data_age_hours")
        age_val = float(age_raw) if age_raw is not None else None

        opt_req = OptimizerRequest(
            field_id=int(payload.get("field_id", 0)),
            area_acres=float(payload["area_acres"]),
            crop_type=str(payload.get("crop_type", "tomato")),
            growth_stage=str(payload.get("growth_stage", "vegetative")),
            soil_moisture_pct=moist_val,
            data_age_hours=age_val,
            ml_predicted_moisture_24h=raw["predicted_moisture_24h_pct"],
            ml_predicted_irrigation_mm=raw["predicted_irrigation_mm"],
            rain_forecast_24h_mm=float(payload.get("rain_forecast_24h_mm", 0.0) or 0.0),
            target_low_pct=float(payload.get("target_low_pct") or (hy["pwp_pct"] + 0.25 * (hy["fc_pct"] - hy["pwp_pct"]))),
            target_high_pct=float(payload.get("target_high_pct") or hy["fc_pct"]),
            daily_water_budget_litres=float(payload["daily_water_budget_litres"]),
            flow_rate_lpm=float(payload["flow_rate_lpm"]) if payload.get("flow_rate_lpm") else None,
            current_hour_local=int(payload.get("hour_of_day", datetime.now(timezone.utc).hour)),
        )
        decision = optimize_irrigation_schedule(opt_req).to_dict()
        return JSONResponse({
            **ml_res,
            "optimized_schedule": decision,
        })
    except Exception as exc:
        return JSONResponse({"detail": str(exc)}, status_code=400)


async def forecast_endpoint(request: Request) -> JSONResponse:
    if not _authorized(request):
        return JSONResponse({"detail": "Unauthorized"}, status_code=401)
    try:
        payload = await request.json()
        ml_res = ENGINE.predict(payload)
        raw = ml_res["raw_ml_prediction"]
        return JSONResponse({
            "prediction_id": ml_res["prediction_id"],
            "field_id": ml_res["field_id"],
            "feature_schema_version": ml_res["feature_schema_version"],
            "horizon_water_demand": raw["horizon_water_demand"],
            "predicted_moisture_24h_pct": raw["predicted_moisture_24h_pct"],
            "model_name": ml_res["model_name"],
            "generated_at": ml_res["generated_at"],
        })
    except Exception as exc:
        return JSONResponse({"detail": str(exc)}, status_code=400)


async def models_status(request: Request) -> JSONResponse:
    if not _authorized(request):
        return JSONResponse({"detail": "Unauthorized"}, status_code=401)
    runs = ENGINE.registry.list_runs()
    active = {**ENGINE.registry_run, "model_version": ENGINE.model_version} if ENGINE.registry_run else None
    return JSONResponse({
        "service_ready": ENGINE.loaded,
        "active_model": active if ENGINE.loaded else None,
        "registered_runs_count": len(runs),
        "feature_schema_version": FEATURE_SCHEMA_VERSION,
        "feature_count": len(FEATURE_COLUMNS),
    })


async def models_metrics(request: Request) -> JSONResponse:
    if not _authorized(request):
        return JSONResponse({"detail": "Unauthorized"}, status_code=401)
    if REPORT_PATH.exists():
        return JSONResponse(json.loads(REPORT_PATH.read_text()))
    return JSONResponse({"benchmarks": [], "runs": ENGINE.registry.list_runs()})


async def get_prediction(request: Request) -> JSONResponse:
    if not _authorized(request):
        return JSONResponse({"detail": "Unauthorized"}, status_code=401)
    pred_id = request.path_params["prediction_id"]
    found = ENGINE.get_prediction(pred_id)
    if not found:
        return JSONResponse({"detail": "Prediction not found"}, status_code=404)
    return JSONResponse(found)


app = Starlette(
    routes=[
        Route("/health", health, methods=["GET"]),
        Route("/api/v1/irrigation/predict", predict_endpoint, methods=["POST"]),
        Route("/api/v1/irrigation/schedule", schedule_endpoint, methods=["POST"]),
        Route("/api/v1/irrigation/forecast", forecast_endpoint, methods=["POST"]),
        Route("/api/v1/models/status", models_status, methods=["GET"]),
        Route("/api/v1/models/metrics", models_metrics, methods=["GET"]),
        Route("/api/v1/irrigation/predictions/{prediction_id}", get_prediction, methods=["GET"]),
    ]
)

if __name__ == "__main__":
    import uvicorn

    port = int(os.getenv("ML_SERVICE_PORT", os.getenv("PORT", "8005")))
    host = os.getenv("ML_SERVICE_HOST", "0.0.0.0")
    uvicorn.run(app, host=host, port=port)
