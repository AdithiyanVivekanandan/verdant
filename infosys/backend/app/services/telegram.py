"""Telegram Bot API transport and account linking."""

import hashlib
import http.client
import json
import re
import secrets
from datetime import datetime, timedelta, timezone
from urllib.parse import urlsplit

from sqlalchemy.exc import IntegrityError

from app.core.config import settings
from app.models import Profile, TelegramConnection
from app.services.providers import ProviderSendResult

LINK_LIFETIME = timedelta(minutes=10)
START_COMMAND = re.compile(r"/start(?:@([A-Za-z0-9_]+))? ([A-Za-z0-9_-]{43})")


def telegram_mode():
    if not re.fullmatch(r"[0-9]+:[A-Za-z0-9_-]+", settings.TELEGRAM_BOT_TOKEN):
        return None
    if not re.fullmatch(r"[A-Za-z0-9_]{5,32}", settings.TELEGRAM_BOT_USERNAME):
        return None
    if settings.TELEGRAM_POLLING_ENABLED:
        if not settings.TELEGRAM_WEBHOOK_URL and settings.APP_ENV == "development":
            return "polling"
        return None
    try:
        url = urlsplit(settings.TELEGRAM_WEBHOOK_URL)
    except ValueError:
        return None
    if (
        url.scheme == "https" and url.hostname and not url.username and not url.query and not url.fragment
        and re.fullmatch(r"[A-Za-z0-9_-]{1,256}", settings.TELEGRAM_WEBHOOK_SECRET)
    ):
        return "webhook"
    return None


def begin_link(db, user_id, now):
    # Serialize issuing, redeeming and revoking a farmer's link.
    db.query(Profile.id).filter_by(id=user_id).with_for_update().one()
    connection = db.get(TelegramConnection, user_id, populate_existing=True)
    if connection and connection.chat_id is not None:
        return None
    if not connection:
        connection = TelegramConnection(user_id=user_id)
        db.add(connection)
    token = secrets.token_urlsafe(32)
    connection.token_digest = hashlib.sha256(token.encode()).hexdigest()
    connection.token_expires_at = now + LINK_LIFETIME
    db.commit()
    return token


def disconnect(db, user_id):
    db.query(Profile.id).filter_by(id=user_id).with_for_update().one()
    db.query(TelegramConnection).filter_by(user_id=user_id).delete()
    db.commit()


def redeem_update(db, update, now=None):
    """Consume a private /start payload from a verified Telegram update."""
    message = update.get("message") if isinstance(update, dict) else None
    chat = message.get("chat") if isinstance(message, dict) else None
    sender = message.get("from") if isinstance(message, dict) else None
    text = message.get("text") if isinstance(message, dict) else None
    if not isinstance(chat, dict) or not isinstance(sender, dict) or not isinstance(text, str):
        return False
    chat_id = chat.get("id")
    if (
        chat.get("type") != "private" or type(chat_id) is not int
        or not 0 < chat_id < 2**52 or sender.get("is_bot") is not False
        or type(sender.get("id")) is not int or sender["id"] != chat_id
    ):
        return False
    match = START_COMMAND.fullmatch(text)
    if not match or (match[1] and match[1].lower() != settings.TELEGRAM_BOT_USERNAME.lower()):
        return False
    digest = hashlib.sha256(match[2].encode()).hexdigest()
    owner = db.query(TelegramConnection.user_id).filter_by(token_digest=digest).scalar()
    if owner is None:
        return False
    profile = db.query(Profile.id).filter_by(id=owner, role="farmer").with_for_update().first()
    if not profile:
        return False
    now = now or datetime.now(timezone.utc)
    connection = db.get(TelegramConnection, owner, populate_existing=True, with_for_update=True)
    if not connection or connection.token_digest != digest or connection.chat_id is not None:
        return False
    expires_at = connection.token_expires_at
    if not expires_at:
        return False
    if expires_at.tzinfo is None:  # SQLite drops timezone information.
        expires_at = expires_at.replace(tzinfo=timezone.utc)
    if expires_at <= now:
        return False
    connection.chat_id = chat_id
    connection.token_digest = None
    connection.token_expires_at = None
    try:
        db.commit()
    except IntegrityError:
        db.rollback()
        return False
    return True


def bot_api(method, payload, *, timeout=10):
    # Keep the token-bearing request path out of HTTP client logs and reported exceptions.
    conn = http.client.HTTPSConnection("api.telegram.org", timeout=timeout)
    try:
        conn.request(
            "POST", f"/bot{settings.TELEGRAM_BOT_TOKEN}/{method}", json.dumps(payload).encode(),
            {"Content-Type": "application/json"},
        )
        response = conn.getresponse()
        result = json.loads(response.read(1024 * 1024))
        if isinstance(result, dict):
            return response.status, result
    except (OSError, http.client.HTTPException, ValueError):
        pass
    finally:
        conn.close()
    return 0, {}


def send_telegram_message(*, chat_id, text):
    if not telegram_mode():
        return ProviderSendResult(False, "telegram", provider_status="unconfigured", error="Telegram is not configured")
    status, reply = bot_api("sendMessage", {
        "chat_id": chat_id, "text": text, "link_preview_options": {"is_disabled": True},
    })
    result = reply.get("result")
    if status == 200 and reply.get("ok") is True and isinstance(result, dict) and type(result.get("message_id")) is int:
        return ProviderSendResult(True, "telegram", str(result["message_id"]), "accepted")
    if status == 429:
        parameters = reply.get("parameters")
        delay = parameters.get("retry_after") if isinstance(parameters, dict) else None
        return ProviderSendResult(
            False, "telegram", provider_status="rate_limited", retryable=True,
            retry_after_seconds=delay if type(delay) is int and delay > 0 else None,
            error="Telegram rate limit",
        )
    if status in {400, 403}:
        description = str(reply.get("description", "")).lower()
        invalid = status == 403 or "chat not found" in description
        return ProviderSendResult(
            False, "telegram", provider_status=f"http_{status}", permanent_invalid_destination=invalid,
            error=f"Telegram rejected the message (HTTP {status})",
        )
    unknown = status == 0 or status == 200 or status >= 500
    return ProviderSendResult(
        False, "telegram", provider_status="submission_unknown" if unknown else f"http_{status}",
        uncertain_submission=unknown, error="Telegram message submission failed",
    )


def render_message(payload):
    heading = [payload["subject"]]
    if payload.get("timestamp"):
        heading.append(payload["timestamp"])
    lines = []
    for section in payload.get("sections", []):
        facts = [(label, value) for label, value in section.get("facts", [])
                 if label not in {"Farmer", "Alert reference", "Location", "Resolved at", "Detected at"}]
        if not facts:
            continue
        lines.extend(("", section["title"], *(f"{label}: {value}" for label, value in facts[:10])))
    action = payload.get("action")
    footer = [f"Action: {action[:450]}" if action else "", payload["url"]]
    # Leave room for the complete dashboard URL and action with UTF-16 sized text.
    fixed = "\n".join(heading + footer)
    budget = max(0, 4000 - len(fixed.encode("utf-16-le")) // 2 - 8)
    body = []
    for line in lines:
        budget -= len(line.encode("utf-16-le")) // 2 + 1
        if budget < 0:
            body.append("More details in Verdant.")
            break
        body.append(line)
    return "\n".join(heading + body + [""] + [line for line in footer if line])
