"""Speech and contextual translation for the authenticated farmer app."""

from typing import Annotated, Literal
from uuid import UUID

from fastapi import APIRouter, Depends, HTTPException, Request
from pydantic import BaseModel, Field
from sqlalchemy.orm import Session

from app.api.deps import get_current_user
from app.api.v1.endpoints.notifications import _check_rate_limit
from app.core.database import get_db
from app.models import AlertEvent, Field as FarmField, IrrigationSchedule, Profile
from app.services import sarvam_speech

router = APIRouter()
Language = Literal["en", "hi", "kn"]
MAX_AUDIO_BYTES = 4 * 1024 * 1024


class TextSpeech(BaseModel):
    kind: Literal["text"]
    language: Language
    text: str = Field(min_length=1, max_length=2500)
    source_language: Literal["en"] | None = None


class ScheduleSpeech(BaseModel):
    kind: Literal["schedule"]
    language: Language
    id: int


class AlertSpeech(BaseModel):
    kind: Literal["alert"]
    language: Language
    id: UUID


SpeechRequest = Annotated[TextSpeech | ScheduleSpeech | AlertSpeech, Field(discriminator="kind")]


def _contextual_text(db: Session, user: Profile, payload: ScheduleSpeech | AlertSpeech) -> str:
    owned_field = FarmField.user_id == user.id
    if isinstance(payload, AlertSpeech):
        row = db.query(AlertEvent, FarmField.field_name).join(FarmField, FarmField.id == AlertEvent.field_id).filter(
            owned_field, AlertEvent.farmer_id == user.id, AlertEvent.id == payload.id,
        ).first()
        if row is None:
            raise HTTPException(404, "Alert not found")
        alert, name = row
        return f"{name}. {alert.title}. {alert.description} {alert.recommended_action}"[:1900]

    row = db.query(IrrigationSchedule, FarmField.field_name).join(FarmField, FarmField.id == IrrigationSchedule.field_id).filter(
        owned_field, IrrigationSchedule.user_id == user.id, IrrigationSchedule.id == payload.id,
    ).first()
    if row is None:
        raise HTTPException(404, "Schedule not found")
    schedule, name = row
    parts = [f"Irrigation schedule for {name} on {schedule.scheduled_date:%d %B %Y}. Status: {schedule.status}."]
    if schedule.recommended_start_time:
        parts.append(f"Recommended start time: {schedule.recommended_start_time:%H:%M} India time.")
    if schedule.estimated_duration_minutes is not None:
        parts.append(f"Estimated duration: {schedule.estimated_duration_minutes:g} minutes.")
    if schedule.estimated_volume_litres is not None:
        parts.append(f"Estimated water: {schedule.estimated_volume_litres:g} litres.")
    if schedule.reason:
        parts.append(schedule.reason)
    return " ".join(parts)[:1900]


@router.post("/transcribe")
async def transcribe(
    request: Request, language: Language, user: Profile = Depends(get_current_user),
):
    _check_rate_limit(f"speech:{user.id}", max_calls=12)
    content_type = request.headers.get("content-type", "").split(";")[0].lower()
    if content_type not in {"audio/webm", "audio/mp4", "audio/ogg", "audio/wav"}:
        raise HTTPException(415, "Unsupported audio format")
    audio = bytearray()
    async for chunk in request.stream():
        if len(audio) + len(chunk) > MAX_AUDIO_BYTES:
            raise HTTPException(413, "The recording is too large")
        audio.extend(chunk)
    if not audio:
        raise HTTPException(422, "The recording is empty")
    try:
        transcript = await sarvam_speech.transcribe(bytes(audio), content_type, language)
    except sarvam_speech.SpeechProviderError as error:
        raise HTTPException(error.status, str(error)) from error
    return {"transcript": transcript, "provider": "sarvam"}


@router.post("/synthesize")
async def synthesize(
    payload: SpeechRequest, db: Session = Depends(get_db), user: Profile = Depends(get_current_user),
):
    _check_rate_limit(f"speech:{user.id}", max_calls=12)
    text = payload.text if isinstance(payload, TextSpeech) else _contextual_text(db, user, payload)
    if not text.strip():
        raise HTTPException(422, "The text is empty")
    requires_translation = payload.language != "en" and (
        not isinstance(payload, TextSpeech) or payload.source_language == "en"
    )
    try:
        if requires_translation:
            text = await sarvam_speech.translate(text[:2000], payload.language)
    except sarvam_speech.SpeechProviderError as error:
        raise HTTPException(error.status, str(error)) from error

    try:
        audio = await sarvam_speech.synthesize(text[:2500], payload.language)
    except sarvam_speech.SpeechProviderError as error:
        # Translation already succeeded, or the text is already in the requested language.
        return {"audio": None, "text": text[:2500], "provider": None, "speech_error": error.status}
    return {"audio": audio, "text": text[:2500], "provider": "sarvam", "speech_error": None}
