"""Verdant M3 ML & Rule-Based Alert Engine.

Evaluates observed sensor readings, ML predictions (with freshness & confidence gates),
soil pH, weather rainfall rules, and sensor health against per-field alert configurations.
Applies hysteresis, cooldowns, deduplication, and automatic resolution.
"""

from __future__ import annotations

from datetime import datetime, timedelta, timezone
from typing import Any, Callable, Optional

from sqlalchemy import desc
from sqlalchemy.orm import Session

from app.models import (
    AlertEvent,
    Field,
    FieldAlertConfig,
    IrrigationPrediction,
    NotificationAuditLog,
    SensorReading,
    SoilAnalysis,
    WeatherRecord,
)
from app.services.agronomy import CROP_PH_BANDS, compute_crop_growth_stage, crop_thresholds

VALID_ALERT_TYPES: dict[str, dict[str, Any]] = {
    "moisture_low": {"unit": "%", "min_allowed": 5.0, "max_allowed": 85.0},
    "moisture_high": {"unit": "%", "min_allowed": 15.0, "max_allowed": 95.0},
    "predicted_moisture_low_24h": {"unit": "%", "min_allowed": 5.0, "max_allowed": 85.0},
    "soil_ph_out_of_range": {"unit": "pH", "min_allowed": 3.5, "max_allowed": 9.5},
    "heavy_rain_forecast": {"unit": "mm", "min_allowed": 5.0, "max_allowed": 300.0},
    "sensor_stale": {"unit": "hours", "min_allowed": 1.0, "max_allowed": 168.0},
}

VALID_SEVERITIES = {"info", "warning", "urgent", "critical"}


def _aware(dt: Optional[datetime]) -> Optional[datetime]:
    if dt is None:
        return None
    return dt if dt.tzinfo is not None else dt.replace(tzinfo=timezone.utc)


def default_alert_configs_for_field(field: Field) -> list[dict[str, Any]]:
    """Compute crop- and growth-stage-aware default alert configurations for a field."""
    gs = compute_crop_growth_stage(field.crop_type, field.sowing_date, field.growth_stage)
    stage = gs["current_stage"] if gs["auto_tracked"] else field.growth_stage
    thr = crop_thresholds(field.crop_type, field.soil_type, stage)
    ph_low, ph_high = CROP_PH_BANDS.get((field.crop_type or "tomato").strip().lower(), (6.0, 7.2))

    return [
        {
            "alert_type": "moisture_low",
            "enabled": True,
            "threshold_min": thr["threshold_low"],
            "threshold_max": None,
            "threshold_unit": "%",
            "severity": "critical",
            "confidence_min": 0.65,
            "cooldown_minutes": 180,
            "hysteresis": 2.0,
        },
        {
            "alert_type": "moisture_high",
            "enabled": True,
            "threshold_min": None,
            "threshold_max": thr["threshold_high"],
            "threshold_unit": "%",
            "severity": "warning",
            "confidence_min": 0.65,
            "cooldown_minutes": 180,
            "hysteresis": 2.0,
        },
        {
            "alert_type": "predicted_moisture_low_24h",
            "enabled": True,
            "threshold_min": thr["threshold_low"],
            "threshold_max": None,
            "threshold_unit": "%",
            "severity": "urgent",
            "confidence_min": 0.70,
            "cooldown_minutes": 360,
            "hysteresis": 2.0,
        },
        {
            "alert_type": "soil_ph_out_of_range",
            "enabled": True,
            "threshold_min": ph_low,
            "threshold_max": ph_high,
            "threshold_unit": "pH",
            "severity": "warning",
            "confidence_min": 0.65,
            "cooldown_minutes": 720,
            "hysteresis": 0.2,
        },
        {
            "alert_type": "heavy_rain_forecast",
            "enabled": True,
            "threshold_min": None,
            "threshold_max": 25.0,
            "threshold_unit": "mm",
            "severity": "warning",
            "confidence_min": 0.65,
            "cooldown_minutes": 360,
            "hysteresis": 5.0,
        },
        {
            "alert_type": "sensor_stale",
            "enabled": True,
            "threshold_min": None,
            "threshold_max": 24.0,
            "threshold_unit": "hours",
            "severity": "warning",
            "confidence_min": 0.65,
            "cooldown_minutes": 360,
            "hysteresis": 2.0,
        },
    ]


def ensure_field_alert_configs(db: Session, field: Field) -> list[FieldAlertConfig]:
    """Return existing field alert configs, seeding crop-aware defaults for missing types."""
    existing = {
        c.alert_type: c
        for c in db.query(FieldAlertConfig).filter(FieldAlertConfig.field_id == field.id).all()
    }
    created = False
    for d in default_alert_configs_for_field(field):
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
        db.commit()
        for c in existing.values():
            db.refresh(c)
    return list(existing.values())


def validate_alert_config_payload(item: dict[str, Any]) -> None:
    atype = item.get("alert_type", "")
    if atype not in VALID_ALERT_TYPES:
        raise ValueError(f"Unsupported alert_type '{atype}'")
    spec = VALID_ALERT_TYPES[atype]
    unit = item.get("threshold_unit", spec["unit"])
    if unit != spec["unit"]:
        raise ValueError(f"alert_type '{atype}' requires unit '{spec['unit']}', got '{unit}'")

    sev = item.get("severity", "warning")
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

    cooldown = int(item.get("cooldown_minutes", 180))
    if cooldown < 5 or cooldown > 10080:
        raise ValueError("cooldown_minutes must be between 5 and 10080")
    hyst = float(item.get("hysteresis", 2.0))
    if hyst < 0 or hyst > 20:
        raise ValueError("hysteresis must be between 0 and 20")
    conf = float(item.get("confidence_min", 0.65))
    if conf < 0.0 or conf > 1.0:
        raise ValueError("confidence_min must be between 0 and 1")


def evaluate_field_alerts(
    db: Session,
    field: Field,
    *,
    now: Optional[datetime] = None,
    prediction_override: Optional[dict[str, Any]] = None,
    on_alert_created: Optional[Callable[[Session, AlertEvent], None]] = None,
) -> dict[str, Any]:
    """Evaluate all enabled alert rules for a field and persist/resolve AlertEvent rows."""
    now = now or datetime.now(timezone.utc)
    configs = ensure_field_alert_configs(db, field)

    latest_r = (
        db.query(SensorReading)
        .filter(SensorReading.field_id == field.id)
        .order_by(desc(SensorReading.recorded_at))
        .first()
    )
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
    latest_pred = (
        db.query(IrrigationPrediction)
        .filter(IrrigationPrediction.field_id == field.id)
        .order_by(desc(IrrigationPrediction.predicted_at))
        .first()
    )

    reading_age_h: Optional[float] = None
    if latest_r and latest_r.recorded_at:
        reading_age_h = round((now - _aware(latest_r.recorded_at)).total_seconds() / 3600.0, 2)

    created_alerts: list[AlertEvent] = []
    resolved_alerts: list[AlertEvent] = []
    skipped: list[dict[str, Any]] = []

    for cfg in configs:
        if not cfg.enabled:
            continue

        dedup_key = f"f{field.id}:{cfg.alert_type}"
        active_alert = (
            db.query(AlertEvent)
            .filter(AlertEvent.deduplication_key == dedup_key, AlertEvent.status.in_(["active", "acknowledged"]))
            .order_by(desc(AlertEvent.created_at))
            .first()
        )

        breach = False
        recovered = False
        observed: Optional[float] = None
        threshold_val: Optional[float] = None
        title = ""
        desc_text = ""
        source = "sensor_rule"
        model_ver = ""
        horizon: Optional[int] = None
        confidence: Optional[float] = None
        evidence: dict[str, Any] = {
            "field_name": field.field_name,
            "crop_type": field.crop_type,
            "reading_age_hours": reading_age_h,
        }

        if cfg.alert_type == "moisture_low" and latest_r is not None and cfg.threshold_min is not None:
            if reading_age_h is not None and reading_age_h > 48.0:
                skipped.append({"alert_type": cfg.alert_type, "reason": "stale_sensor_reading"})
                continue
            observed = float(latest_r.moisture_percentage)
            threshold_val = float(cfg.threshold_min)
            if observed < threshold_val:
                breach = True
                title = f"Low soil moisture in {field.field_name}"
                desc_text = (
                    f"Observed moisture {observed:.1f}% is below configured minimum {threshold_val:.1f}% "
                    f"for {field.crop_type}."
                )
            elif observed >= threshold_val + float(cfg.hysteresis):
                recovered = True

        elif cfg.alert_type == "moisture_high" and latest_r is not None and cfg.threshold_max is not None:
            if reading_age_h is not None and reading_age_h > 48.0:
                skipped.append({"alert_type": cfg.alert_type, "reason": "stale_sensor_reading"})
                continue
            observed = float(latest_r.moisture_percentage)
            threshold_val = float(cfg.threshold_max)
            if observed > threshold_val:
                breach = True
                title = f"Excess soil moisture in {field.field_name}"
                desc_text = (
                    f"Observed moisture {observed:.1f}% exceeds maximum {threshold_val:.1f}% "
                    f"for {field.crop_type}."
                )
            elif observed <= threshold_val - float(cfg.hysteresis):
                recovered = True

        elif cfg.alert_type == "predicted_moisture_low_24h" and cfg.threshold_min is not None:
            pred_val: Optional[float] = None
            pred_conf: Optional[float] = None
            pred_age_h: Optional[float] = None
            if prediction_override is not None:
                pred_val = prediction_override.get("predicted_moisture_pct")
                pred_conf = prediction_override.get("confidence", 0.85)
                model_ver = str(prediction_override.get("model_version", "2.0.0"))
                horizon = int(prediction_override.get("horizon_hours", 24))
                pred_age_h = float(prediction_override.get("age_hours", 0.0))
            elif latest_pred is not None and latest_pred.predicted_moisture is not None:
                pred_val = float(latest_pred.predicted_moisture)
                pred_conf = float(latest_pred.confidence)
                model_ver = latest_pred.model_version
                if latest_pred.target_time and latest_pred.predicted_at:
                    horizon = max(1, int(round((_aware(latest_pred.target_time) - _aware(latest_pred.predicted_at)).total_seconds() / 3600.0)))
                else:
                    horizon = 24
                pred_age_h = (now - _aware(latest_pred.predicted_at)).total_seconds() / 3600.0

            if pred_val is None:
                skipped.append({"alert_type": cfg.alert_type, "reason": "no_prediction"})
                continue
            if pred_age_h is not None and pred_age_h > 12.0:
                skipped.append({"alert_type": cfg.alert_type, "reason": "stale_prediction"})
                continue
            if pred_conf is None or pred_conf < float(cfg.confidence_min):
                skipped.append({"alert_type": cfg.alert_type, "reason": "low_confidence_prediction"})
                continue

            source = "ml_prediction"
            observed = pred_val
            confidence = pred_conf
            threshold_val = float(cfg.threshold_min)
            evidence["prediction_age_hours"] = round(pred_age_h or 0.0, 2)
            if pred_val < threshold_val:
                breach = True
                title = f"Predicted moisture drop ({horizon}h) in {field.field_name}"
                desc_text = (
                    f"ML forecast ({model_ver}, {int(pred_conf * 100)}% conf) predicts {pred_val:.1f}% "
                    f"moisture in {horizon}h, below threshold {threshold_val:.1f}%."
                )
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
            elif tmax is not None and observed > tmax:
                breach = True
                threshold_val = float(tmax)
                title = f"Alkaline soil pH in {field.field_name}"
                desc_text = f"Soil pH {observed:.2f} is above target {tmax:.1f} for {field.crop_type}."
            else:
                low_ok = tmin is None or observed >= tmin + float(cfg.hysteresis)
                high_ok = tmax is None or observed <= tmax - float(cfg.hysteresis)
                if low_ok and high_ok:
                    recovered = True

        elif cfg.alert_type == "heavy_rain_forecast" and latest_w is not None and cfg.threshold_max is not None:
            source = "weather_rule"
            observed = float(latest_w.rainfall or 0.0)
            threshold_val = float(cfg.threshold_max)
            if observed >= threshold_val:
                breach = True
                title = f"Heavy rainfall in {field.field_name}"
                desc_text = f"Rainfall {observed:.1f} mm exceeds {threshold_val:.1f} mm threshold; pause irrigation."
            elif observed <= threshold_val - float(cfg.hysteresis):
                recovered = True

        elif cfg.alert_type == "sensor_stale" and reading_age_h is not None and cfg.threshold_max is not None:
            observed = reading_age_h
            threshold_val = float(cfg.threshold_max)
            if reading_age_h > threshold_val:
                breach = True
                title = f"Sensor data delayed in {field.field_name}"
                desc_text = (
                    f"Data quality warning: last sensor reading is {reading_age_h:.1f}h old "
                    f"(limit {threshold_val:.0f}h)."
                )
            elif reading_age_h <= max(1.0, threshold_val - float(cfg.hysteresis)):
                recovered = True

        # Resolution when condition clears past hysteresis
        if recovered and active_alert is not None:
            active_alert.status = "resolved"
            active_alert.resolved_at = now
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
            resolved_alerts.append(active_alert)
            continue

        if not breach:
            continue

        # Deduplicate equivalent active alerts
        if active_alert is not None:
            skipped.append({"alert_type": cfg.alert_type, "reason": "active_alert_exists"})
            continue

        # Cooldown check against most recent alert of this type (even if resolved)
        last_alert = (
            db.query(AlertEvent)
            .filter(AlertEvent.deduplication_key == dedup_key)
            .order_by(desc(AlertEvent.created_at))
            .first()
        )
        if last_alert and last_alert.created_at:
            elapsed_min = (now - _aware(last_alert.created_at)).total_seconds() / 60.0
            if elapsed_min < float(cfg.cooldown_minutes):
                skipped.append({"alert_type": cfg.alert_type, "reason": "cooldown_active"})
                continue

        # Escalate moisture_low severity if critically below threshold
        severity = cfg.severity
        if cfg.alert_type == "moisture_low" and observed is not None and threshold_val is not None:
            if observed < threshold_val - 5.0:
                severity = "critical"

        evidence.update({
            "observed_value": observed,
            "threshold_value": threshold_val,
            "unit": cfg.threshold_unit,
            "hysteresis": cfg.hysteresis,
            "cooldown_minutes": cfg.cooldown_minutes,
        })

        alert = AlertEvent(
            farmer_id=field.user_id,
            field_id=field.id,
            alert_type=cfg.alert_type,
            severity=severity,
            title=title,
            description=desc_text,
            observed_value=observed,
            threshold_value=threshold_val,
            unit=cfg.threshold_unit,
            prediction_horizon=horizon,
            confidence=confidence,
            source=source,
            model_version=model_ver,
            evidence_json=evidence,
            status="active",
            deduplication_key=dedup_key,
            created_at=now,
        )
        db.add(alert)
        db.flush()

        db.add(
            NotificationAuditLog(
                actor_user_id=None,
                target_user_id=field.user_id,
                field_id=field.id,
                alert_id=alert.id,
                action="alert_created",
                details_json={"alert_type": cfg.alert_type, "severity": severity, "source": source},
            )
        )

        # Transactional outbox: enqueue notification jobs in the same DB transaction
        if on_alert_created is not None:
            on_alert_created(db, alert)

        created_alerts.append(alert)

    db.commit()
    return {
        "field_id": field.id,
        "created_count": len(created_alerts),
        "resolved_count": len(resolved_alerts),
        "created_alert_ids": [str(a.id) for a in created_alerts],
        "resolved_alert_ids": [str(a.id) for a in resolved_alerts],
        "skipped": skipped,
    }
