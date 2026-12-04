"""Complete platform schema migration (Brief, Copilot, Knowledge, Tasks, Agronomy, Vision, Sensor Raw, Ops, Decisions).

Revision ID: 0005_complete_platform_schema
Revises: 0004_irrigation_intelligence
Create Date: 2026-12-03
"""
from __future__ import annotations

from alembic import op
import sqlalchemy as sa
from sqlalchemy.dialects import postgresql

revision = "0005_complete_platform_schema"
down_revision = "0004_irrigation_intelligence"
branch_labels = None
depends_on = None


def _json_type():
    return sa.JSON().with_variant(postgresql.JSONB(astext_type=sa.Text()), "postgresql")


def upgrade() -> None:
    bind = op.get_bind()
    inspector = sa.inspect(bind)
    existing_tables = set(inspector.get_table_names())

    # 1. Profile extensions
    profile_cols = {c["name"] for c in inspector.get_columns("profiles")}
    with op.batch_alter_table("profiles") as batch:
        if "location_label" not in profile_cols:
            batch.add_column(sa.Column("location_label", sa.String(), nullable=False, server_default=""))
        if "water_source" not in profile_cols:
            batch.add_column(sa.Column("water_source", sa.String(), nullable=False, server_default=""))
        if "daily_water_budget_litres" not in profile_cols:
            batch.add_column(sa.Column("daily_water_budget_litres", sa.Float(), nullable=True))
        if "farming_practice" not in profile_cols:
            batch.add_column(sa.Column("farming_practice", sa.String(32), nullable=False, server_default="conventional"))
        if "budget_tier" not in profile_cols:
            batch.add_column(sa.Column("budget_tier", sa.String(32), nullable=False, server_default=""))
        if "telemetry_feedback_consent" not in profile_cols:
            batch.add_column(sa.Column("telemetry_feedback_consent", sa.Boolean(), nullable=False, server_default=sa.false()))

    # 2. Sensor calibration & health columns
    sensor_cols = {c["name"] for c in inspector.get_columns("sensors")}
    with op.batch_alter_table("sensors") as batch:
        if "farmer_id" not in sensor_cols:
            batch.add_column(sa.Column("farmer_id", sa.Uuid(as_uuid=True), nullable=True))
        if "farm_id" not in sensor_cols:
            batch.add_column(sa.Column("farm_id", sa.String(), nullable=False, server_default="default_farm"))
        if "calibration_offset" not in sensor_cols:
            batch.add_column(sa.Column("calibration_offset", sa.Float(), nullable=False, server_default="0"))
        if "calibration_scale" not in sensor_cols:
            batch.add_column(sa.Column("calibration_scale", sa.Float(), nullable=False, server_default="1"))
        if "calibrated_at" not in sensor_cols:
            batch.add_column(sa.Column("calibrated_at", sa.DateTime(timezone=True), nullable=True))
        if "measurement_unit" not in sensor_cols:
            batch.add_column(sa.Column("measurement_unit", sa.String(24), nullable=False, server_default="%"))
        if "expected_interval_minutes" not in sensor_cols:
            batch.add_column(sa.Column("expected_interval_minutes", sa.Integer(), nullable=False, server_default="60"))
        if "offline_after_minutes" not in sensor_cols:
            batch.add_column(sa.Column("offline_after_minutes", sa.Integer(), nullable=False, server_default="180"))
        if "last_seen_at" not in sensor_cols:
            batch.add_column(sa.Column("last_seen_at", sa.DateTime(timezone=True), nullable=True))
        if "connection_status" not in sensor_cols:
            batch.add_column(sa.Column("connection_status", sa.String(24), nullable=False, server_default="unknown"))

    # 3. Create missing platform tables idempotently
    from app.models import Base  # ensure all models registered
    for table in Base.metadata.sorted_tables:
        if table.name not in existing_tables:
            table.create(bind=bind, checkfirst=True)

    # 4. Optional TimescaleDB hypertable upgrade when extension is installed
    if bind.dialect.name == "postgresql":
        op.execute(
            """
            DO $$
            BEGIN
                PERFORM create_hypertable('sensor_readings', 'recorded_at', if_not_exists => TRUE, migrate_data => TRUE);
            EXCEPTION WHEN undefined_function OR insufficient_privilege OR feature_not_supported THEN
                NULL;
            END $$;
            """
        )


def downgrade() -> None:
    for tbl in [
        "decision_snapshots",
        "model_ops_audits",
        "farmer_feedback_outcomes",
        "weather_forecast_snapshots",
        "sensor_readings_raw",
        "vision_diagnoses",
        "crop_cycles",
        "soil_analyses",
        "ai_audit_logs",
        "tool_confirmations",
        "farm_tasks",
        "farmer_memory",
        "messages",
        "conversations",
        "knowledge_records",
        "knowledge_sources",
        "farm_timeline_events",
        "farmer_brief_preferences",
    ]:
        op.drop_table(tbl)
