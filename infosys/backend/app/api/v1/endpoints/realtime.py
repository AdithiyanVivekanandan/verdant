"""Real-time Server-Sent Events (SSE) endpoint for farm & field updates."""

from __future__ import annotations

from fastapi import APIRouter, Depends, Header
from fastapi.responses import StreamingResponse
from typing import Optional

from app.api.deps import get_current_user
from app.models.base import Profile
from app.services.realtime import event_bus

router = APIRouter()


@router.get("/stream")
async def stream_events(
    last_event_id: Optional[str] = Header(None, alias="Last-Event-ID"),
    current_user: Profile = Depends(get_current_user),
):
    return StreamingResponse(
        event_bus.subscribe(str(current_user.id), last_event_id=last_event_id),
        media_type="text/event-stream",
        headers={
            "Cache-Control": "no-cache",
            "Connection": "keep-alive",
            "X-Accel-Buffering": "no",
        },
    )
