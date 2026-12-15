from datetime import datetime, timedelta, timezone
from uuid import UUID, uuid4
from types import SimpleNamespace

import httpx
import pytest
from fastapi import HTTPException
from pywebpush import WebPushException
from starlette.requests import Request
from twilio.base.exceptions import TwilioRestException

from app.api.v1.endpoints.notifications import PushSubscribeBody, list_push_subscriptions, subscribe_push, unsubscribe_push
from app.core.config import settings
from app.models import IrrigationEvent, NotificationJob, SensorReading
from app.services.notification_orchestrator import route_alert_to_jobs
from app.services.notification_worker import claim_due_jobs, dispatch_single_job
from app.services.providers import ProviderSendResult, send_twilio_sms, send_web_push
from test_m3_notifications import _mk_field, _mk_user, db_session
from app.services.alert_engine import evaluate_field_alerts


@pytest.mark.parametrize("http_status", [404, 410])
def test_push_provider_invalidates_expired_destinations(monkeypatch, http_status):
    monkeypatch.setattr(settings, "VAPID_PRIVATE_KEY", "fixture-private")
    monkeypatch.setattr(settings, "VAPID_PUBLIC_KEY", "fixture-public")

    def expired(**kwargs):
        assert kwargs["subscription_info"]["endpoint"].startswith("https://fcm.googleapis.com/")
        assert kwargs["timeout"] == 10
        raise WebPushException("Expired", response=httpx.Response(http_status))

    monkeypatch.setattr("pywebpush.webpush", expired)
    credentials = {"endpoint": "https://fcm.googleapis.com/fcm/send/fixture", "p256dh": "key", "auth": "auth"}
    result = send_web_push(subscription_info=credentials, payload={"title": "Fixture"})
    assert result.permanent_invalid_destination and not result.retryable
    result = send_web_push(subscription_info={**credentials, "endpoint": "https://example.com/"}, payload={})
    assert result.provider_status == "invalid_endpoint"


def test_browser_reenrolment_excludes_previous_account(db_session):
    db = db_session
    first = _mk_user(db, email="m3test_push_first@example.com")
    second = _mk_user(db, email="m3test_push_second@example.com")
    request = Request({"type": "http", "headers": []})
    payload = PushSubscribeBody(endpoint="https://fcm.googleapis.com/fcm/send/test", keys={"p256dh": "key", "auth": "auth"})
    original = subscribe_push(payload, request, db, first)
    assert subscribe_push(payload, request, db, first)["id"] == original["id"]
    with pytest.raises(HTTPException) as refused:
        subscribe_push(payload.model_copy(update={"keys": {"p256dh": "different", "auth": "different"}}), request, db, second)
    assert refused.value.status_code == 409
    db.rollback()
    destination = subscribe_push(payload, request, db, second)
    assert list_push_subscriptions(db, first) == []
    assert len(list_push_subscriptions(db, second)) == 1
    assert unsubscribe_push(None, UUID(destination["id"]), db, first)["removed"] == 0
    assert unsubscribe_push(None, UUID(destination["id"]), db, second)["removed"] == 1


@pytest.mark.parametrize("outcome", ["accepted", "rate_limited", "timeout"])
def test_twilio_payload_and_retry_classification(monkeypatch, outcome):
    monkeypatch.setattr(settings, "TWILIO_ACCOUNT_SID", "AC" + "1" * 32)
    monkeypatch.setattr(settings, "TWILIO_API_KEY_SID", "SK" + "2" * 32)
    monkeypatch.setattr(settings, "TWILIO_API_KEY_SECRET", "fixture-key-secret")
    monkeypatch.setattr(settings, "TWILIO_SMS_TEST_MODE", False)
    monkeypatch.setattr(settings, "TWILIO_AUTH_TOKEN", "fixture-token")
    monkeypatch.setattr(settings, "TWILIO_MESSAGING_SERVICE_SID", "MG" + "3" * 32)
    monkeypatch.setattr(settings, "TWILIO_STATUS_CALLBACK_URL", "https://verdant.example/api/v1/webhooks/twilio/status")

    job_id = uuid4()

    def create(**kwargs):
        assert kwargs["to"] == "+919876543210"
        assert kwargs["messaging_service_sid"] == "MG" + "3" * 32
        assert kwargs["status_callback"] == f"{settings.TWILIO_STATUS_CALLBACK_URL}?job_id={job_id}"
        if outcome == "rate_limited":
            raise TwilioRestException(429, "/Messages", code=20429)
        if outcome == "timeout":
            raise TimeoutError
        return SimpleNamespace(sid="SMfixture", status="queued")

    def client(key_sid, key_secret, *, account_sid, http_client):
        assert (key_sid, key_secret, account_sid) == (
            settings.TWILIO_API_KEY_SID, settings.TWILIO_API_KEY_SECRET, settings.TWILIO_ACCOUNT_SID,
        )
        return SimpleNamespace(messages=SimpleNamespace(create=create))

    monkeypatch.setattr("twilio.rest.Client", client)
    assert send_twilio_sms(to_e164="98765 43210", body="fixture", job_id=str(job_id)).provider_status == "invalid_number"
    result = send_twilio_sms(to_e164="+919876543210", body="fixture", job_id=str(job_id))
    assert result.ok == (outcome == "accepted")
    assert result.retryable == (outcome == "rate_limited")
    assert result.uncertain_submission == (outcome == "timeout")


def test_ambiguous_sms_is_not_automatically_resubmitted(db_session, monkeypatch):
    db = db_session
    farmer = _mk_user(db, email="m3test_sms_timeout@example.com")
    field = _mk_field(db, farmer, "M3Test SMS")
    now = datetime.now(timezone.utc)
    db.add(SensorReading(field_id=field.id, moisture_percentage=1, recorded_at=now))
    db.commit()
    evaluate_field_alerts(db, field, now=now, on_alert_created=route_alert_to_jobs)
    job = db.query(NotificationJob).filter_by(channel="sms").one()
    dispatch_single_job(db, job, now=now, sms_fn=lambda **_: ProviderSendResult(
        ok=False, provider="twilio", uncertain_submission=True, provider_status="submission_unknown",
    ))
    assert job.status == "reconcile"
    assert job.delivery_status == "unknown"
    assert not claim_due_jobs(db, now=now + timedelta(hours=1))

    from fastapi.testclient import TestClient
    from twilio.request_validator import RequestValidator
    from app.core.database import get_db
    from app.main import app

    callback_path = "/api/v1/webhooks/twilio/status"
    monkeypatch.setattr(settings, "TWILIO_ACCOUNT_SID", "ACfixture")
    monkeypatch.setattr(settings, "TWILIO_AUTH_TOKEN", "fixture-token")
    monkeypatch.setattr(settings, "TWILIO_STATUS_CALLBACK_URL", "https://verdant.example" + callback_path)
    params = {"MessageSid": "SMreconciled", "MessageStatus": "delivered"}
    signed_url = f"{settings.TWILIO_STATUS_CALLBACK_URL}?job_id={job.id}"
    signature = RequestValidator(settings.TWILIO_AUTH_TOKEN).compute_signature(signed_url, params)
    app.dependency_overrides[get_db] = lambda: db
    try:
        client = TestClient(app)
        headers = {"X-Twilio-Signature": signature}
        response = client.post(f"{callback_path}?job_id={job.id}", data=params, headers=headers)
        assert response.status_code == 200
        assert response.json()["verified"]
        duplicate = client.post(f"{callback_path}?job_id={job.id}", data=params, headers=headers)
        assert duplicate.json()["status"] == "duplicate_ignored"
        db.refresh(job)
        assert job.status == "delivered" and job.provider_message_id == "SMreconciled"
    finally:
        app.dependency_overrides.pop(get_db, None)



def test_weekly_water_history_distinguishes_unknown_volume_and_checks_ownership(db_session):
    from app.api.v1.endpoints.irrigation_analytics_ml import water_usage_trends

    db = db_session
    farmer = _mk_user(db, email="m3test_water_history@example.com")
    outsider = _mk_user(db, email="m3test_water_private@example.com")
    field = _mk_field(db, farmer, "M3Test Weekly")
    other = _mk_field(db, outsider, "M3Test Private")
    now = datetime.now(timezone.utc)
    db.add_all([
        IrrigationEvent(field_id=field.id, user_id=farmer.id, start_time=now, water_volume_litres=0),
        IrrigationEvent(field_id=field.id, user_id=farmer.id, start_time=now, water_volume_litres=None),
        IrrigationEvent(field_id=other.id, user_id=outsider.id, start_time=now, water_volume_litres=500),
        IrrigationEvent(field_id=field.id, user_id=farmer.id, start_time=now - timedelta(days=8), water_volume_litres=400),
    ])
    db.commit()
    trend = water_usage_trends(days=7, field_id=field.id, db=db, current_user=farmer)
    assert trend["series"] == [{"date": now.date().isoformat(), "litres": 0}]
    assert trend["unmeasured"] == [{"date": now.date().isoformat(), "events": 1}]
    with pytest.raises(HTTPException) as denied:
        water_usage_trends(days=7, field_id=other.id, db=db, current_user=farmer)
    assert denied.value.status_code == 404


def test_settings_test_notifications_use_only_own_destinations(db_session, monkeypatch):
    from fastapi.testclient import TestClient

    from app.api.deps import get_current_user
    from app.core import database
    from app.main import app
    from app.models import TelegramConnection
    from app.services import notification_worker, providers, telegram
    from app.services.email_providers import EmailSendResult

    monkeypatch.setattr(settings, "TELEGRAM_BOT_TOKEN", "123456:fixture_bot_token")
    monkeypatch.setattr(settings, "TELEGRAM_BOT_USERNAME", "VerdantFixtureBot")
    monkeypatch.setattr(settings, "TELEGRAM_WEBHOOK_URL", "https://example.test/api/v1/webhooks/telegram")
    monkeypatch.setattr(settings, "TELEGRAM_WEBHOOK_SECRET", "telegram-fixture")
    monkeypatch.setattr(settings, "TELEGRAM_POLLING_ENABLED", False)

    db = db_session
    farmer = _mk_user(db, email="m3test_settings_test@example.test")
    other = _mk_user(db, email="m3test_settings_other@example.test")
    db.add(TelegramConnection(user_id=farmer.id, chat_id=271828))
    db.commit()
    monkeypatch.setattr(settings, "NOTIFICATION_CHANNELS", "")
    emails, chats = [], []

    def email(request):
        assert "You requested this test" in providers.build_alert_email_bodies(request.payload)[1]
        emails.append(request.to_email)
        return [EmailSendResult(ok=True, provider_name="resend", provider_message_id="test-email", submission_status="accepted")]

    def telegram_api(method, payload):
        assert method == "sendMessage"
        assert "Verdant notification test" in payload["text"]
        chats.append(payload["chat_id"])
        return 200, {"ok": True, "result": {"message_id": 42}}

    monkeypatch.setattr(notification_worker, "send_email_with_failover", email)
    monkeypatch.setattr(telegram, "bot_api", telegram_api)
    app.dependency_overrides[database.get_db] = lambda: db
    path = "/api/v1/notifications/test"
    try:
        client = TestClient(app)
        assert client.post(f"{path}/email").status_code == 401
        app.dependency_overrides[get_current_user] = lambda: other
        assert client.post(f"{path}/telegram").status_code == 409
        app.dependency_overrides[get_current_user] = lambda: farmer
        assert client.post(f"{path}/sms").status_code == 422
        assert client.post(f"{path}/email", json={"email": other.email}).status_code == 200
        assert client.post(f"{path}/email").status_code == 429
        assert client.post(f"{path}/telegram").status_code == 200
        assert client.post(f"{path}/telegram").status_code == 429
        assert emails == [farmer.email]
        assert chats == [271828]
        jobs = db.query(NotificationJob).filter_by(recipient_user_id=farmer.id).all()
        assert len(jobs) == 2
        assert all(job.event_type == "notification_test" and job.status == "submitted" for job in jobs)
        assert {job.provider_message_id for job in jobs} == {"test-email", "42"}
    finally:
        app.dependency_overrides.pop(database.get_db, None)
        app.dependency_overrides.pop(get_current_user, None)
