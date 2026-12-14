"""SQLAlchemy ORM models mirroring the Supabase PostgreSQL schema 1:1."""

from __future__ import annotations

from datetime import datetime, timezone
from uuid import uuid4

from sqlalchemy import (
    BigInteger,
    Boolean,
    CheckConstraint,
    Column,
    Date,
    DateTime,
    Float,
    ForeignKey,
    Integer,
    JSON,
    String,
    Text,
    Time,
    UniqueConstraint,
    Uuid,
    event,
    func,
)
from sqlalchemy.dialects.postgresql import JSONB
from sqlalchemy.orm import Session, with_loader_criteria

from app.core.database import Base

JSONType = JSON().with_variant(JSONB, "postgresql")


def _utcnow() -> datetime:
    return datetime.now(timezone.utc)


class Profile(Base):
    __tablename__ = "profiles"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    supabase_user_id = Column(Uuid(as_uuid=True), unique=True, index=True, nullable=False)
    full_name = Column(String, nullable=False)
    email = Column(String, unique=True, index=True, nullable=False)
    preferred_language = Column(String, default="en", nullable=False)
    theme_preference = Column(String, default="system", nullable=False)
    location_label = Column(String, default="", nullable=False)
    water_source = Column(String, default="", nullable=False)
    daily_water_budget_litres = Column(Float, nullable=True)
    farming_practice = Column(String(32), default="conventional", nullable=False)
    budget_tier = Column(String(32), default="", nullable=False)
    telemetry_feedback_consent = Column(Boolean, default=False, nullable=False)
    role = Column(String(24), default="farmer", nullable=False)
    phone_e164 = Column(String(20), nullable=True)
    phone_verified = Column(Boolean, default=False, nullable=False)
    sms_consent = Column(Boolean, default=False, nullable=False)
    sms_opted_out_at = Column(DateTime(timezone=True), nullable=True)
    email_consent = Column(Boolean, default=False, server_default="false", nullable=False)
    email_verified = Column(Boolean, default=False, server_default="false", nullable=False)
    email_unsubscribed = Column(Boolean, default=False, nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)
    updated_at = Column(DateTime(timezone=True), default=_utcnow, onupdate=_utcnow, nullable=False)


class Field(Base):
    __tablename__ = "fields"

    id = Column(Integer, primary_key=True, index=True)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    field_name = Column(String, nullable=False)
    farmer_name = Column(String, nullable=False)
    location = Column(String, nullable=False)
    village = Column(String, nullable=True)
    district = Column(String, nullable=True)
    state = Column(String, nullable=True)
    latitude = Column(Float, nullable=True)
    longitude = Column(Float, nullable=True)
    area_acres = Column(Float, nullable=False)
    crop_type = Column(String, nullable=False)
    soil_type = Column(String, nullable=False)
    growth_stage = Column(String, nullable=False)
    sowing_date = Column(DateTime(timezone=True), nullable=True)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)
    updated_at = Column(DateTime(timezone=True), default=_utcnow, onupdate=_utcnow, nullable=False)


class Sensor(Base):
    __tablename__ = "sensors"

    id = Column(Integer, primary_key=True, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="CASCADE"), nullable=False, index=True)
    farmer_id = Column(Uuid(as_uuid=True), nullable=True)
    farm_id = Column(String, default="default_farm", nullable=False)
    sensor_identifier = Column(String, nullable=False, index=True)
    sensor_type = Column(String, nullable=False)
    installation_date = Column(DateTime(timezone=True), nullable=True)
    calibration_offset = Column(Float, default=0.0, nullable=False)
    calibration_scale = Column(Float, default=1.0, nullable=False)
    calibrated_at = Column(DateTime(timezone=True), nullable=True)
    measurement_unit = Column(String(24), default="%", nullable=False)
    expected_interval_minutes = Column(Integer, default=60, nullable=False)
    offline_after_minutes = Column(Integer, default=180, nullable=False)
    last_seen_at = Column(DateTime(timezone=True), nullable=True)
    connection_status = Column(String(24), default="unknown", nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)
    updated_at = Column(DateTime(timezone=True), default=_utcnow, onupdate=_utcnow, nullable=False)


class SensorReading(Base):
    __tablename__ = "sensor_readings"

    id = Column(Integer, primary_key=True, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="CASCADE"), nullable=False, index=True)
    sensor_id = Column(Integer, ForeignKey("sensors.id", ondelete="CASCADE"), nullable=True, index=True)
    moisture_percentage = Column(Float, nullable=False)
    soil_temperature = Column(Float, nullable=True)
    growth_stage = Column(String, nullable=True)
    source = Column(String, default="manual", nullable=False)
    recorded_at = Column(DateTime(timezone=True), nullable=False, index=True)
    ingested_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)
    validation_status = Column(String, default="valid", nullable=False)
    idempotency_key = Column(String, unique=True, index=True, nullable=True)


class WeatherRecord(Base):
    __tablename__ = "weather_records"

    id = Column(Integer, primary_key=True, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="CASCADE"), nullable=False, index=True)
    provider = Column(String, default="openweathermap", nullable=False)
    temperature = Column(Float, nullable=False)
    humidity = Column(Float, nullable=False)
    rainfall_probability = Column(Float, nullable=True)
    rainfall = Column(Float, nullable=True)
    wind_speed = Column(Float, nullable=False)
    temperature_min = Column(Float, nullable=True)
    temperature_max = Column(Float, nullable=True)
    et0_mm = Column(Float, nullable=True)
    forecast_for = Column(DateTime(timezone=True), nullable=True)
    recorded_at = Column(DateTime(timezone=True), nullable=False, index=True)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)


class IrrigationEvent(Base):
    __tablename__ = "irrigation_events"

    id = Column(Integer, primary_key=True, index=True)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="CASCADE"), nullable=False, index=True)
    start_time = Column(DateTime(timezone=True), nullable=False, index=True)
    end_time = Column(DateTime(timezone=True), nullable=True)
    duration_minutes = Column(Float, nullable=True)
    water_volume_litres = Column(Float, nullable=True)
    application_method = Column(String, nullable=True)
    water_source = Column(String, nullable=True)
    recorded_by = Column(String, default="manual", nullable=False)
    notes = Column(Text, nullable=True)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)
    updated_at = Column(DateTime(timezone=True), default=_utcnow, onupdate=_utcnow, nullable=False)


class IrrigationSchedule(Base):
    __tablename__ = "irrigation_schedules"

    id = Column(Integer, primary_key=True, index=True)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="CASCADE"), nullable=False, index=True)
    scheduled_date = Column(Date, nullable=False, index=True)
    recommended_start_time = Column(Time, nullable=True)
    recommended_window_end = Column(Time, nullable=True)
    estimated_volume_litres = Column(Float, nullable=True)
    estimated_duration_minutes = Column(Float, nullable=True)
    estimated_depth_mm = Column(Float, nullable=True)
    priority = Column(String, default="medium", nullable=False)
    reason = Column(Text, nullable=True)
    reason_code = Column(String, nullable=True)
    model_version = Column(String, nullable=True)
    confidence = Column(Float, nullable=True)
    uncertainty_litres = Column(Float, nullable=True)
    status = Column(String, default="pending", nullable=False)
    completed_at = Column(DateTime(timezone=True), nullable=True)
    actual_volume_litres = Column(Float, nullable=True)
    actual_duration_minutes = Column(Float, nullable=True)
    actual_start_time = Column(DateTime(timezone=True), nullable=True)
    input_snapshot = Column(JSONType, nullable=True)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)
    updated_at = Column(DateTime(timezone=True), default=_utcnow, onupdate=_utcnow, nullable=False)


class FieldIrrigationSettings(Base):
    __tablename__ = "field_irrigation_settings"

    id = Column(Integer, primary_key=True, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="CASCADE"), unique=True, nullable=False)
    application_method = Column(String, default="drip", nullable=False)
    application_rate_litres_per_min = Column(Float, nullable=True)
    efficiency_percent = Column(Float, default=85.0, nullable=False)
    water_source = Column(String, default="borewell", nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)
    updated_at = Column(DateTime(timezone=True), default=_utcnow, onupdate=_utcnow, nullable=False)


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
    occurred_at = Column(DateTime(timezone=True), nullable=False)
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
    role = Column(String(16), nullable=False)
    content = Column(Text, nullable=False)
    model_name = Column(String(64), default="", nullable=False)
    provider_used = Column(String(32), default="", nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)


class VisionDiagnosis(Base):
    __tablename__ = "vision_diagnoses"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="SET NULL"), nullable=True)
    crop_type = Column(String(64), default="", nullable=False)
    image_ref = Column(Text, default="", nullable=False)
    diagnosis_label = Column(String(120), nullable=False)
    confidence = Column(Float, nullable=True)
    severity = Column(String(24), default="unknown", server_default="unknown", nullable=False)
    recommendations = Column(JSONType, default=list, nullable=False)
    provider = Column(String(32), default="efficientnet_b0", nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)


class IrrigationPrediction(Base):
    __tablename__ = "irrigation_predictions"

    id = Column(Integer, primary_key=True, index=True)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="CASCADE"), nullable=False, index=True)
    predicted_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)
    target_time = Column(DateTime(timezone=True), nullable=True)
    horizon_hours = Column(Integer, default=24, server_default="24", nullable=False)
    current_moisture = Column(Float, nullable=True)
    predicted_moisture = Column(Float, nullable=True)
    moisture_trend = Column(Float, nullable=True)
    irrigation_requirement_mm = Column(Float, nullable=True)
    estimated_volume_litres = Column(Float, nullable=True)
    model_name = Column(String(64), default="GradientBoosting", nullable=False)
    model_version = Column(String(32), default="2.0.0", nullable=False)
    mlflow_run_id = Column(String(64), default="", nullable=False)
    feature_schema_version = Column(String(24), default="v2.0", nullable=False)
    approved_for_alerts = Column(Boolean, default=False, server_default="false", nullable=False)
    confidence = Column(Float, nullable=True)
    status = Column(String(32), default="ok", nullable=False)
    data_freshness = Column(String(32), default="fresh", nullable=False)
    reason = Column(Text, default="", nullable=False)
    input_refs = Column(JSONType, default=dict, nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)


class FarmerIrrigationPreference(Base):
    __tablename__ = "farmer_irrigation_preferences"

    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), primary_key=True)
    preferred_start_time = Column(Time, nullable=True)
    preferred_end_time = Column(Time, nullable=True)
    max_daily_litres = Column(Float, nullable=True)
    auto_schedule_enabled = Column(Boolean, default=True, nullable=False)
    updated_at = Column(DateTime(timezone=True), default=_utcnow, onupdate=_utcnow, nullable=False)


class FarmerMemory(Base):
    __tablename__ = "farmer_memory"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="SET NULL"), nullable=True)
    memory_key = Column(String(120), nullable=False)
    memory_value = Column(Text, nullable=False)
    source = Column(String(32), default="explicit", nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)


class FarmTask(Base):
    __tablename__ = "farm_tasks"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="SET NULL"), nullable=True)
    title = Column(Text, nullable=False)
    description = Column(Text, default="", nullable=False)
    priority = Column(String(16), default="medium", nullable=False)
    status = Column(String(24), default="pending", nullable=False)
    due_date = Column(Date, nullable=True)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)


class ToolConfirmation(Base):
    __tablename__ = "tool_confirmations"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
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
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)


class SoilAnalysis(Base):
    __tablename__ = "soil_analyses"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="CASCADE"), nullable=False, index=True)
    ph = Column(Float, nullable=True)
    ec_ds_m = Column(Float, nullable=True)
    organic_carbon_pct = Column(Float, nullable=True)
    n_kg_ha = Column(Float, nullable=True)
    p_kg_ha = Column(Float, nullable=True)
    k_kg_ha = Column(Float, nullable=True)
    lab_source = Column(String(120), default="", nullable=False)
    notes = Column(Text, nullable=True)
    sampled_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)


class CropCycle(Base):
    __tablename__ = "crop_cycles"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="CASCADE"), nullable=False, index=True)
    crop_type = Column("crop_name", Text, nullable=False)
    variety = Column(String(64), default="", nullable=False)
    season = Column(String(32), default="kharif", nullable=False)
    sowing_date = Column(Date, nullable=False)
    current_stage = Column(String(32), default="initial", nullable=False)
    status = Column(String(24), default="active", nullable=False)
    notes = Column(Text, default="", nullable=False)
    expected_harvest_date = Column(Date, nullable=True)
    marketable_yield_kg_per_acre = Column(Float, nullable=True)
    selling_price_inr_per_kg = Column(Float, nullable=True)
    production_cost_inr = Column(Float, nullable=True)
    estimate_source = Column(String(256), nullable=True)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)


class KnowledgeSource(Base):
    __tablename__ = "knowledge_sources"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    source_org = Column(Text, nullable=False)
    title = Column(Text, nullable=False)
    region = Column(Text, default="India", nullable=False)
    active = Column(Boolean, default=True, nullable=False)


class KnowledgeRecord(Base):
    __tablename__ = "knowledge_records"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    source_id = Column(Uuid(as_uuid=True), ForeignKey("knowledge_sources.id", ondelete="CASCADE"), nullable=False)
    title = Column(Text, nullable=False)
    summary = Column(Text, nullable=False)
    crop = Column(Text, default="", nullable=False)
    domain = Column(Text, default="irrigation", nullable=False)


class SensorReadingRaw(Base):
    __tablename__ = "sensor_readings_raw"

    id = Column(Integer, primary_key=True, index=True)
    farmer_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="CASCADE"), nullable=False, index=True)
    sensor_identifier = Column(Text, default="", nullable=False)
    raw_moisture = Column(Float, nullable=True)
    measurement_unit = Column(String(24), default="%", nullable=False)
    data_quality_status = Column(String(32), default="valid", nullable=False)
    ingestion_source = Column(String(32), default="rest", nullable=False)
    server_recorded_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)


class WeatherForecastSnapshot(Base):
    __tablename__ = "weather_forecast_snapshots"

    id = Column(Integer, primary_key=True, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="CASCADE"), nullable=False, index=True)
    provider = Column(String(32), nullable=False)
    forecast_horizon_hours = Column(Integer, default=24, nullable=True)
    expected_rain_mm = Column(Float, nullable=True)
    rain_probability_pct = Column(Float, nullable=True)
    fetched_at = Column("issued_at", DateTime(timezone=True), default=_utcnow, nullable=False)
    target_timestamp = Column(DateTime(timezone=True), nullable=False)
    horizon_hours = Column(Integer, nullable=False)


class FarmerFeedbackOutcome(Base):
    __tablename__ = "farmer_feedback_outcomes"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="SET NULL"), nullable=True)
    target_type = Column(String(32), nullable=False)
    rating_helpful = Column(Boolean, nullable=False)
    comment = Column(Text, default="", nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)


class ModelOpsAudit(Base):
    __tablename__ = "model_ops_audits"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="SET NULL"), nullable=True)
    audit_kind = Column(String(32), nullable=False)
    status = Column(String(32), default="healthy", nullable=False)
    summary_json = Column(JSONType, default=dict, nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)


# --- M3: Multi-Channel Alert & Notification Delivery Models ---
class SupervisorAssignment(Base):
    __tablename__ = "supervisor_assignments"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    supervisor_user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    farmer_user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="CASCADE"), nullable=True)
    active = Column(Boolean, default=True, nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)


class FieldAlertConfig(Base):
    __tablename__ = "field_alert_configs"
    __table_args__ = (UniqueConstraint("field_id", "alert_type", name="uq_field_alert_type"),)

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="CASCADE"), nullable=False, index=True)
    farmer_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    crop_cycle_id = Column(Uuid(as_uuid=True), ForeignKey("crop_cycles.id", ondelete="SET NULL"), nullable=True)
    alert_type = Column(String(48), nullable=False)
    enabled = Column(Boolean, default=True, nullable=False)
    threshold_min = Column(Float, nullable=True)
    threshold_max = Column(Float, nullable=True)
    drought_warning_level = Column(Float, nullable=True)
    drought_critical_level = Column(Float, nullable=True)
    prediction_horizon_hours = Column(Integer, default=24, server_default="24", nullable=False)
    threshold_unit = Column(String(24), default="%", nullable=False)
    severity = Column(String(20), default="warning", nullable=False)
    confidence_min = Column(Float, default=0.65, nullable=False)
    cooldown_minutes = Column(Integer, default=180, nullable=False)
    hysteresis = Column(Float, default=2.0, nullable=False)
    configuration_json = Column(JSONType, default=dict, nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)
    updated_at = Column(DateTime(timezone=True), default=_utcnow, onupdate=_utcnow, nullable=False)
    updated_by = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="SET NULL"), nullable=True)
    version = Column(Integer, default=1, nullable=False)


class TelegramConnection(Base):
    __tablename__ = "telegram_connections"

    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), primary_key=True)
    id = Column(Uuid(as_uuid=True), default=uuid4, nullable=False, unique=True)
    chat_id = Column(BigInteger, nullable=True, unique=True)
    token_digest = Column(String(64), nullable=True, unique=True)
    token_expires_at = Column(DateTime(timezone=True), nullable=True)


class SmsTestBudget(Base):
    __tablename__ = "sms_test_budgets"
    __table_args__ = (CheckConstraint("submissions BETWEEN 0 AND 2", name="sms_test_budgets_submissions_check"),)

    account_sid = Column(String(34), primary_key=True)
    submissions = Column(Integer, nullable=False)


class NotificationPreference(Base):
    __tablename__ = "notification_preferences"
    __table_args__ = (UniqueConstraint("user_id", "channel", "alert_type", name="uq_notif_pref_user_chan_type"),)

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    channel = Column(String(24), nullable=False)  # push | sms | email | telegram
    alert_type = Column(String(48), default="*", nullable=False)
    enabled = Column(Boolean, default=True, nullable=False)
    severity_minimum = Column(String(20), default="info", nullable=False)
    quiet_hours_start = Column(String(5), nullable=True)
    quiet_hours_end = Column(String(5), nullable=True)
    timezone = Column(String(64), default="Asia/Kolkata", nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)
    updated_at = Column(DateTime(timezone=True), default=_utcnow, onupdate=_utcnow, nullable=False)


class PushSubscription(Base):
    __tablename__ = "push_subscriptions"
    __table_args__ = (UniqueConstraint("user_id", "endpoint", name="uq_push_sub_user_endpoint"),)

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    endpoint = Column(Text, nullable=False)
    p256dh = Column(Text, nullable=False)
    auth = Column(Text, nullable=False)
    expiration_time = Column(BigInteger, nullable=True)
    user_agent = Column(String(255), default="", nullable=False)
    device_label = Column(String(120), default="", nullable=False)
    active = Column(Boolean, default=True, nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)
    updated_at = Column(DateTime(timezone=True), default=_utcnow, onupdate=_utcnow, nullable=False)
    last_success_at = Column(DateTime(timezone=True), nullable=True)
    last_failure_at = Column(DateTime(timezone=True), nullable=True)


class AlertEvent(Base):
    __tablename__ = "alert_events"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    farmer_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="CASCADE"), nullable=False, index=True)
    sensor_id = Column(Integer, ForeignKey("sensors.id", ondelete="SET NULL"), nullable=True, index=True)
    alert_type = Column(String(48), nullable=False)
    severity = Column(String(20), nullable=False)  # info | warning | high | critical (urgent alias)
    title = Column(String(200), nullable=False)
    description = Column(Text, nullable=False)
    recommended_action = Column(Text, default="", nullable=False)
    observed_value = Column(Float, nullable=True)
    threshold_value = Column(Float, nullable=True)
    unit = Column(String(24), default="%", nullable=False)
    prediction_horizon = Column(Integer, nullable=True)
    confidence = Column(Float, nullable=True)
    source = Column(String(32), default="sensor_rule", nullable=False)  # sensor_rule | ml_prediction | weather_rule | deterministic_telemetry_rule | manual
    model_name = Column(String(64), default="", nullable=False)
    model_version = Column(String(64), default="", nullable=False)
    evidence_json = Column(JSONType, default=dict, nullable=False)
    status = Column(String(24), default="active", nullable=False)  # active | acknowledged | resolved | suppressed
    suppression_reason = Column(Text, default="", nullable=False)
    reopened_count = Column(Integer, default=0, nullable=False)
    deduplication_key = Column(String(160), nullable=False, index=True)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)
    last_evaluated_at = Column(DateTime(timezone=True), nullable=True)
    acknowledged_at = Column(DateTime(timezone=True), nullable=True)
    acknowledged_by = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="SET NULL"), nullable=True)
    resolved_at = Column(DateTime(timezone=True), nullable=True)


class NotificationJob(Base):
    __tablename__ = "notification_jobs"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    alert_id = Column(Uuid(as_uuid=True), ForeignKey("alert_events.id", ondelete="CASCADE"), nullable=True, index=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="CASCADE"), nullable=True, index=True)
    event_type = Column(String(48), default="", server_default="", nullable=False)
    subject = Column(Text, default="", server_default="", nullable=False)
    recipient_user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="CASCADE"), nullable=False, index=True)
    channel = Column(String(24), nullable=False)  # push | sms | email | telegram
    destination = Column(Text, nullable=False)
    template_id = Column(String(64), default="", nullable=False)
    payload_json = Column(JSONType, default=dict, nullable=False)
    status = Column(String(24), default="queued", nullable=False)  # queued | processing | submitted | delivered | failed | retrying | cancelled | dead_letter
    attempt_count = Column(Integer, default=0, nullable=False)
    next_attempt_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)
    provider_name = Column(String(32), default="", server_default="", nullable=False)
    provider_message_id = Column(String(160), default="", nullable=False, index=True)
    provider_status = Column(String(48), default="", nullable=False)
    submission_status = Column(String(32), default="queued", server_default="queued", nullable=False)
    delivery_status = Column(String(32), default="pending", server_default="pending", nullable=False)
    error_category = Column(String(48), default="", server_default="", nullable=False)
    failover_reason = Column(Text, default="", server_default="", nullable=False)
    last_error = Column(Text, default="", nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)
    sent_at = Column(DateTime(timezone=True), nullable=True)
    delivered_at = Column(DateTime(timezone=True), nullable=True)
    failed_at = Column(DateTime(timezone=True), nullable=True)
    idempotency_key = Column(String(180), unique=True, nullable=False)
    locked_at = Column(DateTime(timezone=True), nullable=True)
    locked_by = Column(String(80), default="", nullable=False)


class NotificationProviderAttempt(Base):
    __tablename__ = "notification_provider_attempts"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    notification_job_id = Column(Uuid(as_uuid=True), ForeignKey("notification_jobs.id", ondelete="CASCADE"), nullable=False, index=True)
    logical_notification_id = Column(Uuid(as_uuid=True), nullable=False, index=True)
    provider_name = Column(String(32), nullable=False)
    provider_message_id = Column(String(160), default="", nullable=False)
    attempt_number = Column(Integer, default=1, nullable=False)
    submission_status = Column(String(32), default="", nullable=False)
    delivery_status = Column(String(32), default="pending", nullable=False)
    error_category = Column(String(48), default="", nullable=False)
    error_details = Column(Text, default="", nullable=False)
    failover_reason = Column(Text, default="", nullable=False)
    attempt_timestamp = Column(DateTime(timezone=True), default=_utcnow, nullable=False)
    next_retry_timestamp = Column(DateTime(timezone=True), nullable=True)


class NotificationDeliveryEvent(Base):
    __tablename__ = "notification_delivery_events"
    __table_args__ = (UniqueConstraint("provider", "provider_event_id", name="uq_delivery_provider_event"),)

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    notification_job_id = Column(Uuid(as_uuid=True), ForeignKey("notification_jobs.id", ondelete="CASCADE"), nullable=True, index=True)
    provider = Column(String(32), nullable=False)
    provider_event_id = Column(String(180), nullable=False)
    provider_status = Column(String(48), nullable=False)
    event_timestamp = Column(DateTime(timezone=True), default=_utcnow, nullable=False)
    error_info = Column(Text, default="", nullable=False)
    callback_verified = Column(Boolean, default=False, nullable=False)
    raw_payload_json = Column(JSONType, default=dict, nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)


class NotificationAuditLog(Base):
    __tablename__ = "notification_audit_logs"

    id = Column(Uuid(as_uuid=True), primary_key=True, default=uuid4)
    actor_user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="SET NULL"), nullable=True)
    target_user_id = Column(Uuid(as_uuid=True), ForeignKey("profiles.id", ondelete="SET NULL"), nullable=True)
    field_id = Column(Integer, ForeignKey("fields.id", ondelete="SET NULL"), nullable=True)
    alert_id = Column(Uuid(as_uuid=True), ForeignKey("alert_events.id", ondelete="SET NULL"), nullable=True)
    notification_job_id = Column(Uuid(as_uuid=True), ForeignKey("notification_jobs.id", ondelete="SET NULL"), nullable=True)
    action = Column(String(64), nullable=False)
    details_json = Column(JSONType, default=dict, nullable=False)
    created_at = Column(DateTime(timezone=True), default=_utcnow, nullable=False)


@event.listens_for(Session, "do_orm_execute")
def exclude_generated_operational_data(state):
    """Exclude legacy seeded rows from ORM reads while retaining their provenance for review."""
    if not state.is_select or state.execution_options.get("include_generated_data"):
        return
    state.statement = state.statement.options(
        with_loader_criteria(SensorReading, lambda row: (
            (~row.source.in_(("weather_backfill_128h", "synthetic", "demo")))
            & (~func.coalesce(row.idempotency_key, "").like("seed15d-f%"))
            & (~func.coalesce(row.idempotency_key, "").like("backfill128h-f%"))
        ), include_aliases=True),
        with_loader_criteria(WeatherRecord, lambda row: row.provider != "verdant_weather_sync", include_aliases=True),
        with_loader_criteria(SoilAnalysis, lambda row: func.coalesce(row.lab_source, "") != "Verdant 128h Baseline", include_aliases=True),
        with_loader_criteria(IrrigationEvent, lambda row: (
            (~func.coalesce(row.notes, "").contains("[seed-15d]")) & (row.recorded_by != "motor_controller")
        ), include_aliases=True),
        with_loader_criteria(VisionDiagnosis, lambda row: row.provider != "efficientnet_b0_advisory", include_aliases=True),
    )
