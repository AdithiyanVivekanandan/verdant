import os
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timedelta, timezone
from threading import Barrier
from types import SimpleNamespace
from uuid import uuid4

import pytest
from fastapi.testclient import TestClient
from sqlalchemy import create_engine, delete

from app.api.deps import get_current_user
from app.core import database
from app.core.config import settings
from app.db.migrate import run_migrations
from app.main import app
from app.models import (
    AlertEvent, IrrigationSchedule, NotificationAuditLog, NotificationJob, NotificationPreference,
    SmsTestBudget, TelegramConnection,
)
from app.services import providers, telegram
from app.services.notification_orchestrator import route_alert_to_jobs, route_alert_resolution_to_jobs
from app.services.notification_worker import claim_due_jobs, dispatch_single_job
from app.services.scheduled_email import queue_scheduled_farmer_telegram
from test_m3_notifications import _mk_field, _mk_user, db_session


@pytest.fixture
def telegram_config(monkeypatch):
    for key, value in {
        "TELEGRAM_BOT_TOKEN": "123456:fixture_bot_token",
        "TELEGRAM_BOT_USERNAME": "VerdantFixtureBot",
        "TELEGRAM_WEBHOOK_SECRET": "test_telegram_header",
        "TELEGRAM_WEBHOOK_URL": "https://example.test/api/v1/webhooks/telegram",
        "TELEGRAM_POLLING_ENABLED": False,
    }.items():
        monkeypatch.setattr(settings, key, value)


def start_update(token, chat=271828, *, chat_type="private"):
    return {"message": {"text": f"/start {token}", "chat": {"id": chat, "type": chat_type},
                        "from": {"id": chat, "is_bot": False}}}


def test_telegram_link_expiry_reuse_and_private_chat(db_session, telegram_config):
    db = db_session
    farmer = _mk_user(db, email="m3test_message_owner@example.test")
    other = _mk_user(db, email="m3test_message_other@example.test")
    now = datetime.now(timezone.utc)
    old = telegram.begin_link(db, farmer.id, now)
    assert not telegram.redeem_update(db, start_update(old), now + telegram.LINK_LIFETIME)
    token = telegram.begin_link(db, farmer.id, now)
    assert not telegram.redeem_update(db, start_update(old), now)
    assert not telegram.redeem_update(db, start_update(token, chat_type="group"), now)
    assert not telegram.redeem_update(db, {"message": {"chat": []}}, now)
    assert telegram.redeem_update(db, start_update(token), now)
    assert not telegram.redeem_update(db, start_update(token, chat=12345), now)
    link = db.get(TelegramConnection, farmer.id)
    assert link.chat_id == 271828 and link.token_digest is None
    other_token = telegram.begin_link(db, other.id, now)
    assert not telegram.redeem_update(db, start_update(other_token), now)
    assert db.get(TelegramConnection, other.id).chat_id is None
    telegram.disconnect(db, farmer.id)
    assert db.get(TelegramConnection, farmer.id) is None
    assert not telegram.redeem_update(db, start_update(token), now)


def test_telegram_authenticated_endpoints_and_webhook(db_session, telegram_config):
    db = db_session
    farmer = _mk_user(db, email="m3test_messaging_webhook@example.test")
    other = _mk_user(db, email="m3test_messaging_outsider@example.test")
    client = TestClient(app)
    status = "/api/v1/notifications/preferences"
    link = "/api/v1/notifications/telegram/link"
    webhook = "/api/v1/webhooks/telegram"
    app.dependency_overrides[database.get_db] = lambda: db
    try:
        assert client.post(link).status_code in {401, 403}
        app.dependency_overrides[get_current_user] = lambda: farmer
        response = client.post(link)
        assert response.status_code == 200
        deep_link = response.json()["url"]
        assert deep_link.startswith("https://t.me/VerdantFixtureBot?start=")
        update = start_update(deep_link.split("?start=")[-1])
        assert client.post(webhook, json=update).status_code == 403
        headers = {"X-Telegram-Bot-Api-Secret-Token": settings.TELEGRAM_WEBHOOK_SECRET}
        assert client.post(webhook, json=update, headers=headers).status_code == 200
        body = client.get(status).json()
        assert body["telegram_connected"] and body["phone_masked"].endswith("3210")
        assert "271828" not in str(body) and "phone_e164" not in body
        assert client.put(status, json={"preferences": [{"channel": "telegram", "enabled": True}]}).status_code == 200
        app.dependency_overrides[get_current_user] = lambda: other
        assert not client.get(status).json()["telegram_connected"]
        assert client.delete(link).status_code == 200
        app.dependency_overrides[get_current_user] = lambda: farmer
        assert client.get(status).json()["telegram_connected"]
        assert client.delete(link).status_code == 200
        assert not client.get(status).json()["telegram_connected"]
    finally:
        app.dependency_overrides.pop(database.get_db, None)
        app.dependency_overrides.pop(get_current_user, None)


def create_alert(db, farmer, field, *, kind="moisture_high", severity="critical"):
    alert = AlertEvent(
        farmer_id=farmer.id, field_id=field.id, alert_type=kind, severity=severity,
        title="Wet soil", description="Recorded moisture was above the threshold", observed_value=51,
        threshold_value=45, unit="%", recommended_action="Pause irrigation",
        deduplication_key=f"m3test:{uuid4()}",
    )
    db.add(alert)
    db.flush()
    return alert


@pytest.mark.parametrize("outcome", ["accepted", "blocked", "missing", "rate_limit", "ambiguous"])
def test_telegram_dispatch_and_deduplication(db_session, telegram_config, monkeypatch, outcome):
    db = db_session
    farmer = _mk_user(db, email="m3test_telegram_send@example.test", sms_consent=False)
    field = _mk_field(db, farmer, "M3Test North Field")
    now = datetime.now(timezone.utc)
    token = telegram.begin_link(db, farmer.id, now)
    assert telegram.redeem_update(db, start_update(token), now)
    db.add(NotificationPreference(user_id=farmer.id, channel="telegram", alert_type="*", enabled=True))
    db.flush()
    alert = create_alert(db, farmer, field)
    [job] = route_alert_to_jobs(db, alert, now=now)
    db.flush()
    assert not route_alert_to_jobs(db, alert, now=now)
    db.commit()
    assert [claimed.id for claimed in claim_due_jobs(db, now=now)] == [job.id]

    def send(method, payload):
        assert method == "sendMessage"
        assert payload["chat_id"] == 271828
        assert all(part in payload["text"] for part in ("North Field", "CRITICAL", "High soil moisture", "51", "Pause irrigation", "/alerts?id="))
        return {
            "accepted": (200, {"ok": True, "result": {"message_id": 77}}),
            "blocked": (403, {"description": "bot was blocked by the user"}),
            "missing": (400, {"description": "Bad Request: chat not found"}),
            "rate_limit": (429, {"parameters": {"retry_after": 77}}),
            "ambiguous": (0, {}),
        }[outcome]

    monkeypatch.setattr(telegram, "bot_api", send)
    dispatch_single_job(db, job, now=now)
    audit = db.query(NotificationAuditLog).filter_by(notification_job_id=job.id, action="delivery_attempt").one()
    assert audit.details_json["attempt"] == 1
    if outcome == "accepted":
        assert job.status == "submitted" and job.provider_message_id == "77"
        assert audit.details_json["provider_message_id"] == "77"
    elif outcome in {"blocked", "missing"}:
        assert job.status == "failed" and db.get(TelegramConnection, farmer.id) is None
    elif outcome == "rate_limit":
        assert job.status == "retrying"
        retry_at = job.next_attempt_at
        assert (retry_at if retry_at.tzinfo else retry_at.replace(tzinfo=timezone.utc)) == now + timedelta(seconds=77)
    else:
        assert job.status == "reconcile"


def test_telegram_scheduled_and_resolution_jobs_use_farmer_scope(db_session, telegram_config):
    db = db_session
    now = datetime(2026, 12, 7, 5, tzinfo=timezone.utc)
    farmer = _mk_user(db, email="m3test_telegram_digest@example.test", sms_consent=False)
    outsider = _mk_user(db, email="m3test_telegram_digest_outside@example.test", sms_consent=False)
    field = _mk_field(db, farmer, "M3Test Owned")
    _mk_field(db, outsider, "M3Test Outside")
    token = telegram.begin_link(db, farmer.id, now)
    assert telegram.redeem_update(db, start_update(token), now)
    preference = NotificationPreference(user_id=farmer.id, channel="telegram", alert_type="*", enabled=True)
    schedule = IrrigationSchedule(
        user_id=farmer.id, field_id=field.id, scheduled_date=now.date(), estimated_volume_litres=100,
    )
    db.add_all([preference, schedule])
    db.commit()
    queue_scheduled_farmer_telegram(db, now)
    queue_scheduled_farmer_telegram(db, now)
    jobs = db.query(NotificationJob).filter_by(channel="telegram").all()
    assert {job.event_type for job in jobs} == {"daily_summary", "weekly_report", "irrigation_updates"}
    assert len(jobs) == 3
    assert all(job.payload_json["field_ids"] == [field.id] for job in jobs if not job.field_id)
    schedule.estimated_volume_litres = 105
    db.commit()
    queue_scheduled_farmer_telegram(db, now)
    assert db.query(NotificationJob).filter_by(channel="telegram", event_type="irrigation_updates").count() == 1
    schedule.estimated_volume_litres = 150
    db.commit()
    queue_scheduled_farmer_telegram(db, now)
    plans = db.query(NotificationJob).filter_by(channel="telegram", event_type="irrigation_updates").all()
    assert {job.payload_json["recommendation"]["litres"] for job in plans} == {100, 150}
    assert all(job.field_id == field.id and job.payload_json["url"].endswith(f"/fields/{field.id}") for job in plans)
    alert = create_alert(db, farmer, field)
    alert.status, alert.resolved_at = "resolved", now
    [resolution] = route_alert_resolution_to_jobs(db, alert, now=now)
    db.flush()
    assert resolution.event_type == "resolution_alerts"
    assert not route_alert_resolution_to_jobs(db, alert, now=now)
    # An event-specific preference cannot bypass the channel toggle.
    db.add(NotificationPreference(user_id=farmer.id, channel="telegram", alert_type="resolution_alerts", enabled=True))
    preference.enabled = False
    db.commit()
    result = dispatch_single_job(db, resolution, telegram_fn=lambda **_: pytest.fail("disabled Telegram channel"))
    assert result.provider_status == "recipient_ineligible"


@pytest.fixture
def twilio_config(monkeypatch):
    for key, value in {
        "TWILIO_ACCOUNT_SID": "AC" + "1" * 32, "TWILIO_API_KEY_SID": "SK" + "2" * 32,
        "TWILIO_API_KEY_SECRET": "fixture-secret", "TWILIO_FROM_NUMBER": "+15005550006",
        "TWILIO_MESSAGING_SERVICE_SID": "", "TWILIO_STATUS_CALLBACK_URL": "",
        "TWILIO_SMS_TEST_MODE": True, "TWILIO_SMS_TEST_MAX_SENDS": 2,
        "TWILIO_SMS_ALLOWED_RECIPIENT": "+919876543210",
    }.items():
        monkeypatch.setattr(settings, key, value)


@pytest.mark.parametrize("limit", [1, 2])
@pytest.mark.parametrize("database_type", ["sqlite", "postgresql"])
def test_sms_limit_is_persistent_and_atomic(tmp_path, monkeypatch, twilio_config, limit, database_type):
    location = os.environ.get("TEST_POSTGRES_URL") if database_type == "postgresql" else f"sqlite:///{tmp_path / 'budget.db'}"
    if not location:
        pytest.skip("No isolated PostgreSQL database configured")
    engine = create_engine(location)
    if database_type == "sqlite":
        SmsTestBudget.__table__.create(engine)
    else:
        run_migrations(engine)
    account_sid = f"AC{uuid4().hex}"
    monkeypatch.setattr(database, "engine", engine)
    monkeypatch.setattr(settings, "TWILIO_ACCOUNT_SID", account_sid)
    monkeypatch.setattr(settings, "TWILIO_SMS_TEST_MAX_SENDS", limit)
    guard = Barrier(8)

    def client():
        def create(**kwargs):
            assert kwargs["to"] == settings.TWILIO_SMS_ALLOWED_RECIPIENT
            assert kwargs["from_"] == settings.TWILIO_FROM_NUMBER
            return SimpleNamespace(sid="SM" + "8" * 32, status="queued")
        return SimpleNamespace(messages=SimpleNamespace(create=create))

    monkeypatch.setattr(providers, "twilio_client", client)

    def submit():
        guard.wait()
        return providers.send_twilio_sms(
            to_e164=settings.TWILIO_SMS_ALLOWED_RECIPIENT, body="Test", job_id=str(uuid4()), manual_test=True,
        )

    with ThreadPoolExecutor(max_workers=8) as pool:
        results = list(pool.map(lambda _: submit(), range(8)))
    assert sum(result.ok for result in results) == limit
    assert sum(result.provider_status == "test_limit_reached" for result in results) == 8 - limit
    engine.dispose()
    fresh = create_engine(location)
    try:
        assert not providers.reserve_sms_test_submission(fresh, account_sid, limit)
    finally:
        with fresh.begin() as connection:
            connection.execute(delete(SmsTestBudget).where(SmsTestBudget.account_sid == account_sid))
        fresh.dispose()


def test_sms_gate_and_configuration(monkeypatch, twilio_config):
    args = {"to_e164": settings.TWILIO_SMS_ALLOWED_RECIPIENT, "body": "Test", "job_id": str(uuid4())}
    monkeypatch.setattr(providers, "twilio_client", lambda: pytest.fail("Twilio client was created"))
    assert not providers.validate_twilio_config()
    assert providers.send_twilio_sms(**args).provider_status == "test_manual_only"
    assert providers.send_twilio_sms(**{**args, "to_e164": "+919876543211"}, manual_test=True).provider_status == "test_recipient_rejected"
    for recipient in ("9876543210", "+91987 6543210", "+١٢٣٤٥٦٧٨٩"):
        assert providers.send_twilio_sms(**{**args, "to_e164": recipient}, manual_test=True).provider_status == "invalid_number"
    monkeypatch.setattr(settings, "TWILIO_SMS_TEST_MAX_SENDS", 3)
    assert "1 or 2" in providers.validate_twilio_config()
    monkeypatch.setattr(settings, "TWILIO_API_KEY_SECRET", "")
    assert "TWILIO_API_KEY_SECRET" in providers.validate_twilio_config()


def test_sms_scope_and_delivery_time_opt_out(db_session):
    db = db_session
    farmer = _mk_user(db, email="m3test_messaging_sms_scope@example.test")
    field = _mk_field(db, farmer, "M3Test SMS scope")
    assert not route_alert_to_jobs(db, create_alert(db, farmer, field, severity="warning"))
    [job] = route_alert_to_jobs(db, create_alert(db, farmer, field, kind="sensor_stale", severity="warning"))
    assert job.channel == "sms"
    db.add(NotificationPreference(user_id=farmer.id, channel="sms", alert_type="*", enabled=False))
    db.commit()
    assert not route_alert_to_jobs(db, create_alert(db, farmer, field))
    result = dispatch_single_job(db, job, sms_fn=lambda **_: pytest.fail("disabled SMS channel"))
    assert result.provider_status == "recipient_ineligible"


def test_telegram_only_worker_leaves_other_channels_unclaimed(db_session, monkeypatch):
    db = db_session
    farmer = _mk_user(db, email="m3test_telegram_only@example.test")
    now = datetime.now(timezone.utc)
    monkeypatch.setattr(settings, "NOTIFICATION_CHANNELS", "telegram")
    for channel in ("telegram", "sms", "email", "push"):
        db.add(NotificationJob(
            recipient_user_id=farmer.id, channel=channel, destination="fixture",
            idempotency_key=f"m3test:channel:{channel}:{uuid4()}", next_attempt_at=now,
        ))
    db.commit()
    assert [job.channel for job in claim_due_jobs(db, now=now)] == ["telegram"]
    assert db.query(NotificationJob).filter_by(status="queued").count() == 3
