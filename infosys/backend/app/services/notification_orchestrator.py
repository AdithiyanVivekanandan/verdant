"""Central Notification Routing Engine & Transactional Outbox Job Generator."""

from __future__ import annotations

from datetime import datetime, timedelta, timezone
from typing import Any, Optional
from zoneinfo import ZoneInfo

from sqlalchemy import or_
from sqlalchemy.dialects.postgresql import insert as postgres_insert
from sqlalchemy.dialects.sqlite import insert as sqlite_insert
from sqlalchemy.orm import Session

from app.core.config import settings
from app.models import (
    AlertEvent,
    Field,
    NotificationAuditLog,
    NotificationJob,
    NotificationPreference,
    Profile,
    PushSubscription,
    Sensor,
    SensorReading,
    SupervisorAssignment,
    TelegramConnection,
)

from app.services.email_content import facts, local_timestamp, measurement
from app.services.telegram import telegram_mode

SUPERVISOR_EMAIL_DEFAULTS = {
    "critical_alerts": True,
    "sensor_alerts": True,
    "irrigation_updates": True,
    "resolution_alerts": True,
    "daily_summary": False,
    "weekly_report": False,
}

SEVERITY_RANK = {"info": 0, "warning": 1, "high": 2, "urgent": 2, "critical": 3}


def _severity_meets_min(alert_sev: str, min_sev: str) -> bool:
    return SEVERITY_RANK.get(alert_sev, 1) >= SEVERITY_RANK.get(min_sev, 0)


def _resolve_preference(
    db: Session,
    user_id,
    channel: str,
    alert_type: str,
) -> Optional[NotificationPreference]:
    specific = (
        db.query(NotificationPreference)
        .filter(
            NotificationPreference.user_id == user_id,
            NotificationPreference.channel == channel,
            NotificationPreference.alert_type == alert_type,
        )
        .first()
    )
    if specific:
        return specific
    return (
        db.query(NotificationPreference)
        .filter(
            NotificationPreference.user_id == user_id,
            NotificationPreference.channel == channel,
            NotificationPreference.alert_type == "*",
        )
        .first()
    )


def assigned_fields(db: Session, user_id):
    return db.query(Field).join(
        SupervisorAssignment,
        (SupervisorAssignment.farmer_user_id == Field.user_id)
        & or_(SupervisorAssignment.field_id.is_(None), SupervisorAssignment.field_id == Field.id),
    ).filter(
        SupervisorAssignment.supervisor_user_id == user_id,
        SupervisorAssignment.active.is_(True),
    ).distinct()


def supervisor_email_enabled(db: Session, recipient: Profile, event_type: str) -> bool:
    if recipient.role not in {"supervisor", "admin"} or not (
        recipient.email and recipient.email_consent and not recipient.email_unsubscribed
    ):
        return False
    pref = db.query(NotificationPreference).filter_by(
        user_id=recipient.id, channel="email", alert_type=event_type,
    ).first()
    return pref.enabled if pref else SUPERVISOR_EMAIL_DEFAULTS[event_type]


def supervisor_alert_email_preference(db: Session, recipient: Profile, alert: AlertEvent, event_type: str):
    pref = _resolve_preference(db, recipient.id, "email", alert.alert_type)
    immediate = alert.severity == "critical" or alert.alert_type in {"sensor_stale", "moisture_high"}
    eligible = supervisor_email_enabled(db, recipient, event_type) and (not pref or pref.enabled)
    eligible = eligible and (immediate or _severity_meets_min(alert.severity, pref.severity_minimum if pref else "warning"))
    return eligible, immediate, pref


def notification_timezone(db: Session, user_id, channel: str = "email") -> ZoneInfo:
    pref = _resolve_preference(db, user_id, channel, "*")
    try:
        return ZoneInfo(pref.timezone if pref else "Asia/Kolkata")
    except (ValueError, KeyError):
        return ZoneInfo("Asia/Kolkata")


email_timezone = notification_timezone


def queue_supervisor_email(
    db: Session, recipient: Profile, *, event_type: str, payload: dict,
    key: str, now: datetime, field_id: int | None = None, alert: AlertEvent | None = None,
) -> NotificationJob | None:
    values = dict(
        alert_id=alert.id if alert else None, field_id=field_id, event_type=event_type,
        recipient_user_id=recipient.id, channel="email", destination=recipient.email,
        template_id="verdant_email_v1", subject=payload["subject"], payload_json=payload,
        idempotency_key=key, status="queued", created_at=now, next_attempt_at=now,
    )
    return _insert_job(db, **values)


def _insert_job(db: Session, **values) -> NotificationJob | None:
    if values["channel"] not in settings.notification_channels:
        return None
    insert = postgres_insert if db.get_bind().dialect.name == "postgresql" else sqlite_insert
    statement = insert(NotificationJob).values(**values).on_conflict_do_nothing(
        index_elements=[NotificationJob.idempotency_key],
    ).returning(NotificationJob)
    return db.scalars(statement).one_or_none()


def sms_alert_eligible(alert, farmer, pref) -> bool:
    return bool(
        (alert.severity == "critical" or alert.alert_type == "sensor_stale")
        and farmer.role == "farmer" and farmer.sms_consent
        and farmer.sms_opted_out_at is None and farmer.phone_e164
        and (not pref or (pref.enabled and _severity_meets_min(alert.severity, pref.severity_minimum)))
    )


def telegram_preference(db, user_id, event_type):
    master = _resolve_preference(db, user_id, "telegram", "*")
    if master and master.enabled:
        return _resolve_preference(db, user_id, "telegram", event_type) if event_type != "*" else master
    return None


def queue_telegram(
    db, recipient, *, event_type, payload, key, now, field_id=None, alert=None,
):
    if not telegram_mode() or recipient.role != "farmer":
        return None
    connection = db.get(TelegramConnection, recipient.id)
    pref = telegram_preference(db, recipient.id, event_type)
    severity = alert.severity if alert and event_type != "resolution_alerts" else "info"
    if not (connection and connection.chat_id and pref and pref.enabled):
        return None
    if alert and event_type != "resolution_alerts" and not _severity_meets_min(severity, pref.severity_minimum):
        return None
    return _insert_job(
        db, alert_id=alert.id if alert else None, field_id=field_id, event_type=event_type,
        recipient_user_id=recipient.id, channel="telegram", destination=str(connection.id),
        template_id="telegram_v1", subject=payload["subject"], payload_json=payload,
        idempotency_key=key, status="queued", created_at=now,
        next_attempt_at=_compute_next_attempt_for_quiet_hours(pref, severity, now),
    )


def _queue_telegram_alert(db, farmer, field, alert, event_type, now):
    if not (farmer and farmer.role == "farmer" and field and telegram_mode()):
        return None
    connection = db.get(TelegramConnection, farmer.id)
    if not connection or not connection.chat_id:
        return None
    resolved = event_type == "resolution_alerts"
    payload = _supervisor_alert_payload(db, farmer, farmer, field, alert, event_type, now, channel="telegram")
    payload["action"] = alert.recommended_action if not resolved else None
    payload["subject"] = f"{field.field_name} · {payload['subject']}"
    return queue_telegram(
        db, farmer, event_type=event_type, payload=payload, now=now, field_id=field.id, alert=alert,
        key=f"{alert.id}:telegram:{'resolved' if resolved else 'alert'}:{farmer.id}",
    )


def _supervisor_alert_payload(db, recipient, farmer, field, alert, event_type, now, *, channel="email"):
    resolved = event_type == "resolution_alerts"
    sensor_failure = alert.alert_type == "sensor_stale"
    sensor = db.get(Sensor, alert.sensor_id) if alert.sensor_id else None
    evidence = alert.evidence_json or {}
    latest = None
    event_time = (alert.resolved_at if resolved else alert.created_at) or now
    if sensor_failure or resolved:
        readings = db.query(SensorReading).filter_by(field_id=field.id)
        if sensor:
            readings = readings.filter_by(sensor_id=sensor.id)
        latest = readings.filter(
            SensorReading.recorded_at <= event_time, SensorReading.validation_status == "valid",
            SensorReading.moisture_percentage.between(0, 100),
        ).order_by(SensorReading.recorded_at.desc()).first()
    tz = notification_timezone(db, recipient.id, channel)
    category = {
        "moisture_low": "Low soil moisture",
        "predicted_moisture_low_24h": "Low soil moisture forecast",
        "moisture_high": "High soil moisture",
        "sensor_stale": "Sensor stopped reporting",
    }.get(alert.alert_type, alert.alert_type.replace("_", " ").capitalize())
    values = facts(
        ("Farmer", farmer.full_name if farmer else None),
        ("Location", field.location), ("Crop", field.crop_type),
        ("Original alert" if resolved else "Alert category", category),
        ("Original severity" if resolved else "Severity", alert.severity.capitalize()),
        ("Alert reference", str(alert.id)), ("Sensor", sensor.sensor_identifier if sensor else None),
        ("Triggering measurement", measurement(alert.observed_value, alert.unit)),
        ("Configured threshold", measurement(alert.threshold_value, alert.unit)),
        ("Soil moisture at detection", measurement(evidence.get("current_moisture"), "%")),
        ("Weather at detection", measurement(evidence.get("temperature_c"), "°C")),
        ("Expected rain in 24 hours", measurement(evidence.get("expected_rain_mm"), "mm")),
        ("Latest soil moisture", measurement(latest.moisture_percentage, "%") if latest else None),
        ("Last successful reading", local_timestamp(latest.recorded_at, tz) if latest else None),
        ("Sensor last seen", local_timestamp(sensor.last_seen_at, tz) if sensor and sensor.last_seen_at else None),
        ("Monitoring impact", "Check telemetry before relying on automated moisture alerts." if sensor_failure and not resolved else None),
        ("Resolved at" if resolved else "Detected at", local_timestamp(event_time, tz)),
    )
    kind, link_label = (
        ("alert_resolution", "View field status") if resolved else
        ("sensor_failure", "Inspect sensor alert") if sensor_failure else
        ("critical_drought" if alert.severity == "critical" else "drought_warning", "View field alert")
    )
    return {
        "template_type": kind,
        "subject": f"Resolved: {alert.title}" if resolved else f"[{alert.severity.upper()}] {alert.title}",
        "description": (f"Verdant closed this alert. The original alert reported: {alert.description}" if resolved else alert.description),
        "action": ("Continue monitoring this field for new alerts." if resolved else alert.recommended_action),
        "sections": [{"title": field.field_name, "facts": values}],
        "url": f"{settings.APP_BASE_URL.rstrip('/')}{'/alerts?id=' if recipient.id == alert.farmer_id else '/supervisor?alert='}{alert.id}",
        "link_label": link_label,
        "timestamp": local_timestamp(event_time, tz),
    }


def _compute_next_attempt_for_quiet_hours(
    pref: Optional[NotificationPreference],
    severity: str,
    now: datetime,
) -> datetime:
    """Defer non-critical notifications until quiet hours end; critical alerts escalate immediately."""
    if severity == "critical" or not pref or not pref.quiet_hours_start or not pref.quiet_hours_end:
        return now
    try:
        tz = ZoneInfo(pref.timezone or "Asia/Kolkata")
        local_now = now.astimezone(tz)
        sh, sm = map(int, pref.quiet_hours_start.split(":"))
        eh, em = map(int, pref.quiet_hours_end.split(":"))
        start_mins = sh * 60 + sm
        end_mins = eh * 60 + em
        cur_mins = local_now.hour * 60 + local_now.minute

        in_quiet = False
        if start_mins < end_mins:
            in_quiet = start_mins <= cur_mins < end_mins
        elif start_mins > end_mins:
            in_quiet = cur_mins >= start_mins or cur_mins < end_mins

        if not in_quiet:
            return now

        end_dt = local_now.replace(hour=eh, minute=em, second=0, microsecond=0)
        if end_dt <= local_now:
            end_dt += timedelta(days=1)
        return end_dt.astimezone(timezone.utc)
    except Exception:
        return now


def _create_job_if_absent(
    db: Session,
    *,
    alert: AlertEvent,
    recipient_user_id,
    channel: str,
    destination: str,
    template_id: str,
    payload: dict[str, Any],
    idempotency_key: str,
    next_attempt_at: datetime,
) -> Optional[NotificationJob]:
    if channel not in settings.notification_channels:
        return None
    existing = db.query(NotificationJob.id).filter(NotificationJob.idempotency_key == idempotency_key).first()
    if existing:
        return None
    job = NotificationJob(
        alert_id=alert.id,
        field_id=alert.field_id,
        event_type=alert.alert_type,
        subject=payload.get('title', '') if channel == 'email' else '',
        recipient_user_id=recipient_user_id,
        channel=channel,
        destination=destination,
        template_id=template_id,
        payload_json=payload,
        status="queued",
        next_attempt_at=next_attempt_at,
        idempotency_key=idempotency_key,
    )
    db.add(job)
    return job


def route_alert_to_jobs(db: Session, alert: AlertEvent, *, now: Optional[datetime] = None) -> list[NotificationJob]:
    """Resolve farmer & authorized supervisors, apply preferences/routing rules, and persist NotificationJobs."""
    now = now or datetime.now(timezone.utc)
    created_jobs: list[NotificationJob] = []

    farmer = db.query(Profile).filter(Profile.id == alert.farmer_id).first()
    field = db.query(Field).filter(Field.id == alert.field_id).first()
    field_name = field.field_name if field else f"Field #{alert.field_id}"
    alert_url = f"{settings.APP_BASE_URL.rstrip('/')}/alerts?id={alert.id}"

    # 1. Farmer Web Push (normal, urgent, critical)
    if farmer and farmer.role == "farmer":
        push_pref = _resolve_preference(db, farmer.id, "push", alert.alert_type)
        push_enabled = push_pref.enabled if push_pref else True
        push_min_sev = push_pref.severity_minimum if push_pref else "info"

        active_subs = (
            db.query(PushSubscription)
            .filter(PushSubscription.user_id == farmer.id, PushSubscription.active == True)  # noqa: E712
            .all()
        )
        if push_enabled and _severity_meets_min(alert.severity, push_min_sev) and active_subs:
            next_at = _compute_next_attempt_for_quiet_hours(push_pref, alert.severity, now)
            # Minimal privacy-safe push payload
            push_payload = {
                "title": "Verdant",
                "body": "Open Verdant to view a new field alert.",
                "icon": "/icon-192.png",
                "tag": f"verdant-alert-{alert.id}",
                "data": {"url": f"/alerts?id={alert.id}", "alert_id": str(alert.id)},
            }
            for sub in active_subs:
                job = _create_job_if_absent(
                    db,
                    alert=alert,
                    recipient_user_id=farmer.id,
                    channel="push",
                    destination=str(sub.id),
                    template_id="webpush_alert_v1",
                    payload=push_payload,
                    idempotency_key=f"{alert.id}:push:{sub.id}",
                    next_attempt_at=next_at,
                )
                if job:
                    created_jobs.append(job)

        sms_pref = _resolve_preference(db, farmer.id, "sms", alert.alert_type)
        if sms_alert_eligible(alert, farmer, sms_pref):
            # Keep the authenticated app link intact even when the field title is long.
            sms_link = f"{settings.APP_BASE_URL.rstrip('/')}/alerts"
            severity = "Critical" if alert.severity == "critical" else "Sensor"
            heading = f"Verdant {severity}: {field_name} - {alert.title}"
            heading = heading.encode("ascii", errors="replace").decode()
            heading = "".join(char if char.isprintable() and char not in "{}[]~^|\\" else " " for char in heading)
            sms_body = f"{heading[:max(0, 159 - len(sms_link))]} {sms_link}".strip()
            job = _insert_job(
                db, alert_id=alert.id, field_id=alert.field_id, event_type=alert.alert_type,
                recipient_user_id=farmer.id, channel="sms", destination=farmer.phone_e164,
                template_id="twilio_alert_v1", payload_json={"body": sms_body}, status="queued",
                idempotency_key=f"{alert.id}:sms:{farmer.id}",
                next_attempt_at=_compute_next_attempt_for_quiet_hours(sms_pref, alert.severity, now),
            )
            if job:
                created_jobs.append(job)

        job = _queue_telegram_alert(db, farmer, field, alert, alert.alert_type, now)
        if job:
            created_jobs.append(job)

    # 3. Email to the owner and to assigned supervisors who opted in.
    assignments = (
        db.query(SupervisorAssignment)
        .filter(
            SupervisorAssignment.farmer_user_id == alert.farmer_id,
            SupervisorAssignment.active == True,  # noqa: E712
            or_(SupervisorAssignment.field_id.is_(None), SupervisorAssignment.field_id == alert.field_id),
        )
        .all()
    )
    recipient_ids = dict.fromkeys([alert.farmer_id, *(a.supervisor_user_id for a in assignments)])
    for recipient_id in recipient_ids:
        recipient = farmer if recipient_id == alert.farmer_id else db.get(Profile, recipient_id)
        if not recipient or not recipient.email or not recipient.email_consent or recipient.email_unsubscribed:
            continue
        if recipient.id != alert.farmer_id:
            event_type = "sensor_alerts" if alert.alert_type == "sensor_stale" else "critical_alerts"
            eligible, immediate, pref = supervisor_alert_email_preference(db, recipient, alert, event_type)
            if not field or not eligible:
                continue
            key = f"{alert.id}:email:{recipient.id}"
            payload = _supervisor_alert_payload(db, recipient, farmer, field, alert, event_type, now)
            next_at = now if immediate else _compute_next_attempt_for_quiet_hours(pref, alert.severity, now)
            job = queue_supervisor_email(
                db, recipient, event_type=event_type, field_id=field.id, alert=alert, now=now,
                key=key, payload=payload,
            )
            if job:
                job.next_attempt_at = next_at
                created_jobs.append(job)
            elif alert.severity == "critical":
                db.query(NotificationJob).filter_by(idempotency_key=key, status="queued", attempt_count=0).update({
                    NotificationJob.template_id: "verdant_email_v1",
                    NotificationJob.event_type: event_type,
                    NotificationJob.subject: payload["subject"],
                    NotificationJob.payload_json: payload,
                    NotificationJob.next_attempt_at: now,
                })
            continue
        email_pref = _resolve_preference(db, recipient.id, "email", alert.alert_type)
        email_enabled = email_pref.enabled if email_pref else True
        email_min_sev = email_pref.severity_minimum if email_pref else "warning"
        if not email_enabled or not _severity_meets_min(alert.severity, email_min_sev):
            continue

        next_at = _compute_next_attempt_for_quiet_hours(email_pref, alert.severity, now)
        tpl_type = "drought_warning"
        if alert.alert_type in {"moisture_high", "heavy_rain_forecast"}:
            tpl_type = "over_watering"
        elif alert.alert_type == "sensor_stale":
            tpl_type = "sensor_failure"
        elif alert.severity == "critical":
            tpl_type = "critical_drought"

        email_payload = {
            "template_type": tpl_type,
            "alert_type": alert.alert_type,
            "severity": alert.severity,
            "title": alert.title,
            "field_name": field_name,
            "crop_type": field.crop_type if field else "Crop",
            "description": alert.description,
            "recommended_action": getattr(alert, "recommended_action", "") or "",
            "observed_value": alert.observed_value,
            "threshold_value": alert.threshold_value,
            "unit": alert.unit,
            "model_name": getattr(alert, "model_name", "") or "",
            "model_version": alert.model_version or "",
            "prediction_horizon": alert.prediction_horizon,
            "confidence": alert.confidence,
            "created_at": alert.created_at.isoformat() if alert.created_at else now.isoformat(),
            "url": alert_url,
        }
        job = _create_job_if_absent(
            db,
            alert=alert,
            recipient_user_id=recipient.id,
            channel="email",
            destination=recipient.email,
            template_id="sendgrid_alert_v1",
            payload=email_payload,
            idempotency_key=f"{alert.id}:email:{recipient.id}",
            next_attempt_at=next_at,
        )
        if job:
            created_jobs.append(job)

    db.add(
        NotificationAuditLog(
            actor_user_id=None,
            target_user_id=alert.farmer_id,
            field_id=alert.field_id,
            alert_id=alert.id,
            action="routing_completed",
            details_json={
                "jobs_created": len(created_jobs),
                "channels": [j.channel for j in created_jobs],
            },
        )
    )
    return created_jobs


def route_alert_resolution_to_jobs(db: Session, alert: AlertEvent, *, now: Optional[datetime] = None) -> list[NotificationJob]:
    """Send a single follow-up to eligible recipients of the original alert."""
    now = now or datetime.now(timezone.utc)
    field = db.get(Field, alert.field_id)
    farmer = db.get(Profile, alert.farmer_id)
    if field is None:
        return []
    originals = db.query(NotificationJob).filter(
        NotificationJob.alert_id == alert.id, NotificationJob.channel == "email",
        NotificationJob.status == "delivered",
        NotificationJob.event_type != "resolution_alerts",
    ).all()
    telegram_job = _queue_telegram_alert(db, farmer, field, alert, "resolution_alerts", now)
    created_jobs = [telegram_job] if telegram_job else []
    for original in originals:
        recipient = db.get(Profile, original.recipient_user_id)
        if not recipient or recipient.email != original.destination:
            continue
        if recipient.id == alert.farmer_id:
            pref = _resolve_preference(db, recipient.id, "email", alert.alert_type)
            if not (recipient.email_consent and not recipient.email_unsubscribed and (not pref or pref.enabled)):
                continue
        elif not (
            supervisor_email_enabled(db, recipient, "resolution_alerts")
            and assigned_fields(db, recipient.id).filter(Field.id == field.id).first()
        ):
            continue
        job = queue_supervisor_email(
            db, recipient, event_type="resolution_alerts", field_id=field.id, alert=alert, now=now,
            key=f"{alert.id}:email:resolved:{recipient.id}",
            payload=_supervisor_alert_payload(db, recipient, farmer, field, alert, "resolution_alerts", now),
        )
        if job:
            created_jobs.append(job)
    return created_jobs
