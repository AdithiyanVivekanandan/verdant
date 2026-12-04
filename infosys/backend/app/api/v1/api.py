from fastapi import APIRouter
from app.api.v1.endpoints import (
    auth,
    fields,
    sensors,
    weather,
    dashboard,
    guidance,
    irrigation,
    analytics,
    ml,
    decision,
    brief,
    copilot,
    realtime,
)
from app.api.v1.endpoints.platform_extras import (
    conversations_router,
    memory_router,
    knowledge_router,
    tasks_router,
    agent_router,
    agronomy_router,
    vision_router,
    ops_router,
)

api_router = APIRouter()
api_router.include_router(auth.router, prefix="/auth", tags=["auth"])
api_router.include_router(fields.router, prefix="/fields", tags=["fields"])
api_router.include_router(sensors.router, prefix="/sensors", tags=["sensors"])
api_router.include_router(weather.router, prefix="/weather", tags=["weather"])
api_router.include_router(dashboard.router, prefix="/dashboard", tags=["dashboard"])
api_router.include_router(guidance.router, prefix="/guidance", tags=["guidance"])
api_router.include_router(irrigation.router, prefix="/irrigation", tags=["irrigation"])
api_router.include_router(analytics.router, prefix="/analytics", tags=["analytics"])
api_router.include_router(ml.router, prefix="/ml", tags=["ml"])
api_router.include_router(decision.router, prefix="/decision", tags=["decision"])
api_router.include_router(brief.router, prefix="/brief", tags=["brief"])
api_router.include_router(copilot.router, prefix="/copilot", tags=["copilot"])
api_router.include_router(copilot.router, prefix="/ai", tags=["ai"])
api_router.include_router(realtime.router, prefix="/realtime", tags=["realtime"])
api_router.include_router(conversations_router, prefix="/conversations", tags=["conversations"])
api_router.include_router(memory_router, prefix="/memory", tags=["memory"])
api_router.include_router(knowledge_router, prefix="/knowledge", tags=["knowledge"])
api_router.include_router(tasks_router, prefix="/tasks", tags=["tasks"])
api_router.include_router(agent_router, prefix="/agent", tags=["agent"])
api_router.include_router(agronomy_router, prefix="/agronomy", tags=["agronomy"])
api_router.include_router(vision_router, prefix="/vision", tags=["vision"])
api_router.include_router(ops_router, prefix="/ops", tags=["ops"])
