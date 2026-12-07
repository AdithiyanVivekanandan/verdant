"""Agronomic parameters, FAO-56 water balance, crop target bands, growth stage tracking, soil pH, and next-crop prediction."""

from __future__ import annotations

import math
from datetime import datetime, timezone
from typing import Any, Optional

CROP_BANDS: dict[str, tuple[float, float, float]] = {
    # (low_pct, high_pct, kc)
    "rice": (42.0, 65.0, 1.15),
    "paddy": (42.0, 65.0, 1.15),
    "tomato": (28.0, 46.0, 1.05),
    "wheat": (26.0, 44.0, 1.00),
    "maize": (28.0, 46.0, 1.10),
    "corn": (28.0, 46.0, 1.10),
    "cotton": (24.0, 42.0, 1.05),
    "sugarcane": (34.0, 54.0, 1.20),
    "zucchini": (28.0, 45.0, 0.95),
    "olive": (26.0, 45.0, 0.70),
    "blueberry": (30.0, 48.0, 1.00),
    "blackgram": (24.0, 40.0, 0.85),
    "groundnut": (25.0, 42.0, 0.95),
    "chickpea": (22.0, 38.0, 0.80),
    "onion": (30.0, 48.0, 1.00),
}

CROP_PH_BANDS: dict[str, tuple[float, float]] = {
    "rice": (5.5, 7.0),
    "paddy": (5.5, 7.0),
    "tomato": (6.0, 6.8),
    "wheat": (6.0, 7.5),
    "maize": (5.8, 7.0),
    "corn": (5.8, 7.0),
    "cotton": (6.0, 7.8),
    "sugarcane": (6.0, 7.5),
    "zucchini": (6.0, 7.5),
    "olive": (6.5, 8.0),
    "blueberry": (4.5, 5.5),
    "blackgram": (6.0, 7.5),
    "groundnut": (6.0, 7.0),
    "chickpea": (6.0, 7.5),
    "onion": (6.0, 7.0),
}

# Total cycle days & stage breakpoints (fraction of cycle)
CROP_CYCLES_DAYS: dict[str, int] = {
    "tomato": 110,
    "rice": 130,
    "paddy": 130,
    "zucchini": 65,
    "olive": 180,
    "cotton": 160,
    "wheat": 120,
    "maize": 105,
    "corn": 105,
    "sugarcane": 300,
    "blueberry": 150,
    "blackgram": 75,
    "groundnut": 115,
    "chickpea": 100,
    "onion": 120,
}

STAGE_SEQUENCE: list[tuple[str, float, float]] = [
    ("Initial / Seedling", 0.0, 0.18),
    ("Vegetative", 0.18, 0.48),
    ("Flowering", 0.48, 0.72),
    ("Fruiting / Grain Fill", 0.72, 0.90),
    ("Maturity / Harvest", 0.90, 1.01),
]

SOIL_OFFSET: dict[str, float] = {
    "sandy": -4.0,
    "sandy loam": -2.0,
    "loam": 0.0,
    "loamy": 0.0,
    "clay loam": 2.0,
    "clay": 4.0,
    "peat": 5.0,
}

DEFAULT_SOIL_PH: dict[str, float] = {
    "sandy": 6.1,
    "sandy loam": 6.3,
    "loam": 6.6,
    "loamy": 6.6,
    "clay loam": 6.9,
    "clay": 7.2,
    "peat": 5.6,
}


def crop_thresholds(crop_type: str, soil_type: str = "loam", growth_stage: str = "vegetative") -> dict[str, Any]:
    c = (crop_type or "tomato").strip().lower()
    low, high, kc = CROP_BANDS.get(c, (26.0, 45.0, 1.0))
    s_adj = SOIL_OFFSET.get((soil_type or "loam").strip().lower(), 0.0)
    st = (growth_stage or "vegetative").strip().lower()
    if "flower" in st or "fruit" in st or "grain" in st:
        kc = round(kc * 1.10, 2)
    elif "init" in st or "seed" in st:
        kc = round(kc * 0.65, 2)
    elif "harvest" in st or "matur" in st:
        kc = round(kc * 0.75, 2)
    return {
        "threshold_low": round(max(10.0, low + s_adj), 1),
        "threshold_high": round(min(85.0, high + s_adj), 1),
        "kc": kc,
        "crop_band": c in CROP_BANDS,
        "soil_adjusted": s_adj != 0.0,
    }


def compute_crop_growth_stage(
    crop_type: str,
    sowing_date: Optional[datetime],
    fallback_stage: str = "vegetative",
) -> dict[str, Any]:
    """Automatically track current crop growth stage from sowing date and crop lifecycle."""
    c = (crop_type or "tomato").strip().lower()
    total_days = CROP_CYCLES_DAYS.get(c, 110)

    if sowing_date is not None:
        sd = sowing_date if sowing_date.tzinfo is not None else sowing_date.replace(tzinfo=timezone.utc)
        days_elapsed = max(1, (datetime.now(timezone.utc) - sd).days)
        frac = min(1.0, days_elapsed / float(total_days))
        stage_name = STAGE_SEQUENCE[-1][0]
        next_stage = "Harvest Ready"
        days_to_next = 0
        for idx, (name, start_f, end_f) in enumerate(STAGE_SEQUENCE):
            if start_f <= frac < end_f:
                stage_name = name
                if idx + 1 < len(STAGE_SEQUENCE):
                    next_stage = STAGE_SEQUENCE[idx + 1][0]
                    days_to_next = max(1, int(round((end_f * total_days) - days_elapsed)))
                else:
                    next_stage = "Post-Harvest Rotation"
                    days_to_next = max(0, total_days - days_elapsed)
                break
        return {
            "current_stage": stage_name,
            "auto_tracked": True,
            "days_since_sowing": days_elapsed,
            "total_cycle_days": total_days,
            "progress_pct": round(frac * 100.0, 1),
            "next_stage": next_stage,
            "days_to_next_stage": days_to_next,
        }

    # Estimate progress from declared fallback stage
    fb = (fallback_stage or "vegetative").strip().lower()
    est_frac = 0.35
    stage_name = "Vegetative"
    next_stage = "Flowering"
    if "init" in fb or "seed" in fb:
        est_frac, stage_name, next_stage = 0.12, "Initial / Seedling", "Vegetative"
    elif "flower" in fb:
        est_frac, stage_name, next_stage = 0.60, "Flowering", "Fruiting / Grain Fill"
    elif "fruit" in fb or "grain" in fb:
        est_frac, stage_name, next_stage = 0.80, "Fruiting / Grain Fill", "Maturity / Harvest"
    elif "matur" in fb or "harvest" in fb:
        est_frac, stage_name, next_stage = 0.94, "Maturity / Harvest", "Post-Harvest Rotation"

    days_elapsed = int(round(est_frac * total_days))
    return {
        "current_stage": stage_name,
        "auto_tracked": False,
        "days_since_sowing": days_elapsed,
        "total_cycle_days": total_days,
        "progress_pct": round(est_frac * 100.0, 1),
        "next_stage": next_stage,
        "days_to_next_stage": max(1, int(round(0.15 * total_days))),
    }


def evaluate_soil_ph(crop_type: str, ph: Optional[float], soil_type: str = "loam") -> dict[str, Any]:
    """Evaluate soil pH against crop optimal band and provide actionable guidance."""
    c = (crop_type or "tomato").strip().lower()
    opt_low, opt_high = CROP_PH_BANDS.get(c, (6.0, 7.2))
    effective_ph = ph if ph is not None else DEFAULT_SOIL_PH.get((soil_type or "loam").strip().lower(), 6.5)
    is_estimated = ph is None

    if effective_ph < opt_low - 0.5:
        status_code = "acidic"
        advice = f"Soil pH {effective_ph:.1f} is acidic for {crop_type} (target {opt_low:.1f}–{opt_high:.1f}). Apply agricultural lime at 250–400 kg/acre before next cycle."
    elif effective_ph < opt_low:
        status_code = "slightly_acidic"
        advice = f"Soil pH {effective_ph:.1f} is slightly below {opt_low:.1f}. Monitor calcium/magnesium uptake; light dolomitic lime can buffer."
    elif effective_ph > opt_high + 0.5:
        status_code = "alkaline"
        advice = f"Soil pH {effective_ph:.1f} is alkaline for {crop_type} (target {opt_low:.1f}–{opt_high:.1f}). Incorporate gypsum and organic compost to improve micronutrient availability."
    elif effective_ph > opt_high:
        status_code = "slightly_alkaline"
        advice = f"Soil pH {effective_ph:.1f} is slightly above {opt_high:.1f}. Add organic matter or elemental sulfur gradually."
    else:
        status_code = "optimal"
        advice = f"Soil pH {effective_ph:.1f} is within optimal {opt_low:.1f}–{opt_high:.1f} range for {crop_type}."

    return {
        "ph": round(float(effective_ph), 2),
        "estimated": is_estimated,
        "optimal_min": opt_low,
        "optimal_max": opt_high,
        "status": status_code,
        "advice": advice,
    }


def compute_fao56_balance(
    *,
    current_moisture: float,
    threshold_low: float,
    threshold_high: float,
    area_acres: float,
    kc: float = 1.0,
    temp_c: float = 28.0,
    rainfall_mm: float = 0.0,
) -> dict[str, Any]:
    et0 = round(max(2.0, min(8.5, 0.0023 * (temp_c + 17.8) * math.sqrt(8.5) * 15.0)), 2)
    etc = round(et0 * kc, 2)
    eff_rain = round(rainfall_mm * 0.75, 2)
    deficit_pct = max(0.0, threshold_low - current_moisture)
    # 1% volumetric moisture ~ 1.4 mm in effective root zone
    net_mm = round(max(0.0, (deficit_pct * 1.4) + max(0.0, etc - eff_rain) * 0.5), 2)
    if current_moisture >= threshold_high:
        net_mm = 0.0
    area_m2 = max(0.05, area_acres) * 4046.8564
    litres = round(net_mm * area_m2, 0)
    return {
        "et0_mm": et0,
        "etc_mm": etc,
        "effective_rain_mm": eff_rain,
        "net_irrigation_mm": net_mm,
        "recommended_litres": litres,
    }


CROP_CATALOG: list[dict[str, Any]] = [
    {
        "crop": "Blackgram",
        "family": "legume",
        "ph_min": 6.0,
        "ph_max": 7.5,
        "water_need": "low",
        "water_mm": 320,
        "soils": ["loam", "clay loam", "sandy loam"],
        "yield_t_acre": 0.65,
        "net_profit_inr_acre": 28500,
        "cycle_days": 75,
        "benefit": "Fixes atmospheric nitrogen (+25–35 kg N/ha) and breaks cereal/solanaceous pest cycles.",
    },
    {
        "crop": "Tomato",
        "family": "solanaceae",
        "ph_min": 6.0,
        "ph_max": 6.8,
        "water_need": "medium",
        "water_mm": 520,
        "soils": ["loam", "sandy loam", "clay loam"],
        "yield_t_acre": 14.5,
        "net_profit_inr_acre": 72000,
        "cycle_days": 110,
        "benefit": "High-value horticultural crop with strong market return under drip/scheduled irrigation.",
    },
    {
        "crop": "Groundnut",
        "family": "legume",
        "ph_min": 6.0,
        "ph_max": 7.0,
        "water_need": "low-medium",
        "water_mm": 400,
        "soils": ["sandy loam", "sandy", "loam"],
        "yield_t_acre": 1.15,
        "net_profit_inr_acre": 38000,
        "cycle_days": 115,
        "benefit": "Nitrogen-fixing oilseed ideal for light/loamy soils with moderate water availability.",
    },
    {
        "crop": "Maize",
        "family": "cereal",
        "ph_min": 5.8,
        "ph_max": 7.0,
        "water_need": "medium",
        "water_mm": 500,
        "soils": ["loam", "clay loam", "sandy loam"],
        "yield_t_acre": 2.8,
        "net_profit_inr_acre": 34000,
        "cycle_days": 105,
        "benefit": "Responsive to balanced moisture and builds biomass; rotates well after legumes or vegetables.",
    },
    {
        "crop": "Cotton",
        "family": "malvaceae",
        "ph_min": 6.0,
        "ph_max": 7.8,
        "water_need": "medium",
        "water_mm": 580,
        "soils": ["clay loam", "clay", "loam"],
        "yield_t_acre": 1.0,
        "net_profit_inr_acre": 42000,
        "cycle_days": 160,
        "benefit": "Deep-rooted fiber crop suited to heavier soils and slightly alkaline pH.",
    },
    {
        "crop": "Onion",
        "family": "allium",
        "ph_min": 6.0,
        "ph_max": 7.0,
        "water_need": "medium",
        "water_mm": 450,
        "soils": ["loam", "sandy loam"],
        "yield_t_acre": 10.5,
        "net_profit_inr_acre": 64000,
        "cycle_days": 120,
        "benefit": "High profit per acre in well-drained loam with frequent light irrigation.",
    },
    {
        "crop": "Chickpea",
        "family": "legume",
        "ph_min": 6.0,
        "ph_max": 7.5,
        "water_need": "low",
        "water_mm": 280,
        "soils": ["clay loam", "loam", "sandy loam"],
        "yield_t_acre": 0.9,
        "net_profit_inr_acre": 31000,
        "cycle_days": 100,
        "benefit": "Drought-resilient legume that thrives on residual soil moisture and enriches soil N.",
    },
    {
        "crop": "Wheat",
        "family": "cereal",
        "ph_min": 6.0,
        "ph_max": 7.5,
        "water_need": "medium",
        "water_mm": 450,
        "soils": ["loam", "clay loam", "clay"],
        "yield_t_acre": 2.1,
        "net_profit_inr_acre": 32000,
        "cycle_days": 120,
        "benefit": "Reliable staple rotation crop after paddy or legumes with predictable water demand.",
    },
    {
        "crop": "Zucchini",
        "family": "cucurbit",
        "ph_min": 6.0,
        "ph_max": 7.5,
        "water_need": "medium",
        "water_mm": 380,
        "soils": ["loam", "sandy loam"],
        "yield_t_acre": 9.0,
        "net_profit_inr_acre": 52000,
        "cycle_days": 65,
        "benefit": "Fast 65-day harvest cycle maximizing seasonal turnover and water-use efficiency.",
    },
    {
        "crop": "Rice",
        "family": "cereal",
        "ph_min": 5.5,
        "ph_max": 7.0,
        "water_need": "high",
        "water_mm": 1100,
        "soils": ["clay", "clay loam", "loam"],
        "yield_t_acre": 2.6,
        "net_profit_inr_acre": 36000,
        "cycle_days": 130,
        "benefit": "Best suited for high-moisture clay/clay-loam fields with abundant water supply.",
    },
]

CROP_FAMILY_MAP: dict[str, str] = {
    "tomato": "solanaceae",
    "rice": "cereal",
    "paddy": "cereal",
    "wheat": "cereal",
    "maize": "cereal",
    "corn": "cereal",
    "zucchini": "cucurbit",
    "cotton": "malvaceae",
    "olive": "oleaceae",
    "blackgram": "legume",
    "groundnut": "legume",
    "chickpea": "legume",
    "onion": "allium",
    "sugarcane": "cereal",
}


def predict_next_best_crops(
    *,
    current_crop: str,
    soil_type: str,
    soil_ph: float,
    avg_moisture: float,
    area_acres: float,
    water_budget_litres: Optional[float] = None,
    rainfall_7d_mm: float = 0.0,
) -> list[dict[str, Any]]:
    """Rank top 3 next-best crops for rotation, soil pH, water fit, yield, and profit."""
    cur_lower = (current_crop or "").strip().lower()
    cur_family = CROP_FAMILY_MAP.get(cur_lower, "other")
    soil_lower = (soil_type or "loam").strip().lower()

    # Estimate daily water availability per acre
    budget_per_acre = (water_budget_litres / max(0.2, area_acres)) if water_budget_litres else 12000.0
    water_rich = avg_moisture >= 42.0 or rainfall_7d_mm >= 25.0 or budget_per_acre >= 18000.0
    water_scarce = avg_moisture < 30.0 and rainfall_7d_mm < 5.0 and budget_per_acre < 9000.0

    scored: list[dict[str, Any]] = []
    for item in CROP_CATALOG:
        if item["crop"].lower() == cur_lower:
            continue

        score = 62.0
        reasons: list[str] = []

        # 1. Rotation synergy
        if item["family"] != cur_family:
            score += 12.0
            if item["family"] == "legume":
                score += 8.0
                reasons.append(f"Legume rotation restores nitrogen after {current_crop}")
            else:
                reasons.append(f"Breaks {cur_family} pest/disease cycle")
        else:
            score -= 14.0

        # 2. Soil pH compatibility
        if item["ph_min"] <= soil_ph <= item["ph_max"]:
            score += 14.0
            reasons.append(f"Ideal for current soil pH {soil_ph:.1f}")
        else:
            dist = min(abs(soil_ph - item["ph_min"]), abs(soil_ph - item["ph_max"]))
            score -= min(22.0, dist * 16.0)

        # 3. Soil texture match
        if any(s in soil_lower or soil_lower in s for s in item["soils"]):
            score += 7.0
            reasons.append(f"Thrives in {soil_type} soil")

        # 4. Water fit
        if item["water_need"] == "high" and not water_rich:
            score -= 22.0
        elif item["water_need"] == "low" and water_scarce:
            score += 12.0
            reasons.append("Low water demand fits current moisture & budget")
        elif item["water_need"] in {"low-medium", "medium"}:
            score += 5.0

        # 5. Profit boost (normalized)
        profit_bonus = min(8.0, item["net_profit_inr_acre"] / 10000.0)
        score += profit_bonus

        final_score = int(round(max(25.0, min(98.0, score))))
        est_total_profit = int(round(item["net_profit_inr_acre"] * max(0.2, area_acres)))
        est_total_yield = round(item["yield_t_acre"] * max(0.2, area_acres), 2)

        scored.append({
            "crop": item["crop"],
            "family": item["family"],
            "match_score": final_score,
            "expected_yield_t_acre": item["yield_t_acre"],
            "expected_total_yield_tonnes": est_total_yield,
            "estimated_profit_inr_acre": item["net_profit_inr_acre"],
            "estimated_total_profit_inr": est_total_profit,
            "water_need": item["water_need"],
            "water_mm_season": item["water_mm"],
            "cycle_days": item["cycle_days"],
            "ph_range": f"{item['ph_min']:.1f}–{item['ph_max']:.1f}",
            "reasons": reasons[:3],
            "agronomic_benefit": item["benefit"],
        })

    scored.sort(key=lambda x: (x["match_score"], x["estimated_profit_inr_acre"]), reverse=True)
    return scored[:3]
