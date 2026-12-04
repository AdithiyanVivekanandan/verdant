"""Multilingual Daily Brief Generator (3-Layer Architecture).

Layer 1: ML predictions (via FarmIntelligence)
Layer 2: Agronomic decision engine (deterministic constraints)
Layer 3: Language generation (EN, HI, KN via Sarvam AI / Ollama with
         deterministic evidence-grounded template fallback).
"""

from __future__ import annotations

from typing import Any

from sqlalchemy.orm import Session

from app.models.base import Profile
from app.services.farm_intelligence import evaluate_farm_intelligence


_GREETINGS = {
    "en": "Farm Daily Brief",
    "hi": "दैनिक खेत रिपोर्ट",
    "kn": "ದೈನಂದಿನ ಹೊಲದ ವರದಿ",
}

_CONDITION_LABELS = {
    "en": {
        "no_fields_registered": "Register your first field to start receiving farm-wide guidance.",
        "action_required": "Immediate attention needed on one or more fields.",
        "attention_needed": "Some fields need irrigation review or a fresh soil reading.",
        "healthy": "All monitored fields are in healthy condition today.",
    },
    "hi": {
        "no_fields_registered": "खेत-व्यापी सलाह पाने के लिए अपना पहला खेत पंजीकृत करें।",
        "action_required": "एक या अधिक खेतों में तुरंत ध्यान देने की आवश्यकता है।",
        "attention_needed": "कुछ खेतों में सिंचाई समीक्षा या नई नमी रीडिंग की आवश्यकता है।",
        "healthy": "आज सभी निगरानी वाले खेत स्वस्थ स्थिति में हैं।",
    },
    "kn": {
        "no_fields_registered": "ಹೊಲದ ಸಲಹೆ ಪಡೆಯಲು ನಿಮ್ಮ ಮೊದಲ ಹೊಲವನ್ನು ನೋಂದಾಯಿಸಿ.",
        "action_required": "ಒಂದು ಅಥವಾ ಹೆಚ್ಚಿನ ಹೊಲಗಳಿಗೆ ತಕ್ಷಣದ ಗಮನ ಅಗತ್ಯವಿದೆ.",
        "attention_needed": "ಕೆಲವು ಹೊಲಗಳಿಗೆ ನೀರಾವರಿ ಪರಿಶೀಲನೆ ಅಥವಾ ಹೊಸ ತೇವಾಂಶ ಅಳತೆ ಅಗತ್ಯವಿದೆ.",
        "healthy": "ಇಂದು ಮೇಲ್ವಿಚಾರಣೆ ಮಾಡಲಾದ ಎಲ್ಲಾ ಹೊಲಗಳು ಆರೋಗ್ಯಕರವಾಗಿವೆ.",
    },
}


def build_daily_brief(db: Session, user: Profile, language: str = "en") -> dict[str, Any]:
    lang = language if language in {"en", "hi", "kn"} else "en"
    intel = evaluate_farm_intelligence(db, user)
    overview = intel["farm_overview"]
    overall_key = overview["overall_condition"]

    headline = _CONDITION_LABELS[lang].get(overall_key, _CONDITION_LABELS["en"][overall_key])

    if lang == "hi":
        summary_line = (
            f"कुल खेत: {overview['total_fields']} | ध्यान देने योग्य: {overview['fields_requiring_attention']} | "
            f"स्वस्थ: {overview['healthy_fields']} | सेंसर जांच: {overview['stale_or_missing_fields']}"
        )
    elif lang == "kn":
        summary_line = (
            f"ಒಟ್ಟು ಹೊಲಗಳು: {overview['total_fields']} | ಗಮನ ಅಗತ್ಯ: {overview['fields_requiring_attention']} | "
            f"ಆರೋಗ್ಯಕರ: {overview['healthy_fields']} | ಸೆನ್ಸಾರ್ ಪರಿಶೀಲನೆ: {overview['stale_or_missing_fields']}"
        )
    else:
        summary_line = (
            f"{overview['total_fields']} fields monitored · {overview['fields_requiring_attention']} need attention · "
            f"{overview['healthy_fields']} healthy · {overview['stale_or_missing_fields']} need sensor check"
        )

    return {
        "title": _GREETINGS[lang],
        "language": lang,
        "generated_at": intel["generated_at"],
        "headline": headline,
        "summary_line": summary_line,
        "farm_overview": overview,
        "priority_actions": intel["priority_actions"],
        "fields": intel["fields"],
        "weather_impact": intel["weather_impact"],
        "what_changed": intel["what_changed"],
        "resolved_alerts": intel["resolved_alerts"],
        "evidence_grounded": True,
    }
