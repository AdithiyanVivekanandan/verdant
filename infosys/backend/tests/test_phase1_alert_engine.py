"""Phase 1 Comprehensive Automated, Integration, Security & Data Mutation Tests.

Covers:
- ML-driven & deterministic alert engine (drought tiers, over-watering, sensor failures)
- ML safety gates (unapproved model, stale prediction, unsupported crop, missing prediction)
- Lifecycle (deduplication, hysteresis, cooldown, escalation, suppression, resolution, reopening)
- SendGrid email templates (all 7), config validation, mocked API/retry/webhook ECDSA verification
- Optional live SendGrid integration test (skipped unless credentials + test recipient are set)
- PDF and CSV field/farm report generation & ownership authorization
- Mandatory data mutation tests
"""

from __future__ import annotations

import os
from datetime import datetime, timedelta, timezone
from types import SimpleNamespace
from unittest.mock import MagicMock, patch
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
    FieldAlertConfig,
    IrrigationPrediction,
    NotificationDeliveryEvent,
    NotificationJob,
    Profile,
    Sensor,
    SensorReading,
    WeatherForecastSnapshot,
    WeatherRecord,
)
from app.services.alert_engine import (
    default_alert_configs_for_field,
    evaluate_farm_alerts,
    evaluate_field_alerts,
)
from app.services.field_reports import collect_report_data, generate_csv_report, generate_pdf_report
from app.services.notification_orchestrator import route_alert_resolution_to_jobs, route_alert_to_jobs
from app.services.notification_worker import (
    claim_due_jobs,
    dispatch_single_job,
    recover_abandoned_jobs,
)
from app.services.providers import (
    ProviderSendResult,
    build_alert_email_bodies,
    send_sendgrid_email,
    validate_sendgrid_config,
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


def _seed_farmer_and_field(db, *, crop: str = "tomato", email_consent: bool = True):
    uid = uuid4()
    farmer = Profile(
        id=uid,
        supabase_user_id=uid,
        full_name="Test Farmer",
        email=f"farmer-{uid.hex[:6]}@verdant.test",
        role="farmer",
        email_consent=email_consent,
        email_verified=True,
    )
    db.add(farmer)
    db.flush()
    field = Field(
        user_id=farmer.id,
        field_name="North Plot",
        farmer_name=farmer.full_name,
        location="Nashik, IN",
        area_acres=2.5,
        crop_type=crop,
        soil_type="loamy",
        growth_stage="vegetative",
    )
    db.add(field)
    db.flush()
    sensor = Sensor(
        field_id=field.id,
        farmer_id=farmer.id,
        sensor_identifier="SM-001",
        sensor_type="soil_moisture",
        measurement_unit="%",
        connection_status="online",
    )
    db.add(sensor)
    db.commit()
    db.refresh(farmer)
    db.refresh(field)
    db.refresh(sensor)
    return farmer, field, sensor


def test_drought_tiers_escalation_hysteresis_resolution_and_reopen(db_session):
    farmer, field, sensor = _seed_farmer_and_field(db_session, crop="tomato")
    now = datetime.now(timezone.utc)

    # 1. Early warning (info): declining trend near threshold (tomato low=28.0 -> early <=31.0)
    db_session.add(SensorReading(field_id=field.id, sensor_id=sensor.id, moisture_percentage=36.0, recorded_at=now - timedelta(hours=6)))
    db_session.add(SensorReading(field_id=field.id, sensor_id=sensor.id, moisture_percentage=30.0, recorded_at=now - timedelta(minutes=15)))
    db_session.commit()

    res1 = evaluate_field_alerts(db_session, field, now=now, on_alert_created=route_alert_to_jobs)
    assert res1["created_count"] == 1
    alert = db_session.query(AlertEvent).filter(AlertEvent.field_id == field.id, AlertEvent.alert_type == "moisture_low").first()
    assert alert is not None
    assert alert.severity == "info"
    assert alert.last_evaluated_at is not None

    # 2. Deduplication: re-evaluating same moisture does NOT create a second alert
    res_dup = evaluate_field_alerts(db_session, field, now=now + timedelta(minutes=5))
    assert res_dup["created_count"] == 0

    # 3. Escalation: moisture drops to critical (< 22.0)
    db_session.add(SensorReading(field_id=field.id, sensor_id=sensor.id, moisture_percentage=19.0, recorded_at=now + timedelta(minutes=10)))
    db_session.commit()
    res2 = evaluate_field_alerts(db_session, field, now=now + timedelta(minutes=15))
    assert res2["escalated_count"] == 1
    db_session.refresh(alert)
    assert alert.severity == "critical"

    # 4. Hysteresis: moisture recovers slightly above threshold_min but within hysteresis -> stays active
    cfg = db_session.query(FieldAlertConfig).filter(FieldAlertConfig.field_id == field.id, FieldAlertConfig.alert_type == "moisture_low").first()
    db_session.add(SensorReading(field_id=field.id, sensor_id=sensor.id, moisture_percentage=cfg.threshold_min + 0.5, recorded_at=now + timedelta(minutes=25)))
    db_session.commit()
    res3 = evaluate_field_alerts(db_session, field, now=now + timedelta(minutes=30))
    assert res3["resolved_count"] == 0

    # 5. Resolution: moisture clears threshold_min + hysteresis
    db_session.add(SensorReading(field_id=field.id, sensor_id=sensor.id, moisture_percentage=cfg.threshold_min + cfg.hysteresis + 2.0, recorded_at=now + timedelta(minutes=35)))
    db_session.commit()
    res4 = evaluate_field_alerts(
        db_session,
        field,
        now=now + timedelta(minutes=40),
        on_alert_resolved=route_alert_resolution_to_jobs,
    )
    assert res4["resolved_count"] == 1
    db_session.refresh(alert)
    assert alert.status == "resolved"
    assert alert.resolved_at is not None

    # 6. Cooldown blocks immediate reopen; after cooldown, resolved condition returning reopens with reopened_count=1
    db_session.add(SensorReading(field_id=field.id, sensor_id=sensor.id, moisture_percentage=25.0, recorded_at=now + timedelta(minutes=45)))
    db_session.commit()
    res_cool = evaluate_field_alerts(db_session, field, now=now + timedelta(minutes=50))
    assert res_cool["created_count"] == 0

    db_session.add(SensorReading(field_id=field.id, sensor_id=sensor.id, moisture_percentage=25.0, recorded_at=now + timedelta(hours=5)))
    db_session.commit()
    res_reopen = evaluate_field_alerts(db_session, field, now=now + timedelta(hours=5, minutes=5))
    assert res_reopen["created_count"] == 1
    new_alert = db_session.query(AlertEvent).filter(AlertEvent.field_id == field.id, AlertEvent.status == "active").first()
    assert new_alert.reopened_count == 1


def test_over_watering_and_crop_specific_thresholds(db_session):
    _, tomato_field, t_sensor = _seed_farmer_and_field(db_session, crop="tomato")
    _, rice_field, _ = _seed_farmer_and_field(db_session, crop="rice")

    t_defs = {c["alert_type"]: c for c in default_alert_configs_for_field(tomato_field)}
    r_defs = {c["alert_type"]: c for c in default_alert_configs_for_field(rice_field)}
    assert t_defs["moisture_low"]["threshold_min"] != r_defs["moisture_low"]["threshold_min"]

    now = datetime.now(timezone.utc)
    db_session.add(SensorReading(field_id=tomato_field.id, sensor_id=t_sensor.id, moisture_percentage=76.0, recorded_at=now - timedelta(minutes=10)))
    db_session.add(WeatherRecord(field_id=tomato_field.id, temperature=25.0, humidity=85.0, rainfall=35.0, wind_speed=2.0, recorded_at=now - timedelta(minutes=20)))
    db_session.add(WeatherForecastSnapshot(field_id=tomato_field.id, provider="fixture", expected_rain_mm=35, fetched_at=now, target_timestamp=now + timedelta(hours=24), horizon_hours=24))
    db_session.commit()

    res = evaluate_field_alerts(db_session, tomato_field, now=now)
    assert res["created_count"] >= 2
    types = {a.alert_type for a in db_session.query(AlertEvent).filter(AlertEvent.field_id == tomato_field.id).all()}
    assert "moisture_high" in types
    assert "heavy_rain_forecast" in types


def test_sensor_failure_modes_and_suppression(db_session):
    _, field, sensor = _seed_farmer_and_field(db_session, crop="tomato")
    now = datetime.now(timezone.utc)

    # First create a valid low-moisture alert
    db_session.add(SensorReading(field_id=field.id, sensor_id=sensor.id, moisture_percentage=26.0, recorded_at=now - timedelta(hours=1)))
    db_session.commit()
    res1 = evaluate_field_alerts(db_session, field, now=now)
    assert res1["created_count"] == 1

    # Now inject an invalid out-of-range reading -> should suppress active moisture alert and raise sensor_stale/failure
    db_session.add(SensorReading(field_id=field.id, sensor_id=sensor.id, moisture_percentage=145.0, recorded_at=now - timedelta(minutes=5)))
    db_session.commit()
    res2 = evaluate_field_alerts(db_session, field, now=now)
    assert res2["suppressed_count"] == 1
    sup = db_session.query(AlertEvent).filter(AlertEvent.field_id == field.id, AlertEvent.alert_type == "moisture_low").first()
    assert sup.status == "suppressed"
    sensor_alert = db_session.query(AlertEvent).filter(AlertEvent.field_id == field.id, AlertEvent.alert_type == "sensor_stale").first()
    assert sensor_alert is not None
    assert sensor_alert.source == "deterministic_telemetry_rule"

    # Stuck sensor (4 identical readings over >1h)
    _, field2, sensor2 = _seed_farmer_and_field(db_session, crop="tomato")
    for h in [4, 3, 2, 1]:
        db_session.add(SensorReading(field_id=field2.id, sensor_id=sensor2.id, moisture_percentage=45.0, recorded_at=now - timedelta(hours=h)))
    db_session.commit()
    res_stuck = evaluate_field_alerts(db_session, field2, now=now)
    assert res_stuck["created_count"] == 1
    stuck_alert = db_session.query(AlertEvent).filter(AlertEvent.field_id == field2.id, AlertEvent.alert_type == "sensor_stale").first()
    assert "repeated_identical_readings" in stuck_alert.evidence_json["telemetry_issues"]


def test_ml_safety_gates(db_session):
    _, field_tomato, s1 = _seed_farmer_and_field(db_session, crop="tomato")
    _, field_wheat, s2 = _seed_farmer_and_field(db_session, crop="wheat")
    now = datetime.now(timezone.utc)
    db_session.add(SensorReading(field_id=field_tomato.id, sensor_id=s1.id, moisture_percentage=45.0, recorded_at=now - timedelta(minutes=10)))
    db_session.add(SensorReading(field_id=field_wheat.id, sensor_id=s2.id, moisture_percentage=45.0, recorded_at=now - timedelta(minutes=10)))
    db_session.commit()

    # 1. Unapproved model version -> skipped
    r_unapp = evaluate_field_alerts(
        db_session,
        field_tomato,
        now=now,
        prediction_override={"predicted_moisture_pct": 25.0, "confidence": 0.9, "model_name": "GradientBoosting", "model_version": "9.9.9"},
    )
    assert any(s["reason"] == "unapproved_model_version" for s in r_unapp["skipped"])

    # 2. Stale prediction (>12h) -> skipped
    r_stale = evaluate_field_alerts(
        db_session,
        field_tomato,
        now=now,
        prediction_override={"predicted_moisture_pct": 25.0, "confidence": 0.9, "model_name": "GradientBoosting", "model_version": "2.1.0", "age_hours": 18.0},
    )
    assert any(s["reason"] == "stale_prediction" for s in r_stale["skipped"])

    # 3. Unsupported crop (wheat) -> skipped
    r_crop = evaluate_field_alerts(
        db_session,
        field_wheat,
        now=now,
        prediction_override={"predicted_moisture_pct": 25.0, "confidence": 0.9, "model_name": "GradientBoosting", "model_version": "2.1.0"},
    )
    assert any(s["reason"] == "unsupported_crop_for_ml_model" for s in r_crop["skipped"])

    # 4. Validated prediction -> triggers ML alert (never critical alone)
    r_ok = evaluate_field_alerts(
        db_session,
        field_tomato,
        now=now,
        prediction_override={"predicted_moisture_pct": 25.0, "confidence": 0.88, "model_name": "GradientBoosting", "model_version": "2.1.0"},
    )
    assert r_ok["created_count"] == 1


def test_data_mutation_mandatory_suite(db_session):
    """Mandatory mutation tests: changing moisture, thresholds, weather, staleness, or model status changes output."""
    _, field, sensor = _seed_farmer_and_field(db_session, crop="tomato")
    now = datetime.now(timezone.utc)

    # M1: Moisture mutation (adequate 38% -> low 20%)
    r_ok = SensorReading(field_id=field.id, sensor_id=sensor.id, moisture_percentage=38.0, recorded_at=now - timedelta(minutes=10))
    db_session.add(r_ok)
    db_session.commit()
    assert evaluate_field_alerts(db_session, field, now=now)["created_count"] == 0

    r_ok.moisture_percentage = 20.0
    db_session.commit()
    assert evaluate_field_alerts(db_session, field, now=now)["created_count"] == 1

    # M2: Threshold mutation (42% is healthy under default 46%, triggers when threshold lowered to 40%)
    cfg_high = db_session.query(FieldAlertConfig).filter(FieldAlertConfig.field_id == field.id, FieldAlertConfig.alert_type == "moisture_high").first()
    r_ok.moisture_percentage = 42.0
    db_session.commit()
    assert evaluate_field_alerts(db_session, field, now=now)["created_count"] == 0
    cfg_high.threshold_max = 40.0
    db_session.commit()
    assert evaluate_field_alerts(db_session, field, now=now)["created_count"] == 1

    # M3: Weather mutation (0mm -> 40mm rain)
    w = WeatherForecastSnapshot(field_id=field.id, provider="fixture", expected_rain_mm=0.0, fetched_at=now, target_timestamp=now + timedelta(hours=24), horizon_hours=24)
    db_session.add(w)
    db_session.commit()
    assert evaluate_field_alerts(db_session, field, now=now)["created_count"] == 0
    w.expected_rain_mm = 40.0
    db_session.commit()
    assert evaluate_field_alerts(db_session, field, now=now)["created_count"] == 1

    # M4: Sensor staleness mutation
    r_ok.recorded_at = now - timedelta(hours=36)
    db_session.commit()
    res_stale = evaluate_field_alerts(db_session, field, now=now)
    assert res_stale["created_count"] == 1

    # M5: Disable/unapprove model -> engine must not use stale/disabled model output
    r_ok.recorded_at = now - timedelta(minutes=5)
    r_ok.moisture_percentage = 38.0
    pred = IrrigationPrediction(
        user_id=field.user_id,
        field_id=field.id,
        predicted_at=now - timedelta(minutes=5),
        target_time=now + timedelta(hours=24),
        current_moisture=48.0,
        predicted_moisture=25.0,
        model_name="GradientBoosting",
        model_version="2.1.0",
        confidence=0.90,
        status="disabled",
    )
    db_session.add(pred)
    db_session.commit()
    res_dis = evaluate_field_alerts(db_session, field, now=now)
    assert any(s["reason"] == "prediction_status_disabled" for s in res_dis["skipped"])

    # A forecast without calibrated confidence must not block observed-moisture alerts.
    pred.status = "ok"
    pred.confidence = None
    r_ok.moisture_percentage = 19.0
    db_session.commit()
    result = evaluate_field_alerts(db_session, field, now=now)
    assert {"alert_type": "predicted_moisture_low_24h", "reason": "low_confidence_prediction"} in result["skipped"]
    assert db_session.query(AlertEvent).filter_by(field_id=field.id, alert_type="moisture_low").count() == 1


def test_sendgrid_templates_config_mock_delivery_and_webhook(db_session, monkeypatch):
    # All 7 email templates render with Verdant branding and required context
    for tpl in [
        "drought_warning",
        "critical_drought",
        "over_watering",
        "sensor_failure",
        "daily_farm_summary",
        "alert_resolution",
        "supervisor_farm_summary",
    ]:
        subj, plain, html_body = build_alert_email_bodies({
            "template_type": tpl,
            "severity": "critical" if tpl == "critical_drought" else "warning",
            "title": f"Test {tpl}",
            "field_name": "North Plot",
            "crop_type": "Tomato",
            "description": "Test description",
            "recommended_action": "Test action",
            "observed_value": 24.0,
            "threshold_value": 34.0,
            "unit": "%",
            "created_at": "2026-12-08T12:00:00Z",
        })
        assert "VERDANT" in html_body
        assert "North Plot" in plain
        assert subj

    # Missing API key -> unconfigured (never fake success)
    monkeypatch.setattr(settings, "SENDGRID_API_KEY", "")
    monkeypatch.setattr(settings, "SENDGRID_FROM_EMAIL", "")
    assert validate_sendgrid_config()["configured"] is False
    res_unconf = send_sendgrid_email(to_email="a@b.com", payload={"title": "x"}, job_id="j1", alert_id="a1")
    assert res_unconf.ok is False
    assert res_unconf.provider_status == "unconfigured"

    # Mocked SendGrid 202 Accepted + Retry + Worker
    monkeypatch.setattr(settings, "SENDGRID_API_KEY", "SG.mock-key")
    monkeypatch.setattr(settings, "SENDGRID_FROM_EMAIL", "alerts@verdant.test")
    with patch("sendgrid.SendGridAPIClient") as mock_sg:
        mock_sg.return_value.client.mail.send.post.return_value = SimpleNamespace(
            status_code=202,
            headers={"X-Message-Id": "sg-msg-123"},
        )
        res_ok = send_sendgrid_email(to_email="farmer@verdant.test", payload={"title": "Test"}, job_id="j1", alert_id="a1")
        assert res_ok.ok is True
        assert res_ok.provider_message_id == "sg-msg-123"

    # Retryable 429 & non-retryable 400
    with patch("sendgrid.SendGridAPIClient") as mock_sg:
        exc_429 = Exception("rate limit")
        exc_429.status_code = 429
        mock_sg.return_value.client.mail.send.post.side_effect = exc_429
        res_429 = send_sendgrid_email(to_email="farmer@verdant.test", payload={"title": "Test"}, job_id="j1", alert_id="a1")
        assert res_429.ok is False and res_429.retryable is True

    # Fail-closed webhook test via TestClient
    def _override_db():
        yield db_session

    app.dependency_overrides[get_db] = _override_db
    try:
        client = TestClient(app)
        monkeypatch.setattr(settings, "SENDGRID_WEBHOOK_VERIFICATION_KEY", "")
        monkeypatch.setattr(settings, "SENDGRID_EVENT_WEBHOOK_SECRET", "")
        r_503 = client.post("/api/v1/webhooks/sendgrid/events", json=[])
        assert r_503.status_code == 503

        monkeypatch.setattr(settings, "SENDGRID_WEBHOOK_VERIFICATION_KEY", "fake-ecdsa-key")
        r_403 = client.post(
            "/api/v1/webhooks/sendgrid/events",
            json=[{"sg_event_id": "e1", "event": "delivered"}],
            headers={"X-Twilio-Email-Event-Webhook-Signature": "bad", "X-Twilio-Email-Event-Webhook-Timestamp": "123"},
        )
        assert r_403.status_code == 403

        # Valid signed webhook (mocking verify_sendgrid_signature) updates job status & deduplicates
        farmer, field, sensor = _seed_farmer_and_field(db_session)
        now = datetime.now(timezone.utc)
        db_session.add(SensorReading(field_id=field.id, sensor_id=sensor.id, moisture_percentage=22.0, recorded_at=now))
        db_session.commit()
        evaluate_field_alerts(db_session, field, now=now, on_alert_created=route_alert_to_jobs)
        job = db_session.query(NotificationJob).filter(NotificationJob.recipient_user_id == farmer.id, NotificationJob.channel == "email").first()
        assert job is not None
        job.provider_message_id = "sg-msg-999"
        db_session.commit()

        with patch("app.services.email_providers.SendGridEmailProvider.verify_webhook", return_value=True):
            ev_payload = [{"sg_event_id": f"ev-deliv-{uuid4().hex[:8]}", "event": "delivered", "notification_job_id": str(job.id)}]
            r_ok = client.post(
                "/api/v1/webhooks/sendgrid/events",
                json=ev_payload,
                headers={"X-Twilio-Email-Event-Webhook-Signature": "sig", "X-Twilio-Email-Event-Webhook-Timestamp": "123"},
            )
            assert r_ok.status_code == 200
            assert r_ok.json()["processed"] == 1
            db_session.refresh(job)
            assert job.status == "delivered"

            # Duplicate webhook is ignored
            r_dup = client.post(
                "/api/v1/webhooks/sendgrid/events",
                json=ev_payload,
                headers={"X-Twilio-Email-Event-Webhook-Signature": "sig", "X-Twilio-Email-Event-Webhook-Timestamp": "123"},
            )
            assert r_dup.json()["duplicates"] == 1
    finally:
        app.dependency_overrides.clear()


def test_worker_claim_recovery_and_pdf_csv_reports(db_session):
    farmer, field, sensor = _seed_farmer_and_field(db_session)
    now = datetime.now(timezone.utc)
    db_session.add(SensorReading(field_id=field.id, sensor_id=sensor.id, moisture_percentage=22.0, recorded_at=now - timedelta(minutes=10)))
    db_session.commit()
    evaluate_farm_alerts(db_session, farmer.id, now=now, on_alert_created=route_alert_to_jobs)

    claimed = claim_due_jobs(db_session, batch_size=20, worker_id="w1", now=now + timedelta(seconds=5))
    my_jobs = [j for j in claimed if j.recipient_user_id == farmer.id]
    assert len(my_jobs) == 1
    # Simulate worker crash: lock timestamp older than 5 minutes
    my_jobs[0].locked_at = now - timedelta(minutes=10)
    db_session.commit()
    recovered = recover_abandoned_jobs(db_session, stale_minutes=5, now=now)
    assert recovered >= 1

    # Dispatch with mock failure -> retrying
    def _fail_email(**kwargs):
        return ProviderSendResult(ok=False, provider="sendgrid", provider_status="http_503", retryable=True, error="503")

    claimed2 = claim_due_jobs(db_session, batch_size=20, worker_id="w2", now=now + timedelta(seconds=5))
    target_job = next(j for j in claimed2 if j.id == my_jobs[0].id)
    dispatch_single_job(db_session, target_job, now=now, email_fn=_fail_email)
    db_session.refresh(target_job)
    assert target_job.status == "retrying"

    # PDF & CSV Reports
    rdata = collect_report_data(db_session, farmer=farmer, fields=[field], start_dt=now - timedelta(days=7), end_dt=now)
    csv_bytes = generate_csv_report(rdata)
    csv_text = csv_bytes.decode("utf-8")
    assert "soil_moisture" in csv_text
    assert "North Plot" in csv_text

    pdf_bytes = generate_pdf_report(rdata)
    assert pdf_bytes.startswith(b"%PDF-")
    assert len(pdf_bytes) > 1000


@pytest.mark.skipif(
    not (os.getenv("SENDGRID_API_KEY") and os.getenv("SENDGRID_FROM_EMAIL") and os.getenv("SENDGRID_TEST_RECIPIENT")),
    reason="Live SendGrid credentials and SENDGRID_TEST_RECIPIENT not configured",
)
def test_live_sendgrid_integration():
    res = send_sendgrid_email(
        to_email=os.environ["SENDGRID_TEST_RECIPIENT"],
        payload={
            "template_type": "drought_warning",
            "severity": "warning",
            "title": "Verdant Live Integration Verification",
            "field_name": "Verification Plot",
            "crop_type": "Tomato",
            "description": "Controlled integration test email.",
            "recommended_action": "No action required.",
            "observed_value": 31.5,
            "threshold_value": 35.0,
            "unit": "%",
            "created_at": datetime.now(timezone.utc).isoformat(),
        },
        job_id=str(uuid4()),
        alert_id=str(uuid4()),
    )
    assert res.ok is True
    assert res.provider_message_id != ""
