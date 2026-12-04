"""Daily Brief, Farm Timeline & Brief Preferences endpoints."""

from __future__ import annotations

from typing import Optional
from fastapi import APIRouter, Depends, Header, Query
from pydantic import BaseModel
from sqlalchemy import desc
from sqlalchemy.orm import Session

from app.api.deps import get_current_user
from app.core.database import get_db
from app.models.base import Profile
from app.models.platform import FarmerBriefPreference, FarmTimelineEvent
from app.services.brief import build_daily_brief

router = APIRouter()


class BriefPreferencesUpdate(BaseModel):
    timezone: str = "Asia/Kolkata"
    morning_brief_time: str = "06:30"
    evening_brief_enabled: bool = True
    evening_brief_time: str = "18:30"
    preferred_field_ids: list[int] = []
    event_updates_enabled: bool = True
    voice_readout_enabled: bool = False
    detail_level: str = "concise"


@router.get("/today")
def get_today_brief(
    lang: Optional[str] = Query(None),
    accept_language: Optional[str] = Header(None),
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    language = (lang or accept_language or current_user.preferred_language or "en")[:2].lower()
    return build_daily_brief(db, current_user, language=language)


@router.get("/timeline")
def get_brief_timeline(
    limit: int = 25,
    lang: Optional[str] = Query("en"),
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    rows = (
        db.query(FarmTimelineEvent)
        .filter(FarmTimelineEvent.user_id == current_user.id)
        .order_by(desc(FarmTimelineEvent.occurred_at))
        .limit(min(limit, 100))
        .all()
    )
    l = (lang or "en")[:2].lower()
    return [
        {
            "id": r.id,
            "event_key": r.event_key,
            "field_id": r.field_id,
            "event_type": r.event_type,
            "title": r.title_hi if l == "hi" else (r.title_kn if l == "kn" else r.title_en),
            "description": r.desc_hi if l == "hi" else (r.desc_kn if l == "kn" else r.desc_en),
            "source": r.source,
            "supporting_data": r.supporting_data,
            "action_href": r.action_href,
            "occurred_at": r.occurred_at.isoformat() if r.occurred_at else None,
        }
        for r in rows
    ]


@router.get("/preferences")
def get_brief_preferences(
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    pref = db.query(FarmerBriefPreference).filter(FarmerBriefPreference.user_id == current_user.id).first()
    if pref is None:
        return BriefPreferencesUpdate().model_dump()
    return {
        "timezone": pref.timezone,
        "morning_brief_time": pref.morning_brief_time,
        "evening_brief_enabled": pref.evening_brief_enabled,
        "evening_brief_time": pref.evening_brief_time,
        "preferred_field_ids": pref.preferred_field_ids or [],
        "event_updates_enabled": pref.event_updates_enabled,
        "voice_readout_enabled": pref.voice_readout_enabled,
        "detail_level": pref.detail_level,
    }


@router.put("/preferences")
def put_brief_preferences(
    payload: BriefPreferencesUpdate,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    pref = db.query(FarmerBriefPreference).filter(FarmerBriefPreference.user_id == current_user.id).first()
    if pref is None:
        pref = FarmerBriefPreference(user_id=current_user.id)
        db.add(pref)
    for k, v in payload.model_dump().items():
        setattr(pref, k, v)
    db.commit()
    db.refresh(pref)
    return payload.model_dump()
