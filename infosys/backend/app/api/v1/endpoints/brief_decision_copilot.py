"""1:1 Decision, Daily Brief, Copilot, Conversations, and Vision endpoints."""

from __future__ import annotations

from datetime import datetime, timezone
from typing import Optional
from uuid import UUID

from fastapi import APIRouter, Depends, Header, HTTPException, Query, status
from pydantic import BaseModel, Field as InputField
from sqlalchemy import desc
from sqlalchemy.orm import Session

from app.api.deps import get_current_user
from app.api.v1.endpoints.dashboard_weather import build_field_summaries
from app.core.config import settings
from app.core.database import get_db
from app.models import (
    Conversation,
    DecisionSnapshot,
    FarmerBriefPreference,
    FarmTimelineEvent,
    Field,
    Message,
    Profile,
    VisionDiagnosis,
)
from app.services.copilot_tools import explain_farm_evidence
from app.services.farm_evidence import collect_chat_evidence
from app.services.irrigation_guidance import field_water_balance

decision_router = APIRouter()
brief_router = APIRouter()
copilot_router = APIRouter()
conversations_router = APIRouter()
vision_router = APIRouter()


def _build_farm_decision(db: Session, user: Profile, field_id: int | None = None) -> dict:
    summaries = build_field_summaries(db, user.id, field_id, include_irrigation_weather=True)
    cards = []
    for s in summaries:
        bal, limitation = field_water_balance(s)
        rec_litres = bal["recommended_litres"] if bal else None
        rec_mm = bal["net_irrigation_mm"] if bal else None
        gs = s["growth_stage_info"]
        stage_line = f"Growth: {s['growth_stage']}"
        if gs["auto_tracked"]:
            stage_line += f" (estimated day {gs['days_since_sowing']}/{gs['total_cycle_days']})"
        rain_val = s["rain_120h_mm"]
        rain_prob = s["latest_rain_prob"]
        irr_line = limitation or (
            f"Estimated irrigation {rec_litres:,.0f} L ({rec_mm:.1f} mm)"
            if rec_litres else "Recorded inputs indicate irrigation on hold"
        )
        ph_val = s.get("soil_ph")
        ph_status = (s.get("soil_ph_status") or "optimal").replace("_", " ")
        diag = s.get("latest_disease")
        disease_txt = (
            f"Leaf assessment: {diag['label']}"
            if diag and "healthy" not in (diag.get("label") or "").lower()
            else ("Leaf scan healthy" if diag else "No leaf diagnosis recorded")
        )
        ph_line = f"Soil pH {ph_val:.1f} ({ph_status}) · {disease_txt}" if ph_val is not None else disease_txt
        moisture_txt = (
            f"Moisture {s['latest_moisture']:.1f}% (target {s['threshold_low']:.0f}–{s['threshold_high']:.0f}%)"
            if s["latest_moisture"] is not None
            else "No moisture reading yet"
        )

        priority_score = 0
        if s["status"] == "critical":
            priority_score += 100
        elif s["requires_attention"]:
            priority_score += 60
        if diag and "healthy" not in (diag.get("label") or "").lower():
            priority_score += 35
        if rec_litres:
            priority_score += 15

        cards.append({
            "field_id": s["id"],
            "field_name": s["field_name"],
            "crop_type": s["crop_type"],
            "soil_type": s.get("soil_type"),
            "area_acres": s.get("area_acres"),
            "growth_stage": s.get("growth_stage"),
            "growth_stage_info": gs,
            "status_code": s["status"],
            "decision_label": s["status_reason"],
            "current_moisture_pct": s["latest_moisture"],
            "soil_temperature": s.get("soil_temperature"),
            "threshold_low": s["threshold_low"],
            "threshold_high": s["threshold_high"],
            "freshness": s["freshness"],
            "age_hours": s.get("age_hours"),
            "observed_at": s.get("last_updated"),
            "moisture_condition": s.get("moisture_condition"),
            "has_sensor": s.get("has_sensor"),
            "irrigation_limitation": limitation,
            "recommended_mm": rec_mm,
            "recommended_litres": rec_litres,
            "requires_attention": s["requires_attention"],
            "location": s.get("location"),
            "soil_ph": ph_val,
            "soil_ph_status": s.get("soil_ph_status"),
            "soil_ph_optimal_min": s.get("soil_ph_optimal_min"),
            "soil_ph_optimal_max": s.get("soil_ph_optimal_max"),
            "soil_ph_advice": s.get("soil_ph_advice"),
            "rain_128h_mm": rain_val,
            "latest_temp_c": s.get("latest_temp_c"),
            "latest_humidity": s.get("latest_humidity"),
            "latest_rain_prob": rain_prob,
            "latest_disease": diag,
            "latest_schedule": s.get("latest_schedule"),
            "brief_lines": [moisture_txt, stage_line, irr_line, ph_line],
            "priority_score": priority_score,
        })

    cards.sort(key=lambda c: (-c["priority_score"], c["field_id"]))
    return {
        "generated_at": datetime.now(timezone.utc).isoformat(),
        "total_fields": len(cards),
        "attention_count": sum(1 for c in cards if c["requires_attention"]),
        "healthy_count": sum(1 for c in cards if c["status_code"] == "healthy"),
        "fields": cards,
    }


@decision_router.get("/farm")
def decision_farm(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    return _build_farm_decision(db, current_user)


@decision_router.get("/field/{field_id}")
def decision_field(field_id: int, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    farm = _build_farm_decision(db, current_user, field_id)
    match = next((c for c in farm["fields"] if c["field_id"] == field_id), None)
    if not match:
        raise HTTPException(status_code=404, detail="Field not found")
    return match


@decision_router.get("/field/{field_id}/history")
def decision_field_history(field_id: int, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    rows = db.query(DecisionSnapshot).filter(DecisionSnapshot.field_id == field_id).order_by(desc(DecisionSnapshot.created_at)).limit(20).all()
    return [
        {
            "id": r.id,
            "status_code": r.status_code,
            "decision_label": r.decision_label,
            "current_moisture_pct": r.current_moisture_pct,
            "recommended_mm": r.recommended_mm,
            "recommended_litres": r.recommended_litres,
            "summary": r.summary,
            "created_at": r.created_at.isoformat() if r.created_at else None,
        }
        for r in rows
    ]


@brief_router.get("/today")
def brief_today(
    lang: Optional[str] = Query(None),
    accept_language: Optional[str] = Header(None),
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    l = (lang or accept_language or current_user.preferred_language or "en")[:2].lower()
    if l not in {"en", "hi", "kn"}:
        l = "en"
    farm = _build_farm_decision(db, current_user)
    attention = [c for c in farm["fields"] if c["requires_attention"]]
    if l == "hi":
        headline = f"{farm['total_fields']} खेतों में से {farm['attention_count']} को ध्यान की आवश्यकता है।"
    elif l == "kn":
        headline = f"{farm['total_fields']} ಹೊಲಗಳಲ್ಲಿ {farm['attention_count']} ಹೊಲಗಳಿಗೆ ಗಮನ ಅಗತ್ಯವಿದೆ."
    else:
        headline = (
            f"{farm['attention_count']} of {farm['total_fields']} field(s) need attention today."
            if farm["attention_count"] > 0
            else f"{farm['healthy_count']} of {farm['total_fields']} field(s) have a healthy status."
        )
    return {
        "language": l,
        "generated_at": farm["generated_at"],
        "headline": headline,
        "total_fields": farm["total_fields"],
        "attention_count": farm["attention_count"],
        "healthy_count": farm["healthy_count"],
        "priority_actions": attention,
        "fields": farm["fields"],
    }


@brief_router.get("/timeline")
def brief_timeline(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    rows = db.query(FarmTimelineEvent).filter(FarmTimelineEvent.user_id == current_user.id).order_by(desc(FarmTimelineEvent.occurred_at)).limit(30).all()
    return {
        "events": [
            {
                "id": r.id,
                "field_id": r.field_id,
                "event_type": r.event_type,
                "title": r.title_en,
                "description": r.desc_en,
                "occurred_at": r.occurred_at.isoformat() if r.occurred_at else None,
            }
            for r in rows
        ]
    }


@brief_router.get("/preferences")
def get_brief_prefs(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    p = db.query(FarmerBriefPreference).filter(FarmerBriefPreference.user_id == current_user.id).first()
    if not p:
        return {"timezone": "Asia/Kolkata", "morning_brief_time": "06:30", "evening_brief_enabled": True, "detail_level": "concise"}
    return {
        "timezone": p.timezone,
        "morning_brief_time": p.morning_brief_time,
        "evening_brief_enabled": p.evening_brief_enabled,
        "detail_level": p.detail_level,
    }


class CopilotChatRequest(BaseModel):
    message: str = InputField(min_length=1, max_length=6000, pattern=r"\S")
    language: str = "en"
    field_id: Optional[int] = None
    conversation_id: Optional[UUID] = None
    voice_mode: bool = False


def _available(value, unit="") -> str:
    return f"{value}{unit}" if value is not None else "unavailable"


def _render_evidence(evidence: dict) -> str:
    fields = evidence["fields"]
    if not fields:
        return "No fields are registered for this account."
    period = evidence["irrigation_period"]
    water = evidence["water_usage_litres"]
    lines = [
        f"Recorded farm data through {evidence['generated_at']}.",
        f"Water measured since {period['start']}: {_available(water['sum'], ' L')} "
        f"across {water['fields_with_value']} of {water['fields_in_scope']} fields.",
    ]
    for f in fields:
        econ = f["estimated_economics"] or {}
        weather = f["weather"]
        alerts = ", ".join(a["type"] for a in f["alerts"]) or "none recorded"
        prediction = f["prediction"] or {}
        lines.extend([
            f"**{f['field_name']} ({f['crop_type']})**",
            f"- Moisture: {_available(f['current_moisture_pct'], '%')} ({f['freshness']}, "
            f"{_available(f['observed_at'])}); {f['decision_label']}. Soil pH: {_available(f['soil_ph'])}.",
            f"- Weather: {_available(weather['temperature_c'], ' °C')} ({weather['freshness']}); "
            f"forecast rain: {_available(weather['rainfall_24h_mm'], ' mm')}.",
            f"- Irrigation estimate: {_available(f['recommended_litres'], ' L')}. "
            f"Active alerts: {alerts}. Approved moisture forecast: "
            f"{_available(prediction.get('predicted_moisture_pct'), '%')}.",
            f"- Growth stage: {f['growth_stage']}. Expected harvest: {_available(econ.get('expected_harvest_date'))}; "
            f"marketable yield: {_available(econ.get('expected_marketable_yield_kg'), ' kg')}.",
            f"- Estimated revenue: {_available(econ.get('estimated_revenue_inr'), ' INR')}; "
            f"profit after recorded costs: {_available(econ.get('estimated_profit_after_recorded_costs_inr'), ' INR')}.",
        ])
        if f["economics_limitation"]:
            lines.append(f"- {f['economics_limitation']}")
    for key, label in (("estimated_revenue_inr", "Estimated revenue"),
                       ("estimated_profit_after_recorded_costs_inr", "Estimated profit after recorded costs")):
        total = evidence[key]
        lines.append(f"{label} for {total['fields_with_value']} of {total['fields_in_scope']} fields: "
                     f"{_available(total['sum'], ' INR')}.")
    lines.append("Revenue uses expected marketable kilograms × configured price per kilogram. "
                 "Estimated profit subtracts configured production costs. " + evidence["financial_limitations"])
    return "\n".join(lines)


@copilot_router.post("/chat")
async def copilot_chat(
    payload: CopilotChatRequest,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    lang = (payload.language or current_user.preferred_language or "en")[:2].lower()
    if lang not in {"en", "hi", "kn", "ta"}:
        lang = "en"
    farm = _build_farm_decision(db, current_user, payload.field_id)
    if payload.field_id is not None and not farm["fields"]:
        raise HTTPException(status_code=404, detail="Field not found")

    if payload.conversation_id:
        conv = db.query(Conversation).filter(
            Conversation.id == payload.conversation_id, Conversation.user_id == current_user.id
        ).first()
        if conv is None:
            raise HTTPException(status_code=404, detail="Conversation not found")
    else:
        conv = Conversation(user_id=current_user.id, title=payload.message.strip()[:48], language=lang)
        db.add(conv)
        db.flush()
    prev_msgs = db.query(Message).filter(
        Message.conversation_id == conv.id, Message.user_id == current_user.id, Message.role == "user"
    ).order_by(Message.created_at.desc()).limit(6).all()
    history = [{"role": "user", "content": m.content} for m in reversed(prev_msgs)]
    evidence = collect_chat_evidence(db, current_user.id, farm["fields"])
    conversation_id = conv.id
    db.add(Message(conversation_id=conversation_id, user_id=current_user.id, role="user", content=payload.message))
    conv.last_message_at = datetime.now(timezone.utc)
    db.commit()

    result = None
    if evidence["fields"]:
        result = await explain_farm_evidence(payload.message, evidence, history, lang, payload.voice_mode)
    provider, reply = result if result else ("verdant_evidence", _render_evidence(evidence))

    db.add(Message(conversation_id=conversation_id, user_id=current_user.id, role="assistant",
                   content=reply, provider_used=provider))
    conv.last_message_at = datetime.now(timezone.utc)
    db.commit()
    return {
        "reply": reply,
        "conversation_id": str(conversation_id),
        "language": lang,
        "provider": provider,
        "reply_language": lang if result else "en",
        "scope": "field" if payload.field_id is not None else "farm",
        "evidence": evidence,
        "sources": [
            {"label": f"{f['field_name']} ({f['crop_type']})", "field_id": f["field_id"],
             "moisture": _available(f["current_moisture_pct"], "%"), "ph": _available(f["soil_ph"]),
             "rain": _available(f["rain_128h_mm"], " mm")}
            for f in evidence["fields"]
        ],
        "follow_up_questions": [],
        "target_field": farm["fields"][0] if payload.field_id is not None else None,
        "next_best_crops": [],
        "actions": [],
    }


@copilot_router.get("/diagnostics")
def copilot_diagnostics(current_user: Profile = Depends(get_current_user)):
    return {
        "gemini_configured": bool(settings.GEMINI_API_KEY),
        "openrouter_configured": bool(settings.OPENROUTER_API_KEY),
        "sarvam_configured": bool(settings.SARVAM_API_KEY),
    }


@conversations_router.get("/")
def list_conversations(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    rows = db.query(Conversation).filter(Conversation.user_id == current_user.id).order_by(desc(Conversation.last_message_at)).all()
    return [{"id": str(c.id), "title": c.title, "language": c.language, "last_message_at": c.last_message_at.isoformat()} for c in rows]


@vision_router.get("/diagnoses")
def list_diagnoses(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    rows = db.query(VisionDiagnosis).filter(VisionDiagnosis.user_id == current_user.id).order_by(desc(VisionDiagnosis.created_at)).limit(20).all()
    return [{"id": str(r.id), "field_id": r.field_id, "diagnosis_label": r.diagnosis_label, "confidence": r.confidence, "recommendations": r.recommendations} for r in rows]
