"""Explicit operator commands for Telegram setup and limited SMS verification."""

import argparse
import getpass
import re
import sys
import time
from datetime import datetime, timezone
from uuid import UUID, uuid4

from sqlalchemy import text
from sqlalchemy.exc import SQLAlchemyError

from app.core.config import settings
from app.core.database import SessionLocal, engine
from app.models import NotificationJob, SmsTestBudget
from app.services.notification_worker import _recipient_allows_dispatch, dispatch_single_job
from app.services.providers import twilio_client, validate_twilio_config
from app.services.telegram import bot_api, redeem_update, telegram_mode


def configure_telegram_webhook():
    if telegram_mode() != "webhook":
        raise SystemExit("Configure the Telegram token, username, HTTPS webhook URL and secret first.")
    status, response = bot_api("setWebhook", {
        "url": settings.TELEGRAM_WEBHOOK_URL, "secret_token": settings.TELEGRAM_WEBHOOK_SECRET,
        "allowed_updates": ["message"],
    })
    if status != 200 or response.get("ok") is not True:
        raise SystemExit(f"Telegram webhook registration failed (HTTP {status or 'unavailable'}).")
    print("Telegram webhook registered.")


def poll_telegram():
    if telegram_mode() != "polling":
        raise SystemExit("Enable Telegram polling in development and leave the webhook URL empty.")
    if engine.dialect.name != "postgresql":
        raise SystemExit("Telegram polling requires PostgreSQL for its single-process lock.")
    with engine.connect() as lock:
        if not lock.execute(text("SELECT pg_try_advisory_lock(619786405)")).scalar_one():
            raise SystemExit("A Telegram poller is already running against this database.")
        lock.commit()
        try:
            status, response = bot_api("getWebhookInfo", {})
            info = response.get("result")
            if status != 200 or not isinstance(info, dict) or info.get("url"):
                raise SystemExit("Could not confirm polling mode. Check the bot token and remove any active webhook.")
            print("Listening for Telegram links. Press Ctrl+C to stop.")
            offset = 0
            while True:
                status, response = bot_api("getUpdates", {
                    "offset": offset, "timeout": 20, "allowed_updates": ["message"],
                }, timeout=25)
                if status == 409:
                    raise SystemExit("Telegram reports another poller or an active webhook.")
                if status in {401, 404}:
                    raise SystemExit("Telegram rejected the bot token.")
                if status != 200 or response.get("ok") is not True:
                    time.sleep(5)
                    continue
                for update in response["result"]:
                    with SessionLocal() as db:
                        redeem_update(db, update)
                    offset = update["update_id"] + 1
        except KeyboardInterrupt:
            pass
        finally:
            lock.execute(text("SELECT pg_advisory_unlock(619786405)"))


def twilio_test(farmer_id, send):
    error = validate_twilio_config()
    if error or not settings.TWILIO_SMS_TEST_MODE:
        raise SystemExit(error or "TWILIO_SMS_TEST_MODE must be enabled.")
    recipient = settings.TWILIO_SMS_ALLOWED_RECIPIENT
    sender = settings.TWILIO_MESSAGING_SERVICE_SID or settings.TWILIO_FROM_NUMBER
    with SessionLocal() as db:
        budget = db.get(SmsTestBudget, settings.TWILIO_ACCOUNT_SID)
        used = budget.submissions if budget else 0
        print(f"Recipient ending {recipient[-4:]} via sender ending {sender[-4:]}.")
        print(f"Reserved submissions: {used} of {settings.TWILIO_SMS_TEST_MAX_SENDS}.")
        now = datetime.now(timezone.utc)
        job = NotificationJob(
            id=uuid4(), recipient_user_id=farmer_id, channel="sms", destination=recipient,
            template_id="twilio_manual_test", event_type="manual_test",
            idempotency_key=f"twilio-test:{uuid4()}",
            status="processing", locked_at=now, locked_by="twilio-test-cli", attempt_count=1,
            payload_json={"body": "Verdant SMS delivery test."},
        )
        if farmer_id and not _recipient_allows_dispatch(db, job):
            raise SystemExit("The farmer must opt in to SMS and have the configured test number.")
        if not send:
            print("Dry run complete. No message submitted.")
            return
        if not farmer_id:
            raise SystemExit("Specify --farmer-id for the consenting test farmer.")
        if used >= settings.TWILIO_SMS_TEST_MAX_SENDS:
            raise SystemExit("SMS test submission limit reached.")
        if not sys.stdin.isatty():
            raise SystemExit("Use an interactive terminal to confirm the recipient and sender.")
        if getpass.getpass("Enter the full configured test recipient to confirm: ") != recipient:
            raise SystemExit("Recipient confirmation did not match.")
        if input("Type SEND to confirm this sender and submit one SMS: ") != "SEND":
            raise SystemExit("Submission canceled.")
        db.add(job)
        db.commit()
        result = dispatch_single_job(db, job, manual_sms_test=True)
        print(f"Notification {job.id}. Twilio SID {result.provider_message_id or 'unavailable'}.")
        print(f"Twilio status {result.provider_status}. Delivery status {job.delivery_status}.")
        if not result.ok or job.delivery_status in {"failed", "undelivered"}:
            raise SystemExit(result.error or f"Twilio reported {job.delivery_status}.")


def twilio_status(sid):
    if not re.fullmatch(r"(?:SM|MM)[0-9a-fA-F]{32}", sid):
        raise SystemExit("Enter a valid Twilio Message SID.")
    error = validate_twilio_config()
    if error:
        raise SystemExit(error)
    try:
        message = twilio_client().messages(sid).fetch()
    except Exception as exc:
        code = getattr(exc, "code", None)
        raise SystemExit(f"Could not read Twilio status (code {code or 'unavailable'}).") from None
    print(f"Twilio SID {sid}. Status {message.status}. Error code {message.error_code or 'none'}.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    commands.add_parser("telegram-webhook")
    commands.add_parser("telegram-poll")
    test = commands.add_parser("twilio-test")
    test.add_argument("--farmer-id", type=UUID)
    test.add_argument("--send", action="store_true", help="Submit one SMS after interactive confirmation.")
    status = commands.add_parser("twilio-status")
    status.add_argument("sid")
    args = parser.parse_args()
    try:
        if args.command == "telegram-webhook":
            configure_telegram_webhook()
        elif args.command == "telegram-poll":
            poll_telegram()
        elif args.command == "twilio-test":
            twilio_test(args.farmer_id, args.send)
        else:
            twilio_status(args.sid)
    except SQLAlchemyError:
        raise SystemExit("Messaging database unavailable. Check the connection and migrations.") from None


if __name__ == "__main__":
    main()
