from __future__ import annotations

import base64
from datetime import datetime, timezone
from typing import Optional

import httpx
from cryptography.hazmat.backends import default_backend
from cryptography.hazmat.primitives.asymmetric.ec import EllipticCurvePublicKey, SECP256R1
from cryptography.hazmat.primitives.asymmetric.rsa import RSAPublicNumbers
from cryptography.hazmat.primitives.serialization import Encoding, PublicFormat
from jose import jwt

from app.core.config import settings

_jwks_cache: Optional[dict] = None
_jwks_cache_time: Optional[datetime] = None


def _b64url_decode_bytes(data: str) -> bytes:
    data += "=" * (-len(data) % 4)
    return base64.urlsafe_b64decode(data)


def _b64url_decode_uint(data: str) -> int:
    return int.from_bytes(_b64url_decode_bytes(data), "big")


async def fetch_jwks() -> dict:
    global _jwks_cache, _jwks_cache_time
    now = datetime.now(timezone.utc)
    if _jwks_cache is not None and _jwks_cache_time is not None:
        if (now - _jwks_cache_time).total_seconds() < 3600:
            return _jwks_cache
    if not settings.SUPABASE_URL:
        raise ValueError("SUPABASE_URL is not configured")
    jwks_url = f"{settings.SUPABASE_URL.rstrip('/')}/auth/v1/.well-known/jwks.json"
    async with httpx.AsyncClient(timeout=10) as client:
        resp = await client.get(jwks_url)
        resp.raise_for_status()
        _jwks_cache = resp.json()
        _jwks_cache_time = now
        return _jwks_cache


def _public_key_pem(jwks: dict, kid: str) -> Optional[tuple[str, str]]:
    keys = jwks.get("keys", []) if isinstance(jwks, dict) else []
    key = next((k for k in keys if k.get("kid") == kid), None)
    if not key:
        return None
    kty = key.get("kty")
    if kty == "RSA":
        numbers = RSAPublicNumbers(_b64url_decode_uint(key["e"]), _b64url_decode_uint(key["n"]))
        pem = numbers.public_key(default_backend()).public_bytes(Encoding.PEM, PublicFormat.SubjectPublicKeyInfo).decode("ascii")
        return (pem, "RS256")
    if kty == "EC" and key.get("crv") == "P-256":
        encoded = b"\x04" + _b64url_decode_bytes(key["x"]) + _b64url_decode_bytes(key["y"])
        pub = EllipticCurvePublicKey.from_encoded_point(SECP256R1(), encoded)
        pem = pub.public_bytes(Encoding.PEM, PublicFormat.SubjectPublicKeyInfo).decode("ascii")
        return (pem, "ES256")
    return None


async def verify_supabase_jwt(token: str) -> Optional[dict]:
    try:
        unverified = jwt.get_unverified_header(token)
        alg = unverified.get("alg", "")
        if alg == "HS256" and settings.SUPABASE_JWT_SECRET:
            return jwt.decode(
                token,
                settings.SUPABASE_JWT_SECRET,
                algorithms=["HS256"],
                audience="authenticated",
                options={"verify_signature": True, "verify_aud": True, "verify_iss": False},
            )
        kid = unverified.get("kid")
        if not kid:
            return None
        jwks = await fetch_jwks()
        res = _public_key_pem(jwks, kid)
        if not res:
            return None
        pem, algorithm = res
        issuer = f"{settings.SUPABASE_URL.rstrip('/')}/auth/v1"
        return jwt.decode(
            token,
            pem,
            algorithms=[algorithm],
            audience="authenticated",
            issuer=issuer,
            options={"verify_signature": True, "verify_aud": True, "verify_iss": True},
        )
    except Exception:
        return None


async def extract_user_id(token: str) -> Optional[str]:
    payload = await verify_supabase_jwt(token)
    return payload.get("sub") if payload else None
