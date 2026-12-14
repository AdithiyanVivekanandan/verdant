"""Provider-Independent Email Delivery Abstraction, SendGrid & Resend Adapters, and Failover Router.

Implements:
- Common EmailProvider interface for SendGrid (primary) and Resend (secondary fallback).
- Explicit error classification (ACCEPTED, AUTHENTICATION_ERROR, CONFIGURATION_ERROR,
  RATE_LIMITED, PROVIDER_UNAVAILABLE, DEFINITIVE_REJECTION, NETWORK_TIMEOUT, UNKNOWN_SUBMISSION_STATUS).
- Safe failover decision logic that prevents blind duplicate sends on ambiguous timeouts.
- Official SendGrid ECDSA and Resend/Svix HMAC-SHA256 webhook signature verification.
"""

from __future__ import annotations

import base64
import hashlib
import hmac
import re
import socket
import time
from abc import ABC, abstractmethod
from dataclasses import dataclass, field
from datetime import datetime, timezone
from enum import Enum
from typing import Any, Optional

from app.core.config import settings
from app.services.providers import build_alert_email_bodies

EMAIL_RE = re.compile(r"^[^@\s]+@[^@\s]+\.[^@\s]+$")


class EmailErrorCategory(str, Enum):
    ACCEPTED = "ACCEPTED"
    AUTHENTICATION_ERROR = "AUTHENTICATION_ERROR"
    CONFIGURATION_ERROR = "CONFIGURATION_ERROR"
    RATE_LIMITED = "RATE_LIMITED"
    PROVIDER_UNAVAILABLE = "PROVIDER_UNAVAILABLE"
    DEFINITIVE_REJECTION = "DEFINITIVE_REJECTION"
    NETWORK_TIMEOUT = "NETWORK_TIMEOUT"
    UNKNOWN_SUBMISSION_STATUS = "UNKNOWN_SUBMISSION_STATUS"


@dataclass
class EmailSendRequest:
    to_email: str
    payload: dict[str, Any]
    logical_notification_id: str
    alert_id: str
    subject: str = ""
    plain_text: str = ""
    html_body: str = ""


@dataclass
class EmailSendResult:
    ok: bool
    provider_name: str
    provider_message_id: str = ""
    submission_status: str = "failed"  # accepted | deferred | failed | unknown
    error_category: EmailErrorCategory = EmailErrorCategory.UNKNOWN_SUBMISSION_STATUS
    error_details: str = ""
    retryable: bool = False
    retry_after_seconds: Optional[int] = None
    permanent_invalid_destination: bool = False
    ambiguous_submission: bool = False
    failover_reason: str = ""


@dataclass
class NormalizedEmailEvent:
    provider: str
    provider_event_id: str
    provider_message_id: str
    logical_notification_id: str
    event_type: str  # accepted | delivered | deferred | bounced | failed | suppressed | unsubscribe
    reason: str = ""
    timestamp_iso: str = ""
    raw_payload: dict[str, Any] = field(default_factory=dict)


def _sanitize_error(msg: Any) -> str:
    txt = str(msg or "")
    for secret in [settings.SENDGRID_API_KEY, settings.RESEND_API_KEY]:
        if secret and len(secret) > 6 and secret in txt:
            txt = txt.replace(secret, "[REDACTED]")
    return txt[:300]


def _is_timeout_exc(exc: Exception) -> bool:
    if isinstance(exc, (TimeoutError, socket.timeout)):
        return True
    name = type(exc).__name__.lower()
    msg = str(exc).lower()
    return "timeout" in name or "timed out" in msg


class EmailProvider(ABC):
    name: str = ""

    @abstractmethod
    def health_check(self) -> dict[str, Any]:
        ...

    @abstractmethod
    def send_email(self, req: EmailSendRequest) -> EmailSendResult:
        ...

    @abstractmethod
    def verify_webhook(self, raw_body: bytes, headers: dict[str, str]) -> bool:
        ...

    @abstractmethod
    def parse_webhook_events(self, payload: Any, headers: dict[str, str]) -> list[NormalizedEmailEvent]:
        ...


class SendGridEmailProvider(EmailProvider):
    name = "sendgrid"

    def health_check(self) -> dict[str, Any]:
        missing: list[str] = []
        if not (settings.SENDGRID_API_KEY or "").strip():
            missing.append("SENDGRID_API_KEY")
        if not (settings.SENDGRID_FROM_EMAIL or "").strip():
            missing.append("SENDGRID_FROM_EMAIL")
        return {
            "provider": self.name,
            "configured": len(missing) == 0,
            "missing": missing,
            "from_email_configured": bool((settings.SENDGRID_FROM_EMAIL or "").strip()),
            "from_name": settings.SENDGRID_FROM_NAME,
            "template_id_configured": bool((settings.SENDGRID_TEMPLATE_ID or "").strip()),
            "webhook_verification_configured": bool(settings.sendgrid_webhook_key),
        }

    def send_email(self, req: EmailSendRequest) -> EmailSendResult:
        if not (settings.SENDGRID_API_KEY or "").strip() or not (settings.SENDGRID_FROM_EMAIL or "").strip():
            return EmailSendResult(
                ok=False,
                provider_name=self.name,
                submission_status="failed",
                error_category=EmailErrorCategory.CONFIGURATION_ERROR,
                error_details="SendGrid API key or verified sender email is not configured",
                retryable=False,
            )
        if not req.to_email or not EMAIL_RE.match(req.to_email.strip()):
            return EmailSendResult(
                ok=False,
                provider_name=self.name,
                submission_status="failed",
                error_category=EmailErrorCategory.DEFINITIVE_REJECTION,
                error_details="Invalid recipient email address",
                retryable=False,
                permanent_invalid_destination=True,
            )

        try:
            from sendgrid import SendGridAPIClient
            from sendgrid.helpers.mail import Content, CustomArg, Email, Mail, TemplateId, To
        except ImportError as exc:
            return EmailSendResult(
                ok=False,
                provider_name=self.name,
                submission_status="failed",
                error_category=EmailErrorCategory.CONFIGURATION_ERROR,
                error_details=f"sendgrid SDK missing: {exc}",
                retryable=False,
            )

        subject = req.subject
        plain = req.plain_text
        html_body = req.html_body
        if not subject or not plain or not html_body:
            subject, plain, html_body = build_alert_email_bodies(req.payload)

        try:
            mail = Mail(
                from_email=Email(settings.SENDGRID_FROM_EMAIL, settings.SENDGRID_FROM_NAME),
                to_emails=To(req.to_email.strip()),
                subject=subject,
                plain_text_content=Content("text/plain", plain),
                html_content=Content("text/html", html_body),
            )
            if "sections" not in req.payload and (settings.SENDGRID_TEMPLATE_ID or "").strip():
                mail.template_id = TemplateId(settings.SENDGRID_TEMPLATE_ID.strip())
                mail.dynamic_template_data = {
                    "subject": subject,
                    "severity": str(req.payload.get("severity", "warning")).upper(),
                    "title": str(req.payload.get("title", "Verdant Alert")),
                    "field_name": str(req.payload.get("field_name", "Field")),
                    "crop_type": str(req.payload.get("crop_type", "Crop")),
                    "description": str(req.payload.get("description", "")),
                    "recommended_action": str(req.payload.get("recommended_action", "")),
                    "url": str(req.payload.get("url", f"{settings.APP_BASE_URL.rstrip('/')}/alerts")),
                }
            mail.add_custom_arg(CustomArg("notification_job_id", req.logical_notification_id))
            if req.alert_id:
                mail.add_custom_arg(CustomArg("alert_id", req.alert_id))

            sg = SendGridAPIClient(settings.SENDGRID_API_KEY)
            resp = sg.client.mail.send.post(request_body=mail.get())
            code = int(resp.status_code)
            headers = getattr(resp, "headers", {}) or {}
            msg_id = str(headers.get("X-Message-Id") or headers.get("x-message-id") or "")

            if 200 <= code < 300:
                return EmailSendResult(
                    ok=True,
                    provider_name=self.name,
                    provider_message_id=msg_id,
                    submission_status="accepted",
                    error_category=EmailErrorCategory.ACCEPTED,
                )
            return self._classify_http_failure(code, headers, f"SendGrid returned HTTP {code}")
        except Exception as exc:
            if _is_timeout_exc(exc):
                return EmailSendResult(
                    ok=False,
                    provider_name=self.name,
                    submission_status="unknown",
                    error_category=EmailErrorCategory.NETWORK_TIMEOUT,
                    error_details=_sanitize_error(exc),
                    retryable=True,
                    ambiguous_submission=True,
                )
            code = getattr(exc, "status_code", None)
            if code is not None:
                headers = getattr(exc, "headers", {}) or {}
                return self._classify_http_failure(int(code), headers, _sanitize_error(exc))
            return EmailSendResult(
                ok=False,
                provider_name=self.name,
                submission_status="unknown",
                error_category=EmailErrorCategory.UNKNOWN_SUBMISSION_STATUS,
                error_details=_sanitize_error(exc),
                retryable=True,
                ambiguous_submission=True,
            )

    def _classify_http_failure(self, code: int, headers: dict[str, Any], detail: str) -> EmailSendResult:
        if code in {401, 403}:
            return EmailSendResult(
                ok=False,
                provider_name=self.name,
                submission_status="failed",
                error_category=EmailErrorCategory.AUTHENTICATION_ERROR,
                error_details=detail,
                retryable=False,
            )
        if code == 429:
            ra = headers.get("Retry-After") or headers.get("retry-after")
            retry_after = int(ra) if ra and str(ra).isdigit() else 60
            return EmailSendResult(
                ok=False,
                provider_name=self.name,
                submission_status="deferred",
                error_category=EmailErrorCategory.RATE_LIMITED,
                error_details=detail,
                retryable=True,
                retry_after_seconds=retry_after,
            )
        if 400 <= code < 500:
            return EmailSendResult(
                ok=False,
                provider_name=self.name,
                submission_status="failed",
                error_category=EmailErrorCategory.DEFINITIVE_REJECTION,
                error_details=detail,
                retryable=False,
            )
        if code >= 500:
            return EmailSendResult(
                ok=False,
                provider_name=self.name,
                submission_status="failed",
                error_category=EmailErrorCategory.PROVIDER_UNAVAILABLE,
                error_details=detail,
                retryable=True,
            )
        return EmailSendResult(
            ok=False,
            provider_name=self.name,
            submission_status="unknown",
            error_category=EmailErrorCategory.UNKNOWN_SUBMISSION_STATUS,
            error_details=detail,
            retryable=True,
            ambiguous_submission=True,
        )

    def verify_webhook(self, raw_body: bytes, headers: dict[str, str]) -> bool:
        key_str = settings.sendgrid_webhook_key
        sig = headers.get("x-twilio-email-event-webhook-signature") or headers.get("X-Twilio-Email-Event-Webhook-Signature") or ""
        ts = headers.get("x-twilio-email-event-webhook-timestamp") or headers.get("X-Twilio-Email-Event-Webhook-Timestamp") or ""
        if not key_str or not sig or not ts:
            return False
        try:
            from sendgrid.helpers.eventwebhook import EventWebhook
            ew = EventWebhook()
            key = ew.convert_public_key_to_ecdsa(key_str)
            return bool(ew.verify_signature(raw_body.decode("utf-8"), sig, ts, key))
        except Exception:
            return False

    def parse_webhook_events(self, payload: Any, headers: dict[str, str]) -> list[NormalizedEmailEvent]:
        if not isinstance(payload, list):
            return []
        events: list[NormalizedEmailEvent] = []
        for ev in payload:
            if not isinstance(ev, dict):
                continue
            sg_event_id = str(ev.get("sg_event_id") or "")
            if not sg_event_id:
                continue
            ev_type = str(ev.get("event") or "unknown").lower()
            mapped = ev_type
            if ev_type == "processed":
                mapped = "accepted"
            elif ev_type == "bounce":
                mapped = "bounced"
            elif ev_type in {"dropped", "spamreport"}:
                mapped = "suppressed"
            elif ev_type == "blocked":
                mapped = "failed"
            elif ev_type in {"unsubscribe", "group_unsubscribe"}:
                mapped = "unsubscribe"
            try:
                timestamp = datetime.fromtimestamp(float(ev["timestamp"]), tz=timezone.utc).isoformat()
            except (KeyError, ValueError, TypeError, OSError, OverflowError):
                timestamp = ""
            events.append(
                NormalizedEmailEvent(
                    provider=self.name,
                    provider_event_id=sg_event_id,
                    provider_message_id=str(ev.get("sg_message_id") or "").split(".")[0],
                    logical_notification_id=str(ev.get("notification_job_id") or ""),
                    event_type=mapped,
                    reason=str(ev.get("reason") or ""),
                    timestamp_iso=timestamp,
                    raw_payload=ev,
                )
            )
        return events


class ResendEmailProvider(EmailProvider):
    name = "resend"

    def health_check(self) -> dict[str, Any]:
        missing: list[str] = []
        if not (settings.RESEND_API_KEY or "").strip():
            missing.append("RESEND_API_KEY")
        if not (settings.RESEND_FROM_EMAIL or "").strip():
            missing.append("RESEND_FROM_EMAIL")
        return {
            "provider": self.name,
            "configured": len(missing) == 0,
            "missing": missing,
            "from_email_configured": bool((settings.RESEND_FROM_EMAIL or "").strip()),
            "from_name": settings.RESEND_FROM_NAME,
            "webhook_verification_configured": bool((settings.RESEND_WEBHOOK_SECRET or "").strip()),
        }

    def send_email(self, req: EmailSendRequest) -> EmailSendResult:
        if not (settings.RESEND_API_KEY or "").strip() or not (settings.RESEND_FROM_EMAIL or "").strip():
            return EmailSendResult(
                ok=False,
                provider_name=self.name,
                submission_status="failed",
                error_category=EmailErrorCategory.CONFIGURATION_ERROR,
                error_details="Resend API key or verified sender email is not configured",
                retryable=False,
            )
        if not req.to_email or not EMAIL_RE.match(req.to_email.strip()):
            return EmailSendResult(
                ok=False,
                provider_name=self.name,
                submission_status="failed",
                error_category=EmailErrorCategory.DEFINITIVE_REJECTION,
                error_details="Invalid recipient email address",
                retryable=False,
                permanent_invalid_destination=True,
            )

        try:
            import resend
        except ImportError as exc:
            return EmailSendResult(
                ok=False,
                provider_name=self.name,
                submission_status="failed",
                error_category=EmailErrorCategory.CONFIGURATION_ERROR,
                error_details=f"resend SDK missing: {exc}",
                retryable=False,
            )

        subject = req.subject
        plain = req.plain_text
        html_body = req.html_body
        if not subject or not plain or not html_body:
            subject, plain, html_body = build_alert_email_bodies(req.payload)

        from_header = settings.RESEND_FROM_EMAIL.strip()
        if settings.RESEND_FROM_NAME and "<" not in from_header:
            from_header = f"{settings.RESEND_FROM_NAME} <{from_header}>"
        try:
            resend.api_key = settings.RESEND_API_KEY.strip()
            params: dict[str, Any] = {
                "from": from_header,
                "to": [req.to_email.strip()],
                "subject": subject,
                "html": html_body,
                "text": plain,
                "headers": {"X-Entity-Ref-ID": req.logical_notification_id},
                "tags": [
                    {"name": "notification_job_id", "value": req.logical_notification_id},
                ],
            }
            if req.alert_id:
                params["tags"].append({"name": "alert_id", "value": req.alert_id})
            resp = resend.Emails.send(params, {"idempotency_key": f"verdant/{req.logical_notification_id}"})
            msg_id = str((resp.get("id") if isinstance(resp, dict) else getattr(resp, "id", None)) or "")
            if msg_id:
                return EmailSendResult(
                    ok=True,
                    provider_name=self.name,
                    provider_message_id=msg_id,
                    submission_status="accepted",
                    error_category=EmailErrorCategory.ACCEPTED,
                )
            return EmailSendResult(
                ok=False,
                provider_name=self.name,
                submission_status="unknown",
                error_category=EmailErrorCategory.UNKNOWN_SUBMISSION_STATUS,
                error_details="Resend response did not include an email id",
                retryable=True,
                ambiguous_submission=True,
            )
        except Exception as exc:
            if _is_timeout_exc(exc):
                return EmailSendResult(
                    ok=False,
                    provider_name=self.name,
                    submission_status="unknown",
                    error_category=EmailErrorCategory.NETWORK_TIMEOUT,
                    error_details=_sanitize_error(exc),
                    retryable=True,
                    ambiguous_submission=True,
                )
            code = getattr(exc, "code", None) or getattr(exc, "status_code", None)
            if isinstance(code, str) and code.isdecimal():
                code = int(code)
            if isinstance(code, int):
                if code == 409 and getattr(exc, "error_type", "") == "concurrent_idempotent_requests":
                    return EmailSendResult(
                        ok=False, provider_name=self.name, submission_status="unknown",
                        error_category=EmailErrorCategory.UNKNOWN_SUBMISSION_STATUS, error_details=_sanitize_error(exc),
                        retryable=True, ambiguous_submission=True,
                    )
                if code in {401, 403}:
                    return EmailSendResult(
                        ok=False,
                        provider_name=self.name,
                        submission_status="failed",
                        error_category=EmailErrorCategory.AUTHENTICATION_ERROR,
                        error_details=_sanitize_error(exc),
                        retryable=False,
                    )
                if code == 429:
                    return EmailSendResult(
                        ok=False,
                        provider_name=self.name,
                        submission_status="deferred",
                        error_category=EmailErrorCategory.RATE_LIMITED,
                        error_details=_sanitize_error(exc),
                        retryable=True,
                        retry_after_seconds=60,
                    )
                if 400 <= code < 500:
                    return EmailSendResult(
                        ok=False,
                        provider_name=self.name,
                        submission_status="failed",
                        error_category=EmailErrorCategory.DEFINITIVE_REJECTION,
                        error_details=_sanitize_error(exc),
                        retryable=False,
                    )
                if code >= 500:
                    return EmailSendResult(
                        ok=False,
                        provider_name=self.name,
                        submission_status="failed",
                        error_category=EmailErrorCategory.PROVIDER_UNAVAILABLE,
                        error_details=_sanitize_error(exc),
                        retryable=True,
                    )
            return EmailSendResult(
                ok=False,
                provider_name=self.name,
                submission_status="unknown",
                error_category=EmailErrorCategory.UNKNOWN_SUBMISSION_STATUS,
                error_details=_sanitize_error(exc),
                retryable=True,
                ambiguous_submission=True,
            )

    def verify_webhook(self, raw_body: bytes, headers: dict[str, str]) -> bool:
        """Verify Resend/Svix HMAC-SHA256 webhook signature per official Resend documentation."""
        secret = (settings.RESEND_WEBHOOK_SECRET or "").strip()
        svix_id = headers.get("svix-id") or headers.get("Svix-Id") or ""
        svix_ts = headers.get("svix-timestamp") or headers.get("Svix-Timestamp") or ""
        svix_sig = headers.get("svix-signature") or headers.get("Svix-Signature") or ""
        if not secret or not svix_id or not svix_ts or not svix_sig:
            return False
        try:
            ts_int = int(svix_ts)
            if abs(time.time() - ts_int) > 300:
                return False
            key_b64 = secret[len("whsec_"):] if secret.startswith("whsec_") else secret
            key_bytes = base64.b64decode(key_b64)
            signed_content = f"{svix_id}.{svix_ts}.{raw_body.decode('utf-8')}".encode("utf-8")
            expected = base64.b64encode(hmac.new(key_bytes, signed_content, hashlib.sha256).digest()).decode("utf-8")
            for part in svix_sig.split(" "):
                if "," in part:
                    ver, sig_val = part.split(",", 1)
                    if ver == "v1" and hmac.compare_digest(expected, sig_val):
                        return True
            return False
        except Exception:
            return False

    def parse_webhook_events(self, payload: Any, headers: dict[str, str]) -> list[NormalizedEmailEvent]:
        if not isinstance(payload, dict):
            return []
        ev_type = str(payload.get("type") or "").lower()
        data = payload.get("data") or {}
        if not isinstance(data, dict):
            return []
        svix_id = headers.get("svix-id") or headers.get("Svix-Id") or ""
        email_id = str(data.get("email_id") or "")
        ev_id = svix_id or f"{ev_type}:{email_id}"
        if not ev_id:
            return []

        tags = data.get("tags") or {}
        logical_id = ""
        if isinstance(tags, dict):
            logical_id = str(tags.get("notification_job_id") or "")
        elif isinstance(tags, list):
            for t in tags:
                if isinstance(t, dict) and t.get("name") == "notification_job_id":
                    logical_id = str(t.get("value") or "")

        type_map = {
            "email.sent": "accepted",
            "email.delivered": "delivered",
            "email.delivery_delayed": "deferred",
            "email.bounced": "bounced",
            "email.complained": "complained",
            "email.failed": "failed",
            "email.suppressed": "suppressed",
        }
        mapped = type_map.get(ev_type, ev_type)
        reason = ""
        if isinstance(data.get("bounce"), dict):
            reason = str(data["bounce"].get("message") or "")
        return [
            NormalizedEmailEvent(
                provider=self.name,
                provider_event_id=ev_id,
                provider_message_id=email_id,
                logical_notification_id=logical_id,
                event_type=mapped,
                reason=reason,
                timestamp_iso=str(payload.get("created_at") or ""),
                raw_payload=payload,
            )
        ]


_PROVIDER_REGISTRY: dict[str, EmailProvider] = {
    "sendgrid": SendGridEmailProvider(),
    "resend": ResendEmailProvider(),
}
_UNHEALTHY_UNTIL: dict[str, float] = {}


def get_email_provider(name: str) -> Optional[EmailProvider]:
    return _PROVIDER_REGISTRY.get((name or "").strip().lower())


def reset_provider_health_cache() -> None:
    _UNHEALTHY_UNTIL.clear()


def send_email_with_failover(
    req: EmailSendRequest,
    *,
    primary_provider: Optional[EmailProvider] = None,
    fallback_provider: Optional[EmailProvider] = None,
) -> list[EmailSendResult]:
    """Execute primary email send and safe automatic failover according to error classification.

    Returns ordered list of EmailSendResult (1 item if no failover attempted, 2 items if failover ran).
    """
    primary = primary_provider or get_email_provider(settings.EMAIL_PRIMARY_PROVIDER) or _PROVIDER_REGISTRY["sendgrid"]
    fallback = fallback_provider or get_email_provider(settings.EMAIL_FALLBACK_PROVIDER) or _PROVIDER_REGISTRY["resend"]
    failover_enabled = bool(settings.EMAIL_FAILOVER_ENABLED) and (fallback is not None) and (fallback.name != primary.name)

    now_ts = time.monotonic()
    primary_unhealthy = _UNHEALTHY_UNTIL.get(primary.name, 0.0) > now_ts

    results: list[EmailSendResult] = []
    if primary_unhealthy and failover_enabled and fallback.health_check().get("configured"):
        fb_res = fallback.send_email(req)
        fb_res.failover_reason = f"primary_unhealthy_circuit:{primary.name}"
        results.append(fb_res)
        return results

    p_res = primary.send_email(req)
    results.append(p_res)

    # Rule 1: ACCEPTED -> stop immediately
    if p_res.ok or p_res.error_category == EmailErrorCategory.ACCEPTED:
        return results

    # Rules 6 & 7: NETWORK_TIMEOUT or UNKNOWN_SUBMISSION_STATUS -> do NOT blindly duplicate via fallback
    if p_res.ambiguous_submission or p_res.error_category in {
        EmailErrorCategory.NETWORK_TIMEOUT,
        EmailErrorCategory.UNKNOWN_SUBMISSION_STATUS,
    }:
        return results

    # Invalid destination email cannot succeed on fallback either
    if p_res.permanent_invalid_destination:
        return results

    # Mark primary unhealthy on AUTHENTICATION_ERROR
    if p_res.error_category == EmailErrorCategory.AUTHENTICATION_ERROR:
        _UNHEALTHY_UNTIL[primary.name] = now_ts + 300.0

    # Rules 2, 3, 4, 5: Attempt fallback if enabled and configured
    should_failover = failover_enabled and p_res.error_category in {
        EmailErrorCategory.DEFINITIVE_REJECTION,
        EmailErrorCategory.AUTHENTICATION_ERROR,
        EmailErrorCategory.CONFIGURATION_ERROR,
        EmailErrorCategory.PROVIDER_UNAVAILABLE,
        EmailErrorCategory.RATE_LIMITED,
    }
    if should_failover and fallback.health_check().get("configured"):
        fb_res = fallback.send_email(req)
        fb_res.failover_reason = f"{primary.name}:{p_res.error_category.value}"
        results.append(fb_res)

    return results
