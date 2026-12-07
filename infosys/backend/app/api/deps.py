from __future__ import annotations

from typing import Optional
from uuid import UUID

from fastapi import Depends, Header, HTTPException, status
from sqlalchemy.orm import Session

from app.core.config import settings
from app.core.database import get_db
from app.core.security import extract_user_id
from app.models import Profile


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
    if token == "demo-token" and settings.APP_ENV != "production":
        from sqlalchemy import text
        row = db.execute(
            text("SELECT p.id FROM profiles p ORDER BY (SELECT count(*) FROM fields f WHERE f.user_id = p.id) DESC, p.created_at ASC LIMIT 1")
        ).first()
        if row:
            profile_id = row[0] if isinstance(row[0], UUID) else UUID(str(row[0]))
            profile = db.query(Profile).filter(Profile.id == profile_id).first()
            if profile is not None:
                return profile

        demo_uuid = UUID("00000000-0000-0000-0000-000000000001")
        profile = db.query(Profile).filter(Profile.supabase_user_id == demo_uuid).first()
        if profile is None:
            profile = Profile(
                id=demo_uuid,
                supabase_user_id=demo_uuid,
                full_name="Demo Farmer",
                email="demo@verdant.local",
                preferred_language="en",
            )
            db.add(profile)
            db.commit()
            db.refresh(profile)
        return profile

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

    profile = db.query(Profile).filter(Profile.supabase_user_id == user_uuid).first()
    if profile is None:
        raise HTTPException(
            status_code=status.HTTP_401_UNAUTHORIZED,
            detail="Profile not found for authenticated user",
        )
    return profile
