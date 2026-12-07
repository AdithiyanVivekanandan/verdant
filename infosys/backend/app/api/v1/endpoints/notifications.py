"""Verdant M3 Multi-Channel Alert & Notification Endpoints + Webhooks + Observability."""

from __future__ import annotations

import time
from collections import defaultdict
from datetime import datetime, timezone
from typing import Any, Optional
from uuid import UUID

from fastapi import APIRouter, Depends, Header, HTTPException, Query, Request, status
from pydantic import BaseModel, Field as PydanticField
from sqlalchemy import desc, func
from sqlalchemy.orm import Session

from app.api.deps import get_current_user
from app.core.config import settings
from app.core.database import get_db
from app.models import (
    AlertEvent,
    Field,
    FieldAlertConfig,
    NotificationAuditLog,
    NotificationDeliveryEvent,
    NotificationJob,
    NotificationPreference,
    Profile,
    PushSubscription,
    SupervisorAssignment,
)
from app.services.alert_engine import (
    default_alert_configs_for_field,
    ensure_field_alert_configs,
    evaluate_field_alerts,
    validate_alert_config_payload,
)
from app.services.notification_orchestrator import route_alert_to_jobs
from app.services.providers import (
    normalize_phone_e164,
    verify_sendgrid_signature,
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


def _serialize_alert(a: AlertEvent, field_name: str = "") -> dict[str, Any]:
    return {
        "id": str(a.id),
        "farmer_id": str(a.farmer_id),
        "field_id": a.field_id,
        "field_name": field_name,
        "alert_type": a.alert_type,
        "severity": a.severity,
        "title": a.title,
        "description": a.description,
        "observed_value": a.observed_value,
        "threshold_value": a.threshold_value,
        "unit": a.unit,
        "prediction_horizon": a.prediction_horizon,
        "confidence": a.confidence,
        "source": a.source,
        "model_version": a.model_version,
        "evidence": a.evidence_json,
        "status": a.status,
        "created_at": a.created_at.isoformat() if a.created_at else None,
        "acknowledged_at": a.acknowledged_at.isoformat() if a.acknowledged_at else None,
        "resolved_at": a.resolved_at.isoformat() if a.resolved_at else None,
    }


def _serialize_job(j: NotificationJob) -> dict[str, Any]:
    return {
        "id": str(j.id),
        "alert_id": str(j.alert_id),
        "recipient_user_id": str(j.recipient_user_id),
        "channel": j.channel,
        "destination": "***" if j.channel == "push" else j.destination,
        "status": j.status,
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
        "phone_e164": current_user.phone_e164,
        "phone_verified": current_user.phone_verified,
        "sms_consent": current_user.sms_consent,
        "sms_opted_out": current_user.sms_opted_out_at is not None,
        "email": current_user.email,
        "email_unsubscribed": current_user.email_unsubscribed,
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
                current_user.phone_e164 = normalize_phone_e164(payload.phone_number)
                current_user.phone_verified = True
            except ValueError as exc:
                raise HTTPException(status_code=400, detail=str(exc))

    if payload.sms_consent is not None:
        current_user.sms_consent = payload.sms_consent
        current_user.sms_opted_out_at = None if payload.sms_consent else datetime.now(timezone.utc)

    if payload.email_unsubscribed is not None:
        current_user.email_unsubscribed = payload.email_unsubscribed

    for item in payload.preferences:
        if item.channel not in {"push", "sms", "email"}:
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
            details_json={"channels": [p.channel for p in payload.preferences], "sms_consent": current_user.sms_consent},
        )
    )
    db.commit()
    return get_notification_preferences(db=db, current_user=current_user)


@notifications_router.get("/notifications/push/vapid-public-key")
def get_vapid_public_key(current_user: Profile = Depends(get_current_user)):
    return {"public_key": settings.VAPID_PUBLIC_KEY, "configured": bool(settings.VAPID_PUBLIC_KEY)}


class PushSubscribeBody(BaseModel):
    endpoint: str
    keys: dict[str, str]
    expiration_time: Optional[int] = None
    device_label: str = ""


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
    if not payload.endpoint.startswith("https://") and settings.APP_ENV == "production":
        raise HTTPException(status_code=400, detail="Push endpoint must use HTTPS in production")
    if not payload.endpoint or not p256dh or not auth:
        raise HTTPException(status_code=400, detail="Missing endpoint, p256dh, or auth key")

    ua = (request.headers.get("user-agent") or "")[:255]
    existing = (
        db.query(PushSubscription)
        .filter(PushSubscription.user_id == current_user.id, PushSubscription.endpoint == payload.endpoint)
        .first()
    )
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
    subscription_id: Optional[str] = Query(None),
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    q = db.query(PushSubscription).filter(PushSubscription.user_id == current_user.id)
    if subscription_id:
        q = q.filter(PushSubscription.id == UUID(subscription_id))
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
    job = db.query(NotificationJob).filter(NotificationJob.id == job_id).first()
    if not job:
        raise HTTPException(status_code=404, detail="Notification job not found")
    if job.recipient_user_id != current_user.id and current_user.role not in {"supervisor", "admin"}:
        raise HTTPException(status_code=403, detail="Not authorized to retry this notification")
    if job.status not in {"failed", "dead_letter", "retrying"}:
        raise HTTPException(status_code=400, detail=f"Cannot manually retry job in status '{job.status}'")

    job.status = "queued"
    job.attempt_count = 0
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
    return {
        "field_id": f.id,
        "field_name": f.field_name,
        "crop_type": f.crop_type,
        "configs": [
            {
                "id": str(c.id),
                "alert_type": c.alert_type,
                "enabled": c.enabled,
                "threshold_min": c.threshold_min,
                "threshold_max": c.threshold_max,
                "threshold_unit": c.threshold_unit,
                "severity": c.severity,
                "confidence_min": c.confidence_min,
                "cooldown_minutes": c.cooldown_minutes,
                "hysteresis": c.hysteresis,
                "updated_at": c.updated_at.isoformat() if c.updated_at else None,
                "version": c.version,
            }
            for c in configs
        ],
    }


class AlertConfigItemBody(BaseModel):
    alert_type: str
    enabled: bool = True
    threshold_min: Optional[float] = None
    threshold_max: Optional[float] = None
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
def evaluate_field_alerts_endpoint(
    field_id: int,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")
    return evaluate_field_alerts(db, f, on_alert_created=route_alert_to_jobs)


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
    if a.farmer_id != current_user.id and current_user.role not in {"supervisor", "admin"}:
        raise HTTPException(status_code=403, detail="Not authorized")
    f = db.query(Field).filter(Field.id == a.field_id).first()
    jobs = db.query(NotificationJob).filter(NotificationJob.alert_id == a.id).all()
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
    a.status = "resolved"
    a.resolved_at = datetime.now(timezone.utc)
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
@notifications_router.get("/supervisor/notification-summary")
def supervisor_notification_summary(
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    assignments = (
        db.query(SupervisorAssignment)
        .filter(SupervisorAssignment.supervisor_user_id == current_user.id, SupervisorAssignment.active == True)  # noqa: E712
        .all()
    )
    if current_user.role not in {"supervisor", "admin"} and not assignments:
        raise HTTPException(status_code=403, detail="Supervisor authorization required")

    farmer_ids = {a.farmer_user_id for a in assignments}
    scoped_field_ids = {a.field_id for a in assignments if a.field_id is not None}

    if current_user.role == "admin" and not assignments:
        alerts = db.query(AlertEvent).order_by(desc(AlertEvent.created_at)).limit(100).all()
    elif farmer_ids:
        q = db.query(AlertEvent).filter(AlertEvent.farmer_id.in_(farmer_ids))
        if scoped_field_ids and not any(a.field_id is None for a in assignments):
            q = q.filter(AlertEvent.field_id.in_(scoped_field_ids))
        alerts = q.order_by(desc(AlertEvent.created_at)).limit(100).all()
    else:
        alerts = []

    field_ids = {a.field_id for a in alerts}
    fields_map = {f.id: f.field_name for f in db.query(Field).filter(Field.id.in_(field_ids)).all()} if field_ids else {}
    alert_ids = {a.id for a in alerts}
    jobs = db.query(NotificationJob).filter(NotificationJob.alert_id.in_(alert_ids)).all() if alert_ids else []

    return {
        "assigned_farmers": len(farmer_ids),
        "total_alerts": len(alerts),
        "critical_unresolved": sum(1 for a in alerts if a.severity == "critical" and a.status != "resolved"),
        "active_unresolved": sum(1 for a in alerts if a.status != "resolved"),
        "alerts": [_serialize_alert(a, fields_map.get(a.field_id, "")) for a in alerts],
        "delivery_summary": {
            "total_jobs": len(jobs),
            "delivered": sum(1 for j in jobs if j.status in {"delivered", "submitted"}),
            "failed": sum(1 for j in jobs if j.status in {"failed", "dead_letter"}),
            "retrying": sum(1 for j in jobs if j.status == "retrying"),
        },
    }


# --- Observability & Queue Health ---
def compute_notification_health(db: Session) -> dict[str, Any]:
    now = datetime.now(timezone.utc)
    queued_count = db.query(NotificationJob).filter(NotificationJob.status == "queued").count()
    retrying_count = db.query(NotificationJob).filter(NotificationJob.status == "retrying").count()
    delivered_count = db.query(NotificationJob).filter(NotificationJob.status.in_(["delivered", "submitted"])).count()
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
    for ch, pname in [("push", "webpush"), ("sms", "twilio"), ("email", "sendgrid")]:
        tot = db.query(NotificationJob).filter(NotificationJob.channel == ch).count()
        ok = db.query(NotificationJob).filter(NotificationJob.channel == ch, NotificationJob.status.in_(["delivered", "submitted"])).count()
        by_provider[pname] = {
            "total": tot,
            "successful": ok,
            "success_rate": round(ok / tot, 3) if tot > 0 else 1.0,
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
        "jobs_delivered": delivered_count,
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
            "sendgrid": bool(settings.SENDGRID_API_KEY and settings.SENDGRID_FROM_EMAIL),
        },
    }


@notifications_router.get("/ops/notification-health")
def ops_notification_health(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    return compute_notification_health(db)


# --- Provider Webhooks (Twilio & SendGrid) ---
@webhooks_router.post("/webhooks/twilio/status")
async def twilio_status_webhook(
    request: Request,
    x_twilio_signature: Optional[str] = Header(None, alias="X-Twilio-Signature"),
    db: Session = Depends(get_db),
):
    form = await request.form()
    params = {k: str(v) for k, v in form.items()}
    verified = False
    if settings.TWILIO_AUTH_TOKEN:
        url = settings.TWILIO_STATUS_CALLBACK_URL or str(request.url)
        verified = verify_twilio_signature(url, params, x_twilio_signature or "")
        if not verified:
            raise HTTPException(status_code=403, detail="Invalid Twilio webhook signature")

    msg_sid = params.get("MessageSid") or params.get("SmsSid") or ""
    msg_status = (params.get("MessageStatus") or params.get("SmsStatus") or "unknown").lower()
    event_id = f"{msg_sid}:{msg_status}"
    if not msg_sid:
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

    job = db.query(NotificationJob).filter(NotificationJob.provider_message_id == msg_sid).first()
    now = datetime.now(timezone.utc)
    if job:
        job.provider_status = msg_status
        if msg_status == "delivered":
            job.status = "delivered"
            job.delivered_at = now
        elif msg_status in {"failed", "undelivered"}:
            job.status = "failed"
            job.failed_at = now
            job.last_error = params.get("ErrorMessage") or params.get("ErrorCode") or msg_status

    db.add(
        NotificationDeliveryEvent(
            notification_job_id=job.id if job else None,
            provider="twilio",
            provider_event_id=event_id,
            provider_status=msg_status,
            event_timestamp=now,
            error_info=str(params.get("ErrorCode", "")),
            callback_verified=verified,
            raw_payload_json=params,
        )
    )
    db.commit()
    return {"status": "processed", "event_id": event_id, "verified": verified}


@webhooks_router.post("/webhooks/sendgrid/events")
async def sendgrid_events_webhook(
    request: Request,
    x_sg_signature: Optional[str] = Header(None, alias="X-Twilio-Email-Event-Webhook-Signature"),
    x_sg_timestamp: Optional[str] = Header(None, alias="X-Twilio-Email-Event-Webhook-Timestamp"),
    db: Session = Depends(get_db),
):
    raw_body = await request.body()
    verified = False
    if settings.SENDGRID_EVENT_WEBHOOK_SECRET:
        verified = verify_sendgrid_signature(raw_body, x_sg_signature or "", x_sg_timestamp or "")
        if not verified:
            raise HTTPException(status_code=403, detail="Invalid SendGrid webhook signature")

    events = await request.json()
    if not isinstance(events, list):
        raise HTTPException(status_code=400, detail="Expected JSON array of SendGrid events")

    processed = 0
    duplicates = 0
    now = datetime.now(timezone.utc)

    for ev in events:
        sg_event_id = str(ev.get("sg_event_id") or "")
        ev_type = str(ev.get("event") or "unknown").lower()
        if not sg_event_id:
            continue

        dup = (
            db.query(NotificationDeliveryEvent)
            .filter(
                NotificationDeliveryEvent.provider == "sendgrid",
                NotificationDeliveryEvent.provider_event_id == sg_event_id,
            )
            .first()
        )
        if dup:
            duplicates += 1
            continue

        job = None
        job_id_str = ev.get("notification_job_id")
        if job_id_str:
            try:
                job = db.query(NotificationJob).filter(NotificationJob.id == UUID(str(job_id_str))).first()
            except Exception:
                job = None
        if job is None and ev.get("sg_message_id"):
            msg_prefix = str(ev["sg_message_id"]).split(".")[0]
            job = db.query(NotificationJob).filter(NotificationJob.provider_message_id.like(f"{msg_prefix}%")).first()

        if job:
            job.provider_status = ev_type
            if ev_type == "delivered":
                job.status = "delivered"
                job.delivered_at = now
            elif ev_type in {"bounce", "blocked", "dropped", "spamreport"}:
                job.status = "failed"
                job.failed_at = now
                job.last_error = str(ev.get("reason") or ev_type)[:300]
            elif ev_type == "unsubscribe":
                prof = db.query(Profile).filter(Profile.id == job.recipient_user_id).first()
                if prof:
                    prof.email_unsubscribed = True

        db.add(
            NotificationDeliveryEvent(
                notification_job_id=job.id if job else None,
                provider="sendgrid",
                provider_event_id=sg_event_id,
                provider_status=ev_type,
                event_timestamp=now,
                error_info=str(ev.get("reason") or ""),
                callback_verified=verified,
                raw_payload_json=ev,
            )
        )
        processed += 1

    db.commit()
    return {"processed": processed, "duplicates": duplicates, "verified": verified}
