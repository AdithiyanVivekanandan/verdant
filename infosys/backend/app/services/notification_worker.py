"""Durable PostgreSQL-backed Notification Queue Worker with Retry, Backoff, Jitter & Crash Recovery."""

from __future__ import annotations

import asyncio
import logging
import random
import uuid
from datetime import datetime, timedelta, timezone
from typing import Callable, Optional

from sqlalchemy import or_
from sqlalchemy.orm import Session

from app.core.config import settings
from app.core.database import SessionLocal
from app.models import (
    AlertEvent,
    Field,
    IrrigationSchedule,
    NotificationAuditLog,
    NotificationJob,
    NotificationProviderAttempt,
    Profile,
    PushSubscription,
    SupervisorAssignment,
    TelegramConnection,
)
from app.services.email_providers import (
    EmailErrorCategory,
    EmailSendRequest,
    EmailSendResult,
    send_email_with_failover,
    get_email_provider,
)
from app.services.notification_orchestrator import (
    _resolve_preference,
    _severity_meets_min,
    assigned_fields,
    supervisor_email_enabled,
    supervisor_alert_email_preference,
    sms_alert_eligible,
    telegram_preference,
)
from app.services.telegram import render_message, send_telegram_message
from app.services.providers import (
    ProviderSendResult,
    send_sendgrid_email,
    send_twilio_sms,
    send_web_push,
)


NOTIFICATION_TEST_EVENT = "notification_test"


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
    query = db.query(NotificationJob).filter(NotificationJob.status == "processing", NotificationJob.locked_at < cutoff)
    if db.bind and db.bind.dialect.name == "postgresql":
        query = query.with_for_update(skip_locked=True)
    stuck = query.all()
    for job in stuck:
        if job.channel in {"email", "sms", "telegram"} and job.submission_status == "submitting":
            job.status = "reconcile"
            job.submission_status = "unknown"
            job.delivery_status = "unknown"
            job.error_category = EmailErrorCategory.UNKNOWN_SUBMISSION_STATUS.value
            job.last_error = f"{job.channel.upper()} submission was interrupted. Await provider confirmation."
        elif job.event_type == NOTIFICATION_TEST_EVENT:
            job.status = "failed"
            job.last_error = "Test interrupted before submission."
        else:
            job.status = "retrying"
            job.next_attempt_at = now
        job.locked_at = None
        job.locked_by = ""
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
            NotificationJob.channel.in_(settings.notification_channels),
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
        if job.channel == "email":
            job.submission_status = "claimed"
    if jobs:
        db.commit()
    return jobs


def _recipient_allows_dispatch(db: Session, job: NotificationJob) -> bool:
    recipient = db.get(Profile, job.recipient_user_id)
    if not recipient:
        return False
    if job.event_type == NOTIFICATION_TEST_EVENT:
        return job.channel == "email" and recipient.email == job.destination
    alert = db.get(AlertEvent, job.alert_id) if job.alert_id else None
    if job.channel == "email" and job.template_id == "verdant_email_v1":
        if recipient.email != job.destination:
            return False
        if alert and recipient.id == alert.farmer_id:
            pref = _resolve_preference(db, recipient.id, "email", alert.alert_type)
            return recipient.email_consent and not recipient.email_unsubscribed and (not pref or pref.enabled)
        if not supervisor_email_enabled(db, recipient, job.event_type):
            return False
        field_ids = {job.field_id} if job.field_id else set(job.payload_json.get("field_ids", []))
        permitted = assigned_fields(db, recipient.id).filter(
            Field.id.in_(field_ids),
        ).all()
        if not field_ids or {field.id for field in permitted} != field_ids:
            return False
        if job.event_type == "irrigation_updates":
            schedule = db.get(IrrigationSchedule, job.payload_json["schedule_id"])
            return bool(schedule and schedule.status in {"pending", "accepted"}
                        and schedule.field_id == job.field_id and schedule.user_id == permitted[0].user_id)
        if alert and job.event_type in {"critical_alerts", "sensor_alerts"}:
            eligible, _, _ = supervisor_alert_email_preference(db, recipient, alert, job.event_type)
            return eligible
        return True
    if job.channel == "sms" and job.template_id == "twilio_manual_test":
        pref = _resolve_preference(db, recipient.id, "sms", "*")
        return (
            recipient.role == "farmer" and recipient.sms_consent and recipient.sms_opted_out_at is None
            and recipient.phone_e164 == job.destination and (not pref or pref.enabled)
        )
    if not alert:
        return False
    pref = _resolve_preference(db, recipient.id, job.channel, alert.alert_type)
    if pref and (not pref.enabled or not _severity_meets_min(alert.severity, pref.severity_minimum)):
        return False
    if job.channel == "sms":
        return (
            recipient.id == alert.farmer_id
            and recipient.phone_e164 == job.destination
            and sms_alert_eligible(alert, recipient, pref)
        )
    if job.channel == "email":
        if not (recipient.email_consent and not recipient.email_unsubscribed and recipient.email == job.destination):
            return False
        if recipient.id != alert.farmer_id:
            return db.query(SupervisorAssignment.id).filter(
                SupervisorAssignment.supervisor_user_id == recipient.id,
                SupervisorAssignment.farmer_user_id == alert.farmer_id,
                SupervisorAssignment.active.is_(True),
                or_(SupervisorAssignment.field_id.is_(None), SupervisorAssignment.field_id == alert.field_id),
            ).first() is not None
    return recipient.id == alert.farmer_id and (job.channel == "email" or recipient.role == "farmer")


def _telegram_destination(db, job):
    recipient = db.get(Profile, job.recipient_user_id)
    if not recipient or recipient.role != "farmer":
        return None
    connection = db.get(TelegramConnection, recipient.id, with_for_update=True, populate_existing=True)
    if not connection or not connection.chat_id or str(connection.id) != job.destination:
        return None
    if job.event_type == NOTIFICATION_TEST_EVENT:
        return connection
    pref = telegram_preference(db, recipient.id, job.event_type)
    if not pref or not pref.enabled:
        return None
    if job.alert_id:
        alert = db.get(AlertEvent, job.alert_id)
        if not alert or alert.farmer_id != recipient.id:
            return None
        if job.event_type != "resolution_alerts" and not _severity_meets_min(alert.severity, pref.severity_minimum):
            return None
    else:
        field_ids = {job.field_id} if job.field_id else set(job.payload_json.get("field_ids", []))
        owned_ids = {row.id for row in db.query(Field.id).filter(
            Field.id.in_(field_ids), Field.user_id == recipient.id,
        )}
        if not field_ids or owned_ids != field_ids:
            return None
        if job.event_type == "irrigation_updates":
            schedule = db.get(IrrigationSchedule, job.payload_json.get("schedule_id"))
            if not schedule or schedule.field_id != job.field_id or schedule.user_id != recipient.id:
                return None
            if schedule.status not in {"pending", "accepted"}:
                return None
    return connection


def dispatch_single_job(
    db: Session,
    job: NotificationJob,
    *,
    now: Optional[datetime] = None,
    push_fn: Callable[..., ProviderSendResult] = send_web_push,
    sms_fn: Callable[..., ProviderSendResult] = send_twilio_sms,
    email_fn: Callable[..., ProviderSendResult] = send_sendgrid_email,
    telegram_fn: Callable[..., ProviderSendResult] = send_telegram_message,
    manual_sms_test: bool = False,
) -> ProviderSendResult:
    """Deliver a single claimed NotificationJob and update status / retries / audit."""
    now = now or datetime.now(timezone.utc)
    result: ProviderSendResult
    ambiguous_submission = False
    retry_after_s = None
    if job.channel in {"email", "sms", "telegram"} and job.status == "processing":
        job_channel = job.channel
        job_id, worker_id, attempt = job.id, job.locked_by, job.attempt_count
        if db.bind and db.bind.dialect.name == "postgresql":
            job = db.query(NotificationJob).filter(
                NotificationJob.id == job_id, NotificationJob.locked_by == worker_id,
                NotificationJob.attempt_count == attempt, NotificationJob.status == "processing",
            ).populate_existing().with_for_update().one_or_none()
            if job is None:
                db.rollback()
                return ProviderSendResult(ok=False, provider=job_channel, error="Claim expired")
        job.submission_status = "submitting"
        job.locked_at = now
        db.commit()
        if db.bind and db.bind.dialect.name == "postgresql":
            job = db.query(NotificationJob).filter(
                NotificationJob.id == job_id, NotificationJob.locked_by == worker_id,
                NotificationJob.attempt_count == attempt, NotificationJob.status == "processing",
            ).populate_existing().with_for_update().one_or_none()
            if job is None:
                db.rollback()
                return ProviderSendResult(ok=False, provider=job_channel, error="Claim expired")

    if job.channel in {"push", "sms", "email"} and not _recipient_allows_dispatch(db, job):
        result = ProviderSendResult(
            ok=False, provider="", provider_status="recipient_ineligible",
            error="Consent, channel preference, destination, or recipient assignment changed",
        )
    elif job.channel == "push":
        sub = None
        try:
            sub = db.query(PushSubscription).filter(
                PushSubscription.id == uuid.UUID(job.destination),
                PushSubscription.user_id == job.recipient_user_id,
            ).first()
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

    elif job.channel == "telegram":
        connection = _telegram_destination(db, job)
        if connection:
            result = telegram_fn(chat_id=connection.chat_id, text=render_message(job.payload_json))
            if result.permanent_invalid_destination:
                db.delete(connection)
        else:
            result = ProviderSendResult(False, "telegram", provider_status="recipient_ineligible",
                                        error="Telegram connection or preferences changed")
        ambiguous_submission = result.uncertain_submission
        retry_after_s = result.retry_after_seconds
        if job.event_type == NOTIFICATION_TEST_EVENT:
            result.retryable = False
    elif job.channel == "sms":
        extra = {"manual_test": True} if manual_sms_test and job.template_id == "twilio_manual_test" else {}
        result = sms_fn(
            to_e164=job.destination,
            body=str(job.payload_json.get("body", "")),
            job_id=str(job.id),
            **extra,
        )
        ambiguous_submission = result.uncertain_submission
    elif job.channel == "email":
        if email_fn is send_sendgrid_email:
            req = EmailSendRequest(
                to_email=job.destination,
                payload=job.payload_json or {},
                logical_notification_id=str(job.id),
                alert_id=str(job.alert_id) if job.alert_id else "",
            )
            created_at = job.created_at
            if created_at.tzinfo is None:
                created_at = created_at.replace(tzinfo=timezone.utc)
            within_resend_window = now - created_at < timedelta(hours=23)
            pinned_resend = job.provider_name == "resend" and (
                job.delivery_status == "unknown" or db.query(NotificationProviderAttempt.id).filter_by(
                    notification_job_id=job.id, provider_name="resend", submission_status="unknown",
                ).first() is not None
            )
            if pinned_resend and not within_resend_window:
                attempt_results = [EmailSendResult(
                    ok=False, provider_name="resend", submission_status="unknown",
                    error_category=EmailErrorCategory.UNKNOWN_SUBMISSION_STATUS,
                    error_details="Resend retry window expired. Await provider confirmation.",
                    ambiguous_submission=True,
                )]
            elif pinned_resend:
                attempt_results = [get_email_provider("resend").send_email(req)]
            else:
                attempt_results = send_email_with_failover(req)
            final = attempt_results[-1]
            safe_resend_retry = (
                job.event_type != NOTIFICATION_TEST_EVENT and final.provider_name == "resend"
                and final.ambiguous_submission and within_resend_window
                and final.retryable and job.attempt_count < settings.NOTIFICATION_MAX_ATTEMPTS
            )
            ambiguous_submission = final.ambiguous_submission and not safe_resend_retry
            retry_after_s = final.retry_after_seconds
            retryable = job.event_type != NOTIFICATION_TEST_EVENT and not ambiguous_submission and (
                final.retryable or final.error_category in {
                    EmailErrorCategory.CONFIGURATION_ERROR, EmailErrorCategory.AUTHENTICATION_ERROR,
                    EmailErrorCategory.PROVIDER_UNAVAILABLE,
                }
            )
            job.provider_name = final.provider_name
            job.submission_status = final.submission_status
            job.delivery_status = "accepted" if final.ok else ("unknown" if final.ambiguous_submission else "failed")
            job.error_category = final.error_category.value
            job.failover_reason = final.failover_reason
            result = ProviderSendResult(
                ok=final.ok,
                provider=final.provider_name,
                provider_message_id=final.provider_message_id,
                provider_status=final.submission_status,
                retryable=retryable,
                permanent_invalid_destination=final.permanent_invalid_destination,
                error=final.error_details,
            )
            next_retry_ts = (
                now + timedelta(seconds=retry_after_s if retry_after_s else compute_backoff_seconds(job.attempt_count))
                if (not final.ok and retryable and job.attempt_count < settings.NOTIFICATION_MAX_ATTEMPTS)
                else None
            )
            for idx, ar in enumerate(attempt_results, start=1):
                db.add(
                    NotificationProviderAttempt(
                        notification_job_id=job.id,
                        logical_notification_id=job.id,
                        provider_name=ar.provider_name,
                        provider_message_id=ar.provider_message_id,
                        attempt_number=job.attempt_count,
                        submission_status=ar.submission_status,
                        delivery_status="accepted" if ar.ok else ("unknown" if ar.ambiguous_submission else "failed"),
                        error_category=ar.error_category.value,
                        error_details=ar.error_details,
                        failover_reason=ar.failover_reason,
                        attempt_timestamp=now,
                        next_retry_timestamp=next_retry_ts if idx == len(attempt_results) else None,
                    )
                )
        else:
            result = email_fn(
                to_email=job.destination,
                payload=job.payload_json,
                job_id=str(job.id),
                alert_id=str(job.alert_id) if job.alert_id else "",
            )
            retry_after_s = None
            job.provider_name = result.provider or "sendgrid"
            job.submission_status = "accepted" if result.ok else "failed"
            job.delivery_status = "accepted" if result.ok else "failed"
            job.error_category = EmailErrorCategory.ACCEPTED.value if result.ok else EmailErrorCategory.PROVIDER_UNAVAILABLE.value
            db.add(
                NotificationProviderAttempt(
                    notification_job_id=job.id,
                    logical_notification_id=job.id,
                    provider_name=job.provider_name,
                    provider_message_id=result.provider_message_id,
                    attempt_number=job.attempt_count,
                    submission_status=job.submission_status,
                    delivery_status=job.delivery_status,
                    error_category=job.error_category,
                    error_details=result.error,
                    attempt_timestamp=now,
                )
            )
    else:
        retry_after_s = None
        result = ProviderSendResult(ok=False, provider="unknown", retryable=False, error=f"Unknown channel {job.channel}")

    job.locked_at = None
    job.locked_by = ""
    job.provider_status = result.provider_status
    if result.provider_message_id:
        job.provider_message_id = result.provider_message_id

    if job.channel in {"sms", "telegram"}:
        job.provider_name = result.provider or ("twilio" if job.channel == "sms" else "telegram")
        job.submission_status = "accepted" if result.ok else "unknown" if ambiguous_submission else "failed"
        job.delivery_status = "accepted" if result.ok else "unknown" if ambiguous_submission else "pending" if result.retryable else "failed"
        if job.channel == "sms" and result.ok and result.provider_status in {"queued", "sent", "delivered", "failed", "undelivered"}:
            job.delivery_status = result.provider_status

    if result.ok:
        job.status = "submitted"
        job.sent_at = now
        job.last_error = ""
        if job.channel == "sms" and job.delivery_status == "delivered":
            job.status, job.delivered_at = "delivered", now
        elif job.channel == "sms" and job.delivery_status in {"failed", "undelivered"}:
            job.status, job.failed_at = "failed", now
            job.last_error = result.error or job.delivery_status
    else:
        job.last_error = result.error
        if ambiguous_submission:
            job.status = "reconcile"
        elif result.retryable and job.attempt_count < settings.NOTIFICATION_MAX_ATTEMPTS:
            job.status = "retrying"
            delay_s = retry_after_s or compute_backoff_seconds(job.attempt_count)
            job.next_attempt_at = now + timedelta(seconds=delay_s)
        else:
            job.status = "dead_letter" if job.attempt_count >= settings.NOTIFICATION_MAX_ATTEMPTS else "failed"
            if job.channel == "email":
                job.submission_status = "dead_letter" if job.status == "dead_letter" else "failed"
                job.delivery_status = "failed"
            job.failed_at = now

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
                "provider_message_id": result.provider_message_id,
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
    telegram_fn: Callable[..., ProviderSendResult] = send_telegram_message,
) -> int:
    recover_abandoned_jobs(db)
    jobs = claim_due_jobs(db, batch_size=batch_size)
    for job in jobs:
        dispatch_single_job(db, job, push_fn=push_fn, sms_fn=sms_fn, email_fn=email_fn, telegram_fn=telegram_fn)
    return len(jobs)


def _process_worker_batch() -> int:
    with SessionLocal() as db:
        return process_pending_batch(db, batch_size=15)


async def notification_worker_loop(stop_event: asyncio.Event) -> None:
    """Poll PostgreSQL and dispatch providers without blocking the API event loop."""
    while not stop_event.is_set():
        try:
            processed = await asyncio.to_thread(_process_worker_batch)
            await asyncio.wait_for(stop_event.wait(), timeout=2.0 if processed > 0 else 5.0)
        except asyncio.TimeoutError:
            continue
        except Exception:
            logging.getLogger(__name__).exception("Notification delivery batch failed")
            try:
                await asyncio.wait_for(stop_event.wait(), timeout=5.0)
            except asyncio.TimeoutError:
                continue
