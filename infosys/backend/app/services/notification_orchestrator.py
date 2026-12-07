"""Central Notification Routing Engine & Transactional Outbox Job Generator."""

from __future__ import annotations

from datetime import datetime, timedelta, timezone
from typing import Any, Optional
from zoneinfo import ZoneInfo

from sqlalchemy import or_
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
    SupervisorAssignment,
)

SEVERITY_RANK = {"info": 0, "warning": 1, "urgent": 2, "critical": 3}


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
    existing = db.query(NotificationJob.id).filter(NotificationJob.idempotency_key == idempotency_key).first()
    if existing:
        return None
    job = NotificationJob(
        alert_id=alert.id,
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
    if farmer:
        push_pref = _resolve_preference(db, farmer.id, "push", alert.alert_type)
        push_enabled = push_pref.enabled if push_pref else True
        push_min_sev = push_pref.severity_minimum if push_pref else "info"

        active_subs = (
            db.query(PushSubscription)
            .filter(PushSubscription.user_id == farmer.id, PushSubscription.active == True)  # noqa: E712
            .all()
        )
        push_queued_count = 0
        if push_enabled and _severity_meets_min(alert.severity, push_min_sev) and active_subs:
            next_at = _compute_next_attempt_for_quiet_hours(push_pref, alert.severity, now)
            # Minimal privacy-safe push payload
            push_payload = {
                "title": alert.title,
                "body": f"{field_name}: {alert.severity.upper()} alert. Tap to view details.",
                "icon": "/icon-192.png",
                "tag": f"verdant-alert-{alert.id}",
                "data": {"url": f"/alerts?id={alert.id}", "alert_id": str(alert.id), "field_id": alert.field_id},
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
                    push_queued_count += 1

        # 2. Farmer SMS (critical alerts OR urgent offline fallback when no active push subscription)
        sms_pref = _resolve_preference(db, farmer.id, "sms", alert.alert_type)
        sms_enabled = sms_pref.enabled if sms_pref else True
        sms_min_sev = sms_pref.severity_minimum if sms_pref else "urgent"
        is_sms_eligible_sev = (
            alert.severity == "critical"
            or (alert.severity == "urgent" and push_queued_count == 0)
        )
        if (
            is_sms_eligible_sev
            and sms_enabled
            and _severity_meets_min(alert.severity, sms_min_sev)
            and farmer.sms_consent
            and farmer.sms_opted_out_at is None
            and farmer.phone_e164
        ):
            next_at = _compute_next_attempt_for_quiet_hours(sms_pref, alert.severity, now)
            sms_body = f"Verdant {alert.severity.upper()}: {alert.title}. Check app: {alert_url}"
            job = _create_job_if_absent(
                db,
                alert=alert,
                recipient_user_id=farmer.id,
                channel="sms",
                destination=farmer.phone_e164,
                template_id="twilio_alert_v1",
                payload={"body": sms_body, "field_id": alert.field_id, "alert_id": str(alert.id)},
                idempotency_key=f"{alert.id}:sms:{farmer.id}",
                next_attempt_at=next_at,
            )
            if job:
                created_jobs.append(job)

    # 3. Authorized Supervisors -> Email
    assignments = (
        db.query(SupervisorAssignment)
        .filter(
            SupervisorAssignment.farmer_user_id == alert.farmer_id,
            SupervisorAssignment.active == True,  # noqa: E712
            or_(SupervisorAssignment.field_id.is_(None), SupervisorAssignment.field_id == alert.field_id),
        )
        .all()
    )
    seen_sups = set()
    for a in assignments:
        if a.supervisor_user_id in seen_sups:
            continue
        seen_sups.add(a.supervisor_user_id)
        sup = db.query(Profile).filter(Profile.id == a.supervisor_user_id).first()
        if not sup or not sup.email or sup.email_unsubscribed:
            continue
        email_pref = _resolve_preference(db, sup.id, "email", alert.alert_type)
        email_enabled = email_pref.enabled if email_pref else True
        email_min_sev = email_pref.severity_minimum if email_pref else "warning"
        if not email_enabled or not _severity_meets_min(alert.severity, email_min_sev):
            continue

        next_at = _compute_next_attempt_for_quiet_hours(email_pref, alert.severity, now)
        email_payload = {
            "severity": alert.severity,
            "title": alert.title,
            "field_name": field_name,
            "description": alert.description,
            "observed_value": alert.observed_value,
            "threshold_value": alert.threshold_value,
            "unit": alert.unit,
            "created_at": alert.created_at.isoformat() if alert.created_at else now.isoformat(),
            "url": alert_url,
        }
        job = _create_job_if_absent(
            db,
            alert=alert,
            recipient_user_id=sup.id,
            channel="email",
            destination=sup.email,
            template_id="sendgrid_supervisor_v1",
            payload=email_payload,
            idempotency_key=f"{alert.id}:email:{sup.id}",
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
