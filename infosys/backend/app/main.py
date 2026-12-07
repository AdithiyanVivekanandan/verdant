import asyncio
from contextlib import asynccontextmanager

from fastapi import Depends, FastAPI
from fastapi.middleware.cors import CORSMiddleware
from sqlalchemy.orm import Session

from app.api.v1.api import api_router
from app.api.v1.endpoints.notifications import compute_notification_health
from app.core.config import settings
from app.core.database import Base, engine, get_db
from app.db.migrate import run_migrations
from app.services.notification_worker import notification_worker_loop
from app.services.timescale import timescale_health

run_migrations(engine)
Base.metadata.create_all(bind=engine, checkfirst=True)


@asynccontextmanager
async def lifespan(_app: FastAPI):
    stop_event = asyncio.Event()
    worker_task = None
    if settings.NOTIFICATION_WORKER_ENABLED:
        worker_task = asyncio.create_task(notification_worker_loop(stop_event))
    try:
        yield
    finally:
        stop_event.set()
        if worker_task is not None:
            try:
                await asyncio.wait_for(worker_task, timeout=3.0)
            except Exception:
                worker_task.cancel()


app = FastAPI(title=settings.APP_NAME, version="2.0.0", lifespan=lifespan)

cors_origins = settings.cors_origin_list
app.add_middleware(
    CORSMiddleware,
    allow_origins=cors_origins,
    allow_credentials="*" not in cors_origins,
    allow_methods=["*"],
    allow_headers=["*"],
)

app.include_router(api_router, prefix="/api/v1")


@app.get("/health")
def health():
    return {"status": "ok", "app": settings.APP_NAME}


@app.get("/metrics")
def metrics():
    return {"app": settings.APP_NAME, "status": "ok"}


@app.get("/api/v1/health/detailed")
def health_detailed(db: Session = Depends(get_db)):
    return {
        "status": "ok",
        "app": settings.APP_NAME,
        "timescaledb": timescale_health(),
        "notifications": compute_notification_health(db),
    }
