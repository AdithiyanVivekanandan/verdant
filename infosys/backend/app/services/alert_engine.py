"""Verdant Phase 1 ML-Driven & Deterministic Rule-Based Alert Engine.

Evaluates observed sensor readings, deterministic telemetry-health rules,
validated ML predictions (with model-version, crop, freshness & confidence gates),
soil pH, weather rainfall, and recent irrigation against per-field alert configurations.
Implements 4-level severity (info, warning, high, critical), hysteresis, cooldowns,
deduplication, severity escalation, suppression on invalid/stale telemetry, and resolution.
"""

from __future__ import annotations

import math
from datetime import datetime, timedelta, timezone
from typing import Any, Callable, Optional

from sqlalchemy import desc
from sqlalchemy.orm import Session

from app.models import (
    AlertEvent,
    CropCycle,
    Field,
    FieldAlertConfig,
    IrrigationEvent,
    IrrigationPrediction,
    NotificationAuditLog,
    Sensor,
    SensorReading,
    SoilAnalysis,
    WeatherForecastSnapshot,
    WeatherRecord,
)
from app.services.agronomy import CROP_PH_BANDS, compute_crop_growth_stage, crop_thresholds
from app.services.ml_alert_bridge import validate_prediction_for_alerts

VALID_ALERT_TYPES: dict[str, dict[str, Any]] = {
    "moisture_low": {"unit": "%", "min_allowed": 5.0, "max_allowed": 85.0},
    "moisture_high": {"unit": "%", "min_allowed": 15.0, "max_allowed": 95.0},
    "predicted_moisture_low_24h": {"unit": "%", "min_allowed": 5.0, "max_allowed": 85.0},
    "soil_ph_out_of_range": {"unit": "pH", "min_allowed": 3.5, "max_allowed": 9.5},
    "heavy_rain_forecast": {"unit": "mm", "min_allowed": 5.0, "max_allowed": 300.0},
    "sensor_stale": {"unit": "hours", "min_allowed": 1.0, "max_allowed": 168.0},
}

VALID_SEVERITIES = {"info", "warning", "high", "urgent", "critical"}
SEVERITY_RANK = {"info": 0, "warning": 1, "high": 2, "urgent": 2, "critical": 3}


def normalize_severity(sev: str) -> str:
    s = (sev or "warning").strip().lower()
    if s == "urgent":
        return "high"
    return s if s in {"info", "warning", "high", "critical"} else "warning"


def _aware(dt: Optional[datetime]) -> Optional[datetime]:
    if dt is None:
        return None
    return dt if dt.tzinfo is not None else dt.replace(tzinfo=timezone.utc)


def default_alert_configs_for_field(field: Field, db: Optional[Session] = None) -> list[dict[str, Any]]:
    """Compute crop- and growth-stage-aware default alert configurations for a field."""
    active_cycle: Optional[CropCycle] = None
    if db is not None:
        active_cycle = (
            db.query(CropCycle)
            .filter(CropCycle.field_id == field.id, CropCycle.user_id == field.user_id, CropCycle.status == "active")
            .order_by(desc(CropCycle.created_at))
            .first()
        )
    crop = getattr(active_cycle, "crop_type", None) or field.crop_type
    stage_raw = getattr(active_cycle, "current_stage", None) or field.growth_stage
    gs = compute_crop_growth_stage(crop, field.sowing_date, stage_raw)
    stage = gs["current_stage"] if gs["auto_tracked"] else stage_raw
    thr = crop_thresholds(crop, field.soil_type, stage)
    ph_low, ph_high = CROP_PH_BANDS.get((crop or "tomato").strip().lower(), (6.0, 7.2))

    low_thr = float(thr["threshold_low"])
    high_thr = float(thr["threshold_high"])
    drought_warn = round(low_thr, 1)
    drought_crit = round(max(5.0, low_thr - 6.0), 1)
    cycle_id = active_cycle.id if active_cycle else None

    return [
        {
            "alert_type": "moisture_low",
            "enabled": True,
            "threshold_min": low_thr,
            "threshold_max": None,
            "drought_warning_level": drought_warn,
            "drought_critical_level": drought_crit,
            "prediction_horizon_hours": 24,
            "threshold_unit": "%",
            "severity": "warning",
            "confidence_min": 0.65,
            "cooldown_minutes": 180,
            "hysteresis": 2.0,
            "crop_cycle_id": cycle_id,
        },
        {
            "alert_type": "moisture_high",
            "enabled": True,
            "threshold_min": None,
            "threshold_max": high_thr,
            "drought_warning_level": None,
            "drought_critical_level": None,
            "prediction_horizon_hours": 24,
            "threshold_unit": "%",
            "severity": "warning",
            "confidence_min": 0.65,
            "cooldown_minutes": 180,
            "hysteresis": 2.0,
            "crop_cycle_id": cycle_id,
        },
        {
            "alert_type": "predicted_moisture_low_24h",
            "enabled": True,
            "threshold_min": low_thr,
            "threshold_max": None,
            "drought_warning_level": drought_warn,
            "drought_critical_level": drought_crit,
            "prediction_horizon_hours": 24,
            "threshold_unit": "%",
            "severity": "high",
            "confidence_min": 0.70,
            "cooldown_minutes": 360,
            "hysteresis": 2.0,
            "crop_cycle_id": cycle_id,
        },
        {
            "alert_type": "soil_ph_out_of_range",
            "enabled": True,
            "threshold_min": ph_low,
            "threshold_max": ph_high,
            "drought_warning_level": None,
            "drought_critical_level": None,
            "prediction_horizon_hours": 24,
            "threshold_unit": "pH",
            "severity": "warning",
            "confidence_min": 0.65,
            "cooldown_minutes": 720,
            "hysteresis": 0.2,
            "crop_cycle_id": cycle_id,
        },
        {
            "alert_type": "heavy_rain_forecast",
            "enabled": True,
            "threshold_min": None,
            "threshold_max": 25.0,
            "drought_warning_level": None,
            "drought_critical_level": None,
            "prediction_horizon_hours": 24,
            "threshold_unit": "mm",
            "severity": "warning",
            "confidence_min": 0.65,
            "cooldown_minutes": 360,
            "hysteresis": 5.0,
            "crop_cycle_id": cycle_id,
        },
        {
            "alert_type": "sensor_stale",
            "enabled": True,
            "threshold_min": None,
            "threshold_max": 24.0,
            "drought_warning_level": None,
            "drought_critical_level": None,
            "prediction_horizon_hours": 24,
            "threshold_unit": "hours",
            "severity": "warning",
            "confidence_min": 0.65,
            "cooldown_minutes": 360,
            "hysteresis": 2.0,
            "crop_cycle_id": cycle_id,
        },
    ]


def ensure_field_alert_configs(db: Session, field: Field, *, commit: bool = True) -> list[FieldAlertConfig]:
    """Return existing field alert configs, seeding crop-aware defaults for missing types."""
    existing = {
        c.alert_type: c
        for c in db.query(FieldAlertConfig).filter(FieldAlertConfig.field_id == field.id).all()
    }
    created = False
    for d in default_alert_configs_for_field(field, db=db):
        if d["alert_type"] not in existing:
            cfg = FieldAlertConfig(
                field_id=field.id,
                farmer_id=field.user_id,
                updated_by=field.user_id,
                **d,
            )
            db.add(cfg)
            existing[d["alert_type"]] = cfg
            created = True
    if created:
        db.flush()
        if commit:
            db.commit()
    return list(existing.values())


def validate_alert_config_payload(item: dict[str, Any]) -> None:
    atype = item.get("alert_type", "")
    if atype not in VALID_ALERT_TYPES:
        raise ValueError(f"Unsupported alert_type '{atype}'")
    spec = VALID_ALERT_TYPES[atype]
    unit = item.get("threshold_unit", spec["unit"])
    if unit != spec["unit"]:
        raise ValueError(f"alert_type '{atype}' requires unit '{spec['unit']}', got '{unit}'")

    sev = (item.get("severity") or "warning").lower()
    if sev not in VALID_SEVERITIES:
        raise ValueError(f"Invalid severity '{sev}'")

    tmin = item.get("threshold_min")
    tmax = item.get("threshold_max")
    if tmin is not None and (tmin < spec["min_allowed"] or tmin > spec["max_allowed"]):
        raise ValueError(f"threshold_min {tmin} out of bounds [{spec['min_allowed']}, {spec['max_allowed']}]")
    if tmax is not None and (tmax < spec["min_allowed"] or tmax > spec["max_allowed"]):
        raise ValueError(f"threshold_max {tmax} out of bounds [{spec['min_allowed']}, {spec['max_allowed']}]")
    if tmin is not None and tmax is not None and tmin >= tmax:
        raise ValueError("threshold_min must be strictly less than threshold_max")

    dwarn = item.get("drought_warning_level")
    dcrit = item.get("drought_critical_level")
    if dwarn is not None and (dwarn < 5.0 or dwarn > 85.0):
        raise ValueError("drought_warning_level must be between 5 and 85")
    if dcrit is not None and (dcrit < 5.0 or dcrit > 85.0):
        raise ValueError("drought_critical_level must be between 5 and 85")
    if dwarn is not None and dcrit is not None and dcrit >= dwarn:
        raise ValueError("drought_critical_level must be strictly less than drought_warning_level")

    horizon = int(item.get("prediction_horizon_hours", 24))
    if horizon not in {6, 12, 24, 48}:
        raise ValueError("prediction_horizon_hours must be one of 6, 12, 24, 48")

    cooldown = int(item.get("cooldown_minutes", 180))
    if cooldown < 5 or cooldown > 10080:
        raise ValueError("cooldown_minutes must be between 5 and 10080")
    hyst = float(item.get("hysteresis", 2.0))
    if hyst < 0 or hyst > 20:
        raise ValueError("hysteresis must be between 0 and 20")
    conf = float(item.get("confidence_min", 0.65))
    if conf < 0.0 or conf > 1.0:
        raise ValueError("confidence_min must be between 0 and 1")


def _assess_sensor_telemetry_health(
    *,
    sensors: list[Sensor],
    recent_readings: list[SensorReading],
    stale_limit_hours: float,
    now: datetime,
) -> dict[str, Any]:
    """Deterministic telemetry-health evaluation across all required failure modes."""
    issues: list[str] = []
    primary_sensor_id: Optional[int] = sensors[0].id if sensors else None
    reading_age_h: Optional[float] = None

    for s in sensors:
        last_seen = _aware(s.last_seen_at)
        if recent_readings and recent_readings[0].sensor_id == s.id:
            recent = _aware(recent_readings[0].recorded_at)
            last_seen = max(last_seen, recent) if last_seen else recent
        overdue = last_seen and now - last_seen > timedelta(minutes=s.offline_after_minutes or 180)
        if overdue or (s.connection_status or "").lower() in {"offline", "error", "disconnected"}:
            issues.append(f"sensor_offline:{s.sensor_identifier or s.id}")
            primary_sensor_id = s.id
        if not (s.sensor_identifier or "").strip() or not (s.measurement_unit or "").strip():
            issues.append(f"missing_sensor_metadata:{s.id}")
            primary_sensor_id = s.id

    if not recent_readings:
        if sensors:
            issues.append("no_recent_readings")
        return {
            "healthy": len(issues) == 0,
            "issues": issues,
            "reading_age_hours": None,
            "sensor_id": primary_sensor_id,
            "invalid_latest": False,
        }

    latest = recent_readings[0]
    if latest.sensor_id is not None:
        if not issues:
            primary_sensor_id = latest.sensor_id
    elif sensors:
        issues.append("reading_missing_sensor_id")

    rec_at = _aware(latest.recorded_at)
    if rec_at:
        reading_age_h = round((now - rec_at).total_seconds() / 3600.0, 2)
        if reading_age_h < -0.1:
            issues.append("future_timestamp_sequence")
        elif reading_age_h > stale_limit_hours:
            issues.append("stale_readings")

    m_val = latest.moisture_percentage
    invalid_latest = (
        m_val is None
        or math.isnan(float(m_val))
        or math.isinf(float(m_val))
        or float(m_val) < 0.0
        or float(m_val) > 100.0
        or (latest.validation_status or "").lower() in {"invalid", "quarantined", "corrupt"}
    )
    if invalid_latest:
        issues.append("invalid_or_out_of_range_value")

    if latest.soil_temperature is not None:
        st = float(latest.soil_temperature)
        if math.isnan(st) or math.isinf(st) or st < -20.0 or st > 70.0:
            issues.append("invalid_soil_temperature")
            invalid_latest = True

    if len(recent_readings) >= 2:
        t0 = _aware(recent_readings[0].recorded_at)
        t1 = _aware(recent_readings[1].recorded_at)
        ing0 = _aware(recent_readings[0].ingested_at)
        ing1 = _aware(recent_readings[1].ingested_at)
        if t0 and t1 and t0 == t1:
            issues.append("duplicate_timestamp_sequence")
        elif t0 and t1 and ing0 and ing1 and ing0 > ing1 and t0 < t1:
            issues.append("out_of_order_timestamp_sequence")

    if len(recent_readings) >= 4:
        vals = [round(float(r.moisture_percentage), 2) for r in recent_readings[:4] if r.moisture_percentage is not None]
        if len(vals) == 4 and len(set(vals)) == 1:
            oldest_ts = _aware(recent_readings[3].recorded_at)
            if rec_at and oldest_ts and (rec_at - oldest_ts).total_seconds() >= 3600.0:
                issues.append("repeated_identical_readings")

    return {
        "healthy": len(issues) == 0,
        "issues": issues,
        "reading_age_hours": reading_age_h,
        "sensor_id": primary_sensor_id,
        "invalid_latest": invalid_latest,
    }


def _suppress_active_moisture_alerts(db: Session, field: Field, reason: str, now: datetime) -> list[AlertEvent]:
    suppressed: list[AlertEvent] = []
    active = (
        db.query(AlertEvent)
        .filter(
            AlertEvent.field_id == field.id,
            AlertEvent.alert_type.in_(["moisture_low", "moisture_high", "predicted_moisture_low_24h"]),
            AlertEvent.status.in_(["active", "acknowledged"]),
        )
        .all()
    )
    for a in active:
        a.status = "suppressed"
        a.suppression_reason = reason
        a.last_evaluated_at = now
        db.add(
            NotificationAuditLog(
                actor_user_id=None,
                target_user_id=field.user_id,
                field_id=field.id,
                alert_id=a.id,
                action="alert_suppressed",
                details_json={"reason": reason, "alert_type": a.alert_type},
            )
        )
        suppressed.append(a)
    return suppressed


def evaluate_field_alerts(
    db: Session,
    field: Field,
    *,
    now: Optional[datetime] = None,
    prediction_override: Optional[dict[str, Any]] = None,
    on_alert_created: Optional[Callable[[Session, AlertEvent], None]] = None,
    on_alert_resolved: Optional[Callable[[Session, AlertEvent], None]] = None,
) -> dict[str, Any]:
    """Evaluate all enabled alert rules for a field and persist/escalate/resolve AlertEvent rows."""
    now = now or datetime.now(timezone.utc)
    if db.get_bind().dialect.name == "postgresql":
        db.query(Field.id).filter(Field.id == field.id).with_for_update().one()
    configs = ensure_field_alert_configs(db, field, commit=False)

    sensors = db.query(Sensor).filter(Sensor.field_id == field.id).all()
    recent_readings = (
        db.query(SensorReading)
        .filter(SensorReading.field_id == field.id)
        .order_by(desc(SensorReading.recorded_at))
        .limit(10)
        .all()
    )
    latest_r = recent_readings[0] if recent_readings else None

    latest_soil = (
        db.query(SoilAnalysis)
        .filter(SoilAnalysis.field_id == field.id)
        .order_by(desc(SoilAnalysis.sampled_at))
        .first()
    )
    latest_w = (
        db.query(WeatherRecord)
        .filter(WeatherRecord.field_id == field.id)
        .order_by(desc(WeatherRecord.recorded_at))
        .first()
    )
    latest_fc = (
        db.query(WeatherForecastSnapshot)
        .filter(WeatherForecastSnapshot.field_id == field.id, WeatherForecastSnapshot.forecast_horizon_hours == 24)
        .order_by(desc(WeatherForecastSnapshot.fetched_at))
        .first()
    )
    latest_pred = (
        db.query(IrrigationPrediction)
        .filter(IrrigationPrediction.field_id == field.id)
        .order_by(desc(IrrigationPrediction.predicted_at))
        .first()
    )
    recent_irr = (
        db.query(IrrigationEvent)
        .filter(
            IrrigationEvent.field_id == field.id,
            IrrigationEvent.start_time >= now - timedelta(hours=24),
        )
        .all()
    )
    irr_24h_litres = sum(float(e.water_volume_litres or 0.0) for e in recent_irr)

    moisture_trend_pp: Optional[float] = None
    if len(recent_readings) >= 2 and latest_r is not None:
        moisture_trend_pp = round(float(latest_r.moisture_percentage) - float(recent_readings[-1].moisture_percentage), 2)

    expected_rain_mm: Optional[float] = None
    if latest_fc is not None and latest_fc.fetched_at:
        fc_age_h = (now - _aware(latest_fc.fetched_at)).total_seconds() / 3600.0
        if 0 <= fc_age_h <= 24.0 and latest_fc.expected_rain_mm is not None:
            expected_rain_mm = float(latest_fc.expected_rain_mm)

    stale_cfg = next((c for c in configs if c.alert_type == "sensor_stale"), None)
    stale_limit_h = float(stale_cfg.threshold_max or 24.0) if stale_cfg else 24.0
    health = _assess_sensor_telemetry_health(
        sensors=sensors,
        recent_readings=recent_readings,
        stale_limit_hours=stale_limit_h,
        now=now,
    )
    reading_age_h = health["reading_age_hours"]
    telemetry_invalid_or_stale = bool(
        health["invalid_latest"]
        or (reading_age_h is not None and (reading_age_h < -0.1 or reading_age_h > stale_limit_h))
        or (latest_r is not None and latest_r.sensor_id == health["sensor_id"]
            and any(issue.startswith("sensor_offline:") for issue in health["issues"]))
    )

    created_alerts: list[AlertEvent] = []
    escalated_alerts: list[AlertEvent] = []
    resolved_alerts: list[AlertEvent] = []
    suppressed_alerts: list[AlertEvent] = []
    skipped: list[dict[str, Any]] = []

    if telemetry_invalid_or_stale:
        suppressed_alerts.extend(
            _suppress_active_moisture_alerts(
                db,
                field,
                reason=f"Telemetry health issues: {', '.join(health['issues']) or 'stale_or_invalid'}",
                now=now,
            )
        )

    for cfg in configs:
        if not cfg.enabled:
            continue

        dedup_key = f"f{field.id}:{cfg.alert_type}"
        active_alert = (
            db.query(AlertEvent)
            .filter(AlertEvent.deduplication_key == dedup_key, AlertEvent.status.in_(["active", "acknowledged"]))
            .order_by(desc(AlertEvent.created_at))
            .with_for_update()
            .first()
        )

        breach = False
        recovered = False
        observed: Optional[float] = None
        threshold_val: Optional[float] = None
        eval_severity = normalize_severity(cfg.severity)
        title = ""
        desc_text = ""
        recommended_action = ""
        source = "sensor_rule"
        model_name = "DeterministicAgronomyRule"
        model_ver = "1.0.0"
        horizon: Optional[int] = None
        confidence: Optional[float] = None
        sensor_id: Optional[int] = health["sensor_id"]
        evidence: dict[str, Any] = {
            "field_name": field.field_name,
            "crop_type": field.crop_type,
            "growth_stage": field.growth_stage,
            "reading_age_hours": reading_age_h,
            "sensor_reading_id": latest_r.id if latest_r else None,
            "moisture_trend_pp": moisture_trend_pp,
            "expected_rain_mm": expected_rain_mm,
            "temperature_c": (
                latest_w.temperature if latest_w and 0 <= (now - _aware(latest_w.recorded_at)).total_seconds() <= 21600
                else None
            ),
            "current_moisture": latest_r.moisture_percentage if latest_r and not telemetry_invalid_or_stale else None,
            "recent_irrigation_24h_litres": round(irr_24h_litres, 1),
        }

        if cfg.alert_type == "moisture_low" and latest_r is not None and cfg.threshold_min is not None:
            if telemetry_invalid_or_stale:
                skipped.append({"alert_type": cfg.alert_type, "reason": "suppressed_invalid_or_stale_sensor"})
                continue
            observed = float(latest_r.moisture_percentage)
            warn_lvl = float(cfg.drought_warning_level or cfg.threshold_min)
            crit_lvl = float(cfg.drought_critical_level or max(5.0, warn_lvl - 6.0))
            high_lvl = round(warn_lvl - 3.0, 1)
            early_lvl = round(warn_lvl + 3.0, 1)
            threshold_val = warn_lvl

            ml_pred_m: Optional[float] = None
            if latest_pred is not None and latest_pred.predicted_moisture is not None:
                pred_age_h = (now - _aware(latest_pred.predicted_at)).total_seconds() / 3600.0
                ok_ml, _, _ = validate_prediction_for_alerts(
                    model_name=latest_pred.model_name,
                    model_version=latest_pred.model_version,
                    crop_type=field.crop_type,
                    predicted_moisture=float(latest_pred.predicted_moisture),
                    confidence=latest_pred.confidence,
                    confidence_min=float(cfg.confidence_min),
                    prediction_age_hours=pred_age_h,
                    horizon_hours=int(cfg.prediction_horizon_hours or 24),
                    status=latest_pred.status,
                    sensor_fresh_hours=reading_age_h,
                )
                if ok_ml:
                    ml_pred_m = float(latest_pred.predicted_moisture)
                    evidence["validated_ml_predicted_moisture"] = ml_pred_m

            rain_relief = expected_rain_mm is not None and expected_rain_mm >= 8.0
            if observed < crit_lvl:
                threshold_val = crit_lvl
                breach = True
                eval_severity = "critical"
                title = f"Critical drought risk in {field.field_name}"
                desc_text = (
                    f"Observed moisture {observed:.1f}% is below critical level {crit_lvl:.1f}% "
                    f"for {field.crop_type} ({field.growth_stage})."
                )
                recommended_action = "Schedule immediate irrigation using the FAO-56 water-balance calculator and inspect soil moisture."
            elif observed < high_lvl:
                breach = True
                eval_severity = "high"
                title = f"High drought risk in {field.field_name}"
                desc_text = (
                    f"Observed moisture {observed:.1f}% is significantly below target {warn_lvl:.1f}% "
                    f"for {field.crop_type}."
                )
                recommended_action = "Irrigate within the next recommended morning/evening window unless significant rain arrives."
            elif observed < warn_lvl:
                breach = True
                eval_severity = "warning"
                title = f"Moderate drought risk in {field.field_name}"
                desc_text = (
                    f"Observed moisture {observed:.1f}% is below target {warn_lvl:.1f}% "
                    f"for {field.crop_type}."
                )
                recommended_action = "Plan irrigation for the next cycle and monitor forecast rainfall."
            elif (
                observed <= early_lvl
                and not rain_relief
                and ((moisture_trend_pp is not None and moisture_trend_pp <= -2.0) or (ml_pred_m is not None and ml_pred_m < warn_lvl))
            ):
                breach = True
                eval_severity = "info"
                title = f"Early drought warning in {field.field_name}"
                desc_text = (
                    f"Observed moisture {observed:.1f}% is approaching {warn_lvl:.1f}% with a declining trend "
                    f"({moisture_trend_pp if moisture_trend_pp is not None else 'ML forecast'})."
                )
                recommended_action = "Monitor moisture closely over the next 12-24 hours."
            elif observed >= warn_lvl + float(cfg.hysteresis):
                recovered = True

        elif cfg.alert_type == "moisture_high" and latest_r is not None and cfg.threshold_max is not None:
            if telemetry_invalid_or_stale:
                skipped.append({"alert_type": cfg.alert_type, "reason": "suppressed_invalid_or_stale_sensor"})
                continue
            observed = float(latest_r.moisture_percentage)
            threshold_val = float(cfg.threshold_max)

            ml_pred_high: Optional[float] = None
            if latest_pred is not None and latest_pred.predicted_moisture is not None:
                pred_age_h = (now - _aware(latest_pred.predicted_at)).total_seconds() / 3600.0
                ok_ml, _, _ = validate_prediction_for_alerts(
                    model_name=latest_pred.model_name,
                    model_version=latest_pred.model_version,
                    crop_type=field.crop_type,
                    predicted_moisture=float(latest_pred.predicted_moisture),
                    confidence=latest_pred.confidence,
                    confidence_min=float(cfg.confidence_min),
                    prediction_age_hours=pred_age_h,
                    horizon_hours=int(cfg.prediction_horizon_hours or 24),
                    status=latest_pred.status,
                    sensor_fresh_hours=reading_age_h,
                )
                if ok_ml:
                    ml_pred_high = float(latest_pred.predicted_moisture)
                    evidence["validated_ml_predicted_moisture"] = ml_pred_high

            if observed > threshold_val:
                breach = True
                if observed > threshold_val + 8.0 or (expected_rain_mm is not None and expected_rain_mm >= 15.0) or irr_24h_litres > 0:
                    eval_severity = "high"
                else:
                    eval_severity = normalize_severity(cfg.severity)
                title = f"Over-watering risk in {field.field_name}"
                desc_text = (
                    f"Observed moisture {observed:.1f}% exceeds upper target {threshold_val:.1f}% "
                    f"for {field.crop_type}."
                )
                recommended_action = "Halt scheduled irrigation, verify field drainage, and check for recent rainfall or over-application."
            elif ml_pred_high is not None and ml_pred_high > threshold_val + 2.0 and observed >= threshold_val - 4.0:
                breach = True
                source = "ml_prediction"
                model_name = latest_pred.model_name
                model_ver = latest_pred.model_version
                horizon = int(cfg.prediction_horizon_hours or 24)
                confidence = float(latest_pred.confidence)
                eval_severity = "warning"
                title = f"Predicted over-watering risk ({horizon}h) in {field.field_name}"
                desc_text = (
                    f"Validated forecast ({model_name} {model_ver}) predicts {ml_pred_high:.1f}% moisture "
                    f"above upper limit {threshold_val:.1f}%."
                )
                recommended_action = "Skip upcoming irrigation cycle to prevent root-zone waterlogging."
            elif observed <= threshold_val - float(cfg.hysteresis):
                recovered = True

        elif cfg.alert_type == "predicted_moisture_low_24h" and cfg.threshold_min is not None:
            pred_val: Optional[float] = None
            pred_conf: Optional[float] = None
            pred_age_h: Optional[float] = None
            pred_status = "ok"
            if prediction_override is not None:
                pred_val = prediction_override.get("predicted_moisture_pct")
                pred_conf = prediction_override.get("confidence", 0.85)
                model_name = str(prediction_override.get("model_name", "GradientBoosting"))
                model_ver = str(prediction_override.get("model_version", "2.1.0"))
                horizon = int(prediction_override.get("horizon_hours", cfg.prediction_horizon_hours or 24))
                pred_age_h = float(prediction_override.get("age_hours", 0.0))
                pred_status = str(prediction_override.get("status", "ok"))
            elif latest_pred is not None:
                pred_val = float(latest_pred.predicted_moisture) if latest_pred.predicted_moisture is not None else None
                pred_conf = float(latest_pred.confidence)
                model_name = latest_pred.model_name
                model_ver = latest_pred.model_version
                pred_status = latest_pred.status
                if latest_pred.target_time and latest_pred.predicted_at:
                    horizon = max(1, int(round((_aware(latest_pred.target_time) - _aware(latest_pred.predicted_at)).total_seconds() / 3600.0)))
                else:
                    horizon = int(cfg.prediction_horizon_hours or 24)
                pred_age_h = (now - _aware(latest_pred.predicted_at)).total_seconds() / 3600.0

            ok_ml, gate_reason, model_meta = validate_prediction_for_alerts(
                model_name=model_name,
                model_version=model_ver,
                crop_type=field.crop_type,
                predicted_moisture=pred_val,
                confidence=pred_conf,
                confidence_min=float(cfg.confidence_min),
                prediction_age_hours=pred_age_h,
                horizon_hours=horizon or 24,
                status=pred_status,
                sensor_fresh_hours=reading_age_h,
            )
            if not ok_ml:
                skipped.append({"alert_type": cfg.alert_type, "reason": gate_reason})
                continue

            source = "ml_prediction"
            observed = pred_val
            confidence = pred_conf
            threshold_val = float(cfg.threshold_min)
            evidence["prediction_age_hours"] = round(pred_age_h or 0.0, 2)
            evidence["mlflow_run_id"] = model_meta.get("mlflow_run_id", "")
            evidence["model_limitation"] = model_meta.get("known_limitations", "")
            if pred_val < threshold_val:
                breach = True
                eval_severity = "high" if normalize_severity(cfg.severity) == "critical" else normalize_severity(cfg.severity)
                title = f"Predicted drought risk ({horizon}h) in {field.field_name}"
                desc_text = (
                    f"ML forecast ({model_name} {model_ver}, {int((pred_conf or 0) * 100)}% conf) predicts {pred_val:.1f}% "
                    f"moisture in {horizon}h, below threshold {threshold_val:.1f}%."
                )
                recommended_action = "Prepare irrigation schedule for the next window and verify soil sensor reading."
            elif pred_val >= threshold_val + float(cfg.hysteresis):
                recovered = True

        elif cfg.alert_type == "soil_ph_out_of_range" and latest_soil is not None and latest_soil.ph is not None:
            observed = float(latest_soil.ph)
            tmin = cfg.threshold_min
            tmax = cfg.threshold_max
            if tmin is not None and observed < tmin:
                breach = True
                threshold_val = float(tmin)
                title = f"Acidic soil pH in {field.field_name}"
                desc_text = f"Soil pH {observed:.2f} is below target {tmin:.1f} for {field.crop_type}."
                recommended_action = "Apply agricultural lime per soil lab recommendation to raise pH."
            elif tmax is not None and observed > tmax:
                breach = True
                threshold_val = float(tmax)
                title = f"Alkaline soil pH in {field.field_name}"
                desc_text = f"Soil pH {observed:.2f} is above target {tmax:.1f} for {field.crop_type}."
                recommended_action = "Apply elemental sulfur or organic amendment to lower soil pH."
            else:
                low_ok = tmin is None or observed >= tmin + float(cfg.hysteresis)
                high_ok = tmax is None or observed <= tmax - float(cfg.hysteresis)
                if low_ok and high_ok:
                    recovered = True

        elif cfg.alert_type == "heavy_rain_forecast" and expected_rain_mm is not None and cfg.threshold_max is not None:
            source = "weather_rule"
            model_name = "WeatherForecastRule"
            observed = expected_rain_mm
            threshold_val = float(cfg.threshold_max)
            if observed >= threshold_val:
                breach = True
                eval_severity = "high" if observed >= threshold_val * 2.0 else normalize_severity(cfg.severity)
                title = f"Heavy rainfall expected in {field.field_name}"
                desc_text = f"Expected rainfall {observed:.1f} mm exceeds {threshold_val:.1f} mm threshold; pause irrigation."
                recommended_action = "Pause scheduled irrigation and inspect field drainage channels."
            elif observed <= threshold_val - float(cfg.hysteresis):
                recovered = True

        elif cfg.alert_type == "sensor_stale" and cfg.threshold_max is not None:
            source = "deterministic_telemetry_rule"
            model_name = "DeterministicTelemetryHealth"
            model_ver = "1.0.0"
            threshold_val = float(cfg.threshold_max)
            if not health["healthy"]:
                breach = True
                observed = reading_age_h
                issues_str = ", ".join(health["issues"])
                evidence["telemetry_issues"] = health["issues"]
                is_critical_hw = any(
                    k.startswith(("invalid_", "sensor_offline", "no_recent_readings"))
                    for k in health["issues"]
                )
                eval_severity = "high" if is_critical_hw else normalize_severity(cfg.severity)
                title = f"Sensor telemetry failure in {field.field_name}"
                desc_text = (
                    f"Deterministic telemetry check detected issue(s): {issues_str}. "
                    f"Last reading age: {f'{reading_age_h:.1f}h' if reading_age_h is not None else 'none'}."
                )
                recommended_action = "Inspect field sensor power, connectivity, calibration, and recent telemetry logs."
            elif reading_age_h is not None and reading_age_h <= max(1.0, threshold_val - float(cfg.hysteresis)):
                observed = reading_age_h
                recovered = True

        if recovered and active_alert is not None:
            active_alert.status = "resolved"
            active_alert.resolved_at = now
            active_alert.last_evaluated_at = now
            db.add(
                NotificationAuditLog(
                    actor_user_id=None,
                    target_user_id=field.user_id,
                    field_id=field.id,
                    alert_id=active_alert.id,
                    action="alert_resolved",
                    details_json={"alert_type": cfg.alert_type, "observed_value": observed},
                )
            )
            if on_alert_resolved is not None:
                on_alert_resolved(db, active_alert)
            resolved_alerts.append(active_alert)
            continue

        if not breach:
            continue

        if active_alert is not None:
            active_alert.last_evaluated_at = now
            old_rank = SEVERITY_RANK.get(active_alert.severity, 1)
            new_rank = SEVERITY_RANK.get(eval_severity, 1)
            if new_rank > old_rank:
                active_alert.severity = eval_severity
                active_alert.observed_value = observed
                active_alert.title = title
                active_alert.description = desc_text
                active_alert.recommended_action = recommended_action
                active_alert.evidence_json = {**(active_alert.evidence_json or {}), **evidence, "escalated_at": now.isoformat()}
                db.add(
                    NotificationAuditLog(
                        actor_user_id=None,
                        target_user_id=field.user_id,
                        field_id=field.id,
                        alert_id=active_alert.id,
                        action="alert_escalated",
                        details_json={"alert_type": cfg.alert_type, "new_severity": eval_severity, "observed_value": observed},
                    )
                )
                active_alert.threshold_value = threshold_val
                if on_alert_created is not None:
                    on_alert_created(db, active_alert)
                escalated_alerts.append(active_alert)
            else:
                skipped.append({"alert_type": cfg.alert_type, "reason": "active_alert_exists"})
            continue

        last_alert = (
            db.query(AlertEvent)
            .filter(AlertEvent.deduplication_key == dedup_key)
            .order_by(desc(AlertEvent.created_at))
            .first()
        )
        reopened_count = 0
        if last_alert and last_alert.created_at:
            elapsed_min = (now - _aware(last_alert.created_at)).total_seconds() / 60.0
            if elapsed_min < float(cfg.cooldown_minutes):
                skipped.append({"alert_type": cfg.alert_type, "reason": "cooldown_active"})
                continue
            if last_alert.status == "resolved":
                reopened_count = int(getattr(last_alert, "reopened_count", 0) or 0) + 1

        evidence.update({
            "observed_value": observed,
            "threshold_value": threshold_val,
            "unit": cfg.threshold_unit,
            "hysteresis": cfg.hysteresis,
            "cooldown_minutes": cfg.cooldown_minutes,
            "reopened_count": reopened_count,
        })

        alert = AlertEvent(
            farmer_id=field.user_id,
            field_id=field.id,
            sensor_id=sensor_id,
            alert_type=cfg.alert_type,
            severity=eval_severity,
            title=title,
            description=desc_text,
            recommended_action=recommended_action,
            observed_value=observed,
            threshold_value=threshold_val,
            unit=cfg.threshold_unit,
            prediction_horizon=horizon,
            confidence=confidence,
            source=source,
            model_name=model_name,
            model_version=model_ver,
            evidence_json=evidence,
            status="active",
            reopened_count=reopened_count,
            deduplication_key=dedup_key,
            created_at=now,
            last_evaluated_at=now,
        )
        db.add(alert)
        db.flush()

        db.add(
            NotificationAuditLog(
                actor_user_id=None,
                target_user_id=field.user_id,
                field_id=field.id,
                alert_id=alert.id,
                action="alert_reopened" if reopened_count > 0 else "alert_created",
                details_json={"alert_type": cfg.alert_type, "severity": eval_severity, "source": source, "reopened_count": reopened_count},
            )
        )

        if on_alert_created is not None:
            on_alert_created(db, alert)

        created_alerts.append(alert)

    db.commit()
    return {
        "field_id": field.id,
        "created_count": len(created_alerts),
        "escalated_count": len(escalated_alerts),
        "resolved_count": len(resolved_alerts),
        "suppressed_count": len(suppressed_alerts),
        "created_alert_ids": [str(a.id) for a in created_alerts],
        "escalated_alert_ids": [str(a.id) for a in escalated_alerts],
        "resolved_alert_ids": [str(a.id) for a in resolved_alerts],
        "suppressed_alert_ids": [str(a.id) for a in suppressed_alerts],
        "skipped": skipped,
    }


def evaluate_farm_alerts(
    db: Session,
    farmer_id,
    *,
    now: Optional[datetime] = None,
    on_alert_created: Optional[Callable[[Session, AlertEvent], None]] = None,
    on_alert_resolved: Optional[Callable[[Session, AlertEvent], None]] = None,
) -> dict[str, Any]:
    """Evaluate alerts independently across every field owned by a farmer."""
    fields = db.query(Field).filter(Field.user_id == farmer_id).all()
    results = [
        evaluate_field_alerts(
            db,
            f,
            now=now,
            on_alert_created=on_alert_created,
            on_alert_resolved=on_alert_resolved,
        )
        for f in fields
    ]
    return {
        "farmer_id": str(farmer_id),
        "fields_evaluated": len(fields),
        "total_created": sum(r["created_count"] for r in results),
        "total_escalated": sum(r["escalated_count"] for r in results),
        "total_resolved": sum(r["resolved_count"] for r in results),
        "total_suppressed": sum(r["suppressed_count"] for r in results),
        "results": results,
    }
