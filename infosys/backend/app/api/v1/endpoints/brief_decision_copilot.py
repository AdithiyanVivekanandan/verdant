"""1:1 Decision, Daily Brief, Copilot, Conversations, and Vision endpoints."""

from __future__ import annotations

import json
from datetime import datetime, timezone
from typing import Optional
from uuid import UUID

import httpx
from fastapi import APIRouter, Depends, Header, HTTPException, Query, status
from pydantic import BaseModel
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
    FarmerMemory,
    FarmTimelineEvent,
    Field,
    Message,
    Profile,
    VisionDiagnosis,
)
from app.services.agronomy import compute_fao56_balance, crop_thresholds, predict_next_best_crops

decision_router = APIRouter()
brief_router = APIRouter()
copilot_router = APIRouter()
conversations_router = APIRouter()
vision_router = APIRouter()


def _build_farm_decision(db: Session, user: Profile) -> dict:
    summaries = build_field_summaries(db, user.id)
    fields_map = {f.id: f for f in db.query(Field).filter(Field.user_id == user.id).all()}
    cards = []
    for s in summaries:
        f = fields_map.get(s["id"])
        thr = crop_thresholds(s["crop_type"], s.get("soil_type", "loam"), s.get("growth_stage", "vegetative"))
        rec_litres = 0.0
        rec_mm = 0.0
        if s["latest_moisture"] is not None:
            bal = compute_fao56_balance(
                current_moisture=s["latest_moisture"],
                threshold_low=s["threshold_low"],
                threshold_high=s["threshold_high"],
                area_acres=s["area_acres"],
                kc=thr["kc"],
                temp_c=s.get("latest_temp_c") or 28.0,
                rainfall_mm=s.get("rain_128h_mm") or 0.0,
            )
            rec_litres = bal["recommended_litres"]
            rec_mm = bal["net_irrigation_mm"]

        gs = s.get("growth_stage_info") or {}
        stage_line = f"Growth: {s.get('growth_stage', 'Vegetative')} (Day {gs.get('days_since_sowing', 1)}/{gs.get('total_cycle_days', 110)}, {gs.get('progress_pct', 0)}%)"
        rain_val = s.get("rain_120h_mm") or s.get("rain_128h_mm") or 0.0
        rain_prob = s.get("latest_rain_prob") or 0.0
        irr_line = (
            f"Irrigate {rec_litres:,.0f} L ({rec_mm:.1f} mm) · 5-day rain {rain_val:.1f} mm ({rain_prob:.0f}% prob)"
            if rec_litres > 0
            else f"Irrigation on hold · 5-day rain {rain_val:.1f} mm ({rain_prob:.0f}% prob)"
        )
        ph_val = s.get("soil_ph")
        ph_status = (s.get("soil_ph_status") or "optimal").replace("_", " ")
        diag = s.get("latest_disease")
        disease_txt = (
            f"Disease noted: {diag['label']} ({int(round(diag['confidence'] * 100))}% conf)"
            if diag and "healthy" not in (diag.get("label") or "").lower()
            else ("Leaf scan healthy" if diag else "No disease noted")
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
        if rec_litres > 0:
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
            "recommended_mm": rec_mm,
            "recommended_litres": rec_litres,
            "requires_attention": s["requires_attention"],
            "location": f.location if f else s.get("location"),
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
    farm = _build_farm_decision(db, current_user)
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
            else f"All {farm['total_fields']} field(s) are healthy today."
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
    message: str
    language: str = "en"
    field_id: Optional[int] = None
    conversation_id: Optional[str] = None
    voice_mode: bool = False


def _match_field_from_text(text: str, fields: list[dict], explicit_id: Optional[int]) -> Optional[dict]:
    if explicit_id is not None:
        for f in fields:
            if f["field_id"] == explicit_id:
                return f
    q = text.lower()
    for f in fields:
        fname = (f.get("field_name") or "").lower()
        crop = (f.get("crop_type") or "").lower()
        if fname and (fname in q or any(tok in q for tok in fname.split() if len(tok) > 3)):
            return f
        if crop and crop in q:
            return f
    return fields[0] if fields else None


def _build_local_perplexity_reply(
    msg: str,
    farm: dict,
    target: Optional[dict],
    next_crops: list[dict],
    history: list[dict],
    voice_mode: bool,
) -> tuple[str, list[str]]:
    q = msg.lower()
    fields = farm.get("fields", [])
    if not fields:
        return (
            "You do not have any registered fields yet. Register a field first so I can track moisture, soil pH, growth stage, rain, and irrigation.",
            ["How do I register a field?"],
        )

    t = target or fields[0]
    gs = t.get("growth_stage_info") or {}
    followups = [
        f"What should I grow next in {t['field_name']}?",
        f"Check soil pH and rain impact for {t['field_name']}",
        "Which field needs irrigation first today?",
    ]

    if any(k in q for k in ["next crop", "grow next", "best plant", "rotation", "yield", "profit"]):
        if next_crops:
            top = next_crops[0]
            lines = [
                f"For **{t['field_name']}** (currently {t['crop_type']}, {t.get('soil_type', 'loam')} soil, pH {t.get('soil_ph', 6.5):.1f}):",
                f"1. **{top['crop']}** ({top['match_score']}% match) — est. {top['expected_yield_t_acre']} t/acre, ~₹{top['estimated_profit_inr_acre']:,}/acre net profit. {top['agronomic_benefit']}",
            ]
            for idx, c in enumerate(next_crops[1:], start=2):
                lines.append(f"{idx}. **{c['crop']}** ({c['match_score']}% match) — est. ₹{c['estimated_profit_inr_acre']:,}/acre, pH {c['ph_range']}.")
            return ("\n".join(lines), [f"Why is {top['crop']} good for pH {t.get('soil_ph', 6.5):.1f}?", "Show water needs for these crops"])

    if any(k in q for k in ["ph", "acid", "alkaline", "soil"]):
        ph_lines = [
            f"**Soil pH & Nutrient Readiness for {t['field_name']}**:",
            f"- Current Soil pH: **{t.get('soil_ph', 'N/A')}** ({(t.get('soil_ph_status') or 'optimal').replace('_', ' ')}, optimal {t.get('soil_ph_optimal_min', 6.0)}–{t.get('soil_ph_optimal_max', 7.2)})",
            f"- {t.get('soil_ph_advice', '')}",
        ]
        if len(fields) > 1:
            others = ", ".join(f"{f['field_name']}: pH {f.get('soil_ph', '—')}" for f in fields[:4])
            ph_lines.append(f"- Farm-wide pH snapshot: {others}")
        return ("\n".join(ph_lines), [f"Predict next best crop for {t['field_name']}", "Show irrigation guidance"])

    if any(k in q for k in ["stage", "growth", "sow", "harvest", "day"]):
        return (
            f"**Crop Growth Stage — {t['field_name']} ({t['crop_type']})**:\n"
            f"- Current Stage: **{t.get('growth_stage', 'Vegetative')}** (Day {gs.get('days_since_sowing', 1)} of {gs.get('total_cycle_days', 110)}, **{gs.get('progress_pct', 0)}%** complete)\n"
            f"- Next Stage: **{gs.get('next_stage', 'Flowering')}** in ~{gs.get('days_to_next_stage', 10)} days.",
            [f"How does this stage affect irrigation in {t['field_name']}?", f"What crop should follow {t['crop_type']}?"],
        )

    if any(k in q for k in ["rain", "weather", "forecast", "temp", "humidity"]):
        return (
            f"**Weather & Rain — {t['field_name']}**:\n"
            f"- Past 128h cumulative rainfall: **{t.get('rain_128h_mm', 0):.1f} mm**\n"
            f"- Latest conditions: **{t.get('latest_temp_c', 26.0)}°C**, Humidity **{t.get('latest_humidity', 65)}%**, Rain probability **{t.get('latest_rain_prob', 15)}%**\n"
            f"- Current soil moisture is **{t.get('current_moisture_pct', 0)}%** (target {t.get('threshold_low', 28)}–{t.get('threshold_high', 46)}%).",
            [f"Should I irrigate {t['field_name']} today?", "Show all fields moisture summary"],
        )

    if any(k in q for k in ["disease", "leaf", "spot", "blight", "pest", "vision", "scan"]):
        diag = t.get("latest_disease")
        if diag:
            return (
                f"**Disease & Leaf Health — {t['field_name']} ({t['crop_type']})**:\n"
                f"- Latest scan: **{diag['label']}** ({int(round(diag['confidence'] * 100))}% confidence, severity: {diag.get('severity', 'moderate')}).\n"
                f"- You can upload a new leaf photo right here using the camera/image button for instant ML pathology diagnosis.",
                ["What should I do if blight is detected?", f"Check moisture & humidity in {t['field_name']}"],
            )
        return (
            f"No disease has been logged for **{t['field_name']}** yet. Upload a leaf photo using the image button in chat to run the 22-class EfficientNet-B0 plant pathology detector.",
            [f"Show growth stage for {t['field_name']}", "Check farm-wide status"],
        )

    if any(k in q for k in ["all", "farm", "summary", "brief", "today", "status", "which"]):
        lines = [f"**Farm Daily Pulse**: {farm['attention_count']} of {farm['total_fields']} fields need attention ({farm['healthy_count']} healthy)."]
        for f in fields[:6]:
            lines.append(
                f"- **{f['field_name']}** ({f['crop_type']}): {f.get('current_moisture_pct', '—')}% moisture, pH {f.get('soil_ph', '—')}, {f.get('growth_stage', 'Vegetative')} — {f['decision_label']}"
            )
        return ("\n".join(lines), followups)

    # Default targeted field answer (works great for follow-ups & voice mode!)
    if voice_mode:
        return (
            f"{t['field_name']} growing {t['crop_type']} is in {t.get('growth_stage', 'vegetative')} stage. "
            f"Moisture is {t.get('current_moisture_pct', 0)} percent, soil pH is {t.get('soil_ph', 6.5)}, and 128-hour rainfall is {t.get('rain_128h_mm', 0)} millimeters. "
            f"{t['decision_label']}. Recommended irrigation is {t['recommended_litres']:.0f} litres.",
            followups,
        )

    return (
        f"**{t['field_name']} ({t['crop_type']})** — Live Field Snapshot:\n"
        f"- **Moisture & Irrigation**: {t.get('current_moisture_pct', '—')}% (target {t['threshold_low']}–{t['threshold_high']}%) · Recommended: **{t['recommended_litres']:,.0f} L** ({t['recommended_mm']:.1f} mm)\n"
        f"- **Growth Stage**: {t.get('growth_stage', 'Vegetative')} (Day {gs.get('days_since_sowing', 1)}/{gs.get('total_cycle_days', 110)}, {gs.get('progress_pct', 0)}%)\n"
        f"- **Soil pH & Rain**: pH **{t.get('soil_ph', 6.5)}** ({(t.get('soil_ph_status') or 'optimal').replace('_', ' ')}) · 128h rain **{t.get('rain_128h_mm', 0):.1f} mm**\n"
        f"- **Status**: {t['decision_label']}",
        followups,
    )


@copilot_router.post("/chat")
async def copilot_chat(
    payload: CopilotChatRequest,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    lang = (payload.language or current_user.preferred_language or "en")[:2].lower()
    if lang not in {"en", "hi", "kn", "ta"}:
        lang = "en"

    # Load or create Conversation for persistent memory
    conv = None
    if payload.conversation_id:
        try:
            conv = (
                db.query(Conversation)
                .filter(Conversation.id == UUID(payload.conversation_id), Conversation.user_id == current_user.id)
                .first()
            )
        except Exception:
            conv = None
    if conv is None:
        title_snippet = (payload.message.strip() or "Farm conversation")[:48]
        conv = Conversation(user_id=current_user.id, title=title_snippet, language=lang)
        db.add(conv)
        db.commit()
        db.refresh(conv)

    # Fetch recent conversation history for follow-up context
    prev_msgs = (
        db.query(Message)
        .filter(Message.conversation_id == conv.id)
        .order_by(Message.created_at.desc())
        .limit(10)
        .all()
    )
    history = [{"role": m.role, "content": m.content} for m in reversed(prev_msgs)]

    # Fetch persistent farmer memory facts
    memories = db.query(FarmerMemory).filter(FarmerMemory.user_id == current_user.id).limit(15).all()
    memory_ctx = [{"key": m.memory_key, "value": m.memory_value} for m in memories]

    # Save user message
    user_msg = Message(conversation_id=conv.id, user_id=current_user.id, role="user", content=payload.message)
    db.add(user_msg)
    conv.last_message_at = datetime.now(timezone.utc)
    db.commit()

    farm = _build_farm_decision(db, current_user)
    target_field = _match_field_from_text(payload.message, farm["fields"], payload.field_id)
    next_crops = []
    if target_field:
        next_crops = predict_next_best_crops(
            current_crop=target_field["crop_type"],
            soil_type=target_field.get("soil_type") or "loam",
            soil_ph=float(target_field.get("soil_ph") or 6.5),
            avg_moisture=float(target_field.get("current_moisture_pct") or 35.0),
            area_acres=float(target_field.get("area_acres") or 1.0),
            water_budget_litres=current_user.daily_water_budget_litres,
            rainfall_7d_mm=float(target_field.get("rain_128h_mm") or 0.0),
        )

    provider = "verdant_live_rag"
    reply = ""
    followups: list[str] = []

    if settings.SARVAM_API_KEY:
        try:
            system_ctx = {
                "farm_summary": {
                    "total_fields": farm["total_fields"],
                    "attention_count": farm["attention_count"],
                    "healthy_count": farm["healthy_count"],
                },
                "fields": farm["fields"],
                "target_field_next_best_crops": next_crops,
                "farmer_memory": memory_ctx,
            }
            llm_messages = [
                {
                    "role": "system",
                    "content": (
                        f"You are Verdant agricultural AI. Answer in language '{lang}'. "
                        f"{'Keep your answer concise and natural for spoken voice conversation (2-3 sentences).' if payload.voice_mode else 'Give structured, cited, Perplexity-style answers using markdown bullets.'} "
                        f"Use ONLY this live farm data: {json.dumps(system_ctx)[:4500]}"
                    ),
                },
                *history[-6:],
                {"role": "user", "content": payload.message},
            ]
            async with httpx.AsyncClient(timeout=14) as client:
                resp = await client.post(
                    "https://api.sarvam.ai/v1/chat/completions",
                    headers={"Authorization": f"Bearer {settings.SARVAM_API_KEY}", "Content-Type": "application/json"},
                    json={"model": "sarvam-m", "messages": llm_messages, "temperature": 0.2, "max_tokens": 420},
                )
            if resp.status_code == 200:
                reply = resp.json()["choices"][0]["message"]["content"]
                provider = "sarvam_ai"
        except Exception:
            pass

    if not reply:
        reply, followups = _build_local_perplexity_reply(
            payload.message, farm, target_field, next_crops, history, payload.voice_mode
        )
    else:
        followups = [
            f"What should I grow next in {target_field['field_name']}?" if target_field else "Which field needs attention?",
            "Show soil pH and 128h rain summary",
        ]

    # Save assistant message
    asst_msg = Message(
        conversation_id=conv.id,
        user_id=current_user.id,
        role="assistant",
        content=reply,
        provider_used=provider,
    )
    db.add(asst_msg)
    conv.last_message_at = datetime.now(timezone.utc)
    db.commit()

    sources = [
        {
            "label": f"{f['field_name']} ({f['crop_type']})",
            "moisture": f"{f['current_moisture_pct']}%" if f["current_moisture_pct"] is not None else "N/A",
            "ph": f"pH {f['soil_ph']}" if f.get("soil_ph") is not None else "N/A",
            "rain": f"{f.get('rain_128h_mm', 0)}mm",
            "field_id": f["field_id"],
        }
        for f in (([target_field] if target_field else []) + [x for x in farm["fields"] if not target_field or x["field_id"] != target_field["field_id"]])[:3]
    ]

    return {
        "reply": reply,
        "conversation_id": str(conv.id),
        "language": lang,
        "provider": provider,
        "sources": sources,
        "follow_up_questions": followups,
        "target_field": target_field,
        "next_best_crops": next_crops,
        "actions": [],
    }


@copilot_router.get("/diagnostics")
def copilot_diagnostics(current_user: Profile = Depends(get_current_user)):
    return {"sarvam_configured": bool(settings.SARVAM_API_KEY), "ollama_base_url": settings.OLLAMA_BASE_URL}


@conversations_router.get("/")
def list_conversations(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    rows = db.query(Conversation).filter(Conversation.user_id == current_user.id).order_by(desc(Conversation.last_message_at)).all()
    return [{"id": str(c.id), "title": c.title, "language": c.language, "last_message_at": c.last_message_at.isoformat()} for c in rows]


@vision_router.get("/diagnoses")
def list_diagnoses(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    rows = db.query(VisionDiagnosis).filter(VisionDiagnosis.user_id == current_user.id).order_by(desc(VisionDiagnosis.created_at)).limit(20).all()
    return [{"id": str(r.id), "field_id": r.field_id, "diagnosis_label": r.diagnosis_label, "confidence": r.confidence, "recommendations": r.recommendations} for r in rows]
