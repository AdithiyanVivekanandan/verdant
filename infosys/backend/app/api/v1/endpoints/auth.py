"""1:1 Auth endpoints matching infosys/api/internal/api/auth.go."""

from __future__ import annotations

from typing import Optional
from uuid import UUID, uuid4

import httpx
from fastapi import APIRouter, Depends, Header, HTTPException, status
from jose import jwt
from pydantic import BaseModel
from sqlalchemy.orm import Session

from app.api.deps import get_current_user
from app.core.config import settings
from app.core.database import get_db
from app.core.security import extract_user_id
from app.models import Profile
from app.services.providers import normalize_phone_e164

router = APIRouter()

ALLOWED_LANGS = {"en", "hi", "kn", "ta"}
ALLOWED_THEMES = {"light", "dark", "system"}


def _serialize_profile(p: Profile) -> dict:
    return {
        "id": str(p.id),
        "supabase_user_id": str(p.supabase_user_id),
        "full_name": p.full_name,
        "email": p.email,
        "phone_e164": p.phone_e164,
        "preferred_language": p.preferred_language,
        "theme_preference": p.theme_preference,
        "location_label": p.location_label,
        "water_source": p.water_source,
        "daily_water_budget_litres": p.daily_water_budget_litres,
        "farming_practice": p.farming_practice,
        "budget_tier": p.budget_tier,
        "created_at": p.created_at.isoformat() if p.created_at else None,
        "updated_at": p.updated_at.isoformat() if p.updated_at else None,
    }


class LoginRequest(BaseModel):
    identifier: Optional[str] = None
    email: Optional[str] = None
    password: str


class RegisterRequest(BaseModel):
    email: str
    password: str
    phone_number: str
    full_name: str = ""
    preferred_language: str = "en"


class ProfileUpdate(BaseModel):
    full_name: Optional[str] = None
    preferred_language: Optional[str] = None
    theme_preference: Optional[str] = None
    location_label: Optional[str] = None
    water_source: Optional[str] = None
    daily_water_budget_litres: Optional[float] = None
    farming_practice: Optional[str] = None
    budget_tier: Optional[str] = None


@router.get("/me")
def me(current_user: Profile = Depends(get_current_user)):
    return _serialize_profile(current_user)


@router.patch("/me")
def update_me(
    payload: ProfileUpdate,
    current_user: Profile = Depends(get_current_user),
    db: Session = Depends(get_db),
):
    data = payload.model_dump(exclude_unset=True)
    if "preferred_language" in data and data["preferred_language"] not in ALLOWED_LANGS:
        raise HTTPException(status_code=422, detail="preferred_language must be one of en, hi, kn, ta")
    if "theme_preference" in data and data["theme_preference"] not in ALLOWED_THEMES:
        raise HTTPException(status_code=422, detail="theme_preference must be one of light, dark, system")
    for k, v in data.items():
        setattr(current_user, k, v)
    db.commit()
    db.refresh(current_user)
    return _serialize_profile(current_user)


@router.post("/profile")
async def ensure_profile(
    authorization: Optional[str] = Header(None),
    db: Session = Depends(get_db),
):
    if not authorization or not authorization.startswith("Bearer "):
        raise HTTPException(status_code=401, detail="Missing or invalid authorization header")
    token = authorization.split(" ", 1)[1].strip()
    user_id_str = await extract_user_id(token)
    if not user_id_str:
        raise HTTPException(status_code=401, detail="Invalid or expired token")
    user_uuid = UUID(user_id_str)
    existing = db.query(Profile).filter(Profile.supabase_user_id == user_uuid).first()
    if existing:
        return _serialize_profile(existing)

    claims = jwt.get_unverified_claims(token)
    email = claims.get("email") or ""
    meta = claims.get("user_metadata") or {}
    full_name = (meta.get("full_name") or "").strip() or (email.split("@")[0] if email else "User")
    lang = meta.get("preferred_language")
    if lang not in ALLOWED_LANGS:
        lang = "en"
    phone_e164 = meta.get("phone_e164") or None
    created = Profile(
        id=uuid4(),
        supabase_user_id=user_uuid,
        full_name=full_name,
        email=email,
        phone_e164=phone_e164,
        preferred_language=lang,
    )
    db.add(created)
    db.commit()
    db.refresh(created)
    return _serialize_profile(created)


def _sync_profile_from_supabase_user(
    db: Session,
    *,
    user_id_str: str,
    email: str,
    full_name: str = "",
    preferred_language: str = "en",
    phone_e164: Optional[str] = None,
) -> None:
    try:
        user_uuid = UUID(user_id_str)
    except (ValueError, TypeError):
        return
    lang = preferred_language if preferred_language in ALLOWED_LANGS else "en"
    existing = db.query(Profile).filter(Profile.supabase_user_id == user_uuid).first()
    if existing:
        if phone_e164 and not existing.phone_e164:
            existing.phone_e164 = phone_e164
            db.commit()
        return
    resolved_name = full_name.strip() or (email.split("@")[0] if email else "User")
    created = Profile(
        id=uuid4(),
        supabase_user_id=user_uuid,
        full_name=resolved_name,
        email=email,
        phone_e164=phone_e164,
        preferred_language=lang,
    )
    db.add(created)
    db.commit()


@router.post("/login")
async def auth_login(payload: LoginRequest, db: Session = Depends(get_db)):
    raw_identifier = (payload.identifier or payload.email or "").strip()
    if not raw_identifier or not payload.password:
        raise HTTPException(status_code=422, detail="Email or mobile number and password are required")

    if "@" in raw_identifier:
        login_email = raw_identifier
    else:
        try:
            normalized_phone = normalize_phone_e164(raw_identifier)
        except ValueError as exc:
            raise HTTPException(status_code=422, detail="Enter a valid email address or mobile number") from exc
        profile = db.query(Profile).filter(Profile.phone_e164 == normalized_phone).first()
        if not profile or not profile.email:
            raise HTTPException(status_code=401, detail="Invalid mobile number or password")
        login_email = profile.email

    if not settings.SUPABASE_URL or not settings.SUPABASE_ANON_KEY:
        raise HTTPException(status_code=503, detail="Authentication provider not configured")
    url = f"{settings.SUPABASE_URL.rstrip('/')}/auth/v1/token?grant_type=password"
    async with httpx.AsyncClient(timeout=10) as client:
        resp = await client.post(
            url,
            headers={"Content-Type": "application/json", "apikey": settings.SUPABASE_ANON_KEY},
            json={"email": login_email, "password": payload.password},
        )
    data = resp.json()
    if resp.status_code != 200:
        msg = data.get("error_description") or data.get("msg") or "Invalid credentials"
        raise HTTPException(status_code=401, detail=msg)

    user_obj = data.get("user") or {}
    if user_obj.get("id"):
        meta = user_obj.get("user_metadata") or {}
        _sync_profile_from_supabase_user(
            db,
            user_id_str=str(user_obj["id"]),
            email=user_obj.get("email") or login_email,
            full_name=str(meta.get("full_name") or ""),
            preferred_language=str(meta.get("preferred_language") or "en"),
            phone_e164=meta.get("phone_e164") or None,
        )
    return data


@router.post("/register", status_code=status.HTTP_201_CREATED)
async def auth_register(payload: RegisterRequest, db: Session = Depends(get_db)):
    email = payload.email.strip()
    if not email or "@" not in email or len(payload.password) < 6:
        raise HTTPException(status_code=422, detail="Valid email and password (min 6 chars) are required")
    try:
        normalized_phone = normalize_phone_e164(payload.phone_number)
    except ValueError as exc:
        raise HTTPException(status_code=422, detail=str(exc)) from exc

    if db.query(Profile).filter(Profile.phone_e164 == normalized_phone).first():
        raise HTTPException(status_code=409, detail="An account with this mobile number already exists")

    if not settings.SUPABASE_URL or not settings.SUPABASE_ANON_KEY:
        raise HTTPException(status_code=503, detail="Authentication provider not configured")
    lang = payload.preferred_language if payload.preferred_language in ALLOWED_LANGS else "en"
    url = f"{settings.SUPABASE_URL.rstrip('/')}/auth/v1/signup"
    async with httpx.AsyncClient(timeout=10) as client:
        resp = await client.post(
            url,
            headers={"Content-Type": "application/json", "apikey": settings.SUPABASE_ANON_KEY},
            json={
                "email": email,
                "password": payload.password,
                "data": {
                    "full_name": payload.full_name.strip(),
                    "preferred_language": lang,
                    "phone_e164": normalized_phone,
                },
            },
        )
    data = resp.json()
    if resp.status_code >= 400:
        msg = data.get("msg") or data.get("error_description") or "Registration failed"
        raise HTTPException(status_code=resp.status_code, detail=msg)

    user_obj = data.get("user") or data
    user_id = user_obj.get("id") if isinstance(user_obj, dict) else None
    if user_id:
        _sync_profile_from_supabase_user(
            db,
            user_id_str=str(user_id),
            email=email,
            full_name=payload.full_name,
            preferred_language=lang,
            phone_e164=normalized_phone,
        )
    return data


@router.post("/logout")
def logout():
    return {"detail": "Logged out"}
