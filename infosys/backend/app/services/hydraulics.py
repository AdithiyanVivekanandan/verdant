"""Realistic hydraulic pipe, motor pump, friction loss, and far-edge water-spread physics."""

from __future__ import annotations

import math
from typing import Any

METHOD_UNIFORMITY: dict[str, float] = {
    "drip": 0.90,
    "sprinkler": 0.78,
    "furrow": 0.65,
    "flood": 0.55,
}


def compute_irrigation_hydraulics(
    *,
    area_acres: float,
    irrigation_method: str = "drip",
    pipe_diameter_mm: float = 50.0,
    distance_from_motor_m: float = 120.0,
    motor_hp: float = 3.0,
    target_depth_mm: float = 4.0,
) -> dict[str, Any]:
    """Calculate pipe flow volume, Hazen-Williams head loss, far-edge water layer, and motor runtime."""
    method = (irrigation_method or "drip").strip().lower()
    du = METHOD_UNIFORMITY.get(method, 0.80)

    d_m = max(0.015, float(pipe_diameter_mm) / 1000.0)
    dist_m = max(1.0, float(distance_from_motor_m))
    hp = max(0.5, float(motor_hp))
    depth_mm = max(0.0, float(target_depth_mm))
    area_m2 = max(100.0, float(area_acres) * 4046.8564)

    # Pipe cross-section & safe velocity cap (2.1 m/s for PVC/HDPE)
    pipe_area_m2 = math.pi * (d_m / 2.0) ** 2
    pump_head_m = 14.0 + hp * 1.6
    q_pump_m3s = (hp * 746.0 * 0.68) / (9810.0 * pump_head_m)
    q_pipe_cap_m3s = pipe_area_m2 * 2.1
    q_m3s = min(q_pump_m3s, q_pipe_cap_m3s)

    velocity_ms = q_m3s / pipe_area_m2
    nominal_lpm = q_m3s * 60000.0

    # Hazen-Williams friction head loss (C = 140 for PVC/HDPE)
    c_hw = 140.0
    head_loss_m = 10.67 * dist_m * (q_m3s ** 1.852) * (c_hw ** -1.852) * (d_m ** -4.87)
    head_loss_m = min(pump_head_m * 0.75, head_loss_m)

    # Far-edge delivery efficiency after friction drop
    far_edge_factor = max(0.45, 1.0 - (head_loss_m / pump_head_m) * 0.55)
    effective_lpm = nominal_lpm * far_edge_factor
    effective_uniformity = max(0.35, min(0.95, du * far_edge_factor))

    # Gross water volume needed so the far edge receives at least target_depth_mm
    net_litres = depth_mm * area_m2
    gross_litres = net_litres / effective_uniformity if depth_mm > 0 else 0.0
    runtime_minutes = (gross_litres / effective_lpm) if (effective_lpm > 0 and gross_litres > 0) else 0.0

    # Recommended motor throttle % to avoid over-pressurizing small drip pipes
    throttle_pct = 100
    if method == "drip" and velocity_ms > 1.6:
        throttle_pct = max(55, int(round((1.6 / velocity_ms) * 100)))
    elif velocity_ms > 1.95:
        throttle_pct = max(65, int(round((1.95 / velocity_ms) * 100)))

    return {
        "irrigation_method": method,
        "pipe_diameter_mm": round(float(pipe_diameter_mm), 1),
        "distance_from_motor_m": round(dist_m, 1),
        "motor_hp": round(hp, 1),
        "target_depth_mm": round(depth_mm, 2),
        "flow_velocity_ms": round(velocity_ms, 2),
        "nominal_flow_lpm": round(nominal_lpm, 1),
        "effective_flow_lpm": round(effective_lpm, 1),
        "friction_loss_m": round(head_loss_m, 2),
        "far_edge_delivery_pct": round(far_edge_factor * 100.0, 1),
        "distribution_uniformity_pct": round(effective_uniformity * 100.0, 1),
        "gross_volume_litres": round(gross_litres, 0),
        "runtime_minutes": round(runtime_minutes, 0),
        "recommended_throttle_pct": throttle_pct,
    }
