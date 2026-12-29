from __future__ import annotations

from typing import Optional
from uuid import UUID

from fastapi import Depends, Header, HTTPException, status
from sqlalchemy.exc import IntegrityError
from sqlalchemy.orm import Session
from starlette.concurrency import run_in_threadpool

from app.core.config import settings
from app.core.database import get_db
from app.core.security import extract_user_id
from app.models import Profile


def _get_demo_profile(db: Session) -> Profile:
    demo_uuid = UUID("00000000-0000-0000-0000-000000000001")
    profiles = db.query(Profile).filter(Profile.supabase_user_id == demo_uuid)
    profile = profiles.one_or_none()
    if profile is not None:
        return profile

    profile = Profile(
        id=demo_uuid,
        supabase_user_id=demo_uuid,
        full_name="Demo Farmer",
        email="demo@verdant.local",
        preferred_language="en",
    )
    db.add(profile)
    try:
        db.commit()
    except IntegrityError:
        db.rollback()
        existing = profiles.one_or_none()
        if existing is None:
            raise
        return existing
    db.refresh(profile)
    return profile


async def get_current_user(
    authorization: Optional[str] = Header(None),
    db: Session = Depends(get_db),
) -> Profile:
    if authorization is None or not authorization.startswith("Bearer "):
        raise HTTPException(
            status_code=status.HTTP_401_UNAUTHORIZED,
            detail="Missing or invalid authorization header",
            headers={"WWW-Authenticate": "Bearer"},
        )

    token = authorization.split(" ", 1)[1].strip()
    if token == "demo-token" and settings.APP_ENV == "development" and settings.ENABLE_DEMO_LOGIN:
        return await run_in_threadpool(_get_demo_profile, db)

    user_id = await extract_user_id(token)
    if user_id is None:
        raise HTTPException(
            status_code=status.HTTP_401_UNAUTHORIZED,
            detail="Invalid or expired token",
            headers={"WWW-Authenticate": "Bearer"},
        )
    try:
        user_uuid = UUID(user_id)
    except (ValueError, AttributeError):
        raise HTTPException(
            status_code=status.HTTP_401_UNAUTHORIZED,
            detail="Invalid or expired token",
            headers={"WWW-Authenticate": "Bearer"},
        )

    def lookup_profile() -> Profile | None:
        return db.query(Profile).filter(Profile.supabase_user_id == user_uuid).first()

    profile = await run_in_threadpool(lookup_profile)
    if profile is None:
        raise HTTPException(
            status_code=status.HTTP_401_UNAUTHORIZED,
            detail="Profile not found for authenticated user",
        )
    return profile
