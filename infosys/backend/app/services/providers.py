"""Multi-channel notification delivery providers: Web Push (VAPID), Twilio SMS, SendGrid Email."""

from __future__ import annotations

import html
import json
import re
from dataclasses import dataclass
from typing import Any, Optional

from app.core.config import settings

INDIAN_E164_RE = re.compile(r"^\+91[6-9]\d{9}$")
GENERIC_E164_RE = re.compile(r"^\+[1-9]\d{7,14}$")


@dataclass
class ProviderSendResult:
    ok: bool
    provider: str
    provider_message_id: str = ""
    provider_status: str = ""
    retryable: bool = False
    permanent_invalid_destination: bool = False
    error: str = ""


def normalize_phone_e164(raw: str) -> str:
    """Normalize Indian 10-digit or E.164 phone numbers; raise ValueError if invalid."""
    cleaned = re.sub(r"[\s\-()]", "", (raw or "").strip())
    if re.fullmatch(r"[6-9]\d{9}", cleaned):
        cleaned = f"+91{cleaned}"
    elif re.fullmatch(r"91[6-9]\d{9}", cleaned):
        cleaned = f"+{cleaned}"
    elif re.fullmatch(r"0[6-9]\d{9}", cleaned):
        cleaned = f"+91{cleaned[1:]}"
    if not (INDIAN_E164_RE.match(cleaned) or GENERIC_E164_RE.match(cleaned)):
        raise ValueError("Phone number must be a valid E.164 or 10-digit Indian mobile number")
    return cleaned


def send_web_push(
    *,
    subscription_info: dict[str, Any],
    payload: dict[str, Any],
) -> ProviderSendResult:
    """Send a minimal Web Push notification using VAPID credentials."""
    if not settings.VAPID_PRIVATE_KEY or not settings.VAPID_PUBLIC_KEY:
        return ProviderSendResult(
            ok=False,
            provider="webpush",
            provider_status="unconfigured",
            retryable=False,
            error="VAPID keys are not configured",
        )
    try:
        from pywebpush import WebPushException, webpush
    except ImportError as exc:
        return ProviderSendResult(ok=False, provider="webpush", retryable=False, error=f"pywebpush missing: {exc}")

    try:
        resp = webpush(
            subscription_info={
                "endpoint": subscription_info["endpoint"],
                "keys": {
                    "p256dh": subscription_info["p256dh"],
                    "auth": subscription_info["auth"],
                },
            },
            data=json.dumps(payload),
            vapid_private_key=settings.VAPID_PRIVATE_KEY,
            vapid_claims={"sub": settings.VAPID_SUBJECT or "mailto:alerts@verdant.local"},
            ttl=3600,
        )
        status_code = getattr(resp, "status_code", 201)
        if 200 <= status_code < 300:
            return ProviderSendResult(
                ok=True,
                provider="webpush",
                provider_status="submitted",
            )
        return ProviderSendResult(
            ok=False,
            provider="webpush",
            provider_status=f"http_{status_code}",
            retryable=status_code in {429, 500, 502, 503, 504},
            permanent_invalid_destination=status_code in {404, 410},
            error=f"Push service returned HTTP {status_code}",
        )
    except WebPushException as exc:
        status_code = getattr(getattr(exc, "response", None), "status_code", None)
        perm = status_code in {404, 410}
        retryable = status_code in {429, 500, 502, 503, 504} or status_code is None
        return ProviderSendResult(
            ok=False,
            provider="webpush",
            provider_status=f"http_{status_code}" if status_code else "error",
            retryable=retryable and not perm,
            permanent_invalid_destination=perm,
            error=str(exc)[:300],
        )
    except Exception as exc:
        return ProviderSendResult(
            ok=False,
            provider="webpush",
            provider_status="network_error",
            retryable=True,
            error=str(exc)[:300],
        )


def send_twilio_sms(
    *,
    to_e164: str,
    body: str,
    job_id: str,
) -> ProviderSendResult:
    """Submit an SMS via Twilio REST API. Accepted != Delivered."""
    if not settings.TWILIO_ACCOUNT_SID or not settings.TWILIO_AUTH_TOKEN:
        return ProviderSendResult(
            ok=False,
            provider="twilio",
            provider_status="unconfigured",
            retryable=False,
            error="Twilio credentials are not configured",
        )
    if not settings.TWILIO_FROM_NUMBER and not settings.TWILIO_MESSAGING_SERVICE_SID:
        return ProviderSendResult(
            ok=False,
            provider="twilio",
            provider_status="unconfigured",
            retryable=False,
            error="Twilio sender number or Messaging Service SID is not configured",
        )
    try:
        normalized_to = normalize_phone_e164(to_e164)
    except ValueError as exc:
        return ProviderSendResult(
            ok=False,
            provider="twilio",
            provider_status="invalid_number",
            retryable=False,
            permanent_invalid_destination=True,
            error=str(exc),
        )

    # Keep SMS concise (<= 306 chars / 2 GSM-7 segments)
    safe_body = (body or "").strip()[:306]

    try:
        from twilio.base.exceptions import TwilioRestException
        from twilio.rest import Client
    except ImportError as exc:
        return ProviderSendResult(ok=False, provider="twilio", retryable=False, error=f"twilio SDK missing: {exc}")

    try:
        client = Client(settings.TWILIO_ACCOUNT_SID, settings.TWILIO_AUTH_TOKEN)
        kwargs: dict[str, Any] = {"to": normalized_to, "body": safe_body}
        if settings.TWILIO_MESSAGING_SERVICE_SID:
            kwargs["messaging_service_sid"] = settings.TWILIO_MESSAGING_SERVICE_SID
        else:
            kwargs["from_"] = settings.TWILIO_FROM_NUMBER
        if settings.TWILIO_STATUS_CALLBACK_URL:
            kwargs["status_callback"] = settings.TWILIO_STATUS_CALLBACK_URL

        msg = client.messages.create(**kwargs)
        return ProviderSendResult(
            ok=True,
            provider="twilio",
            provider_message_id=str(msg.sid or ""),
            provider_status=str(msg.status or "queued"),
        )
    except TwilioRestException as exc:
        # Permanent Twilio error codes: 21211 invalid number, 21610 unsubscribed, 21408 permission
        perm_codes = {21211, 21610, 21408, 21614}
        is_perm = getattr(exc, "code", None) in perm_codes or (400 <= getattr(exc, "status", 500) < 500 and getattr(exc, "status", 500) != 429)
        return ProviderSendResult(
            ok=False,
            provider="twilio",
            provider_status=f"twilio_{getattr(exc, 'code', 'err')}",
            retryable=not is_perm,
            permanent_invalid_destination=getattr(exc, "code", None) in {21211, 21610},
            error=str(getattr(exc, "msg", exc))[:300],
        )
    except Exception as exc:
        return ProviderSendResult(
            ok=False,
            provider="twilio",
            provider_status="network_error",
            retryable=True,
            error=str(exc)[:300],
        )


def verify_twilio_signature(url: str, params: dict[str, Any], signature: str) -> bool:
    if not settings.TWILIO_AUTH_TOKEN or not signature:
        return False
    try:
        from twilio.request_validator import RequestValidator
        validator = RequestValidator(settings.TWILIO_AUTH_TOKEN)
        return bool(validator.validate(url, params, signature))
    except Exception:
        return False


def build_alert_email_bodies(payload: dict[str, Any]) -> tuple[str, str, str]:
    """Return (subject, plain_text, html_body) for a SendGrid alert email."""
    severity = str(payload.get("severity", "warning")).upper()
    title = str(payload.get("title", "Verdant Field Alert"))
    field_name = str(payload.get("field_name", "Field"))
    desc = str(payload.get("description", ""))
    observed = payload.get("observed_value")
    threshold = payload.get("threshold_value")
    unit = str(payload.get("unit", ""))
    created_at = str(payload.get("created_at", ""))
    alert_url = str(payload.get("url", f"{settings.APP_BASE_URL.rstrip('/')}/alerts"))

    subject = f"[{severity}] {title}"
    obs_line = f"Observed: {observed} {unit} (Threshold: {threshold} {unit})" if observed is not None else ""
    plain = (
        f"Verdant Alert ({severity})\n"
        f"Field: {field_name}\n"
        f"{title}\n\n"
        f"{desc}\n"
        f"{obs_line}\n"
        f"Timestamp: {created_at}\n"
        f"View in Verdant: {alert_url}\n"
    )
    html_body = f"""
    <div style="font-family:Arial,sans-serif;max-width:560px;margin:0 auto;padding:20px;background:#F7F5EE;color:#171B17;border-radius:12px;">
      <div style="font-size:12px;font-weight:700;color:#184E3B;letter-spacing:0.08em;">VERDANT FARMING INTELLIGENCE</div>
      <h2 style="margin:10px 0 6px;font-size:18px;">[{html.escape(severity)}] {html.escape(title)}</h2>
      <p style="margin:0 0 12px;color:#373E37;font-size:14px;">Field: <strong>{html.escape(field_name)}</strong></p>
      <div style="background:#FFFEFA;border:1px solid #E2E0D8;border-radius:8px;padding:14px;font-size:14px;line-height:1.5;">
        <p style="margin:0 0 8px;">{html.escape(desc)}</p>
        {f'<p style="margin:0 0 6px;font-family:monospace;">{html.escape(obs_line)}</p>' if obs_line else ''}
        <p style="margin:0;color:#707873;font-size:12px;">Time: {html.escape(created_at)}</p>
      </div>
      <div style="margin-top:16px;">
        <a href="{html.escape(alert_url)}" style="display:inline-block;padding:10px 18px;background:#184E3B;color:#FFFFFF;text-decoration:none;border-radius:8px;font-weight:600;font-size:14px;">
          Open Alert in Verdant
        </a>
      </div>
    </div>
    """
    return subject, plain, html_body


def send_sendgrid_email(
    *,
    to_email: str,
    payload: dict[str, Any],
    job_id: str,
    alert_id: str,
) -> ProviderSendResult:
    """Send transactional alert email via SendGrid Web API v3."""
    if not settings.SENDGRID_API_KEY or not settings.SENDGRID_FROM_EMAIL:
        return ProviderSendResult(
            ok=False,
            provider="sendgrid",
            provider_status="unconfigured",
            retryable=False,
            error="SendGrid API key or verified sender email is not configured",
        )
    if not to_email or "@" not in to_email:
        return ProviderSendResult(
            ok=False,
            provider="sendgrid",
            provider_status="invalid_email",
            retryable=False,
            permanent_invalid_destination=True,
            error="Invalid recipient email address",
        )

    try:
        from sendgrid import SendGridAPIClient
        from sendgrid.helpers.mail import Content, CustomArg, Email, Mail, To
    except ImportError as exc:
        return ProviderSendResult(ok=False, provider="sendgrid", retryable=False, error=f"sendgrid SDK missing: {exc}")

    subject, plain, html_body = build_alert_email_bodies(payload)
    try:
        mail = Mail(
            from_email=Email(settings.SENDGRID_FROM_EMAIL, settings.SENDGRID_FROM_NAME),
            to_emails=To(to_email),
            subject=subject,
            plain_text_content=Content("text/plain", plain),
            html_content=Content("text/html", html_body),
        )
        mail.add_custom_arg(CustomArg("notification_job_id", job_id))
        mail.add_custom_arg(CustomArg("alert_id", alert_id))

        sg = SendGridAPIClient(settings.SENDGRID_API_KEY)
        resp = sg.client.mail.send.post(request_body=mail.get())
        code = int(getattr(resp, "status_code", 202))
        headers = getattr(resp, "headers", {}) or {}
        msg_id = headers.get("X-Message-Id") or headers.get("x-message-id") or ""
        if 200 <= code < 300:
            return ProviderSendResult(
                ok=True,
                provider="sendgrid",
                provider_message_id=str(msg_id),
                provider_status="submitted",
            )
        return ProviderSendResult(
            ok=False,
            provider="sendgrid",
            provider_status=f"http_{code}",
            retryable=code in {429, 500, 502, 503, 504},
            error=f"SendGrid returned HTTP {code}",
        )
    except Exception as exc:
        status_code = getattr(exc, "status_code", None)
        retryable = status_code in {429, 500, 502, 503, 504} or status_code is None
        return ProviderSendResult(
            ok=False,
            provider="sendgrid",
            provider_status=f"http_{status_code}" if status_code else "error",
            retryable=retryable,
            error=str(exc)[:300],
        )


def verify_sendgrid_signature(payload_bytes: bytes, signature: str, timestamp: str) -> bool:
    """Verify SendGrid Event Webhook ECDSA signature when SENDGRID_EVENT_WEBHOOK_SECRET is set."""
    if not settings.SENDGRID_EVENT_WEBHOOK_SECRET or not signature or not timestamp:
        return False
    try:
        from sendgrid.helpers.eventwebhook import EventWebhook
        ew = EventWebhook()
        key = ew.convert_public_key_to_ecdsa(settings.SENDGRID_EVENT_WEBHOOK_SECRET)
        return bool(ew.verify_signature(payload_bytes.decode("utf-8"), signature, timestamp, key))
    except Exception:
        return False
