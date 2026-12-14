"""Comprehensive SendGrid Primary + Resend Automatic Email Failover Tests.

Covers all 15 required failover, reliability, idempotency, webhook, and concurrency scenarios,
plus real Svix HMAC-SHA256 signature verification for Resend webhooks.
"""

from __future__ import annotations

import base64
import hashlib
import hmac
import json
import os
import time
from datetime import datetime, timedelta, timezone
from types import SimpleNamespace
from unittest.mock import patch
from uuid import uuid4

import pytest
from fastapi.testclient import TestClient
from sqlalchemy import create_engine
from sqlalchemy.orm import sessionmaker
from sqlalchemy.pool import StaticPool

from app.core.config import settings
from app.core.database import Base, get_db
from app.main import app
from app.models import (
    AlertEvent,
    Field,
    NotificationJob,
    NotificationProviderAttempt,
    Profile,
    Sensor,
    SensorReading,
)
from app.services.alert_engine import evaluate_field_alerts
from app.services.email_providers import (
    EmailErrorCategory,
    EmailSendRequest,
    ResendEmailProvider,
    SendGridEmailProvider,
    reset_provider_health_cache,
    send_email_with_failover,
)
from app.services.notification_orchestrator import route_alert_to_jobs
from app.services.notification_worker import (
    claim_due_jobs,
    dispatch_single_job,
    recover_abandoned_jobs,
)


@pytest.fixture()
def db_session():
    test_db_url = os.getenv("TEST_DATABASE_URL", "")
    if test_db_url.startswith("postgresql"):
        from app.db.migrate import run_migrations
        eng = create_engine(test_db_url, pool_pre_ping=True, future=True)
        Base.metadata.create_all(bind=eng)
        run_migrations(eng)
        SessionTesting = sessionmaker(autocommit=False, autoflush=False, bind=eng, future=True)
        db = SessionTesting()
        try:
            yield db
        finally:
            db.close()
        return

    eng = create_engine(
        "sqlite:///:memory:",
        connect_args={"check_same_thread": False},
        poolclass=StaticPool,
        future=True,
    )
    Base.metadata.create_all(bind=eng)
    SessionTesting = sessionmaker(autocommit=False, autoflush=False, bind=eng, future=True)
    db = SessionTesting()
    try:
        yield db
    finally:
        db.close()


@pytest.fixture(autouse=True)
def _clean_circuit():
    reset_provider_health_cache()
    yield
    reset_provider_health_cache()


def _seed_alert_and_job(db):
    uid = uuid4()
    farmer = Profile(
        id=uid,
        supabase_user_id=uid,
        full_name="Failover Farmer",
        email=f"failover-{uid.hex[:6]}@verdant.test",
        role="farmer",
        email_consent=True,
        email_verified=True,
    )
    db.add(farmer)
    db.flush()
    field = Field(
        user_id=farmer.id,
        field_name="Failover Plot",
        farmer_name=farmer.full_name,
        location="Pune, IN",
        area_acres=1.5,
        crop_type="tomato",
        soil_type="loamy",
        growth_stage="vegetative",
    )
    db.add(field)
    db.flush()
    sensor = Sensor(
        field_id=field.id,
        farmer_id=farmer.id,
        sensor_identifier="SM-FO-1",
        sensor_type="soil_moisture",
        measurement_unit="%",
    )
    db.add(sensor)
    now = datetime.now(timezone.utc)
    db.add(SensorReading(field_id=field.id, sensor_id=sensor.id, moisture_percentage=20.0, recorded_at=now - timedelta(minutes=5)))
    db.commit()
    evaluate_field_alerts(db, field, now=now, on_alert_created=route_alert_to_jobs)
    job = db.query(NotificationJob).filter(NotificationJob.recipient_user_id == farmer.id).first()
    return farmer, field, job


def _enable_both_providers(monkeypatch):
    monkeypatch.setattr(settings, "EMAIL_PRIMARY_PROVIDER", "sendgrid")
    monkeypatch.setattr(settings, "EMAIL_FALLBACK_PROVIDER", "resend")
    monkeypatch.setattr(settings, "EMAIL_FAILOVER_ENABLED", True)
    monkeypatch.setattr(settings, "SENDGRID_API_KEY", "SG.test-key")
    monkeypatch.setattr(settings, "SENDGRID_FROM_EMAIL", "alerts@verdant.test")
    monkeypatch.setattr(settings, "RESEND_API_KEY", "re_test_key")
    monkeypatch.setattr(settings, "RESEND_FROM_EMAIL", "alerts@verdant.test")


def test_1_15_sendgrid_primary_success_prevents_duplicate_resend(db_session, monkeypatch):
    _enable_both_providers(monkeypatch)
    _, _, job = _seed_alert_and_job(db_session)
    now = datetime.now(timezone.utc)
    claimed = claim_due_jobs(db_session, batch_size=20, worker_id="w-sg", now=now + timedelta(seconds=5))
    target = next(j for j in claimed if j.id == job.id)

    with patch("sendgrid.SendGridAPIClient") as mock_sg, patch("resend.Emails.send") as mock_re:
        mock_sg.return_value.client.mail.send.post.return_value = SimpleNamespace(
            status_code=202, headers={"X-Message-Id": "sg-ok-101"}
        )
        res = dispatch_single_job(db_session, target, now=now)
        assert res.ok is True
        assert mock_re.call_count == 0

    db_session.refresh(target)
    assert target.provider_name == "sendgrid"
    assert target.provider_message_id == "sg-ok-101"
    assert target.submission_status == "accepted"
    assert target.status == "submitted"
    attempts = db_session.query(NotificationProviderAttempt).filter(NotificationProviderAttempt.notification_job_id == target.id).all()
    assert len(attempts) == 1
    assert attempts[0].provider_name == "sendgrid"
    assert attempts[0].error_category == EmailErrorCategory.ACCEPTED.value


def test_2_sendgrid_definitive_rejection_failover_to_resend(db_session, monkeypatch):
    _enable_both_providers(monkeypatch)
    _, _, job = _seed_alert_and_job(db_session)
    now = datetime.now(timezone.utc)
    claimed = claim_due_jobs(db_session, batch_size=20, worker_id="w-def", now=now + timedelta(seconds=5))
    target = next(j for j in claimed if j.id == job.id)

    exc_400 = Exception("Bad sender domain")
    exc_400.status_code = 400
    with patch("sendgrid.SendGridAPIClient") as mock_sg, patch("resend.Emails.send", return_value={"id": "re-msg-202"}):
        mock_sg.return_value.client.mail.send.post.side_effect = exc_400
        res = dispatch_single_job(db_session, target, now=now)
        assert res.ok is True
        assert res.provider == "resend"
        assert res.provider_message_id == "re-msg-202"

    db_session.refresh(target)
    assert target.provider_name == "resend"
    assert "DEFINITIVE_REJECTION" in target.failover_reason
    attempts = db_session.query(NotificationProviderAttempt).filter(NotificationProviderAttempt.notification_job_id == target.id).all()
    assert len(attempts) == 2
    by_prov = {a.provider_name: a for a in attempts}
    assert by_prov["sendgrid"].error_category == EmailErrorCategory.DEFINITIVE_REJECTION.value
    assert by_prov["resend"].error_category == EmailErrorCategory.ACCEPTED.value


def test_3_sendgrid_auth_failure_marks_unhealthy_and_fails_over(db_session, monkeypatch):
    _enable_both_providers(monkeypatch)
    _, _, job = _seed_alert_and_job(db_session)
    now = datetime.now(timezone.utc)
    claimed = claim_due_jobs(db_session, batch_size=20, worker_id="w-auth", now=now + timedelta(seconds=5))
    target = next(j for j in claimed if j.id == job.id)

    exc_401 = Exception("Unauthorized")
    exc_401.status_code = 401
    with patch("sendgrid.SendGridAPIClient") as mock_sg, patch("resend.Emails.send", return_value={"id": "re-auth-303"}):
        mock_sg.return_value.client.mail.send.post.side_effect = exc_401
        res = dispatch_single_job(db_session, target, now=now)
        assert res.ok is True
        assert res.provider == "resend"

    # Subsequent send uses circuit breaker directly to Resend without hitting SendGrid
    with patch("sendgrid.SendGridAPIClient") as mock_sg2, patch("resend.Emails.send", return_value={"id": "re-auth-304"}):
        req = EmailSendRequest(to_email="a@verdant.test", payload={"title": "x"}, logical_notification_id="j2", alert_id="a2")
        out = send_email_with_failover(req)
        assert mock_sg2.call_count == 0
        assert out[0].provider_name == "resend"
        assert "primary_unhealthy_circuit" in out[0].failover_reason


def test_4_sendgrid_timeout_ambiguous_does_not_blindly_failover(db_session, monkeypatch):
    _enable_both_providers(monkeypatch)
    _, _, job = _seed_alert_and_job(db_session)
    now = datetime.now(timezone.utc)
    claimed = claim_due_jobs(db_session, batch_size=20, worker_id="w-to", now=now + timedelta(seconds=5))
    target = next(j for j in claimed if j.id == job.id)

    with patch("sendgrid.SendGridAPIClient") as mock_sg, patch("resend.Emails.send") as mock_re:
        mock_sg.return_value.client.mail.send.post.side_effect = TimeoutError("read timed out")
        res = dispatch_single_job(db_session, target, now=now)
        assert res.ok is False
        assert mock_re.call_count == 0  # Critical safety: no blind duplicate send!

    db_session.refresh(target)
    assert target.error_category == EmailErrorCategory.NETWORK_TIMEOUT.value
    assert target.submission_status == "unknown"
    assert target.status == "reconcile"
    assert not any(j.id == target.id for j in claim_due_jobs(db_session, now=now + timedelta(days=1)))


def test_5_6_resend_failure_and_both_unavailable_persists_alert(db_session, monkeypatch):
    _enable_both_providers(monkeypatch)
    _, field, job = _seed_alert_and_job(db_session)
    now = datetime.now(timezone.utc)
    job.attempt_count = settings.NOTIFICATION_MAX_ATTEMPTS - 1
    db_session.commit()
    claimed = claim_due_jobs(db_session, batch_size=20, worker_id="w-both", now=now + timedelta(seconds=5))
    target = next(j for j in claimed if j.id == job.id)

    exc_503 = Exception("Service Unavailable")
    exc_503.status_code = 503
    exc_re_500 = Exception("Resend down")
    exc_re_500.status_code = 500
    with patch("sendgrid.SendGridAPIClient") as mock_sg, patch("resend.Emails.send", side_effect=exc_re_500):
        mock_sg.return_value.client.mail.send.post.side_effect = exc_503
        res = dispatch_single_job(db_session, target, now=now)
        assert res.ok is False

    db_session.refresh(target)
    assert target.status == "dead_letter"
    assert target.submission_status == "dead_letter"
    # Underlying alert remains intact
    alert = db_session.query(AlertEvent).filter(AlertEvent.field_id == field.id).first()
    assert alert is not None and alert.status == "active"


def test_7_rate_limiting_respects_retry_after_when_no_failover(db_session, monkeypatch):
    _enable_both_providers(monkeypatch)
    monkeypatch.setattr(settings, "EMAIL_FAILOVER_ENABLED", False)
    _, _, job = _seed_alert_and_job(db_session)
    now = datetime.now(timezone.utc)
    claimed = claim_due_jobs(db_session, batch_size=20, worker_id="w-429", now=now + timedelta(seconds=5))
    target = next(j for j in claimed if j.id == job.id)

    exc_429 = Exception("Rate limited")
    exc_429.status_code = 429
    exc_429.headers = {"Retry-After": "120"}
    with patch("sendgrid.SendGridAPIClient") as mock_sg:
        mock_sg.return_value.client.mail.send.post.side_effect = exc_429
        dispatch_single_job(db_session, target, now=now)

    db_session.refresh(target)
    assert target.error_category == EmailErrorCategory.RATE_LIMITED.value
    assert target.status == "retrying"
    nxt = target.next_attempt_at if target.next_attempt_at.tzinfo else target.next_attempt_at.replace(tzinfo=timezone.utc)
    assert (nxt - now).total_seconds() >= 119


def test_8_duplicate_job_and_11_12_concurrency_and_crash_recovery(db_session):
    _, field, job = _seed_alert_and_job(db_session)
    alert = db_session.query(AlertEvent).filter(AlertEvent.id == job.alert_id).first()
    # Duplicate routing call creates 0 new jobs
    extra = route_alert_to_jobs(db_session, alert)
    assert extra == []

    now = datetime.now(timezone.utc)
    c1 = claim_due_jobs(db_session, batch_size=20, worker_id="w1", now=now + timedelta(seconds=5))
    c2 = claim_due_jobs(db_session, batch_size=20, worker_id="w2", now=now + timedelta(seconds=5))
    assert any(j.id == job.id for j in c1)
    assert not any(j.id == job.id for j in c2)

    # Crash recovery
    db_session.refresh(job)
    job.locked_at = now - timedelta(minutes=10)
    db_session.commit()
    assert recover_abandoned_jobs(db_session, stale_minutes=5, now=now) >= 1
    assert job.status == "retrying"
    claimed = claim_due_jobs(db_session, worker_id="w3", batch_size=1000, now=now + timedelta(seconds=1))
    assert any(j.id == job.id for j in claimed)
    job.submission_status = "submitting"
    job.locked_at = now - timedelta(minutes=10)
    db_session.commit()
    recover_abandoned_jobs(db_session, stale_minutes=5, now=now)
    assert job.status == "reconcile"


def _sign_svix(secret: str, svix_id: str, svix_ts: str, body_bytes: bytes) -> str:
    key_b64 = secret[len("whsec_"):] if secret.startswith("whsec_") else secret
    key_bytes = base64.b64decode(key_b64)
    signed = f"{svix_id}.{svix_ts}.{body_bytes.decode('utf-8')}".encode("utf-8")
    sig = base64.b64encode(hmac.new(key_bytes, signed, hashlib.sha256).digest()).decode("utf-8")
    return f"v1,{sig}"


def test_9_10_13_14_resend_webhook_svix_duplicates_and_out_of_order(db_session, monkeypatch):
    _, _, job = _seed_alert_and_job(db_session)
    job.provider_name = "resend"
    job.provider_message_id = "re_email_999"
    job.status = "submitted"
    job.submission_status = "accepted"
    alert = db_session.get(AlertEvent, job.alert_id)
    alert.status = "resolved"
    alert.resolved_at = datetime.now(timezone.utc)
    db_session.commit()

    def _override_db():
        yield db_session

    app.dependency_overrides[get_db] = _override_db
    try:
        client = TestClient(app)
        monkeypatch.setattr(settings, "RESEND_WEBHOOK_SECRET", "")
        assert client.post("/api/v1/webhooks/resend/events", json={}).status_code == 503

        raw_secret = base64.b64encode(b"super-secret-resend-webhook-key!").decode("utf-8")
        whsec = f"whsec_{raw_secret}"
        monkeypatch.setattr(settings, "RESEND_WEBHOOK_SECRET", whsec)

        svix_ts = str(int(time.time()))
        delivered_payload = {
            "type": "email.delivered",
            "created_at": datetime.now(timezone.utc).isoformat(),
            "data": {
                "email_id": "re_email_999",
                "tags": {"notification_job_id": str(job.id)},
            },
        }
        body_bytes = json.dumps(delivered_payload).encode("utf-8")

        # Bad signature -> 403
        r_bad = client.post(
            "/api/v1/webhooks/resend/events",
            content=body_bytes,
            headers={"svix-id": "msg_1", "svix-timestamp": svix_ts, "svix-signature": "v1,invalid", "content-type": "application/json"},
        )
        assert r_bad.status_code == 403

        # Valid Svix signature -> delivered
        svix_id_1 = f"msg_deliv_{uuid4().hex[:8]}"
        sig_1 = _sign_svix(whsec, svix_id_1, svix_ts, body_bytes)
        r_ok = client.post(
            "/api/v1/webhooks/resend/events",
            content=body_bytes,
            headers={"svix-id": svix_id_1, "svix-timestamp": svix_ts, "svix-signature": sig_1, "content-type": "application/json"},
        )
        assert r_ok.status_code == 200
        assert r_ok.json()["processed"] == 1
        db_session.refresh(job)
        assert job.status == "delivered"
        assert job.delivery_status == "delivered"

        resolution = db_session.query(NotificationJob).filter_by(
            alert_id=job.alert_id, recipient_user_id=job.recipient_user_id, event_type="resolution_alerts",
        ).one()
        assert resolution.status == "queued"

        # Duplicate webhook -> ignored
        r_dup = client.post(
            "/api/v1/webhooks/resend/events",
            content=body_bytes,
            headers={"svix-id": svix_id_1, "svix-timestamp": svix_ts, "svix-signature": sig_1, "content-type": "application/json"},
        )
        assert r_dup.json()["duplicates"] == 1

        # Out-of-order older event (email.delivery_delayed) does NOT overwrite delivered
        delayed_payload = {
            "type": "email.delivery_delayed",
            "created_at": datetime.now(timezone.utc).isoformat(),
            "data": {"email_id": "re_email_999", "tags": {"notification_job_id": str(job.id)}},
        }
        delayed_bytes = json.dumps(delayed_payload).encode("utf-8")
        svix_id_2 = f"msg_delay_{uuid4().hex[:8]}"
        sig_2 = _sign_svix(whsec, svix_id_2, svix_ts, delayed_bytes)
        r_old = client.post(
            "/api/v1/webhooks/resend/events",
            content=delayed_bytes,
            headers={"svix-id": svix_id_2, "svix-timestamp": svix_ts, "svix-signature": sig_2, "content-type": "application/json"},
        )
        assert r_old.status_code == 200
        db_session.refresh(job)
        assert job.status == "delivered"
        assert job.delivery_status == "delivered"
        recipient = db_session.get(Profile, job.recipient_user_id)
        job.status = job.delivery_status = "submitted"
        db_session.commit()
        for provider_type, expected_status in (("email.bounced", "bounced"), ("email.complained", "suppressed")):
            payload = {
                "type": provider_type, "created_at": datetime.now(timezone.utc).isoformat(),
                "data": {"email_id": "re_email_999"},
            }
            signed = json.dumps(payload).encode("utf-8")
            event_id = f"msg_{expected_status}_{uuid4().hex[:8]}"
            response = client.post("/api/v1/webhooks/resend/events", content=signed, headers={
                "svix-id": event_id,
                "svix-timestamp": svix_ts,
                "svix-signature": _sign_svix(whsec, event_id, svix_ts, signed),
                "content-type": "application/json",
            })
            assert response.status_code == 200
            db_session.refresh(job)
            assert job.status == expected_status
        db_session.refresh(recipient)
        assert not recipient.email_consent and recipient.email_unsubscribed
    finally:
        app.dependency_overrides.clear()


@pytest.mark.skipif(
    not (os.getenv("RESEND_API_KEY") and os.getenv("RESEND_FROM_EMAIL") and os.getenv("RESEND_TEST_RECIPIENT")),
    reason="Live Resend credentials and RESEND_TEST_RECIPIENT not configured",
)
def test_live_resend_integration():
    provider = ResendEmailProvider()
    req = EmailSendRequest(
        to_email=os.environ["RESEND_TEST_RECIPIENT"],
        payload={
            "template_type": "drought_warning",
            "severity": "warning",
            "title": "Verdant Resend Live Verification",
            "field_name": "Verification Plot",
            "crop_type": "Tomato",
            "description": "Controlled live Resend integration test.",
            "recommended_action": "No action required.",
            "observed_value": 30.5,
            "threshold_value": 34.0,
            "unit": "%",
            "created_at": datetime.now(timezone.utc).isoformat(),
        },
        logical_notification_id=str(uuid4()),
        alert_id=str(uuid4()),
    )
    res = provider.send_email(req)
    assert res.ok is True
    assert res.provider_message_id != ""


def test_sendgrid_ecdsa_signature_rejects_modified_body(db_session, monkeypatch):
    from cryptography.hazmat.primitives import hashes, serialization
    from cryptography.hazmat.primitives.asymmetric import ec

    private_key = ec.generate_private_key(ec.SECP256R1())
    public_key = private_key.public_key().public_bytes(
        serialization.Encoding.DER, serialization.PublicFormat.SubjectPublicKeyInfo,
    )
    monkeypatch.setattr(settings, "SENDGRID_WEBHOOK_VERIFICATION_KEY", base64.b64encode(public_key).decode())
    _, _, job = _seed_alert_and_job(db_session)
    job.status = "reconcile"
    job.provider_name = "sendgrid"
    db_session.commit()
    body = json.dumps([{"sg_event_id": str(uuid4()), "event": "processed",
                        "notification_job_id": str(job.id)}]).encode()
    timestamp = str(int(time.time()))
    signature = private_key.sign(timestamp.encode() + body, ec.ECDSA(hashes.SHA256()))
    headers = {"X-Twilio-Email-Event-Webhook-Timestamp": timestamp,
               "X-Twilio-Email-Event-Webhook-Signature": base64.b64encode(signature).decode()}

    def test_db():
        yield db_session

    app.dependency_overrides[get_db] = test_db
    try:
        client = TestClient(app)
        url = "/api/v1/webhooks/sendgrid/events"
        assert client.post(url, content=body + b" ", headers=headers).status_code == 403
        assert client.post(url, content=body, headers=headers).json()["processed"] == 1
        assert client.post(url, content=body, headers=headers).json()["duplicates"] == 1
        db_session.refresh(job)
        assert job.status == "submitted"
        assert job.delivery_status == "accepted"
    finally:
        app.dependency_overrides.pop(get_db, None)


def test_postgres_worker_skips_job_locked_by_another_connection(db_session):
    if db_session.bind.dialect.name != "postgresql":
        pytest.skip("Requires PostgreSQL row locks")
    _, _, job = _seed_alert_and_job(db_session)
    job_id = job.id
    now = datetime.now(timezone.utc) + timedelta(seconds=5)
    SessionTesting = sessionmaker(bind=db_session.bind)
    with SessionTesting() as worker:
        db_session.query(NotificationJob).filter(NotificationJob.id == job_id).with_for_update().one()
        assert job_id not in {row.id for row in claim_due_jobs(worker, worker_id="worker-b", now=now, batch_size=1000)}
        db_session.rollback()
        assert job_id in {row.id for row in claim_due_jobs(worker, worker_id="worker-b", now=now, batch_size=1000)}
    db_session.refresh(job)
    assert job.status == "processing" and job.locked_by == "worker-b"


def test_notification_worker_does_not_block_api_event_loop(monkeypatch):
    import asyncio
    import threading

    from app.services import notification_worker

    started = threading.Event()
    finished = threading.Event()

    def slow_batch():
        started.set()
        finished.wait(timeout=3)
        return 0

    async def check():
        stop = asyncio.Event()
        task = asyncio.create_task(notification_worker.notification_worker_loop(stop))
        try:
            await asyncio.sleep(0)
            assert await asyncio.to_thread(started.wait, 1)
            assert not task.done()
            assert not finished.is_set()
        finally:
            stop.set()
            finished.set()
            await asyncio.wait_for(task, timeout=2)

    monkeypatch.setattr(notification_worker, "_process_worker_batch", slow_batch)
    asyncio.run(check())


def test_resend_timeout_retries_the_same_request_without_failover(db_session, monkeypatch):
    _enable_both_providers(monkeypatch)
    monkeypatch.setattr(settings, "EMAIL_PRIMARY_PROVIDER", "resend")
    monkeypatch.setattr(settings, "EMAIL_FALLBACK_PROVIDER", "sendgrid")
    monkeypatch.setattr(settings, "RESEND_FROM_EMAIL", "Verdant <alerts@verdant.test>")
    _, _, job = _seed_alert_and_job(db_session)
    now = datetime.now(timezone.utc) + timedelta(seconds=1)
    claim_due_jobs(db_session, now=now)

    with (
        patch("resend.Emails.send", side_effect=[TimeoutError("Timed out"), {"id": "resend-retry"}]) as resend,
        patch("sendgrid.SendGridAPIClient") as sendgrid,
    ):
        first = dispatch_single_job(db_session, job, now=now)
        assert first.retryable and job.status == "retrying"
        retry_at = job.next_attempt_at
        if retry_at.tzinfo is None:
            retry_at = retry_at.replace(tzinfo=timezone.utc)
        claim_due_jobs(db_session, now=retry_at)
        assert dispatch_single_job(db_session, job, now=retry_at).ok
        assert resend.call_count == 2 and resend.call_args_list[0] == resend.call_args_list[1]
        assert resend.call_args.args[0]["from"] == "Verdant <alerts@verdant.test>"
        assert resend.call_args.args[1] == {"idempotency_key": f"verdant/{job.id}"}
        sendgrid.assert_not_called()

    assert job.status == "submitted"
    assert job.provider_message_id == "resend-retry"
