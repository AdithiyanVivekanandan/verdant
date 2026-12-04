"""In-process real-time SSE event bus scoped by authenticated farmer user_id.

Supports event identifiers, timestamps, idempotency deduplication, and
selective field-level recalculation notifications so the Next.js frontend
updates affected components without full page reloads or polling.
"""

from __future__ import annotations

import asyncio
import json
import uuid
from collections import defaultdict, deque
from datetime import datetime, timezone
from typing import Any, AsyncGenerator, Optional


class RealtimeEventBus:
    def __init__(self, max_history_per_user: int = 100) -> None:
        self._subscribers: dict[str, set[asyncio.Queue]] = defaultdict(set)
        self._history: dict[str, deque[dict[str, Any]]] = defaultdict(
            lambda: deque(maxlen=max_history_per_user)
        )
        self._seen_keys: deque[str] = deque(maxlen=1000)

    def publish(
        self,
        user_id: str,
        event_type: str,
        payload: dict[str, Any],
        *,
        field_id: Optional[int] = None,
        idempotency_key: Optional[str] = None,
    ) -> Optional[dict[str, Any]]:
        if idempotency_key:
            scoped_key = f"{user_id}:{event_type}:{idempotency_key}"
            if scoped_key in self._seen_keys:
                return None
            self._seen_keys.append(scoped_key)

        event = {
            "event_id": str(uuid.uuid4()),
            "event_type": event_type,
            "field_id": field_id,
            "timestamp": datetime.now(timezone.utc).isoformat(),
            "payload": payload,
        }
        self._history[user_id].append(event)

        for queue in list(self._subscribers.get(user_id, ())):
            try:
                queue.put_nowait(event)
            except asyncio.QueueFull:
                pass
        return event

    def recent_events(self, user_id: str, since_event_id: Optional[str] = None) -> list[dict[str, Any]]:
        events = list(self._history.get(user_id, ()))
        if not since_event_id:
            return events[-10:]
        for idx, ev in enumerate(events):
            if ev["event_id"] == since_event_id:
                return events[idx + 1 :]
        return events[-10:]

    async def subscribe(
        self, user_id: str, last_event_id: Optional[str] = None
    ) -> AsyncGenerator[str, None]:
        queue: asyncio.Queue = asyncio.Queue(maxsize=64)
        self._subscribers[user_id].add(queue)
        try:
            # Send initial connected frame
            yield f"event: connected\ndata: {json.dumps({'status': 'connected', 'timestamp': datetime.now(timezone.utc).isoformat()})}\n\n"
            # Replay missed events if client reconnected with Last-Event-ID
            if last_event_id:
                for missed in self.recent_events(user_id, since_event_id=last_event_id):
                    yield f"id: {missed['event_id']}\nevent: {missed['event_type']}\ndata: {json.dumps(missed)}\n\n"

            while True:
                try:
                    event = await asyncio.wait_for(queue.get(), timeout=25.0)
                    yield f"id: {event['event_id']}\nevent: {event['event_type']}\ndata: {json.dumps(event)}\n\n"
                except asyncio.TimeoutError:
                    # Heartbeat keep-alive comment
                    yield ": keep-alive\n\n"
        finally:
            self._subscribers[user_id].discard(queue)
            if not self._subscribers[user_id]:
                self._subscribers.pop(user_id, None)


event_bus = RealtimeEventBus()
