"""Durable PostgreSQL-backed Notification Queue Worker with Retry, Backoff, Jitter & Crash Recovery."""

from __future__ import annotations

import asyncio
import random
import uuid
from datetime import datetime, timedelta, timezone
from typing import Callable, Optional

from sqlalchemy.orm import Session

from app.core.config import settings
from app.core.database import SessionLocal
from app.models import (
    AlertEvent,
    NotificationAuditLog,
    NotificationJob,
    Profile,
    PushSubscription,
)
from app.services.providers import (
    ProviderSendResult,
    send_sendgrid_email,
    send_twilio_sms,
    send_web_push,
)


def compute_backoff_seconds(attempt_count: int) -> int:
    base = max(1, settings.NOTIFICATION_RETRY_BASE_SECONDS)
    cap = max(base, settings.NOTIFICATION_RETRY_MAX_SECONDS)
    exp = min(cap, base * (2 ** max(0, attempt_count - 1)))
    jitter = random.randint(0, min(15, max(1, exp // 4)))
    return min(cap, exp + jitter)


def recover_abandoned_jobs(db: Session, *, stale_minutes: int = 5, now: Optional[datetime] = None) -> int:
    """Reset jobs stuck in 'processing' (e.g. after worker crash) back to 'retrying'."""
    now = now or datetime.now(timezone.utc)
    cutoff = now - timedelta(minutes=stale_minutes)
    stuck = (
        db.query(NotificationJob)
        .filter(NotificationJob.status == "processing", NotificationJob.locked_at < cutoff)
        .all()
    )
    for job in stuck:
        job.status = "retrying"
        job.locked_at = None
        job.locked_by = ""
        job.next_attempt_at = now
        job.last_error = (job.last_error or "") + " [recovered from abandoned processing]"
    if stuck:
        db.commit()
    return len(stuck)


def claim_due_jobs(db: Session, *, batch_size: int = 10, worker_id: str = "", now: Optional[datetime] = None) -> list[NotificationJob]:
    """Atomically claim due jobs using FOR UPDATE SKIP LOCKED on PostgreSQL."""
    now = now or datetime.now(timezone.utc)
    wid = worker_id or f"worker-{uuid.uuid4().hex[:8]}"
    q = (
        db.query(NotificationJob)
        .filter(
            NotificationJob.status.in_(["queued", "retrying"]),
            NotificationJob.next_attempt_at <= now,
        )
        .order_by(NotificationJob.next_attempt_at.asc(), NotificationJob.created_at.asc())
        .limit(batch_size)
    )
    if db.bind and db.bind.dialect.name == "postgresql":
        q = q.with_for_update(skip_locked=True)

    jobs = q.all()
    for job in jobs:
        job.status = "processing"
        job.locked_at = now
        job.locked_by = wid
        job.attempt_count += 1
    if jobs:
        db.commit()
    return jobs


def _maybe_enqueue_sms_fallback(db: Session, job: NotificationJob, now: datetime) -> None:
    """If an urgent/critical Web Push job permanently fails, enqueue SMS fallback if consented."""
    if job.channel != "push":
        return
    alert = db.query(AlertEvent).filter(AlertEvent.id == job.alert_id).first()
    farmer = db.query(Profile).filter(Profile.id == job.recipient_user_id).first()
    if not alert or not farmer or alert.severity not in {"urgent", "critical"}:
        return
    if not (farmer.sms_consent and farmer.sms_opted_out_at is None and farmer.phone_e164):
        return
    # Only fallback if no other active push subscription remains
    remaining = (
        db.query(PushSubscription)
        .filter(PushSubscription.user_id == farmer.id, PushSubscription.active == True)  # noqa: E712
        .count()
    )
    if remaining > 0:
        return
    fb_key = f"{alert.id}:sms_fallback:{farmer.id}"
    if db.query(NotificationJob.id).filter(NotificationJob.idempotency_key == fb_key).first():
        return
    alert_url = f"{settings.APP_BASE_URL.rstrip('/')}/alerts?id={alert.id}"
    db.add(
        NotificationJob(
            alert_id=alert.id,
            recipient_user_id=farmer.id,
            channel="sms",
            destination=farmer.phone_e164,
            template_id="twilio_alert_fallback_v1",
            payload_json={"body": f"Verdant {alert.severity.upper()}: {alert.title}. {alert_url}"},
            status="queued",
            next_attempt_at=now,
            idempotency_key=fb_key,
        )
    )


def dispatch_single_job(
    db: Session,
    job: NotificationJob,
    *,
    now: Optional[datetime] = None,
    push_fn: Callable[..., ProviderSendResult] = send_web_push,
    sms_fn: Callable[..., ProviderSendResult] = send_twilio_sms,
    email_fn: Callable[..., ProviderSendResult] = send_sendgrid_email,
) -> ProviderSendResult:
    """Deliver a single claimed NotificationJob and update status / retries / audit."""
    now = now or datetime.now(timezone.utc)
    result: ProviderSendResult

    if job.channel == "push":
        sub = None
        try:
            sub = db.query(PushSubscription).filter(PushSubscription.id == uuid.UUID(job.destination)).first()
        except Exception:
            sub = None
        if not sub or not sub.active:
            result = ProviderSendResult(
                ok=False,
                provider="webpush",
                provider_status="subscription_inactive",
                retryable=False,
                permanent_invalid_destination=True,
                error="Push subscription missing or inactive",
            )
        else:
            result = push_fn(
                subscription_info={"endpoint": sub.endpoint, "p256dh": sub.p256dh, "auth": sub.auth},
                payload=job.payload_json,
            )
            if result.ok:
                sub.last_success_at = now
            else:
                sub.last_failure_at = now
                if result.permanent_invalid_destination:
                    sub.active = False
                    db.flush()

    elif job.channel == "sms":
        result = sms_fn(
            to_e164=job.destination,
            body=str(job.payload_json.get("body", "")),
            job_id=str(job.id),
        )
    elif job.channel == "email":
        result = email_fn(
            to_email=job.destination,
            payload=job.payload_json,
            job_id=str(job.id),
            alert_id=str(job.alert_id),
        )
    else:
        result = ProviderSendResult(ok=False, provider="unknown", retryable=False, error=f"Unknown channel {job.channel}")

    job.locked_at = None
    job.locked_by = ""
    job.provider_status = result.provider_status
    if result.provider_message_id:
        job.provider_message_id = result.provider_message_id

    if result.ok:
        job.status = "submitted"
        job.sent_at = now
        job.last_error = ""
    else:
        job.last_error = result.error
        if result.retryable and job.attempt_count < settings.NOTIFICATION_MAX_ATTEMPTS:
            job.status = "retrying"
            job.next_attempt_at = now + timedelta(seconds=compute_backoff_seconds(job.attempt_count))
        else:
            job.status = "dead_letter" if job.attempt_count >= settings.NOTIFICATION_MAX_ATTEMPTS else "failed"
            job.failed_at = now
            _maybe_enqueue_sms_fallback(db, job, now)

    db.add(
        NotificationAuditLog(
            actor_user_id=None,
            target_user_id=job.recipient_user_id,
            alert_id=job.alert_id,
            notification_job_id=job.id,
            action="delivery_attempt",
            details_json={
                "channel": job.channel,
                "attempt": job.attempt_count,
                "status": job.status,
                "provider_status": job.provider_status,
                "error": job.last_error,
            },
        )
    )
    db.commit()
    return result


def process_pending_batch(
    db: Session,
    *,
    batch_size: int = 10,
    push_fn: Callable[..., ProviderSendResult] = send_web_push,
    sms_fn: Callable[..., ProviderSendResult] = send_twilio_sms,
    email_fn: Callable[..., ProviderSendResult] = send_sendgrid_email,
) -> int:
    recover_abandoned_jobs(db)
    jobs = claim_due_jobs(db, batch_size=batch_size)
    for job in jobs:
        dispatch_single_job(db, job, push_fn=push_fn, sms_fn=sms_fn, email_fn=email_fn)
    return len(jobs)


async def notification_worker_loop(stop_event: asyncio.Event) -> None:
    """Background asyncio worker polling PostgreSQL notification_jobs."""
    while not stop_event.is_set():
        try:
            db = SessionLocal()
            try:
                processed = process_pending_batch(db, batch_size=15)
            finally:
                db.close()
            await asyncio.wait_for(stop_event.wait(), timeout=2.0 if processed > 0 else 5.0)
        except asyncio.TimeoutError:
            continue
        except Exception:
            try:
                await asyncio.wait_for(stop_event.wait(), timeout=5.0)
            except asyncio.TimeoutError:
                continue
