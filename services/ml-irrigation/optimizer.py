"""Deterministic Irrigation Schedule Optimizer for Verdant Milestone 2.

Separates raw ML predictions from agronomic and hydraulic rule enforcement:
  - Preserves `ml_raw_prediction` cleanly for observability and evaluation.
  - Enforces stale-sensor quarantine, rain deferral, midday evaporation windowing,
    hydraulic pump flow/budget caps, and minimum dose thresholds.
"""
from __future__ import annotations

from dataclasses import dataclass, asdict
from typing import Any


@dataclass
class OptimizerRequest:
    field_id: int
    area_acres: float
    crop_type: str
    growth_stage: str
    soil_moisture_pct: float | None
    data_age_hours: float | None
    ml_predicted_moisture_24h: float
    ml_predicted_irrigation_mm: float
    rain_forecast_24h_mm: float
    target_low_pct: float
    target_high_pct: float
    daily_water_budget_litres: float = 15000.0
    flow_rate_lpm: float | None = None
    current_hour_local: int = 8
    urgent_rain_override_margin: float = 4.0


@dataclass
class OptimizerDecision:
    field_id: int
    action: str  # "irrigate" | "defer_rain" | "no_irrigation" | "verify_soil_reading"
    recommended_window: str  # "immediate" | "morning_06_08" | "evening_17_19" | "after_rain" | "none"
    ml_predicted_moisture_24h: float
    ml_predicted_irrigation_mm: float
    recommended_irrigation_mm: float
    recommended_litres: float
    duration_minutes: float | None
    budget_capped: bool
    reason_codes: list[str]
    constraints_applied: list[str]
    summary: str

    def to_dict(self) -> dict[str, Any]:
        return asdict(self)


def optimize_irrigation_schedule(req: OptimizerRequest) -> OptimizerDecision:
    raw_mm = round(max(0.0, float(req.ml_predicted_irrigation_mm)), 2)
    raw_m24 = round(float(req.ml_predicted_moisture_24h), 2)
    area_m2 = max(0.05, float(req.area_acres)) * 4046.8564
    reasons: list[str] = []
    constraints: list[str] = []

    # 1. Sensor freshness / missing reading safeguard
    if req.soil_moisture_pct is None or (req.data_age_hours is not None and req.data_age_hours > 48.0):
        reasons.append("stale_or_missing_soil_sensor")
        constraints.append("sensor_quarantine_guard")
        return OptimizerDecision(
            field_id=req.field_id,
            action="verify_soil_reading",
            recommended_window="none",
            ml_predicted_moisture_24h=raw_m24,
            ml_predicted_irrigation_mm=raw_mm,
            recommended_irrigation_mm=0.0,
            recommended_litres=0.0,
            duration_minutes=None,
            budget_capped=False,
            reason_codes=reasons,
            constraints_applied=constraints,
            summary="Soil reading is missing or older than 48 hours; inspect field moisture before scheduling water.",
        )

    # 2. Excess moisture guard
    if req.soil_moisture_pct >= req.target_high_pct:
        reasons.append("soil_above_target_high")
        constraints.append("over_irrigation_lockout")
        return OptimizerDecision(
            field_id=req.field_id,
            action="no_irrigation",
            recommended_window="none",
            ml_predicted_moisture_24h=raw_m24,
            ml_predicted_irrigation_mm=raw_mm,
            recommended_irrigation_mm=0.0,
            recommended_litres=0.0,
            duration_minutes=None,
            budget_capped=False,
            reason_codes=reasons,
            constraints_applied=constraints,
            summary=f"Soil moisture ({req.soil_moisture_pct:.1f}%) is already at or above target band ({req.target_high_pct:.0f}%).",
        )

    # 3. Expected meaningful rain check (unless severe crop stress below target_low - margin)
    is_critical_stress = req.soil_moisture_pct < (req.target_low_pct - req.urgent_rain_override_margin)
    if req.rain_forecast_24h_mm >= 5.0 and not is_critical_stress:
        reasons.append(f"meaningful_rain_forecast_{req.rain_forecast_24h_mm:.1f}mm")
        constraints.append("rainfall_deferral_rule")
        return OptimizerDecision(
            field_id=req.field_id,
            action="defer_rain",
            recommended_window="after_rain",
            ml_predicted_moisture_24h=raw_m24,
            ml_predicted_irrigation_mm=raw_mm,
            recommended_irrigation_mm=0.0,
            recommended_litres=0.0,
            duration_minutes=None,
            budget_capped=False,
            reason_codes=reasons,
            constraints_applied=constraints,
            summary=f"Hold watering: {req.rain_forecast_24h_mm:.1f} mm rain forecast within 24h; re-check after rainfall.",
        )

    # 4. Minimum practical dose floor (avoid shallow surface evaporation loss < 2.0 mm)
    if raw_mm < 2.0 and not is_critical_stress:
        reasons.append("below_minimum_effective_dose_2mm")
        constraints.append("evaporation_efficiency_floor")
        return OptimizerDecision(
            field_id=req.field_id,
            action="no_irrigation",
            recommended_window="none",
            ml_predicted_moisture_24h=raw_m24,
            ml_predicted_irrigation_mm=raw_mm,
            recommended_irrigation_mm=0.0,
            recommended_litres=0.0,
            duration_minutes=None,
            budget_capped=False,
            reason_codes=reasons,
            constraints_applied=constraints,
            summary="Projected crop water deficit is minimal (< 2 mm); hold irrigation today.",
        )

    rec_mm = max(2.0, min(45.0, raw_mm))
    if is_critical_stress and rec_mm < 6.0:
        rec_mm = 8.0
        reasons.append("critical_wilting_floor")
        constraints.append("stress_protection_floor")

    rec_litres = round(rec_mm * area_m2, 1)
    budget_capped = False
    if req.daily_water_budget_litres > 0 and rec_litres > req.daily_water_budget_litres:
        rec_litres = round(req.daily_water_budget_litres, 1)
        rec_mm = round(rec_litres / area_m2, 2)
        budget_capped = True
        reasons.append("capped_to_daily_water_budget")
        constraints.append("farm_budget_cap")

    # 5. Optimal diurnal watering window (avoid 11:00..15:59 evaporation losses unless urgent)
    hr = int(req.current_hour_local) % 24
    if is_critical_stress:
        window = "immediate"
        reasons.append("urgent_low_moisture")
    elif hr < 9:
        window = "morning_06_08"
    elif 11 <= hr <= 15:
        window = "evening_17_19"
        constraints.append("midday_evaporation_shift")
        reasons.append("shifted_from_midday_heat")
    elif hr >= 16 and hr <= 20:
        window = "evening_17_19"
    else:
        window = "morning_06_08"

    duration_min: float | None = None
    if req.flow_rate_lpm is not None and req.flow_rate_lpm > 0:
        duration_min = round(rec_litres / req.flow_rate_lpm, 1)

    return OptimizerDecision(
        field_id=req.field_id,
        action="irrigate",
        recommended_window=window,
        ml_predicted_moisture_24h=raw_m24,
        ml_predicted_irrigation_mm=raw_mm,
        recommended_irrigation_mm=round(rec_mm, 2),
        recommended_litres=rec_litres,
        duration_minutes=duration_min,
        budget_capped=budget_capped,
        reason_codes=reasons or ["optimal_crop_replenishment"],
        constraints_applied=constraints,
        summary=f"Apply ~{rec_mm:.1f} mm ({rec_litres:,.0f} L) during {window.replace('_', ' ')}.",
    )
