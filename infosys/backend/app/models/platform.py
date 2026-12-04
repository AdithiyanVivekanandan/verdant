"""Extended Verdant platform data models (Daily Brief, Copilot, Knowledge, Tasks, Agronomy, Vision, Sensor Raw, Ops, Decisions)."""

from __future__ import annotations

from datetime import datetime, timezone
from uuid import uuid4

from sqlalchemy import (
    Boolean,
    Column,
    Date,
    DateTime,
    Float,
    ForeignKey,
    Index,
    Integer,
    JSON,
    String,
    Text,
    UniqueConstraint,
    Uuid,
)
from sqlalchemy.dialects.postgresql import JSONB

from app.core.database import Base

JSONType = JSON().with_variant(JSONB, "postgresql")


def _utcnow() -> datetime:
    return datetime.now(timezone.utc)


class FarmerBriefPreference(Base):
    __tablename__ = "farmer_brief_preferences"

    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), primary_key=True)
    timezone = Column(String(64), default="Asia/Kolkata", nullable=False)
    morning_brief_time = Column(String(5), default="06:30", nullable=False)
    evening_brief_enabled = Column(Boolean, default=True, nullable=False)
    evening_brief_time = Column(String(5), default="18:30", nullable=False)
    preferred_field_ids = Column(JSONType, default=list, nullable=False)
    event_updates_enabled = Column(Boolean, default=True, nullable=False)
    voice_readout_enabled = Column(Boolean, default=False, nullable=False)
    detail_level = Column(String(16), default="concise", nullable=False)
    updated_at = Column(DateTime(timezone=True), default=_utcnow, onupdate=_utcnow, nullable=False)


class FarmTimelineEvent(Base):
    __tablename__ = "farm_timeline_events"

    id = Column(Integer, primary_key=True, index=True)
    event_key = Column(String(180), unique=True, nullable=False)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="CASCADE"), nullable=True, index=True)
    event_type = Column(String(48), nullable=False)
    title_en = Column(Text, nullable=False)
    title_hi = Column(Text, nullable=False)
    title_kn = Column(Text, nullable=False)
    desc_en = Column(Text, nullable=False)
    desc_hi = Column(Text, nullable=False)
    desc_kn = Column(Text, nullable=False)
    source = Column(String(64), nullable=False)
    supporting_data = Column(JSONType, default=dict, nullable=False)
    relevance_score = Column(Integer, default=50, nullable=False)
    action_href = Column(String(160), nullable=True)
    occurred_at = Column(DateTime(timezone=True), nullable=False, index=True)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)


class KnowledgeSource(Base):
    __tablename__ = "knowledge_sources"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    source_org = Column(Text, nullable=False)
    title = Column(Text, nullable=False)
    license_status = Column(Text, nullable=False)
    region = Column(Text, default="India", nullable=False)
    url = Column(Text, nullable=False)
    published_at = Column(Date, nullable=True)
    verified_at = Column(DateTime(timezone=True), nullable=True)
    checksum = Column(Text, default="", nullable=False)
    active = Column(Boolean, default=True, nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)

    __table_args__ = (UniqueConstraint("source_org", "url", name="uq_knowledge_source_org_url"),)


class KnowledgeRecord(Base):
    __tablename__ = "knowledge_records"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    source_id = Column(Uuid(as_uuid=True), ForeignKey("knowledge_sources.id", ondelete="CASCADE"), nullable=False, index=True)
    record_slug = Column(String(160), unique=True, nullable=False)
    domain = Column(Text, nullable=False)
    crop = Column(Text, default="", nullable=False)
    variety = Column(Text, default="", nullable=False)
    region = Column(Text, default="India", nullable=False)
    soil_type = Column(Text, default="", nullable=False)
    climate = Column(Text, default="", nullable=False)
    growth_stage = Column(Text, default="", nullable=False)
    title = Column(Text, nullable=False)
    summary = Column(Text, nullable=False)
    body = Column(Text, nullable=False)
    structured_data = Column(JSONType, default=dict, nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)


class Conversation(Base):
    __tablename__ = "conversations"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    primary_field_id = Column(Integer, ForeignKey("fields.id", ondelete="SET NULL"), nullable=True)
    title = Column(Text, default="Farm conversation", nullable=False)
    language = Column(String(8), default="en", nullable=False)
    pinned = Column(Boolean, default=False, nullable=False)
    archived = Column(Boolean, default=False, nullable=False)
    last_message_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)
    updated_at = Column(DateTime(timezone=True), default=_utcnow, onupdate=_utcnow, nullable=False)


class Message(Base):
    __tablename__ = "messages"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    conversation_id = Column(Uuid(as_uuid=True), ForeignKey("conversations.id", ondelete="CASCADE"), nullable=False, index=True)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    client_idempotency_key = Column(String(96), nullable=True, index=True)
    parent_message_id = Column(Uuid(as_uuid=True), nullable=True)
    role = Column(String(16), nullable=False)
    language = Column(String(8), default="en", nullable=False)
    content = Column(Text, nullable=False)
    model_used = Column(String(64), default="", nullable=False)
    provider = Column(String(32), default="", nullable=False)
    citations = Column(JSONType, default=list, nullable=False)
    actions = Column(JSONType, default=list, nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)


class FarmerMemory(Base):
    __tablename__ = "farmer_memory"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="SET NULL"), nullable=True)
    memory_key = Column(String(120), nullable=False)
    memory_value = Column(Text, nullable=False)
    source = Column(String(32), default="explicit", nullable=False)
    confidence = Column(Float, default=1.0, nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)
    updated_at = Column(DateTime(timezone=True), default=_utcnow, onupdate=_utcnow, nullable=False)

    __table_args__ = (UniqueConstraint("user_id", "field_id", "memory_key", name="uq_farmer_memory_key"),)


class FarmTask(Base):
    __tablename__ = "farm_tasks"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="SET NULL"), nullable=True)
    conversation_id = Column(Uuid(as_uuid=True), nullable=True)
    title = Column(Text, nullable=False)
    description = Column(Text, default="", nullable=False)
    category = Column(String(32), default="general", nullable=False)
    priority = Column(String(16), default="medium", nullable=False)
    status = Column(String(24), default="pending", nullable=False)
    due_date = Column(Date, nullable=True)
    completed_at = Column(DateTime(timezone=True), nullable=True)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)
    updated_at = Column(DateTime(timezone=True), default=_utcnow, onupdate=_utcnow, nullable=False)


class ToolConfirmation(Base):
    __tablename__ = "tool_confirmations"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    conversation_id = Column(Uuid(as_uuid=True), nullable=True)
    tool_name = Column(String(64), nullable=False)
    payload = Column(JSONType, default=dict, nullable=False)
    summary = Column(Text, default="", nullable=False)
    status = Column(String(24), default="pending", nullable=False)
    resolved_at = Column(DateTime(timezone=True), nullable=True)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)


class AIAuditLog(Base):
    __tablename__ = "ai_audit_logs"

    id = Column(Integer, primary_key=True, index=True)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    action_type = Column(String(64), nullable=False)
    provider = Column(String(32), default="", nullable=False)
    model = Column(String(64), default="", nullable=False)
    language = Column(String(8), default="en", nullable=False)
    input_summary = Column(Text, default="", nullable=False)
    output_summary = Column(Text, default="", nullable=False)
    metadata_json = Column(JSONType, default=dict, nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)


class SoilAnalysis(Base):
    __tablename__ = "soil_analyses"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="CASCADE"), nullable=False, index=True)
    ph = Column(Float, nullable=True)
    ec_ds_m = Column(Float, nullable=True)
    organic_carbon_pct = Column(Float, nullable=True)
    nitrogen_kg_ha = Column(Float, nullable=True)
    phosphorus_kg_ha = Column(Float, nullable=True)
    potassium_kg_ha = Column(Float, nullable=True)
    soil_texture = Column(String(64), default="", nullable=False)
    lab_name = Column(String(120), default="", nullable=False)
    sampled_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)


class CropCycle(Base):
    __tablename__ = "crop_cycles"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="CASCADE"), nullable=False, index=True)
    crop_type = Column(String(64), nullable=False)
    variety = Column(String(64), default="", nullable=False)
    season = Column(String(32), default="kharif", nullable=False)
    sowing_date = Column(Date, nullable=False)
    expected_harvest_date = Column(Date, nullable=True)
    current_stage = Column(String(32), default="initial", nullable=False)
    status = Column(String(24), default="active", nullable=False)
    notes = Column(Text, default="", nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)
    updated_at = Column(DateTime(timezone=True), default=_utcnow, onupdate=_utcnow, nullable=False)


class VisionDiagnosis(Base):
    __tablename__ = "vision_diagnoses"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="SET NULL"), nullable=True)
    crop_type = Column(String(64), default="", nullable=False)
    image_ref = Column(Text, default="", nullable=False)
    diagnosis_label = Column(String(120), nullable=False)
    confidence = Column(Float, default=0.0, nullable=False)
    recommendations = Column(JSONType, default=list, nullable=False)
    provider = Column(String(32), default="heuristic", nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)


class SensorReadingRaw(Base):
    __tablename__ = "sensor_readings_raw"

    id = Column(Integer, primary_key=True, index=True)
    reading_id = Column(Uuid(as_uuid=True), unique=True, default=uuid4, nullable=False)
    farmer_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    farm_id = Column(String(64), default="default_farm", nullable=False)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="CASCADE"), nullable=False, index=True)
    sensor_id = Column(Integer, ForeignKey("sensors.id", ondelete="SET NULL"), nullable=True)
    sensor_identifier = Column(Text, default="", nullable=False)
    raw_moisture = Column(Float, nullable=True)
    raw_temperature = Column(Float, nullable=True)
    raw_ec = Column(Float, nullable=True)
    measurement_unit = Column(String(24), default="%", nullable=False)
    data_quality_status = Column(String(32), default="valid", nullable=False)
    rejection_reason = Column(Text, default="", nullable=False)
    ingestion_source = Column(String(32), default="rest", nullable=False)
    idempotency_key = Column(Text, nullable=True, index=True)
    device_timestamp = Column(DateTime(timezone=True), nullable=True)
    server_recorded_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)


class WeatherForecastSnapshot(Base):
    __tablename__ = "weather_forecast_snapshots"

    id = Column(Integer, primary_key=True, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="CASCADE"), nullable=False, index=True)
    provider = Column(String(32), nullable=False)
    horizon_hours = Column(Integer, default=24, nullable=False)
    expected_rain_mm = Column(Float, nullable=True)
    rain_probability_pct = Column(Float, nullable=True)
    temp_min_c = Column(Float, nullable=True)
    temp_max_c = Column(Float, nullable=True)
    humidity_pct = Column(Float, nullable=True)
    wind_speed_kmh = Column(Float, nullable=True)
    et0_mm = Column(Float, nullable=True)
    raw_payload = Column(JSONType, default=dict, nullable=False)
    fetched_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False, index=True)


class FarmerFeedbackOutcome(Base):
    __tablename__ = "farmer_feedback_outcomes"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="SET NULL"), nullable=True)
    target_type = Column(String(32), nullable=False)
    target_id = Column(Text, default="", nullable=False)
    rating_helpful = Column(Boolean, nullable=False)
    outcome_status = Column(String(32), default="unknown", nullable=False)
    actual_moisture_after = Column(Float, nullable=True)
    comment = Column(Text, default="", nullable=False)
    consented_for_retraining = Column(Boolean, default=False, nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)


class ModelOpsAudit(Base):
    __tablename__ = "model_ops_audits"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="SET NULL"), nullable=True)
    audit_kind = Column(String(32), nullable=False)
    status = Column(String(32), default="healthy", nullable=False)
    summary_json = Column(JSONType, default=dict, nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)


class DecisionSnapshot(Base):
    __tablename__ = "decision_snapshots"

    id = Column(Integer, primary_key=True, index=True)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="CASCADE"), nullable=False, index=True)
    status_code = Column(String(48), nullable=False)
    decision_label = Column(String(120), nullable=False)
    awc_pct = Column(Float, nullable=True)
    current_moisture_pct = Column(Float, nullable=True)
    recommended_mm = Column(Float, default=0.0, nullable=False)
    recommended_litres = Column(Float, default=0.0, nullable=False)
    provenance_engine = Column(String(48), default="fao56_rule_based", nullable=False)
    trigger_reason = Column(String(64), default="recomputed", nullable=False)
    summary = Column(Text, default="", nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)

    __table_args__ = (Index("ix_decision_snapshots_field_time", "field_id", "created_at"),)


class TelemetrySyncOutbox(Base):
    """Durable outbox for reconciling Supabase sensor_readings with TimescaleDB."""

    __tablename__ = "telemetry_sync_outbox"

    id = Column(Integer, primary_key=True, index=True)
    event_id = Column(String(96), unique=True, nullable=False, index=True)
    reading_id = Column(Integer, ForeignKey("sensor_readings.id", ondelete="CASCADE"), nullable=False, index=True)
    field_id = Column(Integer, nullable=False, index=True)
    payload_json = Column(JSONType, default=dict, nullable=False)
    status = Column(String(24), default="pending", nullable=False, index=True)  # pending | synced | failed
    attempts = Column(Integer, default=0, nullable=False)
    last_error = Column(Text, default="", nullable=False)
    synced_at = Column(DateTime(timezone=True), nullable=True)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)
