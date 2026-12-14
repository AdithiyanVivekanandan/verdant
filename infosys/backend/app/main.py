import asyncio
from contextlib import asynccontextmanager

from fastapi import Depends, FastAPI, HTTPException
from fastapi.middleware.cors import CORSMiddleware
from sqlalchemy import text
from sqlalchemy.exc import SQLAlchemyError
from sqlalchemy.orm import Session

from app.api.v1.api import api_router
from app.api.deps import get_current_user
from app.models import Profile
from app.api.v1.endpoints.notifications import compute_notification_health
from app.core.config import settings
from app.core.database import Base, engine, get_db
from app.db.migrate import run_migrations
from app.services.notification_scheduler import notification_scheduler_loop
from app.services.notification_worker import notification_worker_loop
from app.services.timescale import timescale_health

Base.metadata.create_all(bind=engine, checkfirst=True)
run_migrations(engine)


@asynccontextmanager
async def lifespan(_app: FastAPI):
    stop_event = asyncio.Event()
    tasks = []
    if settings.NOTIFICATION_WORKER_ENABLED:
        tasks = [asyncio.create_task(loop(stop_event)) for loop in (notification_worker_loop, notification_scheduler_loop)]
    try:
        yield
    finally:
        stop_event.set()
        if tasks:
            try:
                await asyncio.wait_for(asyncio.gather(*tasks), timeout=3.0)
            except asyncio.TimeoutError:
                pass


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


@app.get("/api/v1/health/ready")
def readiness(db: Session = Depends(get_db)):
    try:
        db.execute(text("SELECT 1"))
    except SQLAlchemyError as error:
        raise HTTPException(status_code=503, detail="Database unavailable") from error
    return {"status": "ready"}


@app.get("/metrics")
def metrics():
    return {"app": settings.APP_NAME, "status": "ok"}


@app.get("/api/v1/health/detailed")
def health_detailed(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    return {
        "status": "ok",
        "app": settings.APP_NAME,
        "timescaledb": timescale_health(),
        "notifications": (compute_notification_health(db) if current_user.role in {"admin", "supervisor"}
                          else {"worker_enabled": settings.NOTIFICATION_WORKER_ENABLED}),
    }
