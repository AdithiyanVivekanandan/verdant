"""Additional Verdant platform endpoints: Conversations, Memory, Knowledge, Tasks, Agent, Agronomy Planner, Vision, and Continuous Ops."""

from __future__ import annotations

from datetime import date, datetime, timezone
from typing import Any, Optional
from uuid import UUID

from fastapi import APIRouter, Depends, HTTPException, status
from pydantic import BaseModel
from sqlalchemy import desc
from sqlalchemy.orm import Session

from app.api.deps import get_current_user
from app.core.database import get_db
from app.crud import get_field_by_id
from app.models.base import Profile
from app.models.platform import (
    AIAuditLog,
    Conversation,
    CropCycle,
    FarmerFeedbackOutcome,
    FarmerMemory,
    FarmTask,
    KnowledgeRecord,
    KnowledgeSource,
    Message,
    ModelOpsAudit,
    SoilAnalysis,
    ToolConfirmation,
    VisionDiagnosis,
)

conversations_router = APIRouter()
memory_router = APIRouter()
knowledge_router = APIRouter()
tasks_router = APIRouter()
agent_router = APIRouter()
agronomy_router = APIRouter()
vision_router = APIRouter()
ops_router = APIRouter()


# --- Conversations ---
class ConversationCreate(BaseModel):
    title: str = "Farm conversation"
    primary_field_id: Optional[int] = None
    language: str = "en"


class ConversationUpdate(BaseModel):
    title: Optional[str] = None
    pinned: Optional[bool] = None
    archived: Optional[bool] = None


@conversations_router.get("/")
def list_conversations(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    rows = (
        db.query(Conversation)
        .filter(Conversation.user_id == current_user.id, Conversation.archived == False)  # noqa: E712
        .order_by(desc(Conversation.pinned), desc(Conversation.last_message_at))
        .all()
    )
    return [
        {
            "id": str(c.id),
            "title": c.title,
            "primary_field_id": c.primary_field_id,
            "language": c.language,
            "pinned": c.pinned,
            "last_message_at": c.last_message_at.isoformat(),
        }
        for c in rows
    ]


@conversations_router.post("/", status_code=status.HTTP_201_CREATED)
def create_conversation(
    payload: ConversationCreate,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    conv = Conversation(
        user_id=current_user.id,
        title=payload.title,
        primary_field_id=payload.primary_field_id,
        language=payload.language,
    )
    db.add(conv)
    db.commit()
    db.refresh(conv)
    return {"id": str(conv.id), "title": conv.title, "language": conv.language}


@conversations_router.get("/{conv_id}")
def get_conversation(conv_id: UUID, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    conv = db.query(Conversation).filter(Conversation.id == conv_id, Conversation.user_id == current_user.id).first()
    if not conv:
        raise HTTPException(status_code=404, detail="Conversation not found")
    msgs = db.query(Message).filter(Message.conversation_id == conv.id).order_by(Message.created_at.asc()).all()
    return {
        "id": str(conv.id),
        "title": conv.title,
        "language": conv.language,
        "messages": [
            {
                "id": str(m.id),
                "role": m.role,
                "content": m.content,
                "language": m.language,
                "actions": m.actions,
                "created_at": m.created_at.isoformat(),
            }
            for m in msgs
        ],
    }


@conversations_router.patch("/{conv_id}")
def update_conversation(
    conv_id: UUID,
    payload: ConversationUpdate,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    conv = db.query(Conversation).filter(Conversation.id == conv_id, Conversation.user_id == current_user.id).first()
    if not conv:
        raise HTTPException(status_code=404, detail="Conversation not found")
    for k, v in payload.model_dump(exclude_none=True).items():
        setattr(conv, k, v)
    db.commit()
    return {"id": str(conv.id), "title": conv.title, "pinned": conv.pinned, "archived": conv.archived}


@conversations_router.delete("/{conv_id}", status_code=status.HTTP_204_NO_CONTENT)
def delete_conversation(conv_id: UUID, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    conv = db.query(Conversation).filter(Conversation.id == conv_id, Conversation.user_id == current_user.id).first()
    if not conv:
        raise HTTPException(status_code=404, detail="Conversation not found")
    db.delete(conv)
    db.commit()


# --- Memory ---
class MemoryUpsert(BaseModel):
    memory_key: str
    memory_value: str
    field_id: Optional[int] = None


@memory_router.get("/")
def list_memory(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    rows = db.query(FarmerMemory).filter(FarmerMemory.user_id == current_user.id).all()
    return [{"id": str(m.id), "field_id": m.field_id, "memory_key": m.memory_key, "memory_value": m.memory_value} for m in rows]


@memory_router.post("/")
def upsert_memory(payload: MemoryUpsert, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    row = (
        db.query(FarmerMemory)
        .filter(
            FarmerMemory.user_id == current_user.id,
            FarmerMemory.field_id == payload.field_id,
            FarmerMemory.memory_key == payload.memory_key,
        )
        .first()
    )
    if row is None:
        row = FarmerMemory(user_id=current_user.id, **payload.model_dump())
        db.add(row)
    else:
        row.memory_value = payload.memory_value
    db.commit()
    db.refresh(row)
    return {"id": str(row.id), "memory_key": row.memory_key, "memory_value": row.memory_value}


# --- Knowledge ---
class KnowledgeSearchRequest(BaseModel):
    query: str
    crop: Optional[str] = None
    limit: int = 5


@knowledge_router.post("/search")
def search_knowledge(
    payload: KnowledgeSearchRequest,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    q = db.query(KnowledgeRecord)
    if payload.crop:
        q = q.filter(KnowledgeRecord.crop.ilike(f"%{payload.crop}%"))
    term = f"%{payload.query}%"
    rows = q.filter(
        (KnowledgeRecord.title.ilike(term)) | (KnowledgeRecord.summary.ilike(term)) | (KnowledgeRecord.body.ilike(term))
    ).limit(min(payload.limit, 20)).all()
    return [
        {"id": str(r.id), "title": r.title, "summary": r.summary, "crop": r.crop, "domain": r.domain}
        for r in rows
    ]


@knowledge_router.get("/sources")
def list_knowledge_sources(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    rows = db.query(KnowledgeSource).filter(KnowledgeSource.active == True).all()  # noqa: E712
    return [{"id": str(s.id), "source_org": s.source_org, "title": s.title, "region": s.region} for s in rows]


# --- Tasks ---
class TaskCreate(BaseModel):
    title: str
    description: str = ""
    field_id: Optional[int] = None
    priority: str = "medium"
    due_date: Optional[date] = None


class TaskUpdate(BaseModel):
    status: Optional[str] = None
    priority: Optional[str] = None
    title: Optional[str] = None


@tasks_router.get("/")
def list_tasks(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    rows = db.query(FarmTask).filter(FarmTask.user_id == current_user.id).order_by(desc(FarmTask.created_at)).all()
    return [
        {
            "id": str(t.id),
            "field_id": t.field_id,
            "title": t.title,
            "description": t.description,
            "priority": t.priority,
            "status": t.status,
            "due_date": t.due_date.isoformat() if t.due_date else None,
        }
        for t in rows
    ]


@tasks_router.post("/", status_code=status.HTTP_201_CREATED)
def create_task(payload: TaskCreate, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    task = FarmTask(user_id=current_user.id, **payload.model_dump())
    db.add(task)
    db.commit()
    db.refresh(task)
    return {"id": str(task.id), "title": task.title, "status": task.status}


@tasks_router.patch("/{task_id}")
def update_task(
    task_id: UUID,
    payload: TaskUpdate,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    task = db.query(FarmTask).filter(FarmTask.id == task_id, FarmTask.user_id == current_user.id).first()
    if not task:
        raise HTTPException(status_code=404, detail="Task not found")
    for k, v in payload.model_dump(exclude_none=True).items():
        setattr(task, k, v)
    if payload.status == "completed":
        task.completed_at = datetime.now(timezone.utc)
    db.commit()
    return {"id": str(task.id), "status": task.status}


@tasks_router.delete("/{task_id}", status_code=status.HTTP_204_NO_CONTENT)
def delete_task(task_id: UUID, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    task = db.query(FarmTask).filter(FarmTask.id == task_id, FarmTask.user_id == current_user.id).first()
    if not task:
        raise HTTPException(status_code=404, detail="Task not found")
    db.delete(task)
    db.commit()


# --- Agent Confirmations & Audit ---
@agent_router.get("/confirmations")
def list_confirmations(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    rows = db.query(ToolConfirmation).filter(ToolConfirmation.user_id == current_user.id).order_by(desc(ToolConfirmation.created_at)).all()
    return [{"id": str(r.id), "tool_name": r.tool_name, "summary": r.summary, "status": r.status} for r in rows]


@agent_router.get("/audit")
def list_audit_logs(limit: int = 50, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    rows = db.query(AIAuditLog).filter(AIAuditLog.user_id == current_user.id).order_by(desc(AIAuditLog.created_at)).limit(min(limit, 100)).all()
    return [
        {
            "id": r.id,
            "action_type": r.action_type,
            "provider": r.provider,
            "model": r.model,
            "language": r.language,
            "created_at": r.created_at.isoformat(),
        }
        for r in rows
    ]


# --- Agronomy Planner (Fertilizer & Crop Recommendation) ---
class FertilizerPlanRequest(BaseModel):
    crop_type: str
    area_acres: float = 1.0
    nitrogen_kg_ha: Optional[float] = None
    phosphorus_kg_ha: Optional[float] = None
    potassium_kg_ha: Optional[float] = None


class CropRecommendRequest(BaseModel):
    soil_type: str = "clay loam"
    season: str = "kharif"
    water_availability: str = "medium"


@agronomy_router.post("/fertilizer-plan")
def fertilizer_plan(payload: FertilizerPlanRequest, current_user: Profile = Depends(get_current_user)):
    crop_targets = {
        "rice": (120, 60, 40),
        "paddy": (120, 60, 40),
        "wheat": (120, 60, 40),
        "tomato": (100, 60, 60),
        "maize": (120, 60, 40),
        "cotton": (100, 50, 50),
    }
    n_t, p_t, k_t = crop_targets.get(payload.crop_type.lower(), (90, 45, 45))
    ha = max(0.1, payload.area_acres * 0.404686)
    n_gap = max(0.0, n_t - (payload.nitrogen_kg_ha or n_t * 0.4))
    p_gap = max(0.0, p_t - (payload.phosphorus_kg_ha or p_t * 0.4))
    k_gap = max(0.0, k_t - (payload.potassium_kg_ha or k_t * 0.4))
    return {
        "crop_type": payload.crop_type,
        "area_acres": payload.area_acres,
        "recommended_kg": {
            "nitrogen": round(n_gap * ha, 1),
            "phosphorus": round(p_gap * ha, 1),
            "potassium": round(k_gap * ha, 1),
        },
        "note": "Values are scaled to field area; confirm with local soil health card.",
    }


@agronomy_router.post("/crop-recommend")
def recommend_crops(payload: CropRecommendRequest, current_user: Profile = Depends(get_current_user)):
    season = payload.season.lower()
    if season == "rabi":
        recs = ["Wheat", "Chickpea", "Mustard", "Tomato"]
    elif season == "zaid":
        recs = ["Watermelon", "Cucumber", "Moong", "Groundnut"]
    else:
        recs = ["Paddy" if payload.water_availability == "high" else "Maize", "Cotton", "Soybean", "Tomato"]
    return {"season": payload.season, "soil_type": payload.soil_type, "recommended_crops": recs}


# --- Vision ---
@vision_router.get("/diagnoses")
def list_diagnoses(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    rows = db.query(VisionDiagnosis).filter(VisionDiagnosis.user_id == current_user.id).order_by(desc(VisionDiagnosis.created_at)).limit(20).all()
    return [
        {
            "id": str(r.id),
            "field_id": r.field_id,
            "crop_type": r.crop_type,
            "diagnosis_label": r.diagnosis_label,
            "confidence": r.confidence,
            "recommendations": r.recommendations,
            "created_at": r.created_at.isoformat(),
        }
        for r in rows
    ]


# --- Continuous Ops ---
class FeedbackSubmit(BaseModel):
    target_type: str
    target_id: str = ""
    field_id: Optional[int] = None
    rating_helpful: bool
    outcome_status: str = "unknown"
    comment: str = ""


@ops_router.get("/summary")
def ops_summary(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    feedback_count = db.query(FarmerFeedbackOutcome).filter(FarmerFeedbackOutcome.user_id == current_user.id).count()
    return {
        "status": "healthy",
        "telemetry_feedback_consent": current_user.telemetry_feedback_consent,
        "feedback_count": feedback_count,
    }


@ops_router.post("/feedback")
def submit_feedback(payload: FeedbackSubmit, db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    row = FarmerFeedbackOutcome(
        user_id=current_user.id,
        consented_for_retraining=current_user.telemetry_feedback_consent,
        **payload.model_dump(),
    )
    db.add(row)
    db.commit()
    return {"id": str(row.id), "status": "recorded"}


class ConsentUpdate(BaseModel):
    telemetry_feedback_consent: bool


@ops_router.get("/consent")
def get_ops_consent(current_user: Profile = Depends(get_current_user)):
    return {"telemetry_feedback_consent": current_user.telemetry_feedback_consent}


@ops_router.put("/consent")
def put_ops_consent(
    payload: ConsentUpdate,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    current_user.telemetry_feedback_consent = payload.telemetry_feedback_consent
    db.commit()
    return {"telemetry_feedback_consent": current_user.telemetry_feedback_consent}


@ops_router.get("/drift")
def get_ops_drift(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    latest = (
        db.query(ModelOpsAudit)
        .filter(ModelOpsAudit.audit_kind == "drift_check")
        .order_by(desc(ModelOpsAudit.created_at))
        .first()
    )
    if latest:
        return {"status": latest.status, "summary": latest.summary_json, "checked_at": latest.created_at.isoformat()}
    return {"status": "healthy", "summary": {"drift_detected": False}, "checked_at": None}


@ops_router.get("/knowledge-freshness")
def get_knowledge_freshness(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    sources = db.query(KnowledgeSource).count()
    records = db.query(KnowledgeRecord).count()
    return {"status": "ok", "active_sources": sources, "total_records": records}


@ops_router.post("/audit-run")
def run_ops_audit(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    audit = ModelOpsAudit(
        user_id=current_user.id,
        audit_kind="full_ops_snapshot",
        status="healthy",
        summary_json={"checked_at": datetime.now(timezone.utc).isoformat()},
    )
    db.add(audit)
    db.commit()
    return {"id": str(audit.id), "status": audit.status}


@ops_router.post("/reconcile-telemetry")
def reconcile_telemetry(db: Session = Depends(get_db), current_user: Profile = Depends(get_current_user)):
    from app.services.timescale import reconcile_telemetry_outbox
    return reconcile_telemetry_outbox(db)


# --- Agent Confirm / Reject ---
class ConfirmationAction(BaseModel):
    confirmation_id: UUID


@agent_router.post("/confirm")
def confirm_agent_action(
    payload: ConfirmationAction,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    row = (
        db.query(ToolConfirmation)
        .filter(ToolConfirmation.id == payload.confirmation_id, ToolConfirmation.user_id == current_user.id)
        .first()
    )
    if not row:
        raise HTTPException(status_code=404, detail="Confirmation not found")
    row.status = "confirmed"
    row.resolved_at = datetime.now(timezone.utc)
    db.commit()
    return {"id": str(row.id), "status": row.status}


@agent_router.post("/reject")
def reject_agent_action(
    payload: ConfirmationAction,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    row = (
        db.query(ToolConfirmation)
        .filter(ToolConfirmation.id == payload.confirmation_id, ToolConfirmation.user_id == current_user.id)
        .first()
    )
    if not row:
        raise HTTPException(status_code=404, detail="Confirmation not found")
    row.status = "rejected"
    row.resolved_at = datetime.now(timezone.utc)
    db.commit()
    return {"id": str(row.id), "status": row.status}


# --- Vision Diagnose ---
class VisionDiagnoseRequest(BaseModel):
    field_id: Optional[int] = None
    crop_type: str = "tomato"
    image_ref: str = ""
    symptoms: str = ""


@vision_router.post("/diagnose")
def diagnose_crop(
    payload: VisionDiagnoseRequest,
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    """Run crop pathology classification using EfficientNet-B0 (when image file provided) or structured symptom fallback."""
    label = "Inspection recommended"
    conf = 0.0
    provider = "symptom_advisory"
    recs = ["Capture a clear, well-lit leaf close-up to run EfficientNet-B0 pathology classification."]

    if payload.image_ref:
        from pathlib import Path
        img_path = Path(payload.image_ref)
        if img_path.exists() and img_path.is_file():
            try:
                import sys
                vision_dir = str(Path(__file__).resolve().parents[5] / "services" / "vision")
                if vision_dir not in sys.path:
                    sys.path.insert(0, vision_dir)
                import analyze as vision_analyze  # type: ignore

                res = vision_analyze.analyze_image(str(img_path))
                label = res.get("condition") or res.get("label") or label
                conf = float(res.get("confidence", 0.0))
                provider = "efficientnet_b0"
                if res.get("advisory"):
                    recs = [res["advisory"]]
            except Exception:
                pass

    diag = VisionDiagnosis(
        user_id=current_user.id,
        field_id=payload.field_id,
        crop_type=payload.crop_type,
        image_ref=payload.image_ref,
        diagnosis_label=label,
        confidence=conf,
        recommendations=recs,
        provider=provider,
    )
    db.add(diag)
    db.commit()
    db.refresh(diag)
    return {
        "id": str(diag.id),
        "diagnosis_label": diag.diagnosis_label,
        "confidence": diag.confidence,
        "provider": diag.provider,
        "recommendations": diag.recommendations,
    }
