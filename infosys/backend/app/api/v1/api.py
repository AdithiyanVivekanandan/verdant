from fastapi import APIRouter

from app.api.v1.endpoints.auth import router as auth_router
from app.api.v1.endpoints.fields_sensors import fields_router, sensors_router
from app.api.v1.endpoints.dashboard_weather import dashboard_router, weather_router
from app.api.v1.endpoints.irrigation_analytics_ml import (
    guidance_router,
    analytics_router,
    irrigation_router,
    ml_router,
)
from app.api.v1.endpoints.brief_decision_copilot import (
    decision_router,
    brief_router,
    copilot_router,
    conversations_router,
    vision_router,
)
from app.api.v1.endpoints.full_parity import parity_router
from app.api.v1.endpoints.notifications import notifications_router, webhooks_router
from app.api.v1.endpoints.reports import reports_router
from app.api.v1.endpoints.speech import router as speech_router

api_router = APIRouter()
api_router.include_router(auth_router, prefix="/auth", tags=["auth"])
api_router.include_router(fields_router, prefix="/fields", tags=["fields"])
api_router.include_router(sensors_router, prefix="/sensors", tags=["sensors"])
api_router.include_router(dashboard_router, prefix="/dashboard", tags=["dashboard"])
api_router.include_router(weather_router, prefix="/weather", tags=["weather"])
api_router.include_router(guidance_router, prefix="/guidance", tags=["guidance"])
api_router.include_router(analytics_router, prefix="/analytics", tags=["analytics"])
api_router.include_router(irrigation_router, prefix="/irrigation", tags=["irrigation"])
api_router.include_router(ml_router, prefix="/ml", tags=["ml"])
api_router.include_router(decision_router, prefix="/decision", tags=["decision"])
api_router.include_router(brief_router, prefix="/brief", tags=["brief"])
api_router.include_router(copilot_router, prefix="/copilot", tags=["copilot"])
api_router.include_router(copilot_router, prefix="/ai", tags=["ai"])
api_router.include_router(conversations_router, prefix="/conversations", tags=["conversations"])
api_router.include_router(vision_router, prefix="/vision", tags=["vision"])
api_router.include_router(parity_router, tags=["parity"])
api_router.include_router(notifications_router, tags=["notifications"])
api_router.include_router(webhooks_router, tags=["webhooks"])
api_router.include_router(reports_router, prefix="/reports", tags=["reports"])
api_router.include_router(speech_router, prefix="/speech", tags=["speech"])
