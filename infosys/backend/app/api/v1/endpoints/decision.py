"""Farm-wide & field-level decision intelligence endpoints."""

from __future__ import annotations

from fastapi import APIRouter, Depends, HTTPException
from sqlalchemy import desc
from sqlalchemy.orm import Session

from app.api.deps import get_current_user
from app.core.database import get_db
from app.crud import get_field_by_id
from app.models.base import Profile
from app.models.platform import DecisionSnapshot
from app.services.farm_intelligence import evaluate_farm_intelligence, recompute_field_intelligence

router = APIRouter()


@router.get("/farm")
def farm_decision_overview(
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    return evaluate_farm_intelligence(db, current_user)


@router.get("/field/{field_id}")
def field_decision_detail(
    field_id: int,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    field = get_field_by_id(db, field_id, current_user.id)
    if not field:
        raise HTTPException(status_code=404, detail="Field not found")
    snap = recompute_field_intelligence(
        db,
        field,
        trigger_reason="field_detail_view",
        daily_water_budget_litres=current_user.daily_water_budget_litres or 15000.0,
    )
    return {
        "field_id": field.id,
        "field_name": field.field_name,
        "status_code": snap.status_code,
        "decision_label": snap.decision_label,
        "awc_pct": snap.awc_pct,
        "current_moisture_pct": snap.current_moisture_pct,
        "recommended_mm": snap.recommended_mm,
        "recommended_litres": snap.recommended_litres,
        "provenance_engine": snap.provenance_engine,
        "summary": snap.summary,
        "created_at": snap.created_at.isoformat() if snap.created_at else None,
    }


@router.get("/field/{field_id}/history")
def field_decision_history(
    field_id: int,
    limit: int = 20,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    field = get_field_by_id(db, field_id, current_user.id)
    if not field:
        raise HTTPException(status_code=404, detail="Field not found")
    rows = (
        db.query(DecisionSnapshot)
        .filter(DecisionSnapshot.field_id == field_id)
        .order_by(desc(DecisionSnapshot.created_at))
        .limit(min(limit, 100))
        .all()
    )
    return [
        {
            "id": r.id,
            "status_code": r.status_code,
            "decision_label": r.decision_label,
            "current_moisture_pct": r.current_moisture_pct,
            "recommended_mm": r.recommended_mm,
            "recommended_litres": r.recommended_litres,
            "provenance_engine": r.provenance_engine,
            "trigger_reason": r.trigger_reason,
            "summary": r.summary,
            "created_at": r.created_at.isoformat() if r.created_at else None,
        }
        for r in rows
    ]
