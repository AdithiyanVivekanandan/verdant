"""Run background alert evaluation and notification scheduling independently of provider delivery."""

import asyncio
import logging
from datetime import datetime, timezone

from sqlalchemy import exists, text

from app.core.config import settings

from app.core.database import SessionLocal
from app.models import Field, NotificationPreference, Profile, SupervisorAssignment, TelegramConnection
from app.services.alert_engine import evaluate_field_alerts
from app.services.notification_orchestrator import route_alert_resolution_to_jobs, route_alert_to_jobs
from app.services.providers import validate_twilio_config
from app.services.scheduled_email import queue_scheduled_farmer_telegram, queue_scheduled_supervisor_emails
from app.services.telegram import telegram_mode

logger = logging.getLogger(__name__)


def _evaluate_monitored_fields(now):
    with SessionLocal() as scheduler_db:
        if scheduler_db.get_bind().dialect.name == "postgresql":
            if not scheduler_db.execute(text("SELECT pg_try_advisory_xact_lock(619786403)")).scalar_one():
                return
        monitored = exists().where(
            SupervisorAssignment.farmer_user_id == Field.user_id,
            SupervisorAssignment.active.is_(True),
            SupervisorAssignment.field_id.is_(None) | (SupervisorAssignment.field_id == Field.id),
        )
        if telegram_mode():
            monitored |= exists().where(
                TelegramConnection.user_id == Field.user_id, TelegramConnection.chat_id.is_not(None),
                NotificationPreference.user_id == TelegramConnection.user_id,
                NotificationPreference.channel == "telegram", NotificationPreference.alert_type == "*",
                NotificationPreference.enabled.is_(True),
            )
        if not settings.TWILIO_SMS_TEST_MODE and not validate_twilio_config():
            monitored |= exists().where(
                Profile.id == Field.user_id, Profile.role == "farmer", Profile.phone_e164.is_not(None),
                Profile.sms_consent.is_(True), Profile.sms_opted_out_at.is_(None),
            )
        field_ids = [row.id for row in scheduler_db.query(Field.id).filter(monitored)]
        for field_id in field_ids:
            with SessionLocal() as db:
                field = db.get(Field, field_id)
                if field is None:
                    continue
                try:
                    evaluate_field_alerts(
                        db, field, now=now,
                        on_alert_created=route_alert_to_jobs, on_alert_resolved=route_alert_resolution_to_jobs,
                    )
                except Exception:
                    logger.exception("Scheduled alert evaluation failed for field %s", field_id)


def _queue_scheduled_notifications(now):
    with SessionLocal() as db:
        if "email" in settings.notification_channels:
            queue_scheduled_supervisor_emails(db, now)
        if "telegram" in settings.notification_channels:
            queue_scheduled_farmer_telegram(db, now)


async def notification_scheduler_loop(stop_event: asyncio.Event):
    last_evaluation = None
    while not stop_event.is_set():
        now = datetime.now(timezone.utc)
        slot = int(now.timestamp()) // 300
        try:
            if last_evaluation != slot:
                await asyncio.to_thread(_evaluate_monitored_fields, now)
                last_evaluation = slot
            await asyncio.to_thread(_queue_scheduled_notifications, datetime.now(timezone.utc))
        except Exception:
            logger.exception("Notification scheduler cycle failed")
        try:
            await asyncio.wait_for(stop_event.wait(), timeout=30)
        except asyncio.TimeoutError:
            continue
