from datetime import date, time
from uuid import uuid4

import httpx
import pytest
from fastapi.testclient import TestClient

from app.api.deps import get_current_user
from app.core.config import settings
from app.core.database import get_db
from app.main import app
from app.models import AlertEvent, IrrigationSchedule
from app.services import sarvam_speech
from test_m3_notifications import _mk_field, _mk_user, db_session


@pytest.fixture()
def speech_client(db_session):
    farmer = _mk_user(db_session, email="m3test_speech@example.com")
    field = _mk_field(db_session, farmer, "M3Test Spoken field")
    outsider = _mk_user(db_session, email="m3test_speech_other@example.com")
    other_field = _mk_field(db_session, outsider, "M3Test Private field")
    schedule = IrrigationSchedule(
        user_id=farmer.id, field_id=field.id, scheduled_date=date(2026, 12, 10),
        estimated_duration_minutes=24, recommended_start_time=time(6, 45), estimated_volume_litres=320,
    )
    alert = AlertEvent(
        farmer_id=outsider.id, field_id=other_field.id, severity="warning", alert_type="sensor_stale",
        title="Private alert", description="Private observation", deduplication_key=str(uuid4()),
    )
    db_session.add_all([schedule, alert])
    db_session.commit()
    app.dependency_overrides[get_db] = lambda: db_session
    app.dependency_overrides[get_current_user] = lambda: farmer
    try:
        yield TestClient(app), schedule, alert
    finally:
        app.dependency_overrides.pop(get_db, None)
        app.dependency_overrides.pop(get_current_user, None)


def test_schedule_translation_uses_database_and_rejects_foreign_alert(speech_client, monkeypatch):
    client, schedule, private = speech_client
    seen = []

    async def translate(text, lang):
        seen.append((text, lang))
        return "ಬೆಳಿಗ್ಗೆ ನೀರಾವರಿ ಮಾಡಿ"

    async def synthesize(text, lang):
        seen.append((text, lang))
        return "UklGRgAAAABXQVZF"

    monkeypatch.setattr(sarvam_speech, "translate", translate)
    monkeypatch.setattr(sarvam_speech, "synthesize", synthesize)
    response = client.post("/api/v1/speech/synthesize", json={"kind": "schedule", "id": schedule.id, "language": "kn"})
    assert response.status_code == 200
    assert response.json()["provider"] == "sarvam"
    text, lang = seen[0]
    assert "M3Test Spoken field" in text and "06:45" in text and "24 minutes" in text and "320 litres" in text
    assert lang == "kn" and seen[1] == ("ಬೆಳಿಗ್ಗೆ ನೀರಾವರಿ ಮಾಡಿ", "kn")
    response = client.post("/api/v1/speech/synthesize", json={"kind": "alert", "id": str(private.id), "language": "hi"})
    assert response.status_code == 404
    assert len(seen) == 2


def test_speech_reports_provider_unavailability_and_preserves_local_text(speech_client, monkeypatch):
    client, schedule, _ = speech_client
    monkeypatch.setattr(settings, "SARVAM_API_KEY", "")
    stt = client.post("/api/v1/speech/transcribe?language=hi", content=b"audio", headers={"Content-Type": "audio/webm"})
    assert stt.status_code == 503
    context = client.post("/api/v1/speech/synthesize", json={"kind": "schedule", "id": schedule.id, "language": "hi"})
    assert context.status_code == 503
    tts = client.post("/api/v1/speech/synthesize", json={"kind": "text", "text": "नमस्ते", "language": "hi"})
    assert tts.json() == {"audio": None, "text": "नमस्ते", "provider": None, "speech_error": 503}


def test_sarvam_rest_request_formats_and_rate_limit(speech_client, monkeypatch):
    client, _, _ = speech_client
    monkeypatch.setattr(settings, "SARVAM_API_KEY", "fixture-key")
    original_client = httpx.AsyncClient

    async def provider(request):
        assert request.headers["api-subscription-key"] == "fixture-key"
        body = await request.aread()
        if request.url.path == "/speech-to-text":
            assert b'saaras:v4' in body and b'hi-IN' in body and b'audio/webm' in body
            return httpx.Response(200, json={"transcript": "मिट्टी की नमी"})
        assert request.url.path == "/text-to-speech"
        assert b'"language_code":"hi-IN"' in body and b'"model":"bulbul:v3"' in body
        return httpx.Response(429)

    def mock_client(**kwargs):
        return original_client(transport=httpx.MockTransport(provider), **kwargs)

    monkeypatch.setattr(sarvam_speech.httpx, "AsyncClient", mock_client)
    response = client.post("/api/v1/speech/transcribe?language=hi", content=b"audio", headers={"Content-Type": "audio/webm"})
    assert response.json() == {"transcript": "मिट्टी की नमी", "provider": "sarvam"}
    response = client.post("/api/v1/speech/synthesize", json={"kind": "text", "text": "नमस्ते", "language": "hi"})
    assert response.json()["speech_error"] == 429
