"""Read-only, owner-scoped data tools shared by Copilot and farm reporting."""
from datetime import datetime, timezone

from sqlalchemy import func
from sqlalchemy.orm import Session

from app.models import AlertEvent, CropCycle, Field, IrrigationEvent, IrrigationPrediction
from app.services.weather_context import get_live_weather_context


def crop_financial_estimate(cycle: CropCycle, area_acres: float) -> dict:
    yield_kg = cycle.marketable_yield_kg_per_acre
    price = cycle.selling_price_inr_per_kg
    cost = cycle.production_cost_inr
    quantity = yield_kg * area_acres if yield_kg is not None and area_acres > 0 else None
    revenue = round(quantity * price, 2) if quantity is not None and price is not None else None
    return {
        "crop_cycle_id": str(cycle.id),
        "crop": cycle.crop_type,
        "area_acres": area_acres,
        "growth_stage": cycle.current_stage,
        "expected_harvest_date": cycle.expected_harvest_date,
        "marketable_yield_kg_per_acre": yield_kg,
        "expected_marketable_yield_kg": round(quantity, 2) if quantity is not None else None,
        "expected_price_inr_per_kg": price,
        "expected_total_production_cost_inr": cost,
        "estimated_revenue_inr": revenue,
        "estimated_profit_after_recorded_costs_inr": round(revenue - cost, 2) if revenue is not None and cost is not None else None,
        "input_source": cycle.estimate_source or None,
        "estimate_kind": "farmer_configured",
    }


def field_cycles(db: Session, owner_id, field_ids: list[int]):
    return (
        db.query(CropCycle)
        .join(Field, Field.id == CropCycle.field_id)
        .filter(Field.user_id == owner_id, CropCycle.user_id == owner_id,
                CropCycle.field_id.in_(field_ids), CropCycle.status == "active")
        .order_by(CropCycle.sowing_date.desc(), CropCycle.created_at.desc(), CropCycle.id)
        .all()
    )


def water_usage_by_field(db: Session, owner_id, field_ids: list[int], start: datetime, end: datetime):
    rows = (
        db.query(IrrigationEvent.field_id, func.sum(IrrigationEvent.water_volume_litres),
                 func.count(IrrigationEvent.water_volume_litres), func.count(IrrigationEvent.id))
        .join(Field, Field.id == IrrigationEvent.field_id)
        .filter(Field.user_id == owner_id, IrrigationEvent.user_id == owner_id,
                IrrigationEvent.field_id.in_(field_ids), IrrigationEvent.start_time >= start,
                IrrigationEvent.start_time <= end)
        .group_by(IrrigationEvent.field_id)
        .all()
    )
    return {
        field_id: {"measured_litres": round(volume, 1) if volume is not None else None,
                   "measured_events": measured, "events_with_unknown_volume": total - measured}
        for field_id, volume, measured, total in rows
    }


def collect_chat_evidence(db: Session, owner_id, cards: list[dict], now: datetime | None = None) -> dict:
    """Each tool receives a server-selected field set in addition to the owner."""
    now = now or datetime.now(timezone.utc)
    month_start = now.replace(day=1, hour=0, minute=0, second=0, microsecond=0)
    fields = {f.id: f for f in db.query(Field).filter(
        Field.user_id == owner_id, Field.id.in_([c["field_id"] for c in cards])
    ).all()}
    field_ids = list(fields)
    water = water_usage_by_field(db, owner_id, field_ids, month_start, now)
    cycles = {}
    for cycle in field_cycles(db, owner_id, field_ids):
        cycles.setdefault(cycle.field_id, []).append(cycle)
    evidence = []
    for card in cards:
        field_id = card["field_id"]
        if field_id not in fields:
            continue
        active_cycles = cycles.get(field_id, [])
        alerts = db.query(AlertEvent).filter(
            AlertEvent.field_id == field_id, AlertEvent.farmer_id == owner_id,
            AlertEvent.status.in_(["active", "acknowledged"])
        ).order_by(AlertEvent.created_at.desc()).limit(12).all()
        prediction = db.query(IrrigationPrediction).filter(
            IrrigationPrediction.user_id == owner_id, IrrigationPrediction.field_id == field_id,
            IrrigationPrediction.approved_for_alerts.is_(True), IrrigationPrediction.target_time >= now,
            IrrigationPrediction.predicted_at <= now, IrrigationPrediction.status == "ok",
        ).order_by(IrrigationPrediction.predicted_at.desc()).first()
        economics = (
            crop_financial_estimate(active_cycles[0], fields[field_id].area_acres)
            if len(active_cycles) == 1 else None
        )
        evidence.append({
            **card,
            "weather": get_live_weather_context(db, field_id, now=now),
            "active_crop_cycles": [{"crop": c.crop_type, "stage": c.current_stage, "sowing_date": c.sowing_date}
                                   for c in active_cycles],
            "estimated_economics": economics,
            "economics_limitation": ("Multiple active crop cycles; area allocation is unknown."
                                     if len(active_cycles) > 1 else "No active crop cycle." if not active_cycles else None),
            "alerts": [{"type": a.alert_type, "severity": a.severity, "observed": a.observed_value,
                        "unit": a.unit, "created_at": a.created_at} for a in alerts],
            "prediction": {"model": prediction.model_name, "version": prediction.model_version,
                           "target_time": prediction.target_time, "predicted_at": prediction.predicted_at,
                           "predicted_moisture_pct": prediction.predicted_moisture,
                           "confidence": prediction.confidence} if prediction else None,
            "irrigation_this_month": water.get(field_id, {"measured_litres": None, "measured_events": 0,
                                                          "events_with_unknown_volume": 0}),
        })
    def total(group: str, key: str) -> dict:
        values = [(item.get(group) or {}).get(key) for item in evidence]
        available = [value for value in values if value is not None]
        return {"sum": round(sum(available), 2) if available else None, "fields_with_value": len(available),
                "fields_in_scope": len(values)}

    return {
        "generated_at": now.isoformat(),
        "irrigation_period": {"start": month_start.isoformat(), "end": now.isoformat()},
        "fields": evidence,
        "water_usage_litres": total("irrigation_this_month", "measured_litres"),
        "estimated_revenue_inr": total("estimated_economics", "estimated_revenue_inr"),
        "estimated_profit_after_recorded_costs_inr": total("estimated_economics", "estimated_profit_after_recorded_costs_inr"),
        "financial_limitations": "Forecasts based on configured inputs. Actual revenue, gross margin and net profit require accounting records.",
    }
