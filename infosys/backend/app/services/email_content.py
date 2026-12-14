"""Shared Verdant email layout for transactional and scheduled notifications."""

from datetime import datetime
from ipaddress import ip_address
from pathlib import Path
from urllib.parse import urlsplit

from jinja2 import Environment, FileSystemLoader, StrictUndefined, select_autoescape

from app.core.config import settings

_environment = Environment(
    loader=FileSystemLoader(Path(__file__).resolve().parents[1] / "templates" / "email"),
    autoescape=select_autoescape(["html"]),
    undefined=StrictUndefined,
)


def facts(*items):
    return [(label, str(value)) for label, value in items if value is not None and value != ""]


def measurement(value, unit):
    return f"{value:g} {unit}".strip() if value is not None else None


def _public_origin(value: str):
    try:
        url = urlsplit(value)
        host = url.hostname
        if url.scheme != "https" or not host or url.username or url.password:
            return None
        if "." not in host or host.endswith((".localhost", ".local", ".internal")):
            return None
        try:
            if not ip_address(host).is_global:
                return None
        except ValueError:
            pass
        return url.scheme, host, url.port or (443 if url.scheme == "https" else 80)
    except ValueError:
        return None


def render_email(payload: dict) -> tuple[str, str, str]:
    base_url = settings.APP_BASE_URL.rstrip("/")
    origin = _public_origin(base_url)
    target = payload.get("url", "")
    url = target if origin and _public_origin(target) == origin else ""
    sections = []
    for section in payload["sections"]:
        rows = [(label, value) for label, value in section["facts"]
                if value is not None and str(value).strip().casefold() not in {"", "unavailable"}]
        if rows:
            sections.append({"title": section["title"], "facts": rows})
    kind = payload.get("template_type", "")
    content = {**payload, "base_url": base_url if origin else "", "url": url, "sections": sections,
               "kind": kind, "action": payload.get("action", "")}
    lines = ["Verdant", content["subject"], content["timestamp"], "", content["description"]]
    if content["action"]:
        lines.extend(["", content["action"]])
    for section in sections:
        lines.extend(["", section["title"]])
        lines.extend(f"{label}: {value}" for label, value in section["facts"])
    if url:
        lines.extend(["", f'{content["link_label"]}: {url}'])
        if kind == "weekly_report":
            lines.append(f"Open Verdant: {base_url}/supervisor")
    if origin:
        lines.append(f"Notification preferences: {base_url}/settings")
    return content["subject"], "\n".join(lines), _environment.get_template("notification.html").render(**content)


def local_timestamp(instant: datetime, zone) -> str:
    from datetime import timezone

    if instant.tzinfo is None:
        instant = instant.replace(tzinfo=timezone.utc)
    return instant.astimezone(zone).strftime("%d %b %Y, %H:%M %Z (%z)")
