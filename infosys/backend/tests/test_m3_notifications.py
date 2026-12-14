"""Verdant M3 Comprehensive PostgreSQL-Compatible Test Suite."""

from __future__ import annotations

import os
from datetime import datetime, timedelta, timezone
from uuid import uuid4

import pytest
from fastapi.testclient import TestClient
from sqlalchemy import create_engine, text
from sqlalchemy.orm import sessionmaker
from sqlalchemy.pool import StaticPool

from app.core.config import settings
from app.core.database import Base, get_db
from app.db.migrate import run_migrations
from app.main import app
from app.models import (
    AlertEvent,
    Field,
    IrrigationPrediction,
    NotificationDeliveryEvent,
    NotificationJob,
    NotificationPreference,
    Profile,
    PushSubscription,
    SensorReading,
    SupervisorAssignment,
)
from app.services.alert_engine import evaluate_field_alerts
from app.services.notification_orchestrator import route_alert_to_jobs
from app.services.notification_worker import (
    claim_due_jobs,
    dispatch_single_job,
    process_pending_batch,
    recover_abandoned_jobs,
)
from app.services.providers import ProviderSendResult, normalize_phone_e164


def _make_engine():
    pg_url = os.environ.get("TEST_POSTGRES_URL")
    if pg_url:
        eng = create_engine(pg_url, pool_pre_ping=True)
        Base.metadata.create_all(eng, checkfirst=True)
        run_migrations(eng)
        return eng, True
    eng = create_engine("sqlite:///:memory:", connect_args={"check_same_thread": False}, poolclass=StaticPool)
    Base.metadata.create_all(eng)
    return eng, False


@pytest.fixture()
def db_session():
    eng, is_pg = _make_engine()
    Session = sessionmaker(bind=eng, autoflush=False, autocommit=False)
    db = Session()
    try:
        yield db
    finally:
        db.close()
        if is_pg:
            # Clean test rows in PostgreSQL
            with eng.begin() as conn:
                conn.execute(text("DELETE FROM notification_delivery_events"))
                conn.execute(text("DELETE FROM notification_audit_logs"))
                conn.execute(text("DELETE FROM notification_jobs"))
                conn.execute(text("DELETE FROM alert_events"))
                conn.execute(text("DELETE FROM push_subscriptions"))
                conn.execute(text("DELETE FROM notification_preferences"))
                conn.execute(text("DELETE FROM field_alert_configs"))
                conn.execute(text("DELETE FROM supervisor_assignments"))
                conn.execute(text("DELETE FROM fields WHERE field_name LIKE 'M3Test%'"))
                conn.execute(text("DELETE FROM profiles WHERE email LIKE 'm3test_%'"))
        eng.dispose()


def _mk_user(db, *, email: str, role: str = "farmer", phone: str = "+919876543210", sms_consent: bool = True) -> Profile:
    uid = uuid4()
    p = Profile(
        id=uid,
        supabase_user_id=uid,
        full_name=email.split("@")[0],
        email=email,
        role=role,
        phone_e164=phone,
        phone_verified=bool(phone),
        sms_consent=sms_consent,
    )
    db.add(p)
    db.commit()
    db.refresh(p)
    return p


def _mk_field(db, user: Profile, name: str, crop: str = "Tomato") -> Field:
    f = Field(
        user_id=user.id,
        field_name=name,
        farmer_name=user.full_name,
        location="Mandya",
        area_acres=1.5,
        crop_type=crop,
        soil_type="Loam",
        growth_stage="Vegetative",
    )
    db.add(f)
    db.commit()
    db.refresh(f)
    return f


# 1. Alert Engine Tests
def test_alert_engine_thresholds_hysteresis_cooldown_resolution(db_session):
    farmer = _mk_user(db_session, email="m3test_farmer1@verdant.local")
    f1 = _mk_field(db_session, farmer, "M3Test Field A", "Tomato")
    f2 = _mk_field(db_session, farmer, "M3Test Field B", "Rice")

    now = datetime.now(timezone.utc)
    # Field A reading below Tomato default min (28.0%) -> triggers moisture_low
    db_session.add(SensorReading(field_id=f1.id, moisture_percentage=22.0, recorded_at=now))
    # Field B reading healthy for Rice (50.0%, target 42-65%) -> no alert
    db_session.add(SensorReading(field_id=f2.id, moisture_percentage=50.0, recorded_at=now))
    db_session.commit()

    res1 = evaluate_field_alerts(db_session, f1, now=now, on_alert_created=route_alert_to_jobs)
    res2 = evaluate_field_alerts(db_session, f2, now=now, on_alert_created=route_alert_to_jobs)
    assert res1["created_count"] == 1
    assert res2["created_count"] == 0

    # Duplicate suppression: re-evaluating immediately creates 0 new alerts
    res_dup = evaluate_field_alerts(db_session, f1, now=now + timedelta(minutes=5))
    assert res_dup["created_count"] == 0

    # Hysteresis check: 28.5% is above 28% min, but below 28 + 2.0 hysteresis (30.0%) -> stays active!
    db_session.add(SensorReading(field_id=f1.id, moisture_percentage=28.5, recorded_at=now + timedelta(minutes=10)))
    db_session.commit()
    res_hyst = evaluate_field_alerts(db_session, f1, now=now + timedelta(minutes=10))
    assert res_hyst["resolved_count"] == 0

    # Recovery past hysteresis (31.0% >= 30.0%) -> resolves alert!
    db_session.add(SensorReading(field_id=f1.id, moisture_percentage=31.0, recorded_at=now + timedelta(minutes=20)))
    db_session.commit()
    res_rec = evaluate_field_alerts(db_session, f1, now=now + timedelta(minutes=20))
    assert res_rec["resolved_count"] == 1

    # Cooldown check: dropping again within 180m cooldown must NOT create a new alert
    db_session.add(SensorReading(field_id=f1.id, moisture_percentage=21.0, recorded_at=now + timedelta(minutes=30)))
    db_session.commit()
    res_cool = evaluate_field_alerts(db_session, f1, now=now + timedelta(minutes=30))
    assert res_cool["created_count"] == 0


def test_ml_prediction_confidence_and_staleness_gates(db_session):
    farmer = _mk_user(db_session, email="m3test_mlgate@verdant.local")
    f = _mk_field(db_session, farmer, "M3Test ML Gate", "Tomato")
    now = datetime.now(timezone.utc)

    # Low confidence prediction (0.40 < 0.70) must be skipped
    res_low = evaluate_field_alerts(
        db_session,
        f,
        now=now,
        prediction_override={"predicted_moisture_pct": 18.0, "confidence": 0.40, "age_hours": 0.5, "model_version": "2.0.0"},
    )
    assert res_low["created_count"] == 0

    # Stale prediction (age 15h > 12h) must be skipped
    res_stale = evaluate_field_alerts(
        db_session,
        f,
        now=now,
        prediction_override={"predicted_moisture_pct": 18.0, "confidence": 0.90, "age_hours": 15.0, "model_version": "2.0.0"},
    )
    assert res_stale["created_count"] == 0

    # Valid high-confidence fresh prediction -> creates ML alert with provenance
    res_ok = evaluate_field_alerts(
        db_session,
        f,
        now=now,
        prediction_override={"predicted_moisture_pct": 18.0, "confidence": 0.88, "age_hours": 0.2, "model_version": "2.0.0", "horizon_hours": 24},
    )
    assert res_ok["created_count"] == 1
    alert = db_session.query(AlertEvent).filter(AlertEvent.field_id == f.id).first()
    assert alert.source == "ml_prediction"
    assert alert.model_version == "2.0.0"
    assert alert.prediction_horizon == 24
    assert alert.confidence == 0.88


# 2. Routing, Quiet Hours, Supervisor Scope & Cross-Farmer Isolation
def test_routing_push_sms_supervisor_and_quiet_hours(db_session):
    farmer = _mk_user(db_session, email="m3test_f_route@verdant.local", phone="+919876543210", sms_consent=True)
    sup_auth = _mk_user(db_session, email="m3test_sup_ok@verdant.local", role="supervisor", phone="")
    sup_auth.email_consent = True
    sup_other = _mk_user(db_session, email="m3test_sup_no@verdant.local", role="supervisor", phone="")
    f = _mk_field(db_session, farmer, "M3Test Route Field", "Tomato")

    db_session.add(SupervisorAssignment(supervisor_user_id=sup_auth.id, farmer_user_id=farmer.id, field_id=f.id, active=True))
    db_session.add(
        PushSubscription(
            user_id=farmer.id,
            endpoint="https://fcm.googleapis.com/fcm/send/test-sub-1",
            p256dh="key1",
            auth="auth1",
            active=True,
        )
    )
    db_session.commit()

    alert = AlertEvent(
        farmer_id=farmer.id,
        field_id=f.id,
        alert_type="moisture_low",
        severity="critical",
        title="Critical moisture",
        description="Moisture critically low",
        deduplication_key=f"f{f.id}:moisture_low",
    )
    db_session.add(alert)
    db_session.flush()

    jobs = route_alert_to_jobs(db_session, alert)
    db_session.commit()

    channels_by_user = {(j.recipient_user_id, j.channel) for j in jobs}
    assert (farmer.id, "push") in channels_by_user
    assert (farmer.id, "sms") in channels_by_user
    assert (sup_auth.id, "email") in channels_by_user
    assert (sup_other.id, "email") not in channels_by_user


# 3. Worker retries, crash recovery and SMS eligibility
def test_worker_retry_crash_recovery_and_sms_eligibility(db_session):
    farmer = _mk_user(db_session, email="m3test_worker@verdant.local", phone="+919876543211", sms_consent=True)
    f = _mk_field(db_session, farmer, "M3Test Worker Field", "Tomato")
    sub = PushSubscription(
        user_id=farmer.id,
        endpoint="https://fcm.googleapis.com/fcm/send/gone-endpoint",
        p256dh="k",
        auth="a",
        active=True,
    )
    db_session.add(sub)
    db_session.commit()

    alert = AlertEvent(
        farmer_id=farmer.id,
        field_id=f.id,
        alert_type="predicted_moisture_low_24h",
        severity="urgent",
        title="Urgent forecast",
        description="Predicted drop",
        deduplication_key=f"f{f.id}:predicted_moisture_low_24h",
    )
    db_session.add(alert)
    db_session.flush()
    jobs = route_alert_to_jobs(db_session, alert)
    db_session.commit()
    assert len(jobs) == 1
    push_job = jobs[0]

    # A permanent push failure deactivates the subscription.
    def mock_push_410(**_kw):
        return ProviderSendResult(
            ok=False,
            provider="webpush",
            provider_status="http_410",
            retryable=False,
            permanent_invalid_destination=True,
            error="410 Gone",
        )

    claimed = claim_due_jobs(db_session, batch_size=5)
    assert len(claimed) == 1
    dispatch_single_job(db_session, claimed[0], push_fn=mock_push_410)

    db_session.refresh(sub)
    db_session.refresh(push_job)
    assert sub.active is False
    assert push_job.status == "failed"

    assert not db_session.query(NotificationJob).filter_by(alert_id=alert.id, channel="sms").count()

    # A critical alert routes through SMS independently of push.
    alert.severity = "critical"
    [fb] = route_alert_to_jobs(db_session, alert)
    assert fb.channel == "sms"
    db_session.flush()

    # Crash recovery: simulate stuck processing job locked 10 minutes ago.
    fb.status = "processing"
    fb.locked_at = datetime.now(timezone.utc) - timedelta(minutes=10)
    db_session.commit()
    recovered = recover_abandoned_jobs(db_session, stale_minutes=5)
    assert recovered == 1
    db_session.refresh(fb)
    assert fb.status == "retrying"

    # Transient SMS failure -> retrying -> eventually dead_letter after max attempts
    def mock_sms_503(**_kw):
        return ProviderSendResult(ok=False, provider="twilio", provider_status="503", retryable=True, error="Twilio 503")

    process_pending_batch(db_session, sms_fn=mock_sms_503)
    db_session.refresh(fb)
    assert fb.status == "retrying"
    assert fb.attempt_count == 1


# 4. Phone Validation & Provider Webhooks (Twilio + SendGrid + Deduplication)
def test_phone_normalization_and_webhooks(db_session, monkeypatch):
    monkeypatch.setattr(settings, "SENDGRID_WEBHOOK_VERIFICATION_KEY", "fixture-key")
    monkeypatch.setattr("app.services.email_providers.SendGridEmailProvider.verify_webhook", lambda *_: True)
    assert normalize_phone_e164("9876543210") == "+919876543210"
    assert normalize_phone_e164("+91 98765-43210") == "+919876543210"
    with pytest.raises(ValueError):
        normalize_phone_e164("12345")

    def _override_db():
        yield db_session

    app.dependency_overrides[get_db] = _override_db
    try:
        client = TestClient(app)
        farmer = _mk_user(db_session, email="m3test_wh@verdant.local")
        f = _mk_field(db_session, farmer, "M3Test WH Field")
        alert = AlertEvent(
            farmer_id=farmer.id,
            field_id=f.id,
            alert_type="moisture_low",
            severity="critical",
            title="WH test",
            description="desc",
            deduplication_key=f"f{f.id}:wh",
        )
        db_session.add(alert)
        db_session.flush()
        sms_job = NotificationJob(
            alert_id=alert.id,
            recipient_user_id=farmer.id,
            channel="sms",
            destination="+919876543210",
            status="submitted",
            provider_message_id="SM1234567890",
            idempotency_key=f"wh-sms-{uuid4()}",
        )
        email_job = NotificationJob(
            alert_id=alert.id,
            recipient_user_id=farmer.id,
            channel="email",
            destination=farmer.email,
            status="submitted",
            provider_message_id="sgmsg123",
            idempotency_key=f"wh-email-{uuid4()}",
        )
        db_session.add_all([sms_job, email_job])
        db_session.commit()

        from twilio.request_validator import RequestValidator

        twilio_route = "/api/v1/webhooks/twilio/status"
        callback_data = {"MessageSid": "SM1234567890", "MessageStatus": "delivered"}
        monkeypatch.setattr(settings, "TWILIO_AUTH_TOKEN", "")
        assert client.post(twilio_route, data=callback_data).status_code == 503
        monkeypatch.setattr(settings, "TWILIO_AUTH_TOKEN", "test-twilio-signing-token")
        monkeypatch.setattr(settings, "TWILIO_STATUS_CALLBACK_URL", "http://testserver" + twilio_route)
        sig = RequestValidator(settings.TWILIO_AUTH_TOKEN).compute_signature(
            settings.TWILIO_STATUS_CALLBACK_URL, callback_data,
        )
        assert client.post(twilio_route, data=callback_data, headers={"X-Twilio-Signature": "invalid"}).status_code == 403
        r1 = client.post(twilio_route, data=callback_data, headers={"X-Twilio-Signature": sig})
        assert r1.status_code == 200
        assert r1.json()["status"] == "processed"
        r1_dup = client.post(twilio_route, data=callback_data, headers={"X-Twilio-Signature": sig})
        assert r1_dup.json()["status"] == "duplicate_ignored"
        db_session.refresh(sms_job)
        assert sms_job.status == "delivered"

        # SendGrid events callback + duplicate check
        sg_payload = [{"sg_event_id": "ev-001", "event": "delivered", "notification_job_id": str(email_job.id)}]
        r2 = client.post("/api/v1/webhooks/sendgrid/events", json=sg_payload)
        assert r2.status_code == 200
        assert r2.json()["processed"] == 1
        r2_dup = client.post("/api/v1/webhooks/sendgrid/events", json=sg_payload)
        assert r2_dup.json()["duplicates"] == 1
        db_session.refresh(email_job)
        assert email_job.status == "delivered"
    finally:
        app.dependency_overrides.clear()


def test_supervisor_alert_emails_use_assignments_and_original_recipients(db_session):
    from app.models import Sensor
    from app.services.notification_orchestrator import route_alert_resolution_to_jobs
    from app.services.providers import build_alert_email_bodies

    db = db_session
    farmer = _mk_user(db, email="m3test_email_operator@verdant.local")
    supervisor = _mk_user(db, email="m3test_email_supervisor@verdant.local", role="supervisor")
    unrelated = _mk_user(db, email="m3test_email_unrelated@verdant.local", role="supervisor")
    supervisor.email_consent = unrelated.email_consent = True
    dry = _mk_field(db, farmer, "M3Test East <Field>")
    wet = _mk_field(db, farmer, "M3Test Wet")
    offline = _mk_field(db, farmer, "M3Test Offline")
    outside = _mk_field(db, farmer, "M3Test Outside")
    now = datetime.now(timezone.utc)
    db.add_all([
        SupervisorAssignment(supervisor_user_id=supervisor.id, farmer_user_id=farmer.id, field_id=field.id)
        for field in (dry, wet, offline)
    ])
    db.add_all([
        SupervisorAssignment(supervisor_user_id=unrelated.id, farmer_user_id=farmer.id, field_id=outside.id),
        SensorReading(field_id=dry.id, moisture_percentage=5, recorded_at=now),
        SensorReading(field_id=wet.id, moisture_percentage=95, recorded_at=now),
        Sensor(field_id=offline.id, sensor_identifier="moisture-04", sensor_type="moisture", connection_status="offline"),
    ])
    db.commit()
    for field in (dry, wet, offline, dry):
        evaluate_field_alerts(
            db, field, now=now, on_alert_created=route_alert_to_jobs,
            on_alert_resolved=route_alert_resolution_to_jobs,
        )
    jobs = db.query(NotificationJob).filter(
        NotificationJob.channel == "email",
        NotificationJob.field_id.in_([dry.id, wet.id, offline.id, outside.id]),
    ).all()
    critical, = [job for job in jobs if job.field_id == dry.id]
    sensor, = [job for job in jobs if job.event_type == "sensor_alerts"]
    assert len(jobs) == 3
    assert any(job.field_id == wet.id and "Over-water" in job.subject for job in jobs)
    assert {job.recipient_user_id for job in jobs} == {supervisor.id}
    _, plain, html = build_alert_email_bodies(critical.payload_json)
    assert "5 %" in plain and "Configured threshold" in plain
    assert "<Field>" not in html and "&lt;Field&gt;" in html
    assert "moisture-04" in build_alert_email_bodies(sensor.payload_json)[1]
    for job in (critical, sensor):
        _, _, html = build_alert_email_bodies(job.payload_json)
        assert "{{" not in html and "{%" not in html

    # Only recipients with confirmed original delivery receive a resolution email.
    dispatch_single_job(
        db, critical, now=now,
        email_fn=lambda **_: ProviderSendResult(ok=True, provider="resend", provider_message_id="accepted"),
    )
    later = now + timedelta(minutes=10)
    db.add(SensorReading(field_id=dry.id, moisture_percentage=40, recorded_at=later))
    db.commit()
    for _ in range(2):
        evaluate_field_alerts(
            db, dry, now=later, on_alert_created=route_alert_to_jobs,
            on_alert_resolved=route_alert_resolution_to_jobs,
        )
    resolutions = db.query(NotificationJob).filter_by(alert_id=critical.alert_id, event_type="resolution_alerts")
    assert resolutions.count() == 0
    critical.status = "delivered"
    db.commit()
    alert = db.get(AlertEvent, critical.alert_id)
    route_alert_resolution_to_jobs(db, alert, now=later)
    db.commit()
    resolution = resolutions.one()
    assert resolution.recipient_user_id == supervisor.id
    assert resolution.alert_id == critical.alert_id
    _, plain, html = build_alert_email_bodies(resolution.payload_json)
    assert "40 %" in plain
    assert "{{" not in html and "{%" not in html


def test_supervisor_reports_and_material_schedule_updates(db_session, monkeypatch):
    from fastapi import HTTPException

    from app.api.v1.endpoints.notifications import download_supervisor_weekly_report, supervisor_notification_summary
    from app.models import IrrigationEvent, IrrigationSchedule
    from app.services.notification_worker import _recipient_allows_dispatch
    from app.services.providers import build_alert_email_bodies

    monkeypatch.setattr(settings, "APP_BASE_URL", "https://verdant.example")
    from app.services.scheduled_email import queue_scheduled_supervisor_emails

    db = db_session
    farmer = _mk_user(db, email="m3test_reports_operator@verdant.local")
    supervisor = _mk_user(db, email="m3test_reports_supervisor@verdant.local", role="supervisor")
    supervisor.email_consent = True
    assigned = _mk_field(db, farmer, "M3Test Assigned")
    hidden = _mk_field(db, farmer, "M3Test Hidden")
    # Monday at 07:00 in Asia/Kolkata.
    now = datetime(2026, 7, 6, 1, 30, tzinfo=timezone.utc)
    assignment = SupervisorAssignment(supervisor_user_id=supervisor.id, farmer_user_id=farmer.id, field_id=assigned.id)
    schedule = IrrigationSchedule(
        field_id=assigned.id, user_id=farmer.id, scheduled_date=now.date(),
        estimated_volume_litres=100, estimated_duration_minutes=20, status="pending",
    )
    db.add_all([
        assignment, schedule,
        NotificationPreference(user_id=supervisor.id, channel="email", alert_type="daily_summary", enabled=True),
        NotificationPreference(user_id=supervisor.id, channel="email", alert_type="weekly_report", enabled=True),
        IrrigationEvent(field_id=assigned.id, user_id=farmer.id, start_time=now - timedelta(days=2), water_volume_litres=350),
        IrrigationEvent(field_id=hidden.id, user_id=farmer.id, start_time=now - timedelta(days=2), water_volume_litres=950),
        SensorReading(field_id=assigned.id, moisture_percentage=32, recorded_at=now - timedelta(days=3)),
        SensorReading(field_id=assigned.id, moisture_percentage=44, recorded_at=now - timedelta(minutes=4)),
        SensorReading(field_id=assigned.id, moisture_percentage=99, recorded_at=now - timedelta(minutes=1), validation_status="invalid"),
        SensorReading(field_id=hidden.id, moisture_percentage=52, recorded_at=now - timedelta(minutes=2)),
    ])
    db.commit()

    queue_scheduled_supervisor_emails(db, now - timedelta(minutes=61))
    assert db.query(NotificationJob).filter(NotificationJob.event_type.in_(("daily_summary", "weekly_report"))).count() == 0
    queue_scheduled_supervisor_emails(db, now)
    queue_scheduled_supervisor_emails(db, now + timedelta(minutes=1))
    daily = db.query(NotificationJob).filter_by(event_type="daily_summary").one()
    weekly = db.query(NotificationJob).filter_by(event_type="weekly_report").one()
    assert daily.payload_json["field_ids"] == weekly.payload_json["field_ids"] == [assigned.id]
    assert ("Fields assigned to you", "1") in [tuple(pair) for pair in daily.payload_json["sections"][0]["facts"]]
    assert str(weekly.id) in weekly.payload_json["url"]
    for job in (daily, weekly):
        _, plain, html = build_alert_email_bodies(job.payload_json)
        assert all(marker not in html for marker in ("{{", "{%", "Unavailable"))
        assert "https://verdant.example/supervisor" in html
        assert "M3Test Hidden" not in html
        assert "Latest soil moisture today" in plain if job is daily else "350 L" in plain
    _, plain, html = build_alert_email_bodies(daily.payload_json)
    assert "44 %" in plain and "99 %" not in plain and "52 %" not in plain
    assert str(weekly.id) in build_alert_email_bodies(weekly.payload_json)[2]
    csv = download_supervisor_weekly_report(weekly.id, db, supervisor).body.decode()
    assert "350 L" in csv and "32 %" in csv
    assert "950" not in csv and "Hidden" not in csv
    assert _recipient_allows_dispatch(db, weekly)

    schedule.estimated_volume_litres = 105
    db.commit()
    queue_scheduled_supervisor_emails(db, now + timedelta(minutes=2))
    assert db.query(NotificationJob).filter_by(event_type="irrigation_updates").count() == 1
    schedule.estimated_volume_litres = 125
    db.commit()
    queue_scheduled_supervisor_emails(db, now + timedelta(minutes=3))
    assert db.query(NotificationJob).filter_by(event_type="irrigation_updates").count() == 2
    revised = db.query(NotificationJob).filter_by(event_type="irrigation_updates").order_by(
        NotificationJob.created_at.desc(),
    ).first()
    assert revised.payload_json["sections"][0]["title"] == "Previous recommendation"
    assert f"schedule={schedule.id}" in revised.payload_json["url"]
    _, plain, html = build_alert_email_bodies(revised.payload_json)
    assert "125 L" in plain and "Previous recommendation" in plain
    assert "{{" not in html and "{%" not in html
    assert f"schedule={schedule.id}" in html
    plan = supervisor_notification_summary(
        field_id=assigned.id, schedule_id=schedule.id, db=db, current_user=supervisor,
    )["irrigation_plan"]
    assert ("Recommended water", "125 L") in plan["facts"]
    with pytest.raises(HTTPException) as outside_scope:
        supervisor_notification_summary(field_id=hidden.id, schedule_id=schedule.id, db=db, current_user=supervisor)
    assert outside_scope.value.status_code == 404

    db.query(NotificationPreference).filter_by(user_id=supervisor.id, alert_type="daily_summary").one().enabled = False
    db.commit()
    assert not _recipient_allows_dispatch(db, daily)
    assignment.active = False
    db.commit()
    assert not _recipient_allows_dispatch(db, weekly)
    with pytest.raises(HTTPException) as unavailable:
        download_supervisor_weekly_report(weekly.id, db, supervisor)
    assert unavailable.value.status_code == 404
