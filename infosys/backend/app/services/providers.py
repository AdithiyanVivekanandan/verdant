"""Multi-channel notification delivery providers: Web Push (VAPID), Twilio SMS, SendGrid Email."""

from __future__ import annotations

import html
import json
import logging
import re
from dataclasses import dataclass
from typing import Any, Optional
from urllib.parse import parse_qsl, urlencode, urlsplit
from uuid import UUID

from app.core.config import settings

INDIAN_E164_RE = re.compile(r"^\+91[6-9]\d{9}$", re.ASCII)
GENERIC_E164_RE = re.compile(r"^\+[1-9]\d{7,14}$", re.ASCII)


@dataclass
class ProviderSendResult:
    ok: bool
    provider: str
    provider_message_id: str = ""
    provider_status: str = ""
    retryable: bool = False
    permanent_invalid_destination: bool = False
    error: str = ""
    uncertain_submission: bool = False
    retry_after_seconds: int | None = None


def normalize_phone_e164(raw: str) -> str:
    """Normalize Indian 10-digit or E.164 phone numbers; raise ValueError if invalid."""
    cleaned = re.sub(r"[\s\-()]", "", (raw or "").strip())
    if re.fullmatch(r"[6-9]\d{9}", cleaned):
        cleaned = f"+91{cleaned}"
    elif re.fullmatch(r"91[6-9]\d{9}", cleaned):
        cleaned = f"+{cleaned}"
    elif re.fullmatch(r"0[6-9]\d{9}", cleaned):
        cleaned = f"+91{cleaned[1:]}"
    valid = INDIAN_E164_RE.fullmatch(cleaned) if cleaned.startswith("+91") else GENERIC_E164_RE.fullmatch(cleaned)
    if not valid:
        raise ValueError("Phone number must be a valid E.164 or 10-digit Indian mobile number")
    return cleaned


# Browser push endpoints are capabilities on known push services, never arbitrary URLs.
def is_supported_push_endpoint(endpoint: str) -> bool:
    try:
        url = urlsplit(endpoint)
        host = url.hostname or ""
        return (
            url.scheme == "https" and url.port in (None, 443)
            and url.username is None and url.password is None and not url.fragment
            and url.path.startswith("/") and (
                host == "fcm.googleapis.com"
                or host in {"updates.push.services.mozilla.com", "web.push.apple.com"}
                or host.endswith(".notify.windows.com")
            )
        )
    except ValueError:
        return False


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
    if not is_supported_push_endpoint(subscription_info.get("endpoint", "")):
        return ProviderSendResult(
            ok=False, provider="webpush", provider_status="invalid_endpoint",
            permanent_invalid_destination=True, error="Unsupported push endpoint",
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
            timeout=10,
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
            error="Push service request failed",
        )
    except Exception as exc:
        return ProviderSendResult(
            ok=False,
            provider="webpush",
            provider_status="network_error",
            retryable=True,
            error="Push service request failed",
        )


def twilio_status_callback_url(job_id: UUID) -> str:
    base = urlsplit(settings.TWILIO_STATUS_CALLBACK_URL)
    query = [(key, value) for key, value in parse_qsl(base.query, keep_blank_values=True) if key != "job_id"]
    return base._replace(query=urlencode([*query, ("job_id", str(job_id))])).geturl()


def validate_twilio_config() -> str:
    """Return a redacted configuration error, or an empty string."""
    for name, prefix in (
        ("TWILIO_ACCOUNT_SID", "AC"), ("TWILIO_API_KEY_SID", "SK"),
    ):
        if not re.fullmatch(prefix + r"[0-9a-fA-F]{32}", getattr(settings, name)):
            return f"{name} is missing or invalid"
    if not settings.TWILIO_API_KEY_SECRET.strip():
        return "TWILIO_API_KEY_SECRET is missing"
    if settings.TWILIO_MESSAGING_SERVICE_SID:
        if not re.fullmatch(r"MG[0-9a-fA-F]{32}", settings.TWILIO_MESSAGING_SERVICE_SID):
            return "TWILIO_MESSAGING_SERVICE_SID is invalid"
    elif not GENERIC_E164_RE.fullmatch(settings.TWILIO_FROM_NUMBER):
        return "TWILIO_FROM_NUMBER must be in E.164 format"
    if settings.TWILIO_SMS_TEST_MODE:
        if not 1 <= settings.TWILIO_SMS_TEST_MAX_SENDS <= 2:
            return "TWILIO_SMS_TEST_MAX_SENDS must be 1 or 2"
        if not GENERIC_E164_RE.fullmatch(settings.TWILIO_SMS_ALLOWED_RECIPIENT):
            return "TWILIO_SMS_ALLOWED_RECIPIENT must be in E.164 format"
    if settings.TWILIO_STATUS_CALLBACK_URL:
        try:
            callback = urlsplit(settings.TWILIO_STATUS_CALLBACK_URL)
            if callback.scheme != "https" or not callback.hostname or callback.username or callback.fragment:
                return "TWILIO_STATUS_CALLBACK_URL must be a public HTTPS URL"
        except ValueError:
            return "TWILIO_STATUS_CALLBACK_URL is invalid"
        if not settings.TWILIO_AUTH_TOKEN:
            return "TWILIO_AUTH_TOKEN is required for callback verification"
    return ""


def reserve_sms_test_submission(engine, account_sid: str, limit: int) -> bool:
    """Commit a reservation before calling Twilio, including when the result is unknown."""
    from app.models import SmsTestBudget

    if not 1 <= limit <= 2:
        return False
    if engine.dialect.name == "postgresql":
        from sqlalchemy.dialects.postgresql import insert
    elif engine.dialect.name == "sqlite":
        from sqlalchemy.dialects.sqlite import insert
    else:
        return False
    budget = SmsTestBudget.__table__
    statement = insert(budget).values(account_sid=account_sid, submissions=1)
    statement = statement.on_conflict_do_update(
        index_elements=[budget.c.account_sid],
        set_={"submissions": budget.c.submissions + 1},
        where=budget.c.submissions < limit,
    ).returning(budget.c.submissions)
    with engine.begin() as connection:
        return connection.execute(statement).scalar_one_or_none() is not None


def twilio_client():
    from twilio.http.http_client import TwilioHttpClient
    from twilio.rest import Client

    sdk_logger = logging.Logger("verdant.twilio.transport", level=logging.CRITICAL)
    return Client(
        settings.TWILIO_API_KEY_SID, settings.TWILIO_API_KEY_SECRET,
        account_sid=settings.TWILIO_ACCOUNT_SID,
        http_client=TwilioHttpClient(timeout=10, logger=sdk_logger),
    )


def send_twilio_sms(*, to_e164: str, body: str, job_id: str, manual_test: bool = False) -> ProviderSendResult:
    """Submit through the configured sender. A provider SID indicates acceptance."""
    error = validate_twilio_config()
    if error:
        return ProviderSendResult(False, "twilio", provider_status="unconfigured", error=error)
    if not GENERIC_E164_RE.fullmatch(to_e164 or ""):
        return ProviderSendResult(
            False, "twilio", provider_status="invalid_number", permanent_invalid_destination=True,
            error="SMS destination must be in E.164 format",
        )
    if settings.TWILIO_SMS_TEST_MODE:
        if to_e164 != settings.TWILIO_SMS_ALLOWED_RECIPIENT:
            return ProviderSendResult(False, "twilio", provider_status="test_recipient_rejected", error="SMS test recipient is not allowed")
        if not manual_test:
            return ProviderSendResult(False, "twilio", provider_status="test_manual_only", error="SMS test mode requires an explicit manual submission")
    elif manual_test:
        return ProviderSendResult(False, "twilio", provider_status="test_mode_required", error="Enable SMS test mode first")

    from twilio.base.exceptions import TwilioRestException

    kwargs: dict[str, Any] = {"to": to_e164, "body": (body or "").strip()[:160]}
    if settings.TWILIO_MESSAGING_SERVICE_SID:
        kwargs["messaging_service_sid"] = settings.TWILIO_MESSAGING_SERVICE_SID
    else:
        kwargs["from_"] = settings.TWILIO_FROM_NUMBER
    if settings.TWILIO_STATUS_CALLBACK_URL:
        kwargs["status_callback"] = twilio_status_callback_url(UUID(job_id))

    client = twilio_client()
    if manual_test:
        from sqlalchemy.exc import SQLAlchemyError
        from app.core.database import engine

        try:
            allowed = reserve_sms_test_submission(
                engine, settings.TWILIO_ACCOUNT_SID, settings.TWILIO_SMS_TEST_MAX_SENDS,
            )
        except SQLAlchemyError:
            return ProviderSendResult(False, "twilio", provider_status="test_budget_unavailable", error="SMS test budget is unavailable")
        if not allowed:
            return ProviderSendResult(False, "twilio", provider_status="test_limit_reached", error="SMS test submission limit reached")
    try:
        msg = client.messages.create(**kwargs)
        if msg.sid:
            code = getattr(msg, "error_code", None)
            return ProviderSendResult(
                True, "twilio", str(msg.sid), str(msg.status or "queued"),
                error=f"Twilio error {code}" if code else "",
            )
    except TwilioRestException as exc:
        code = getattr(exc, "code", None)
        http_status = getattr(exc, "status", 500) or 500
        return ProviderSendResult(
            False, "twilio", provider_status=f"twilio_{code or 'error'}",
            retryable=http_status == 429 and not manual_test,
            uncertain_submission=http_status >= 500,
            permanent_invalid_destination=code in {21211, 21610, 21614},
            error=f"Twilio returned HTTP {http_status}",
        )
    except Exception:
        pass
    return ProviderSendResult(
        False, "twilio", provider_status="submission_unknown", uncertain_submission=True,
        error="Twilio submission could not be confirmed. Check the provider before resending.",
    )


def verify_twilio_signature(url: str, params: Any, signature: str) -> bool:
    if not settings.TWILIO_AUTH_TOKEN or not signature:
        return False
    try:
        from twilio.request_validator import RequestValidator
        validator = RequestValidator(settings.TWILIO_AUTH_TOKEN)
        return bool(validator.validate(url, params, signature))
    except Exception:
        return False


def validate_sendgrid_config() -> dict[str, Any]:
    """Validate SendGrid configuration without exposing secret values."""
    missing: list[str] = []
    if not (settings.SENDGRID_API_KEY or "").strip():
        missing.append("SENDGRID_API_KEY")
    if not (settings.SENDGRID_FROM_EMAIL or "").strip():
        missing.append("SENDGRID_FROM_EMAIL")
    return {
        "configured": len(missing) == 0,
        "missing": missing,
        "from_email_configured": bool((settings.SENDGRID_FROM_EMAIL or "").strip()),
        "from_name": settings.SENDGRID_FROM_NAME,
        "template_id_configured": bool((settings.SENDGRID_TEMPLATE_ID or "").strip()),
        "webhook_verification_configured": bool(settings.sendgrid_webhook_key),
    }


def _resolve_email_template_kind(payload: dict[str, Any]) -> str:
    explicit = str(payload.get("template_type") or "").strip().lower()
    if explicit in {
        "drought_warning",
        "critical_drought",
        "over_watering",
        "sensor_failure",
        "daily_farm_summary",
        "alert_resolution",
        "supervisor_farm_summary",
    }:
        return explicit
    atype = str(payload.get("alert_type") or "").lower()
    sev = str(payload.get("severity") or "warning").lower()
    if atype in {"moisture_high", "heavy_rain_forecast"}:
        return "over_watering"
    if atype == "sensor_stale":
        return "sensor_failure"
    if sev == "critical":
        return "critical_drought"
    return "drought_warning"


def build_alert_email_bodies(payload: dict[str, Any]) -> tuple[str, str, str]:
    """Return (subject, plain_text, html_body) for any of the 7 Verdant SendGrid email types."""
    if "sections" in payload:
        from app.services.email_content import render_email

        return render_email(payload)
    kind = _resolve_email_template_kind(payload)
    severity = str(payload.get("severity", "warning")).upper()
    title = str(payload.get("title", "Verdant Field Alert"))
    field_name = str(payload.get("field_name", "Field"))
    crop_type = str(payload.get("crop_type", "Crop"))
    desc = str(payload.get("description", ""))
    recommended_action = str(payload.get("recommended_action", ""))
    observed = payload.get("observed_value")
    threshold = payload.get("threshold_value")
    unit = str(payload.get("unit", ""))
    created_at = str(payload.get("created_at", ""))
    alert_url = str(payload.get("url", f"{settings.APP_BASE_URL.rstrip('/')}/alerts"))
    model_name = str(payload.get("model_name", ""))
    model_version = str(payload.get("model_version", ""))
    horizon = payload.get("prediction_horizon")
    confidence = payload.get("confidence")

    accent_map = {
        "critical_drought": ("#991B1B", "#FEF2F2", "CRITICAL DROUGHT ALERT"),
        "drought_warning": ("#B45309", "#FFFBEB", "DROUGHT RISK WARNING"),
        "over_watering": ("#0369A1", "#F0F9FF", "OVER-WATERING ALERT"),
        "sensor_failure": ("#6D28D9", "#F5F3FF", "SENSOR TELEMETRY FAILURE"),
        "alert_resolution": ("#166534", "#F0FDF4", "ALERT RESOLVED"),
        "daily_farm_summary": ("#184E3B", "#F7F5EE", "DAILY FARM ALERT SUMMARY"),
        "supervisor_farm_summary": ("#184E3B", "#F7F5EE", "SUPERVISOR FARM-WIDE SUMMARY"),
    }
    badge_color, badge_bg, kind_label = accent_map.get(kind, ("#184E3B", "#F7F5EE", "FIELD ALERT"))

    if kind == "alert_resolution":
        subject = f"[RESOLVED] {title} — {field_name}"
    elif kind == "daily_farm_summary":
        subject = f"[Verdant Daily Summary] {title}"
    elif kind == "supervisor_farm_summary":
        subject = f"[Verdant Supervisor Summary] {title}"
    else:
        subject = f"[{severity}] {title}"

    obs_line = (
        f"Current Measurement: {observed} {unit} (Target/Threshold: {threshold} {unit})"
        if observed is not None and threshold is not None
        else (f"Current Measurement: {observed} {unit}" if observed is not None else "")
    )
    pred_line = ""
    if model_name and horizon:
        conf_pct = f"{int(float(confidence) * 100)}%" if confidence is not None else "n/a"
        pred_line = f"Prediction: {model_name} {model_version} ({horizon}h horizon, confidence {conf_pct})"

    summary_rows = payload.get("summary_items") or []
    summary_plain = ""
    summary_html = ""
    if isinstance(summary_rows, list) and summary_rows:
        summary_plain = "\n".join(f"- {r.get('field_name', 'Field')}: {r.get('title', '')} [{r.get('severity', '')}]" for r in summary_rows[:15])
        summary_html = (
            '<table style="width:100%;border-collapse:collapse;margin-top:10px;font-size:13px;">'
            '<thead><tr style="background:#EEF2EC;text-align:left;"><th style="padding:6px 8px;">Field</th><th style="padding:6px 8px;">Alert</th><th style="padding:6px 8px;">Severity</th></tr></thead><tbody>'
            + "".join(
                f'<tr style="border-top:1px solid #E2E0D8;"><td style="padding:6px 8px;">{html.escape(str(r.get("field_name", "")))}</td>'
                f'<td style="padding:6px 8px;">{html.escape(str(r.get("title", "")))}</td>'
                f'<td style="padding:6px 8px;font-weight:600;">{html.escape(str(r.get("severity", "")).upper())}</td></tr>'
                for r in summary_rows[:15]
            )
            + "</tbody></table>"
        )

    plain = (
        f"Verdant Farming Intelligence — {kind_label}\n"
        f"Field: {field_name} | Crop: {crop_type}\n"
        f"Severity: {severity}\n"
        f"{title}\n\n"
        f"{desc}\n"
        f"{obs_line}\n"
        f"{pred_line}\n"
        f"{f'Recommended Action: {recommended_action}' if recommended_action else ''}\n"
        f"{summary_plain}\n"
        f"Timestamp: {created_at}\n"
        f"View in Verdant: {alert_url}\n"
    )
    html_body = f"""
    <div style="font-family:Arial,Helvetica,sans-serif;max-width:600px;margin:0 auto;padding:22px;background:#F7F5EE;color:#171B17;border-radius:12px;">
      <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:10px;">
        <span style="font-size:11px;font-weight:700;color:#184E3B;letter-spacing:0.08em;">VERDANT FARMING INTELLIGENCE</span>
        <span style="display:inline-block;padding:3px 9px;border-radius:999px;font-size:11px;font-weight:700;background:{badge_bg};color:{badge_color};border:1px solid {badge_color}33;">{html.escape(kind_label)}</span>
      </div>
      <h2 style="margin:8px 0 6px;font-size:19px;line-height:1.3;">[{html.escape(severity)}] {html.escape(title)}</h2>
      <p style="margin:0 0 12px;color:#373E37;font-size:14px;">Field: <strong>{html.escape(field_name)}</strong> &middot; Crop: <strong>{html.escape(crop_type)}</strong></p>
      <div style="background:#FFFEFA;border:1px solid #E2E0D8;border-radius:8px;padding:15px;font-size:14px;line-height:1.55;">
        <p style="margin:0 0 10px;">{html.escape(desc)}</p>
        {f'<p style="margin:0 0 6px;font-family:monospace;font-size:13px;background:#F5F4EE;padding:6px 8px;border-radius:6px;">{html.escape(obs_line)}</p>' if obs_line else ''}
        {f'<p style="margin:0 0 8px;color:#4B5563;font-size:13px;">{html.escape(pred_line)}</p>' if pred_line else ''}
        {f'<p style="margin:8px 0 6px;padding:8px 10px;background:#F0FDF4;border-left:3px solid #184E3B;font-size:13px;"><strong>Recommended Action:</strong> {html.escape(recommended_action)}</p>' if recommended_action else ''}
        {summary_html}
        <p style="margin:10px 0 0;color:#707873;font-size:12px;">Timestamp: {html.escape(created_at)}</p>
      </div>
      <div style="margin-top:16px;">
        <a href="{html.escape(alert_url)}" style="display:inline-block;padding:10px 18px;background:#184E3B;color:#FFFFFF;text-decoration:none;border-radius:8px;font-weight:600;font-size:14px;">
          Open in Verdant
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
        if (settings.SENDGRID_TEMPLATE_ID or "").strip():
            from sendgrid.helpers.mail import TemplateId
            mail.template_id = TemplateId(settings.SENDGRID_TEMPLATE_ID.strip())
            mail.dynamic_template_data = {
                "subject": subject,
                "severity": str(payload.get("severity", "warning")).upper(),
                "title": str(payload.get("title", "Verdant Alert")),
                "field_name": str(payload.get("field_name", "Field")),
                "crop_type": str(payload.get("crop_type", "Crop")),
                "description": str(payload.get("description", "")),
                "recommended_action": str(payload.get("recommended_action", "")),
                "url": str(payload.get("url", f"{settings.APP_BASE_URL.rstrip('/')}/alerts")),
            }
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
    """Verify SendGrid Event Webhook ECDSA signature using SENDGRID_WEBHOOK_VERIFICATION_KEY or SENDGRID_EVENT_WEBHOOK_SECRET."""
    key_str = settings.sendgrid_webhook_key
    if not key_str or not signature or not timestamp:
        return False
    try:
        from sendgrid.helpers.eventwebhook import EventWebhook
        ew = EventWebhook()
        key = ew.convert_public_key_to_ecdsa(key_str)
        return bool(ew.verify_signature(payload_bytes.decode("utf-8"), signature, timestamp, key))
    except Exception:
        return False
