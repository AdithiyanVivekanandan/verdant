"""Verdant M3 Multi-Channel Alert & Notification Endpoints + Webhooks + Observability."""

from __future__ import annotations

import time
from collections import defaultdict
from datetime import datetime, timedelta, timezone
from typing import Any, Literal, Optional
from uuid import UUID
from secrets import compare_digest
from zoneinfo import ZoneInfo

from fastapi import APIRouter, Depends, Header, HTTPException, Query, Request, status
from fastapi.responses import Response
from pydantic import BaseModel, Field as PydanticField
from sqlalchemy import desc, func, or_
from sqlalchemy.exc import IntegrityError
from sqlalchemy.orm import Session

from app.api.deps import get_current_user
from app.core.config import settings
from app.core.database import get_db
from app.models import (
    AlertEvent,
    Field,
    FieldAlertConfig,
    IrrigationSchedule,
    NotificationAuditLog,
    NotificationDeliveryEvent,
    NotificationJob,
    NotificationPreference,
    NotificationProviderAttempt,
    Profile,
    PushSubscription,
    SupervisorAssignment,
    TelegramConnection,
)
from app.services.alert_engine import (
    default_alert_configs_for_field,
    ensure_field_alert_configs,
    evaluate_farm_alerts,
    evaluate_field_alerts,
    validate_alert_config_payload,
)
from app.services.email_providers import EmailProvider, ResendEmailProvider, SendGridEmailProvider
from app.services.ml_alert_bridge import generate_and_persist_field_prediction
from app.services.notification_orchestrator import (
    SUPERVISOR_EMAIL_DEFAULTS, assigned_fields, route_alert_resolution_to_jobs, route_alert_to_jobs,
)
from app.services.notification_worker import NOTIFICATION_TEST_EVENT, dispatch_single_job
from app.services.telegram import LINK_LIFETIME, begin_link, disconnect, redeem_update, telegram_mode
from app.services.scheduled_email import schedule_facts, weekly_report_csv
from app.services.providers import (
    is_supported_push_endpoint,
    normalize_phone_e164,
    twilio_status_callback_url,
    validate_sendgrid_config,
    verify_twilio_signature,
)

notifications_router = APIRouter()
webhooks_router = APIRouter()

# Simple in-process sliding-window rate limiter for subscription/config endpoints
_RATE_BUCKETS: dict[str, list[float]] = defaultdict(list)


def _check_rate_limit(key: str, max_calls: int = 30, window_sec: int = 60) -> None:
    now = time.monotonic()
    bucket = [t for t in _RATE_BUCKETS[key] if now - t < window_sec]
    if len(bucket) >= max_calls:
        raise HTTPException(status_code=429, detail="Rate limit exceeded; please retry shortly")
    bucket.append(now)
    _RATE_BUCKETS[key] = bucket


_ALERT_CATEGORY_MAP = {
    "moisture_low": "drought_risk",
    "predicted_moisture_low_24h": "drought_risk",
    "moisture_high": "over_watering",
    "heavy_rain_forecast": "over_watering",
    "sensor_stale": "sensor_failure",
    "soil_ph_out_of_range": "soil_health",
}


def _serialize_alert(a: AlertEvent, field_name: str = "") -> dict[str, Any]:
    return {
        "id": str(a.id),
        "farmer_id": str(a.farmer_id),
        "field_id": a.field_id,
        "field_name": field_name,
        "sensor_id": getattr(a, "sensor_id", None),
        "alert_type": a.alert_type,
        "alert_category": _ALERT_CATEGORY_MAP.get(a.alert_type, "general"),
        "severity": a.severity,
        "title": a.title,
        "description": a.description,
        "recommended_action": getattr(a, "recommended_action", "") or "",
        "observed_value": a.observed_value,
        "threshold_value": a.threshold_value,
        "unit": a.unit,
        "prediction_horizon": a.prediction_horizon,
        "confidence": a.confidence,
        "source": a.source,
        "model_name": getattr(a, "model_name", "") or "",
        "model_version": a.model_version,
        "evidence": a.evidence_json,
        "status": a.status,
        "suppression_reason": getattr(a, "suppression_reason", "") or "",
        "reopened_count": getattr(a, "reopened_count", 0) or 0,
        "created_at": a.created_at.isoformat() if a.created_at else None,
        "last_evaluated_at": a.last_evaluated_at.isoformat() if getattr(a, "last_evaluated_at", None) else None,
        "acknowledged_at": a.acknowledged_at.isoformat() if a.acknowledged_at else None,
        "resolved_at": a.resolved_at.isoformat() if a.resolved_at else None,
    }


def _mask_phone(phone: str | None) -> str | None:
    return f"••••{phone[-4:]}" if phone else None


def _serialize_job(j: NotificationJob) -> dict[str, Any]:
    return {
        "id": str(j.id),
        "alert_id": str(j.alert_id) if j.alert_id else None,
        "field_id": j.field_id,
        "event_type": j.event_type,
        "subject": j.subject,
        "recipient_user_id": str(j.recipient_user_id),
        "channel": j.channel,
        "destination": (
            "***" if j.channel in {"push", "telegram"}
            else _mask_phone(j.destination) if j.channel == "sms" else j.destination
        ),
        "status": j.status,
        "provider_name": getattr(j, "provider_name", "") or "",
        "provider_message_id": j.provider_message_id or "",
        "submission_status": getattr(j, "submission_status", "") or "",
        "delivery_status": getattr(j, "delivery_status", "") or "",
        "error_category": getattr(j, "error_category", "") or "",
        "failover_reason": getattr(j, "failover_reason", "") or "",
        "attempt_count": j.attempt_count,
        "provider_status": j.provider_status,
        "last_error": j.last_error,
        "created_at": j.created_at.isoformat() if j.created_at else None,
        "sent_at": j.sent_at.isoformat() if j.sent_at else None,
        "delivered_at": j.delivered_at.isoformat() if j.delivered_at else None,
        "failed_at": j.failed_at.isoformat() if j.failed_at else None,
    }


# --- Notification Preferences & Push Subscriptions ---
@notifications_router.get("/notifications/preferences")
def get_notification_preferences(
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    prefs = (
        db.query(NotificationPreference)
        .filter(NotificationPreference.user_id == current_user.id)
        .all()
    )
    return {
        "user_id": str(current_user.id),
        "role": current_user.role,
        "phone_masked": _mask_phone(current_user.phone_e164),
        "telegram_available": current_user.role == "farmer" and telegram_mode() is not None,
        "telegram_connected": (
            current_user.role == "farmer"
            and bool(db.query(TelegramConnection.user_id).filter(
                TelegramConnection.user_id == current_user.id, TelegramConnection.chat_id.is_not(None),
            ).first())
        ),
        "phone_verified": current_user.phone_verified,
        "sms_consent": current_user.sms_consent,
        "sms_opted_out": current_user.sms_opted_out_at is not None,
        "email": current_user.email,
        "email_consent": current_user.email_consent,
        "email_unsubscribed": current_user.email_unsubscribed,
        "supervisor_email": {
            **SUPERVISOR_EMAIL_DEFAULTS,
            **{p.alert_type: p.enabled for p in prefs
               if p.channel == "email" and p.alert_type in SUPERVISOR_EMAIL_DEFAULTS},
        } if current_user.role in {"supervisor", "admin"} else None,
        "preferences": [
            {
                "id": str(p.id),
                "channel": p.channel,
                "alert_type": p.alert_type,
                "enabled": p.enabled,
                "severity_minimum": p.severity_minimum,
                "quiet_hours_start": p.quiet_hours_start,
                "quiet_hours_end": p.quiet_hours_end,
                "timezone": p.timezone,
            }
            for p in prefs
        ],
    }


class PreferenceItemBody(BaseModel):
    channel: str
    alert_type: str = "*"
    enabled: bool = True
    severity_minimum: str = "info"
    quiet_hours_start: Optional[str] = None
    quiet_hours_end: Optional[str] = None
    timezone: str = "Asia/Kolkata"


class PreferencesUpdateBody(BaseModel):
    phone_number: Optional[str] = None
    sms_consent: Optional[bool] = None
    email_consent: Optional[bool] = None
    email_unsubscribed: Optional[bool] = None
    preferences: list[PreferenceItemBody] = PydanticField(default_factory=list)


@notifications_router.put("/notifications/preferences")
def update_notification_preferences(
    payload: PreferencesUpdateBody,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    _check_rate_limit(f"prefs:{current_user.id}", max_calls=30)

    if payload.phone_number is not None:
        if payload.phone_number.strip() == "":
            current_user.phone_e164 = None
            current_user.phone_verified = False
        else:
            try:
                new_phone = normalize_phone_e164(payload.phone_number)
                if new_phone != current_user.phone_e164:
                    current_user.phone_e164 = new_phone
                    current_user.phone_verified = False
                    current_user.sms_consent = False
            except ValueError as exc:
                raise HTTPException(status_code=400, detail=str(exc))

    if payload.sms_consent is not None:
        if payload.sms_consent and not current_user.phone_e164:
            raise HTTPException(status_code=400, detail="Add a mobile number before opting in to SMS.")
        current_user.sms_consent = payload.sms_consent
        current_user.sms_opted_out_at = None if payload.sms_consent else datetime.now(timezone.utc)
    if not current_user.phone_e164:
        current_user.sms_consent = False

    if payload.email_unsubscribed is not None:
        current_user.email_unsubscribed = payload.email_unsubscribed
        if payload.email_unsubscribed:
            current_user.email_consent = False
    if payload.email_consent is not None:
        if payload.email_consent and not current_user.email:
            raise HTTPException(status_code=400, detail="An account email is required to opt in to email alerts.")
        current_user.email_consent = payload.email_consent
        current_user.email_unsubscribed = not payload.email_consent

    db.query(Profile.id).filter(Profile.id == current_user.id).with_for_update().one()
    for item in payload.preferences:
        try:
            if len(item.timezone) > 64:
                raise ValueError("Timezone too long")
            ZoneInfo(item.timezone)
        except (ValueError, KeyError):
            raise HTTPException(status_code=422, detail="Enter a valid IANA timezone, such as Asia/Kolkata.")
        if item.channel != "telegram" and item.alert_type in SUPERVISOR_EMAIL_DEFAULTS and (
            item.channel != "email" or current_user.role not in {"supervisor", "admin"}
        ):
            raise HTTPException(status_code=403, detail="Supervisor email preference required")
        if item.channel == "telegram" and current_user.role != "farmer":
            raise HTTPException(status_code=403, detail="A farmer account is required for Telegram")
        if item.channel not in {"push", "sms", "email", "telegram"}:
            raise HTTPException(status_code=400, detail=f"Invalid channel '{item.channel}'")
        if item.severity_minimum not in {"info", "warning", "urgent", "critical"}:
            raise HTTPException(status_code=400, detail=f"Invalid severity_minimum '{item.severity_minimum}'")
        existing = (
            db.query(NotificationPreference)
            .filter(
                NotificationPreference.user_id == current_user.id,
                NotificationPreference.channel == item.channel,
                NotificationPreference.alert_type == item.alert_type,
            )
            .first()
        )
        if existing:
            existing.enabled = item.enabled
            existing.severity_minimum = item.severity_minimum
            existing.quiet_hours_start = item.quiet_hours_start
            existing.quiet_hours_end = item.quiet_hours_end
            existing.timezone = item.timezone
        else:
            db.add(
                NotificationPreference(
                    user_id=current_user.id,
                    channel=item.channel,
                    alert_type=item.alert_type,
                    enabled=item.enabled,
                    severity_minimum=item.severity_minimum,
                    quiet_hours_start=item.quiet_hours_start,
                    quiet_hours_end=item.quiet_hours_end,
                    timezone=item.timezone,
                )
            )

    db.add(
        NotificationAuditLog(
            actor_user_id=current_user.id,
            target_user_id=current_user.id,
            action="preferences_updated",
            details_json={
                "channels": [p.channel for p in payload.preferences],
                "sms_consent": current_user.sms_consent,
                "email_consent": current_user.email_consent,
            },
        )
    )
    db.commit()
    return get_notification_preferences(db=db, current_user=current_user)


@notifications_router.post("/notifications/test/{channel}")
def send_notification_test(
    channel: Literal["email", "telegram"],
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    """Submit one test immediately to the authenticated account's destination."""
    recipient = db.query(Profile).filter_by(id=current_user.id).populate_existing().with_for_update().one()
    if channel == "email":
        destination = recipient.email
        if not destination:
            raise HTTPException(status_code=409, detail="Add an email address to your account first.")
    else:
        connection = db.get(TelegramConnection, recipient.id) if recipient.role == "farmer" else None
        if not connection or not connection.chat_id:
            raise HTTPException(status_code=409, detail="Connect Telegram before sending a test.")
        if not telegram_mode():
            raise HTTPException(status_code=503, detail="Telegram delivery is unavailable.")
        destination = str(connection.id)

    now = datetime.now(timezone.utc)
    recent = db.query(NotificationJob.id).filter(
        NotificationJob.recipient_user_id == recipient.id,
        NotificationJob.event_type == NOTIFICATION_TEST_EVENT,
        NotificationJob.channel == channel,
        NotificationJob.created_at > now - timedelta(minutes=5),
    ).first()
    if recent:
        raise HTTPException(status_code=429, detail="Wait five minutes before sending another test on this channel.")

    subject = "Verdant notification test"
    settings_url = f"{settings.APP_BASE_URL.rstrip('/')}/settings"
    job = NotificationJob(
        recipient_user_id=recipient.id, channel=channel, destination=destination,
        event_type=NOTIFICATION_TEST_EVENT, template_id=NOTIFICATION_TEST_EVENT,
        subject=subject, status="processing", attempt_count=1, locked_at=now, locked_by="settings-test",
        created_at=now, next_attempt_at=now,
        idempotency_key=f"test:{channel}:{recipient.id}:{now.isoformat()}",
        payload_json={
            "template_type": "notification_test",
            "subject": subject, "title": subject,
            "description": "You requested this test from Verdant Settings.",
            "timestamp": now.isoformat(), "sections": [], "action": "", "url": settings_url,
            "link_label": "Open Verdant Settings",
        },
    )
    db.add(job)
    db.commit()
    result = dispatch_single_job(db, job, now=now)
    if not result.ok:
        if job.submission_status == "unknown":
            raise HTTPException(status_code=502, detail="The provider could not confirm the test. Check your inbox before retrying.")
        raise HTTPException(status_code=502, detail="The provider could not send this test. Check the channel configuration.")
    return {"notification_id": str(job.id), "provider_status": job.provider_status}


@notifications_router.post("/notifications/telegram/link")
def link_telegram(
    response: Response, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user),
):
    if current_user.role != "farmer":
        raise HTTPException(status_code=403, detail="A farmer account is required for Telegram")
    if not telegram_mode():
        raise HTTPException(status_code=503, detail="Telegram is unavailable")
    _check_rate_limit(f"telegram-link:{current_user.id}", max_calls=10)
    token = begin_link(db, current_user.id, datetime.now(timezone.utc))
    if not token:
        raise HTTPException(status_code=409, detail="Disconnect your current Telegram chat first")
    response.headers["Cache-Control"] = "no-store"
    return {
        "url": f"https://t.me/{settings.TELEGRAM_BOT_USERNAME}?start={token}",
        "expires_in": int(LINK_LIFETIME.total_seconds()),
    }


@notifications_router.delete("/notifications/telegram/link")
def unlink_telegram(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    if current_user.role != "farmer":
        raise HTTPException(status_code=403, detail="A farmer account is required for Telegram")
    disconnect(db, current_user.id)
    return {"connected": False}


@webhooks_router.post("/webhooks/telegram")
def telegram_webhook(
    update: dict[str, Any],
    secret: str = Header("", alias="X-Telegram-Bot-Api-Secret-Token"),
    db: Session = Depends(get_db),
):
    if telegram_mode() != "webhook":
        raise HTTPException(status_code=503, detail="Telegram webhook is unavailable")
    if not compare_digest(secret.encode(), settings.TELEGRAM_WEBHOOK_SECRET.encode()):
        raise HTTPException(status_code=403, detail="Invalid Telegram webhook secret")
    redeem_update(db, update)
    # Return the same response for successful and invalid link attempts.
    return {"ok": True}


@notifications_router.get("/notifications/push/vapid-public-key")
def get_vapid_public_key(current_user: Profile = Depends(get_current_user)):
    return {"public_key": settings.VAPID_PUBLIC_KEY, "configured": bool(settings.VAPID_PUBLIC_KEY and settings.VAPID_PRIVATE_KEY)}


class PushSubscribeBody(BaseModel):
    endpoint: str = PydanticField(max_length=2048)
    keys: dict[str, str]
    expiration_time: Optional[int] = None
    device_label: str = PydanticField(default="", max_length=120)


@notifications_router.get("/notifications/push/subscriptions")
def list_push_subscriptions(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    subs = (
        db.query(PushSubscription)
        .filter(PushSubscription.user_id == current_user.id, PushSubscription.active == True)  # noqa: E712
        .order_by(desc(PushSubscription.updated_at))
        .all()
    )
    # Never expose p256dh or auth keys
    return [
        {
            "id": str(s.id),
            "device_label": s.device_label or "Browser Device",
            "active": s.active,
            "created_at": s.created_at.isoformat() if s.created_at else None,
            "last_success_at": s.last_success_at.isoformat() if s.last_success_at else None,
        }
        for s in subs
    ]


@notifications_router.post("/notifications/push/subscribe", status_code=status.HTTP_201_CREATED)
def subscribe_push(
    payload: PushSubscribeBody,
    request: Request,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    _check_rate_limit(f"push_sub:{current_user.id}", max_calls=20)
    p256dh = (payload.keys or {}).get("p256dh", "").strip()
    auth = (payload.keys or {}).get("auth", "").strip()
    if not is_supported_push_endpoint(payload.endpoint):
        raise HTTPException(status_code=400, detail="Unsupported browser push endpoint")
    if not (p256dh.isascii() and auth.isascii() and 1 <= len(p256dh) <= 100 and 1 <= len(auth) <= 32):
        raise HTTPException(status_code=400, detail="Invalid subscription keys")

    # Serialize re-enrolment of the same browser endpoint across concurrent API instances.
    if db.get_bind().dialect.name == "postgresql":
        db.execute(func.pg_advisory_xact_lock(func.hashtext(payload.endpoint)).select())
    subscriptions = db.query(PushSubscription).filter(PushSubscription.endpoint == payload.endpoint).all()
    for other in subscriptions:
        if other.user_id == current_user.id or not other.active:
            continue
        if not (compare_digest(other.p256dh.encode(), p256dh.encode()) and compare_digest(other.auth.encode(), auth.encode())):
            raise HTTPException(status_code=409, detail="Push endpoint is already registered")
        other.active = False

    ua = (request.headers.get("user-agent") or "")[:255]
    existing = next((sub for sub in subscriptions if sub.user_id == current_user.id), None)
    if existing:
        existing.p256dh = p256dh
        existing.auth = auth
        existing.expiration_time = payload.expiration_time
        existing.user_agent = ua
        existing.device_label = payload.device_label or existing.device_label or "Browser Device"
        existing.active = True
        sub = existing
    else:
        sub = PushSubscription(
            user_id=current_user.id,
            endpoint=payload.endpoint,
            p256dh=p256dh,
            auth=auth,
            expiration_time=payload.expiration_time,
            user_agent=ua,
            device_label=payload.device_label or "Browser Device",
            active=True,
        )
        db.add(sub)
    db.commit()
    db.refresh(sub)
    return {"id": str(sub.id), "active": sub.active, "device_label": sub.device_label}


class PushUnsubscribeBody(BaseModel):
    endpoint: Optional[str] = None
    subscription_id: Optional[str] = None


@notifications_router.delete("/notifications/push/subscribe")
def unsubscribe_push(
    endpoint: Optional[str] = Query(None),
    subscription_id: Optional[UUID] = Query(None),
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    q = db.query(PushSubscription).filter(PushSubscription.user_id == current_user.id)
    if subscription_id:
        q = q.filter(PushSubscription.id == subscription_id)
    elif endpoint:
        q = q.filter(PushSubscription.endpoint == endpoint)
    rows = q.all()
    for r in rows:
        r.active = False
    db.commit()
    return {"removed": len(rows)}


# --- Notification Centre (Jobs + Alert Context) ---
@notifications_router.get("/notifications")
def list_notifications(
    limit: int = Query(50, ge=1, le=200),
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    jobs = (
        db.query(NotificationJob)
        .filter(NotificationJob.recipient_user_id == current_user.id)
        .order_by(desc(NotificationJob.created_at))
        .limit(limit)
        .all()
    )
    alert_ids = {j.alert_id for j in jobs}
    alerts_map = (
        {a.id: a for a in db.query(AlertEvent).filter(AlertEvent.id.in_(alert_ids)).all()}
        if alert_ids
        else {}
    )
    unread_count = (
        db.query(AlertEvent)
        .filter(AlertEvent.farmer_id == current_user.id, AlertEvent.status == "active")
        .count()
    )
    return {
        "unread_count": unread_count,
        "notifications": [
            {
                **_serialize_job(j),
                "alert": _serialize_alert(alerts_map[j.alert_id]) if j.alert_id in alerts_map else None,
            }
            for j in jobs
        ],
    }


@notifications_router.get("/notifications/{job_id}")
def get_notification_detail(
    job_id: UUID,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    job = (
        db.query(NotificationJob)
        .filter(NotificationJob.id == job_id, NotificationJob.recipient_user_id == current_user.id)
        .first()
    )
    if not job:
        raise HTTPException(status_code=404, detail="Notification not found")
    events = (
        db.query(NotificationDeliveryEvent)
        .filter(NotificationDeliveryEvent.notification_job_id == job.id)
        .order_by(desc(NotificationDeliveryEvent.event_timestamp))
        .all()
    )
    return {
        **_serialize_job(job),
        "delivery_events": [
            {
                "id": str(e.id),
                "provider": e.provider,
                "provider_status": e.provider_status,
                "event_timestamp": e.event_timestamp.isoformat() if e.event_timestamp else None,
                "callback_verified": e.callback_verified,
                "error_info": e.error_info,
            }
            for e in events
        ],
    }


@notifications_router.post("/notifications/{job_id}/acknowledge")
def acknowledge_notification(
    job_id: UUID,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    job = (
        db.query(NotificationJob)
        .filter(NotificationJob.id == job_id, NotificationJob.recipient_user_id == current_user.id)
        .first()
    )
    if not job:
        raise HTTPException(status_code=404, detail="Notification not found")
    alert = db.query(AlertEvent).filter(AlertEvent.id == job.alert_id).first()
    if alert and alert.status == "active":
        alert.status = "acknowledged"
        alert.acknowledged_at = datetime.now(timezone.utc)
        alert.acknowledged_by = current_user.id
        db.add(
            NotificationAuditLog(
                actor_user_id=current_user.id,
                target_user_id=alert.farmer_id,
                field_id=alert.field_id,
                alert_id=alert.id,
                notification_job_id=job.id,
                action="alert_acknowledged",
                details_json={"via": "notification_id"},
            )
        )
        db.commit()
    return {"status": "acknowledged", "alert_id": str(job.alert_id)}


@notifications_router.post("/notifications/{job_id}/retry")
def manual_retry_notification(
    job_id: UUID,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    job = db.query(NotificationJob).filter(NotificationJob.id == job_id).with_for_update().first()
    if not job:
        raise HTTPException(status_code=404, detail="Notification job not found")
    if job.recipient_user_id != current_user.id and current_user.role != "admin":
        alert = db.get(AlertEvent, job.alert_id)
        assigned = alert and current_user.role == "supervisor" and db.query(SupervisorAssignment.id).filter(
            SupervisorAssignment.supervisor_user_id == current_user.id,
            SupervisorAssignment.farmer_user_id == alert.farmer_id,
            SupervisorAssignment.active.is_(True),
            or_(SupervisorAssignment.field_id.is_(None), SupervisorAssignment.field_id == alert.field_id),
        ).first()
        if not assigned:
            raise HTTPException(status_code=404, detail="Notification job not found")
    if job.event_type == NOTIFICATION_TEST_EVENT:
        raise HTTPException(status_code=400, detail="Request a new test in Settings when the cooldown ends.")
    if job.channel == "sms" and (job.template_id == "twilio_manual_test" or job.provider_message_id):
        raise HTTPException(status_code=400, detail="An SMS already submitted to Twilio cannot be retried here")
    if job.status not in {"failed", "dead_letter", "retrying"}:
        raise HTTPException(status_code=400, detail=f"Cannot manually retry job in status '{job.status}'")

    job.status = "queued"
    job.next_attempt_at = datetime.now(timezone.utc)
    job.failed_at = None
    db.add(
        NotificationAuditLog(
            actor_user_id=current_user.id,
            target_user_id=job.recipient_user_id,
            alert_id=job.alert_id,
            notification_job_id=job.id,
            action="manual_retry",
            details_json={"channel": job.channel},
        )
    )
    db.commit()
    return _serialize_job(job)


# --- Field Alert Configuration ---
@notifications_router.get("/fields/{field_id}/alert-config")
def get_field_alert_config(
    field_id: int,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    configs = ensure_field_alert_configs(db, f)
    defaults_map = {d["alert_type"]: d for d in default_alert_configs_for_field(f, db=db)}
    out_configs = []
    for c in configs:
        d = defaults_map.get(c.alert_type, {})
        is_override = (
            c.threshold_min != d.get("threshold_min")
            or c.threshold_max != d.get("threshold_max")
            or getattr(c, "drought_warning_level", None) != d.get("drought_warning_level")
            or getattr(c, "drought_critical_level", None) != d.get("drought_critical_level")
            or getattr(c, "prediction_horizon_hours", 24) != d.get("prediction_horizon_hours", 24)
            or c.enabled != d.get("enabled", True)
        )
        out_configs.append(
            {
                "id": str(c.id),
                "alert_type": c.alert_type,
                "enabled": c.enabled,
                "threshold_min": c.threshold_min,
                "threshold_max": c.threshold_max,
                "drought_warning_level": getattr(c, "drought_warning_level", None),
                "drought_critical_level": getattr(c, "drought_critical_level", None),
                "prediction_horizon_hours": getattr(c, "prediction_horizon_hours", 24),
                "threshold_unit": c.threshold_unit,
                "severity": c.severity,
                "confidence_min": c.confidence_min,
                "cooldown_minutes": c.cooldown_minutes,
                "hysteresis": c.hysteresis,
                "crop_cycle_id": str(c.crop_cycle_id) if getattr(c, "crop_cycle_id", None) else None,
                "is_override": is_override,
                "default_values": {
                    "threshold_min": d.get("threshold_min"),
                    "threshold_max": d.get("threshold_max"),
                    "drought_warning_level": d.get("drought_warning_level"),
                    "drought_critical_level": d.get("drought_critical_level"),
                    "prediction_horizon_hours": d.get("prediction_horizon_hours", 24),
                },
                "updated_at": c.updated_at.isoformat() if c.updated_at else None,
                "version": c.version,
            }
        )
    return {
        "field_id": f.id,
        "field_name": f.field_name,
        "crop_type": f.crop_type,
        "growth_stage": f.growth_stage,
        "configs": out_configs,
    }


class AlertConfigItemBody(BaseModel):
    alert_type: str
    enabled: bool = True
    threshold_min: Optional[float] = None
    threshold_max: Optional[float] = None
    drought_warning_level: Optional[float] = None
    drought_critical_level: Optional[float] = None
    prediction_horizon_hours: int = 24
    threshold_unit: str = "%"
    severity: str = "warning"
    confidence_min: float = 0.65
    cooldown_minutes: int = 180
    hysteresis: float = 2.0


class AlertConfigUpdateBody(BaseModel):
    restore_defaults: bool = False
    configs: list[AlertConfigItemBody] = PydanticField(default_factory=list)


@notifications_router.put("/fields/{field_id}/alert-config")
def update_field_alert_config(
    field_id: int,
    payload: AlertConfigUpdateBody,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    _check_rate_limit(f"alert_cfg:{current_user.id}", max_calls=30)
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")

    ensure_field_alert_configs(db, f)
    items = default_alert_configs_for_field(f) if payload.restore_defaults else [c.model_dump() for c in payload.configs]

    for item in items:
        try:
            validate_alert_config_payload(item)
        except ValueError as exc:
            raise HTTPException(status_code=400, detail=str(exc))

        cfg = (
            db.query(FieldAlertConfig)
            .filter(FieldAlertConfig.field_id == f.id, FieldAlertConfig.alert_type == item["alert_type"])
            .first()
        )
        if cfg:
            cfg.enabled = item["enabled"]
            cfg.threshold_min = item.get("threshold_min")
            cfg.threshold_max = item.get("threshold_max")
            cfg.drought_warning_level = item.get("drought_warning_level")
            cfg.drought_critical_level = item.get("drought_critical_level")
            cfg.prediction_horizon_hours = int(item.get("prediction_horizon_hours", 24))
            cfg.threshold_unit = item["threshold_unit"]
            cfg.severity = item["severity"]
            cfg.confidence_min = item["confidence_min"]
            cfg.cooldown_minutes = item["cooldown_minutes"]
            cfg.hysteresis = item["hysteresis"]
            cfg.updated_by = current_user.id
            cfg.version += 1
        else:
            db.add(
                FieldAlertConfig(
                    field_id=f.id,
                    farmer_id=f.user_id,
                    updated_by=current_user.id,
                    **item,
                )
            )

    db.add(
        NotificationAuditLog(
            actor_user_id=current_user.id,
            target_user_id=f.user_id,
            field_id=f.id,
            action="thresholds_restored_defaults" if payload.restore_defaults else "thresholds_updated",
            details_json={"alert_types": [i["alert_type"] for i in items]},
        )
    )
    db.commit()
    return get_field_alert_config(field_id=field_id, db=db, current_user=current_user)


@notifications_router.post("/fields/{field_id}/alerts/evaluate")
async def evaluate_field_alerts_endpoint(
    field_id: int,
    refresh_ml: bool = Query(True),
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    if refresh_ml:
        try:
            await generate_and_persist_field_prediction(db, f)
        except Exception:
            pass
    return evaluate_field_alerts(
        db,
        f,
        on_alert_created=route_alert_to_jobs,
        on_alert_resolved=route_alert_resolution_to_jobs,
    )


@notifications_router.post("/alerts/evaluate-farm")
async def evaluate_farm_alerts_endpoint(
    refresh_ml: bool = Query(True),
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    if refresh_ml:
        fields = db.query(Field).filter(Field.user_id == current_user.id).all()
        for f in fields:
            try:
                await generate_and_persist_field_prediction(db, f)
            except Exception:
                pass
    return evaluate_farm_alerts(
        db,
        current_user.id,
        on_alert_created=route_alert_to_jobs,
        on_alert_resolved=route_alert_resolution_to_jobs,
    )


@notifications_router.get("/fields/{field_id}/alerts")
def list_field_alerts(
    field_id: int,
    status_filter: Optional[str] = Query(None, alias="status"),
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    q = db.query(AlertEvent).filter(AlertEvent.field_id == f.id)
    if status_filter:
        q = q.filter(AlertEvent.status == status_filter)
    rows = q.order_by(desc(AlertEvent.created_at)).limit(100).all()
    return [_serialize_alert(a, f.field_name) for a in rows]


# --- Farm-Wide Alerts ---
@notifications_router.get("/alerts")
def list_alerts(
    field_id: Optional[int] = Query(None),
    severity: Optional[str] = Query(None),
    category: Optional[str] = Query(None),
    status_filter: Optional[str] = Query(None, alias="status"),
    from_date: Optional[str] = Query(None),
    to_date: Optional[str] = Query(None),
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    fields = {f.id: f.field_name for f in db.query(Field).filter(Field.user_id == current_user.id).all()}
    q = db.query(AlertEvent).filter(AlertEvent.farmer_id == current_user.id)
    if field_id is not None:
        q = q.filter(AlertEvent.field_id == field_id)
    if severity:
        q = q.filter(AlertEvent.severity == severity)
    if category:
        matching_types = [k for k, v in _ALERT_CATEGORY_MAP.items() if v == category]
        if matching_types:
            q = q.filter(AlertEvent.alert_type.in_(matching_types))
    if status_filter:
        q = q.filter(AlertEvent.status == status_filter)
    if from_date:
        q = q.filter(AlertEvent.created_at >= datetime.fromisoformat(from_date))
    if to_date:
        q = q.filter(AlertEvent.created_at <= datetime.fromisoformat(to_date))
    rows = q.order_by(desc(AlertEvent.created_at)).limit(150).all()
    return [_serialize_alert(a, fields.get(a.field_id, "")) for a in rows]


@notifications_router.get("/alerts/{alert_id}")
def get_alert_detail(
    alert_id: UUID,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    a = db.query(AlertEvent).filter(AlertEvent.id == alert_id).first()
    if not a:
        raise HTTPException(status_code=404, detail="Alert not found")
    owner = a.farmer_id == current_user.id
    if not owner and current_user.role != "admin" and (
        current_user.role != "supervisor"
        or not assigned_fields(db, current_user.id).filter(Field.id == a.field_id).first()
    ):
        raise HTTPException(status_code=404, detail="Alert not found")
    f = db.get(Field, a.field_id)
    jobs_query = db.query(NotificationJob).filter(NotificationJob.alert_id == a.id)
    if not owner and current_user.role != "admin":
        jobs_query = jobs_query.filter(NotificationJob.recipient_user_id == current_user.id)
    jobs = jobs_query.all()
    return {
        **_serialize_alert(a, f.field_name if f else ""),
        "notification_jobs": [_serialize_job(j) for j in jobs],
    }


@notifications_router.post("/alerts/{alert_id}/acknowledge")
def acknowledge_alert(
    alert_id: UUID,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    a = db.query(AlertEvent).filter(AlertEvent.id == alert_id, AlertEvent.farmer_id == current_user.id).first()
    if not a:
        raise HTTPException(status_code=404, detail="Alert not found")
    if a.status == "active":
        a.status = "acknowledged"
        a.acknowledged_at = datetime.now(timezone.utc)
        a.acknowledged_by = current_user.id
        db.add(
            NotificationAuditLog(
                actor_user_id=current_user.id,
                target_user_id=a.farmer_id,
                field_id=a.field_id,
                alert_id=a.id,
                action="alert_acknowledged",
                details_json={},
            )
        )
        db.commit()
    return _serialize_alert(a)


@notifications_router.post("/alerts/{alert_id}/resolve")
def resolve_alert(
    alert_id: UUID,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    a = db.query(AlertEvent).filter(AlertEvent.id == alert_id, AlertEvent.farmer_id == current_user.id).first()
    if not a:
        raise HTTPException(status_code=404, detail="Alert not found")
    db.query(Field.id).filter(Field.id == a.field_id).with_for_update().one()
    db.refresh(a, with_for_update=True)
    if a.status == "resolved":
        return _serialize_alert(a)
    a.status = "resolved"
    a.resolved_at = datetime.now(timezone.utc)
    route_alert_resolution_to_jobs(db, a, now=a.resolved_at)
    db.add(
        NotificationAuditLog(
            actor_user_id=current_user.id,
            target_user_id=a.farmer_id,
            field_id=a.field_id,
            alert_id=a.id,
            action="alert_resolved_manual",
            details_json={},
        )
    )
    db.commit()
    return _serialize_alert(a)


# --- Supervisor Scope & Summary ---
@notifications_router.get("/supervisor/weekly-reports/{job_id}")
def download_supervisor_weekly_report(
    job_id: UUID,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    job = db.query(NotificationJob).filter_by(
        id=job_id, recipient_user_id=current_user.id, event_type="weekly_report",
    ).first()
    if job is None or current_user.role not in {"supervisor", "admin"}:
        raise HTTPException(status_code=404, detail="Weekly report not found")
    field_ids = set(job.payload_json["field_ids"])
    allowed = assigned_fields(db, current_user.id).filter(Field.id.in_(field_ids)).all()
    if {field.id for field in allowed} != field_ids:
        raise HTTPException(status_code=404, detail="Weekly report not found")
    return Response(
        weekly_report_csv(job), media_type="text/csv",
        headers={"Content-Disposition": 'attachment; filename="verdant-weekly-report.csv"', "Cache-Control": "no-store"},
    )


@notifications_router.get("/supervisor/notification-summary")
def supervisor_notification_summary(
    field_id: int | None = Query(None),
    schedule_id: int | None = Query(None, ge=1),
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    assignments = (
        db.query(SupervisorAssignment)
        .filter(SupervisorAssignment.supervisor_user_id == current_user.id, SupervisorAssignment.active == True)  # noqa: E712
        .all()
    )
    if current_user.role not in {"supervisor", "admin"}:
        raise HTTPException(status_code=403, detail="Supervisor authorization required")

    farmer_ids = {a.farmer_user_id for a in assignments}
    query = db.query(AlertEvent)
    if current_user.role != "admin" or assignments:
        visible_fields = assigned_fields(db, current_user.id)
        if field_id is not None and not visible_fields.filter(Field.id == field_id).first():
            raise HTTPException(status_code=404, detail="Assigned field not found")
        query = query.filter(AlertEvent.field_id.in_(visible_fields.with_entities(Field.id).statement))
    if field_id is not None:
        query = query.filter(AlertEvent.field_id == field_id)
    plan = None
    if field_id is not None and schedule_id is not None:
        field = db.get(Field, field_id)
        schedule = db.query(IrrigationSchedule).filter_by(
            id=schedule_id, field_id=field_id,
            user_id=field.user_id if field else None,
        ).first()
        if schedule and field:
            plan = {"field_name": field.field_name, "facts": schedule_facts(schedule), "reason": schedule.reason}
    alerts = query.order_by(desc(AlertEvent.created_at)).limit(100).all()

    field_ids = {a.field_id for a in alerts}
    fields_map = {f.id: f.field_name for f in db.query(Field).filter(Field.id.in_(field_ids)).all()} if field_ids else {}
    jobs = db.query(NotificationJob).filter(NotificationJob.recipient_user_id == current_user.id).all()

    return {
        "irrigation_plan": plan,
        "assigned_farmers": len(farmer_ids),
        "total_alerts": len(alerts),
        "critical_unresolved": sum(1 for a in alerts if a.severity == "critical" and a.status != "resolved"),
        "active_unresolved": sum(1 for a in alerts if a.status != "resolved"),
        "alerts": [_serialize_alert(a, fields_map.get(a.field_id, "")) for a in alerts],
        "delivery_summary": {
            "total_jobs": len(jobs),
            "delivered": sum(1 for j in jobs if j.status == "delivered"),
            "submitted": sum(1 for j in jobs if j.status == "submitted"),
            "failed": sum(1 for j in jobs if j.status in {"failed", "dead_letter"}),
            "retrying": sum(1 for j in jobs if j.status == "retrying"),
        },
    }


# --- Observability & Queue Health ---
def compute_notification_health(db: Session) -> dict[str, Any]:
    now = datetime.now(timezone.utc)
    queued_count = db.query(NotificationJob).filter(NotificationJob.status == "queued").count()
    retrying_count = db.query(NotificationJob).filter(NotificationJob.status == "retrying").count()
    delivered_count = db.query(NotificationJob).filter(NotificationJob.status == "delivered").count()
    submitted_count = db.query(NotificationJob).filter(NotificationJob.status == "submitted").count()
    failed_count = db.query(NotificationJob).filter(NotificationJob.status == "failed").count()
    dead_letter_count = db.query(NotificationJob).filter(NotificationJob.status == "dead_letter").count()

    oldest = (
        db.query(NotificationJob)
        .filter(NotificationJob.status.in_(["queued", "retrying"]))
        .order_by(NotificationJob.created_at.asc())
        .first()
    )
    oldest_age_sec = (
        round((now - (oldest.created_at if oldest.created_at.tzinfo else oldest.created_at.replace(tzinfo=timezone.utc))).total_seconds(), 1)
        if oldest and oldest.created_at
        else 0.0
    )

    invalid_push_subs = db.query(PushSubscription).filter(PushSubscription.active == False).count()  # noqa: E712
    twilio_errors = (
        db.query(NotificationJob)
        .filter(NotificationJob.channel == "sms", NotificationJob.status.in_(["failed", "dead_letter", "retrying"]))
        .count()
    )
    sendgrid_bounces = (
        db.query(NotificationDeliveryEvent)
        .filter(NotificationDeliveryEvent.provider == "sendgrid", NotificationDeliveryEvent.provider_status.in_(["bounce", "blocked", "dropped", "spamreport"]))
        .count()
    )

    by_provider = {}
    for channel, provider in [("push", "webpush"), ("sms", "twilio"), ("telegram", "telegram"), ("email", "sendgrid"), ("email", "resend")]:
        query = db.query(NotificationJob).filter(NotificationJob.channel == channel)
        if channel == "email":
            query = query.filter(NotificationJob.provider_name == provider)
        total = query.count()
        successful = query.filter(NotificationJob.status.in_(["delivered", "submitted"])).count()
        by_provider[provider] = {
            "total": total,
            "successful": successful,
            "success_rate": round(successful / total, 3) if total else 1.0,
        }

    # Average delivery latency (seconds) for sent jobs
    sent_jobs = db.query(NotificationJob).filter(NotificationJob.sent_at.isnot(None)).order_by(desc(NotificationJob.sent_at)).limit(100).all()
    latencies = [
        (j.sent_at - j.created_at).total_seconds()
        for j in sent_jobs
        if j.sent_at and j.created_at
    ]
    avg_latency_sec = round(sum(latencies) / len(latencies), 2) if latencies else 0.0

    alert_counts = dict(db.query(AlertEvent.severity, func.count(AlertEvent.id)).group_by(AlertEvent.severity).all())

    return {
        "worker_enabled": settings.NOTIFICATION_WORKER_ENABLED,
        "queue_depth": queued_count + retrying_count,
        "jobs_queued": queued_count,
        "jobs_retrying": retrying_count,
        "jobs_awaiting_reconciliation": db.query(NotificationJob).filter(NotificationJob.status == "reconcile").count(),
        "jobs_delivered": delivered_count,
        "jobs_submitted": submitted_count,
        "jobs_failed": failed_count,
        "dead_letter_count": dead_letter_count,
        "oldest_pending_age_seconds": oldest_age_sec,
        "avg_delivery_latency_seconds": avg_latency_sec,
        "invalid_push_subscriptions": invalid_push_subs,
        "twilio_errors": twilio_errors,
        "sendgrid_bounces_blocks": sendgrid_bounces,
        "provider_stats": by_provider,
        "alerts_by_severity": alert_counts,
        "providers_configured": {
            "webpush": bool(settings.VAPID_PUBLIC_KEY and settings.VAPID_PRIVATE_KEY),
            "twilio": bool(settings.TWILIO_ACCOUNT_SID and settings.TWILIO_AUTH_TOKEN),
            "sendgrid": SendGridEmailProvider().health_check()["configured"],
            "resend": ResendEmailProvider().health_check()["configured"],
        },
        "sendgrid_validation": SendGridEmailProvider().health_check(),
        "resend_validation": ResendEmailProvider().health_check(),
        "email_failover": {
            "primary_provider": settings.EMAIL_PRIMARY_PROVIDER,
            "fallback_provider": settings.EMAIL_FALLBACK_PROVIDER,
            "failover_enabled": settings.EMAIL_FAILOVER_ENABLED,
        },
    }


@notifications_router.get("/ops/notification-health")
def ops_notification_health(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    return compute_notification_health(db)


# --- Provider Webhooks (Twilio & SendGrid) ---
@webhooks_router.post("/webhooks/twilio/status")
async def twilio_status_webhook(
    request: Request,
    job_id: Optional[UUID] = Query(None),
    x_twilio_signature: Optional[str] = Header(None, alias="X-Twilio-Signature"),
    db: Session = Depends(get_db),
):
    form = await request.form()
    params = {k: str(v) for k, v in form.items()}
    if not settings.TWILIO_AUTH_TOKEN or not settings.TWILIO_STATUS_CALLBACK_URL:
        raise HTTPException(status_code=503, detail="Twilio webhook verification is not configured")
    url = settings.TWILIO_STATUS_CALLBACK_URL or str(request.url)
    if job_id and settings.TWILIO_STATUS_CALLBACK_URL:
        url = twilio_status_callback_url(job_id)
    verified = verify_twilio_signature(url, form, x_twilio_signature or "")
    if not verified:
        raise HTTPException(status_code=403, detail="Invalid Twilio webhook signature")

    msg_sid = params.get("MessageSid") or params.get("SmsSid") or ""
    msg_status = (params.get("MessageStatus") or params.get("SmsStatus") or "unknown").lower()
    event_id = f"{msg_sid}:{msg_status}"
    if params.get("AccountSid") and params["AccountSid"] != settings.TWILIO_ACCOUNT_SID:
        raise HTTPException(status_code=403, detail="Unexpected Twilio account")
    if not msg_sid or len(msg_sid) > 34:
        raise HTTPException(status_code=400, detail="Missing MessageSid")

    existing = (
        db.query(NotificationDeliveryEvent)
        .filter(
            NotificationDeliveryEvent.provider == "twilio",
            NotificationDeliveryEvent.provider_event_id == event_id,
        )
        .first()
    )
    if existing:
        return {"status": "duplicate_ignored", "event_id": event_id}

    sms_jobs = db.query(NotificationJob).filter(NotificationJob.channel == "sms")
    if job_id:
        job = sms_jobs.filter(
            NotificationJob.id == job_id,
            or_(NotificationJob.provider_message_id == "", NotificationJob.provider_message_id == msg_sid),
            NotificationJob.status.in_(("processing", "reconcile", "submitted", "delivered", "failed")),
        ).with_for_update().first()
    else:
        job = sms_jobs.filter(NotificationJob.provider_message_id == msg_sid).with_for_update().first()
    ranks = {"accepted": 0, "scheduled": 0, "queued": 1, "sending": 2, "sent": 3,
             "failed": 4, "undelivered": 4, "canceled": 4, "delivered": 5}
    if msg_status not in ranks:
        return {"status": "ignored"}
    now = datetime.now(timezone.utc)
    if job and ranks[msg_status] > ranks.get(job.provider_status, -1):
        job.provider_message_id = msg_sid
        job.submission_status = "accepted"
        if job.status in {"processing", "reconcile"}:
            job.status = "submitted"
            job.delivery_status = "accepted"
            job.sent_at = now
            job.locked_at = None
            job.locked_by = ""
            job.last_error = ""
        job.provider_status = msg_status
        job.delivery_status = msg_status
        if msg_status == "delivered":
            job.status = "delivered"
            job.delivery_status = "delivered"
            job.delivered_at = now
        elif msg_status in {"failed", "undelivered", "canceled"}:
            job.status = "failed"
            job.delivery_status = msg_status
            job.failed_at = now
            job.last_error = params.get("ErrorCode") or msg_status

    db.add(
        NotificationDeliveryEvent(
            notification_job_id=job.id if job else None,
            provider="twilio",
            provider_event_id=event_id,
            provider_status=msg_status,
            event_timestamp=now,
            error_info=str(params.get("ErrorCode", "")),
            callback_verified=verified,
            raw_payload_json={"MessageSid": msg_sid, "MessageStatus": msg_status, "ErrorCode": params.get("ErrorCode", "")},
        )
    )
    try:
        db.commit()
    except IntegrityError:
        db.rollback()
        if db.query(NotificationDeliveryEvent.id).filter_by(provider="twilio", provider_event_id=event_id).first():
            return {"status": "duplicate_ignored", "event_id": event_id}
        raise
    return {"status": "processed", "event_id": event_id, "verified": verified}


async def _process_email_webhook(request: Request, db: Session, provider: EmailProvider) -> dict:
    headers = {key.lower(): value for key, value in request.headers.items()}
    raw_body = await request.body()
    if not provider.verify_webhook(raw_body, headers):
        raise HTTPException(status_code=403, detail=f"Invalid {provider.name} webhook signature")
    try:
        payload = await request.json()
    except ValueError:
        raise HTTPException(status_code=400, detail="Expected a valid JSON webhook")
    if provider.name == "sendgrid" and not isinstance(payload, list):
        raise HTTPException(status_code=400, detail="Expected JSON array of SendGrid events")

    processed = duplicates = 0
    now = datetime.now(timezone.utc)
    terminal = {"delivered", "bounced", "failed", "suppressed"}
    for ev in provider.parse_webhook_events(payload, headers):
        if not ev.provider_event_id or len(ev.provider_event_id) > 180:
            continue
        query = db.query(NotificationJob).filter(NotificationJob.channel == "email")
        job = None
        if ev.logical_notification_id:
            try:
                logical_id = UUID(ev.logical_notification_id)
            except ValueError:
                logical_id = None
            if logical_id:
                job = query.filter(NotificationJob.id == logical_id).with_for_update().first()
        if job is None and ev.provider_message_id:
            job = query.filter(NotificationJob.provider_name == provider.name,
                               NotificationJob.provider_message_id == ev.provider_message_id).with_for_update().first()
        try:
            occurred = datetime.fromisoformat(ev.timestamp_iso) if ev.timestamp_iso else now
            if occurred.tzinfo is None:
                occurred = occurred.replace(tzinfo=timezone.utc)
        except ValueError:
            occurred = now
        try:
            with db.begin_nested():
                db.add(NotificationDeliveryEvent(
                    notification_job_id=job.id if job else None, provider=provider.name,
                    provider_event_id=ev.provider_event_id, provider_status=ev.event_type[:48],
                    event_timestamp=occurred, error_info=ev.reason[:300], callback_verified=True,
                    raw_payload_json=ev.raw_payload,
                ))
                db.flush()
        except IntegrityError:
            duplicates += 1
            continue
        processed += 1
        if job is None:
            continue
        attempt = db.query(NotificationProviderAttempt).filter(
            NotificationProviderAttempt.notification_job_id == job.id,
            NotificationProviderAttempt.provider_name == provider.name,
        ).order_by(NotificationProviderAttempt.attempt_number.desc()).first()
        matches_current = (
            job.provider_name in {"", provider.name}
            and (not job.provider_message_id or not ev.provider_message_id or job.provider_message_id == ev.provider_message_id)
        )
        if attempt and (not attempt.provider_message_id or not ev.provider_message_id
                        or attempt.provider_message_id == ev.provider_message_id):
            if (ev.event_type in terminal | {"accepted", "deferred", "unsubscribe"}
                    and attempt.delivery_status not in terminal):
                attempt.delivery_status = ev.event_type
        if not matches_current:
            continue
        if ev.event_type in {"unsubscribe", "complained"}:
            prof = db.get(Profile, job.recipient_user_id)
            if prof and prof.email == job.destination:
                prof.email_consent = False
                prof.email_unsubscribed = True
        if job.status in terminal and ev.event_type != "complained":
            continue
        if ev.event_type not in terminal | {"accepted", "deferred", "unsubscribe", "complained"}:
            continue
        if ev.event_type == "accepted" and job.delivery_status == "deferred":
            continue
        job.provider_name = provider.name
        job.provider_status = ev.event_type
        job.provider_message_id = job.provider_message_id or ev.provider_message_id
        job.submission_status = "accepted"
        job.sent_at = job.sent_at or occurred
        job.locked_at = None
        job.locked_by = ""
        if ev.event_type == "delivered":
            job.status = job.delivery_status = "delivered"
            job.delivered_at = occurred
        elif ev.event_type in {"accepted", "deferred"}:
            job.status = "submitted"
            job.delivery_status = ev.event_type
        else:
            job.status = job.delivery_status = "suppressed" if ev.event_type in {"unsubscribe", "complained"} else ev.event_type
            job.failed_at = occurred
            job.last_error = ev.reason[:300] or ev.event_type
        if job.alert_id and job.event_type != "resolution_alerts" and ev.event_type == "delivered":
            alert = db.query(AlertEvent).filter_by(id=job.alert_id).with_for_update().populate_existing().first()
            if alert and alert.status == "resolved":
                db.flush()
                route_alert_resolution_to_jobs(db, alert, now=now)
    db.commit()
    return {"processed": processed, "duplicates": duplicates, "verified": True}


@webhooks_router.post("/webhooks/sendgrid/events")
async def sendgrid_events_webhook(request: Request, db: Session = Depends(get_db)):
    if not settings.sendgrid_webhook_key:
        raise HTTPException(status_code=503, detail="SendGrid webhook verification key is not configured")
    return await _process_email_webhook(request, db, SendGridEmailProvider())


@webhooks_router.post("/webhooks/resend/events")
async def resend_events_webhook(request: Request, db: Session = Depends(get_db)):
    if not settings.RESEND_WEBHOOK_SECRET.strip():
        raise HTTPException(status_code=503, detail="Resend webhook secret is not configured")
    return await _process_email_webhook(request, db, ResendEmailProvider())
