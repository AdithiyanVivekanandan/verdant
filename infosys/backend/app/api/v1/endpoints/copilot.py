"""Multilingual Agricultural AI Copilot (Sarvam AI + Ollama + Deterministic Grounded Fallback)."""

from __future__ import annotations

from typing import Any, Optional
import httpx
from fastapi import APIRouter, Depends
from pydantic import BaseModel
from sqlalchemy.orm import Session

from app.api.deps import get_current_user
from app.core.config import settings
from app.core.database import get_db
from app.models.base import Profile
from app.models.platform import AIAuditLog
from app.services.farm_intelligence import evaluate_farm_intelligence

router = APIRouter()


class CopilotChatRequest(BaseModel):
    message: str
    language: str = "en"
    field_id: Optional[int] = None
    conversation_id: Optional[str] = None


def _build_deterministic_reply(intel: dict[str, Any], message: str, lang: str) -> str:
    overview = intel["farm_overview"]
    actions = intel["priority_actions"]
    fields = intel["fields"]

    if lang == "hi":
        if not fields:
            return "अभी आपके खाते में कोई खेत पंजीकृत नहीं है। कृपया पहले खेत जोड़ें।"
        top = actions[0] if actions else fields[0]
        return (
            f"आपके {overview['total_fields']} खेतों में से {overview['fields_requiring_attention']} को ध्यान की आवश्यकता है। "
            f"मुख्य स्थिति ({top['field_name']}): {top.get('main_issue') or top.get('decision_label')}। "
            f"{intel['weather_impact']['headline']}"
        )
    if lang == "kn":
        if not fields:
            return "ನಿಮ್ಮ ಖಾತೆಯಲ್ಲಿ ಇನ್ನೂ ಯಾವುದೇ ಹೊಲವನ್ನು ನೋಂದಾಯಿಸಿಲ್ಲ. ದಯವಿಟ್ಟು ಮೊದಲು ಹೊಲವನ್ನು ಸೇರಿಸಿ."
        top = actions[0] if actions else fields[0]
        return (
            f"ನಿಮ್ಮ {overview['total_fields']} ಹೊಲಗಳಲ್ಲಿ {overview['fields_requiring_attention']} ಹೊಲಗಳಿಗೆ ಗಮನ ಅಗತ್ಯವಿದೆ. "
            f"ಮುಖ್ಯ ಸ್ಥಿತಿ ({top['field_name']}): {top.get('main_issue') or top.get('decision_label')}. "
            f"{intel['weather_impact']['headline']}"
        )

    if not fields:
        return "You have not registered any fields yet. Add a field to receive moisture and irrigation guidance."
    if actions:
        top = actions[0]
        return (
            f"Across your {overview['total_fields']} field(s), {overview['fields_requiring_attention']} need attention. "
            f"Top priority: {top['field_name']} ({top['crop_type']}) — {top['main_issue']}. "
            f"Next step: {top['recommended_next_step']} (evidence: {top['evidence_freshness']})."
        )
    return (
        f"All {overview['total_fields']} field(s) are currently healthy. "
        f"{intel['weather_impact']['headline']}"
    )


async def _try_sarvam(prompt: str, context_json: str, lang: str) -> Optional[str]:
    if not settings.SARVAM_API_KEY:
        return None
    try:
        async with httpx.AsyncClient(timeout=12) as client:
            resp = await client.post(
                "https://api.sarvam.ai/v1/chat/completions",
                headers={"Authorization": f"Bearer {settings.SARVAM_API_KEY}", "Content-Type": "application/json"},
                json={
                    "model": "sarvam-m",
                    "messages": [
                        {
                            "role": "system",
                            "content": (
                                f"You are Verdant, an agricultural advisor for Indian farmers. Respond in language '{lang}'. "
                                "Use ONLY the verified farm data provided. Never invent sensor readings, rainfall, or water quantities.\n"
                                f"VERIFIED_FARM_DATA: {context_json[:3000]}"
                            ),
                        },
                        {"role": "user", "content": prompt},
                    ],
                    "temperature": 0.2,
                    "max_tokens": 300,
                },
            )
            if resp.status_code == 200:
                data = resp.json()
                return data["choices"][0]["message"]["content"]
    except Exception:
        return None
    return None


@router.post("/chat")
async def copilot_chat(
    payload: CopilotChatRequest,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    lang = (payload.language or current_user.preferred_language or "en")[:2].lower()
    if lang not in {"en", "hi", "kn"}:
        lang = "en"

    intel = evaluate_farm_intelligence(db, current_user)
    import json
    context_str = json.dumps({
        "farm_overview": intel["farm_overview"],
        "priority_actions": intel["priority_actions"][:4],
        "weather_impact": intel["weather_impact"],
    })

    provider = "deterministic_farm_intelligence"
    model_used = "verdant-agronomy-rules-v1"
    reply = await _try_sarvam(payload.message, context_str, lang)
    if reply:
        provider = "sarvam_ai"
        model_used = "sarvam-m"
    else:
        reply = _build_deterministic_reply(intel, payload.message, lang)

    actions = []
    if intel["priority_actions"]:
        top = intel["priority_actions"][0]
        actions.append({
            "type": "VIEW_FIELD",
            "label": f"Review {top['field_name']}",
            "href": top["action_href"],
            "field_id": top["field_id"],
        })

    db.add(
        AIAuditLog(
            user_id=current_user.id,
            action_type="copilot_chat",
            provider=provider,
            model=model_used,
            language=lang,
            input_summary=payload.message[:200],
            output_summary=reply[:200],
        )
    )
    db.commit()

    return {
        "reply": reply,
        "language": lang,
        "provider": provider,
        "model": model_used,
        "actions": actions,
        "evidence_grounded": True,
    }


@router.get("/diagnostics")
def ai_diagnostics(current_user: Profile = Depends(get_current_user)):
    return {
        "sarvam_configured": bool(settings.SARVAM_API_KEY),
        "ollama_base_url": settings.OLLAMA_BASE_URL,
        "deterministic_fallback": "active",
        "supported_languages": ["en", "hi", "kn"],
    }
