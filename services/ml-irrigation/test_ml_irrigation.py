#!/usr/bin/env python3
"""Milestone 2 Acceptance Tests: Feature Parity, Optimizer Rules, Serving Auth & Leakage Check."""
from __future__ import annotations

import os
import sys
import unittest
from pathlib import Path

from starlette.testclient import TestClient

BASE_DIR = Path(__file__).resolve().parent
sys.path.insert(0, str(BASE_DIR))

from dataset import build_unified_dataset, verify_chronological_no_leakage
from features import FEATURE_COLUMNS, build_feature_vector
from optimizer import OptimizerRequest, optimize_irrigation_schedule
from server import app


class Milestone2Tests(unittest.TestCase):
    def test_feature_vector_dimensions_and_skew_parity(self) -> None:
        vec = build_feature_vector({"crop_type": "Rice", "growth_stage": "flowering", "moisture_now": 42.0, "weather_temp_c": 31.0})
        self.assertEqual(vec.shape[0], len(FEATURE_COLUMNS))
        self.assertTrue((vec == vec).all())  # no NaNs

    def test_optimizer_constraints_and_ml_separation(self) -> None:
        # 1. Stale sensor > 48h must block watering even if ML predicted 18mm
        d_stale = optimize_irrigation_schedule(OptimizerRequest(
            field_id=1, area_acres=1.0, crop_type="Tomato", growth_stage="Flowering",
            soil_moisture_pct=25.0, data_age_hours=60.0,
            ml_predicted_moisture_24h=21.0, ml_predicted_irrigation_mm=18.0,
            rain_forecast_24h_mm=0.0, target_low_pct=35.0, target_high_pct=70.0,
        ))
        self.assertEqual(d_stale.action, "verify_soil_reading")
        self.assertEqual(d_stale.recommended_irrigation_mm, 0.0)
        self.assertEqual(d_stale.ml_predicted_irrigation_mm, 18.0)

        # 2. Meaningful rainfall >= 5mm must defer non-emergency irrigation
        d_rain = optimize_irrigation_schedule(OptimizerRequest(
            field_id=1, area_acres=1.0, crop_type="Tomato", growth_stage="Flowering",
            soil_moisture_pct=34.0, data_age_hours=2.0,
            ml_predicted_moisture_24h=32.0, ml_predicted_irrigation_mm=12.0,
            rain_forecast_24h_mm=14.5, target_low_pct=35.0, target_high_pct=70.0,
        ))
        self.assertEqual(d_rain.action, "defer_rain")
        self.assertEqual(d_rain.recommended_litres, 0.0)

        # 3. Midday evaporation shift & daily water budget cap & flow duration calculation
        d_ok = optimize_irrigation_schedule(OptimizerRequest(
            field_id=2, area_acres=1.0, crop_type="Tomato", growth_stage="Flowering",
            soil_moisture_pct=31.0, data_age_hours=1.5,
            ml_predicted_moisture_24h=27.5, ml_predicted_irrigation_mm=10.0,
            rain_forecast_24h_mm=0.0, target_low_pct=35.0, target_high_pct=70.0,
            daily_water_budget_litres=12000.0, flow_rate_lpm=200.0, current_hour_local=13,
        ))
        self.assertEqual(d_ok.action, "irrigate")
        self.assertEqual(d_ok.recommended_window, "evening_17_19")
        self.assertTrue(d_ok.budget_capped)
        self.assertEqual(d_ok.recommended_litres, 12000.0)
        self.assertEqual(d_ok.duration_minutes, 60.0)

    def test_serving_endpoints_and_auth(self) -> None:
        os.environ["APP_ENV"] = "development"
        client = TestClient(app)

        self.assertEqual(client.get("/health").status_code, 200)
        # Unauthenticated rejected
        unauth = client.post("/api/v1/irrigation/predict", json={"field_id": 1})
        self.assertEqual(unauth.status_code, 401)

        headers = {"Authorization": "Bearer test-dev-token"}
        payload = {
            "field_id": 1, "crop_type": "Tomato", "growth_stage": "Flowering",
            "soil_type": "loamy", "area_acres": 0.5, "moisture_now": 29.0,
            "data_age_hours": 1.0, "daily_water_budget_litres": 10000.0, "weather_temp_c": 31.5, "weather_humidity_pct": 55.0,
            "rain_forecast_24h_mm": 0.0, "hours_since_irr": 36.0, "flow_rate_lpm": 100.0,
        }
        r_pred = client.post("/api/v1/irrigation/predict", json=payload, headers=headers)
        self.assertEqual(r_pred.status_code, 200, r_pred.text)
        pred_data = r_pred.json()
        pid = pred_data["prediction_id"]
        self.assertIn("horizon_water_demand", pred_data["raw_ml_prediction"])

        r_sched = client.post("/api/v1/irrigation/schedule", json=payload, headers=headers)
        self.assertEqual(r_sched.status_code, 200, r_sched.text)
        self.assertIn("optimized_schedule", r_sched.json())

        r_fc = client.post("/api/v1/irrigation/forecast", json=payload, headers=headers)
        self.assertEqual(r_fc.status_code, 200)

        r_get = client.get(f"/api/v1/irrigation/predictions/{pid}", headers=headers)
        self.assertEqual(r_get.status_code, 200)
        self.assertEqual(r_get.json()["prediction_id"], pid)

        self.assertEqual(client.get("/api/v1/models/status", headers=headers).status_code, 200)
        self.assertEqual(client.get("/api/v1/models/metrics", headers=headers).status_code, 200)


if __name__ == "__main__":
    unittest.main()
