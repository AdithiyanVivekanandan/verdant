"""Supervisor digests and meaningful changes to persisted irrigation schedules."""

import csv
import io
from datetime import datetime, time, timedelta, timezone

from sqlalchemy import func, text

from app.core.config import settings
from app.models import (
    AlertEvent, Field, IrrigationEvent, IrrigationPrediction, IrrigationSchedule, NotificationJob,
    Profile, Sensor, SensorReading, TelegramConnection, WeatherRecord,
)
from app.services.email_content import facts, local_timestamp, measurement
from app.services.irrigation_guidance import IRRIGATION_ZONE
from app.services.notification_orchestrator import (
    assigned_fields, email_timezone, notification_timezone,
    queue_supervisor_email, queue_telegram, supervisor_email_enabled, telegram_preference,
)
from app.services.telegram import telegram_mode
from app.services.weather_context import get_live_weather_context

DROUGHT_TYPES = ("moisture_low", "predicted_moisture_low_24h")
PLAN_STATUSES = ("pending", "accepted")


def _recommendation_changed(previous, current):
    if previous is None or any(previous[key] != current[key] for key in ("start", "end", "priority")):
        return True
    for key, absolute in (("litres", 1.0), ("depth", 0.5), ("duration", 5.0)):
        old, new = previous[key], current[key]
        if old != new and (old is None or new is None or abs(new - old) >= max(absolute, abs(old) * 0.15)):
            return True
    return False


def schedule_facts(schedule):
    start = schedule.recommended_start_time
    end = schedule.recommended_window_end
    window = start.strftime("%H:%M") if start else None
    if (schedule.input_snapshot or {}).get("window") == "immediate":
        window = "As soon as possible"
    if window and end:
        window = f"{window}–{end:%H:%M}"
    return facts(
        ("Scheduled date", schedule.scheduled_date.isoformat()),
        ("Irrigation window (Asia/Kolkata)", window),
        ("Duration", measurement(schedule.estimated_duration_minutes, "min")),
        ("Recommended water", measurement(schedule.estimated_volume_litres, "L")),
        ("Status", schedule.status.capitalize()),
    )


def queue_irrigation_recommendations(db, recipient, fields, now, *, channel="email"):
    telegram = channel == "telegram"
    queue = queue_telegram if telegram else queue_supervisor_email
    local_now = now.astimezone(IRRIGATION_ZONE)
    today = local_now.date()
    for field in fields:
        schedules = db.query(IrrigationSchedule).filter(
            IrrigationSchedule.field_id == field.id, IrrigationSchedule.user_id == field.user_id,
            IrrigationSchedule.scheduled_date >= today, IrrigationSchedule.status.in_(PLAN_STATUSES),
        ).order_by(IrrigationSchedule.scheduled_date, IrrigationSchedule.id.desc()).all()
        seen_dates = set()
        for schedule in schedules:
            if schedule.scheduled_date in seen_dates:
                continue
            seen_dates.add(schedule.scheduled_date)
            if schedule.scheduled_date == today and schedule.recommended_window_end and local_now.time() >= schedule.recommended_window_end:
                continue
            key_prefix = f"irrigation:{recipient.id}:{field.id}:{schedule.scheduled_date}:"
            if telegram:
                key_prefix = f"telegram:{key_prefix}"
            previous = db.query(NotificationJob).filter(
                NotificationJob.recipient_user_id == recipient.id,
                NotificationJob.field_id == field.id,
                NotificationJob.event_type == "irrigation_updates",
                NotificationJob.idempotency_key.startswith(key_prefix),
            ).order_by(NotificationJob.created_at.desc(), NotificationJob.idempotency_key.desc()).first()
            current = {
                "start": str(schedule.recommended_start_time), "end": str(schedule.recommended_window_end),
                "litres": schedule.estimated_volume_litres, "depth": schedule.estimated_depth_mm,
                "duration": schedule.estimated_duration_minutes, "priority": schedule.priority,
            }
            if not _recommendation_changed(previous.payload_json["recommendation"] if previous else None, current):
                continue
            previous_sections = []
            if previous:
                prior = previous.payload_json["recommendation"]
                previous_sections.append({"title": "Previous recommendation", "facts": facts(
                    ("Scheduled date", schedule.scheduled_date.isoformat()),
                    ("Start time (Asia/Kolkata)", prior["start"] if prior["start"] != "None" else None),
                    ("End time (Asia/Kolkata)", prior["end"] if prior["end"] != "None" else None),
                    ("Duration", measurement(prior["duration"], "min")),
                    ("Recommended water", measurement(prior["litres"], "L")),
                    ("Priority", prior["priority"]),
                )})
            revision = int(previous.idempotency_key.rsplit(":", 1)[1]) + 1 if previous else 1
            farmer = db.get(Profile, field.user_id)
            reading = db.query(SensorReading).filter(
                SensorReading.field_id == field.id, SensorReading.recorded_at <= now,
                SensorReading.recorded_at >= now - timedelta(hours=6),
                SensorReading.validation_status == "valid",
            ).order_by(SensorReading.recorded_at.desc()).first()
            prediction = db.query(IrrigationPrediction).filter(
                IrrigationPrediction.field_id == field.id, IrrigationPrediction.user_id == field.user_id,
                IrrigationPrediction.status == "ok", IrrigationPrediction.predicted_at <= now,
                IrrigationPrediction.target_time >= now,
            ).order_by(IrrigationPrediction.predicted_at.desc()).first()
            weather = get_live_weather_context(db, field.id, now=now)
            evidence = schedule.input_snapshot or {}
            subject = f"{'Updated irrigation recommendation' if previous else 'Irrigation recommendation'} for {field.field_name}"
            path = f"/fields/{field.id}" if telegram else f"/supervisor?field={field.id}&schedule={schedule.id}"
            queue(
                db, recipient, event_type="irrigation_updates", field_id=field.id, now=now,
                key=f"{key_prefix}{revision:010d}",
                payload={
                    "template_type": "irrigation_updates", "subject": subject, "description": schedule.reason or "Review the irrigation schedule for this field.",
                    "action": None if telegram else "Review the schedule and field conditions before irrigating.",
                    "url": f"{settings.APP_BASE_URL.rstrip('/')}{path}", "link_label": "Review irrigation plan",
                    "timestamp": local_timestamp(now, notification_timezone(db, recipient.id, channel)),
                    "recommendation": current, "schedule_id": schedule.id,
                    "sections": [*previous_sections, {"title": "Updated schedule" if previous else "Recommended schedule", "facts": facts(
                        ("Field", field.field_name),
                        ("Farmer", farmer.full_name if farmer else None),
                        ("Crop", evidence.get("crop_type", field.crop_type)),
                        ("Growth stage", evidence.get("growth_stage", field.growth_stage)),
                        ("Current soil moisture", measurement(evidence.get("current_moisture", reading.moisture_percentage if reading else None), "%")),
                        ("Predicted soil moisture", measurement(evidence.get("predicted_moisture", prediction.predicted_moisture if prediction else None), "%")),
                        ("Expected rain (24 hours)", measurement(evidence.get("expected_rain_mm", weather["rainfall_24h_mm"]), "mm")),
                    ) + schedule_facts(schedule)}],
                },
            )
            db.flush()


def _daily_content(db, fields, now, local_now):
    sections = []
    critical_alerts = []
    plans = []
    weather_summary = []
    moisture_summary = []
    totals = dict(irrigation=0, drought=0, over_watering=0, sensors=0, schedules=0)
    schedule_start = datetime.combine(local_now.date(), time.min, local_now.tzinfo)
    schedule_end = datetime.combine(local_now.date() + timedelta(days=1), time.min, local_now.tzinfo)
    for field in fields:
        db_start = schedule_start.astimezone(timezone.utc)
        active = AlertEvent.status.in_(("active", "acknowledged"))
        scoped_alerts = db.query(AlertEvent).filter(
            AlertEvent.field_id == field.id, AlertEvent.farmer_id == field.user_id,
            AlertEvent.created_at <= now,
        )
        critical_alerts.extend((field.field_name, alert.title) for alert in
                               scoped_alerts.filter(active, AlertEvent.severity == "critical").order_by(AlertEvent.created_at.desc()))
        drought = scoped_alerts.filter(active, AlertEvent.alert_type.in_(DROUGHT_TYPES)).count()
        relevant = scoped_alerts.filter(active | (AlertEvent.created_at >= db_start))
        over_water = relevant.filter(AlertEvent.alert_type == "moisture_high").count()
        sensors = relevant.filter(AlertEvent.alert_type == "sensor_stale").count()
        farm_zone = IRRIGATION_ZONE
        start_date = schedule_start.astimezone(farm_zone).date()
        end_date = (schedule_end - timedelta(microseconds=1)).astimezone(farm_zone).date()
        schedules = db.query(IrrigationSchedule).filter(
            IrrigationSchedule.field_id == field.id, IrrigationSchedule.user_id == field.user_id,
            IrrigationSchedule.scheduled_date.between(start_date, end_date),
            IrrigationSchedule.status.in_(PLAN_STATUSES),
        ).order_by(IrrigationSchedule.scheduled_date, IrrigationSchedule.id).all()
        schedules = [
            s for s in schedules
            if (s.scheduled_date == now.astimezone(farm_zone).date() if s.recommended_start_time is None
                else schedule_start <= datetime.combine(s.scheduled_date, s.recommended_start_time, farm_zone) < schedule_end)
        ]
        totals["irrigation"] += bool(schedules)
        totals["schedules"] += len(schedules)
        totals["drought"] += bool(drought)
        totals["over_watering"] += over_water
        totals["sensors"] += sensors
        recent_moisture = db.query(SensorReading).filter(
            SensorReading.field_id == field.id,
            SensorReading.validation_status == "valid",
            SensorReading.moisture_percentage.between(0, 100),
            SensorReading.recorded_at >= db_start,
            SensorReading.recorded_at <= now,
        ).order_by(SensorReading.recorded_at.desc(), SensorReading.id.desc()).first()
        if recent_moisture:
            moisture_summary.append((field.field_name,
                f"{measurement(recent_moisture.moisture_percentage, '%')} at "
                f"{local_timestamp(recent_moisture.recorded_at, local_now.tzinfo)}"))
        weather = get_live_weather_context(db, field.id, now=now)
        weather_details = facts(
            ("Temperature", measurement(weather["temperature_c"], "°C") if weather["freshness"] == "fresh" else None),
            ("Expected rain in the next 24 hours", measurement(weather["rainfall_24h_mm"], "mm")),
        )
        if weather_details:
            weather_summary.append((field.field_name, " · ".join(f"{label}: {value}" for label, value in weather_details)))
        for schedule in schedules:
            plans.append((field.field_name, " · ".join(value for _, value in schedule_facts(schedule))))
        sections.append((field.field_name, f"{drought} active drought, {over_water} over-watering, {sensors} sensor alerts"))
    return [
        {"title": "Today at a glance", "facts": facts(
            ("Fields assigned to you", len(fields)), ("Fields with irrigation scheduled today", totals["irrigation"]),
            ("Fields with active drought alerts", totals["drought"]), ("Over-watering alerts", totals["over_watering"]),
            ("Sensor failure alerts", totals["sensors"]), ("Irrigation schedules", totals["schedules"]),
        )},
        {"title": "Critical alerts requiring attention", "facts": critical_alerts},
        {"title": "Irrigation today", "facts": plans},
        {"title": "Field activity", "facts": sections},
        {"title": "Latest soil moisture today", "facts": moisture_summary or [("Readings", "No valid readings today")]},
        {"title": "Latest weather by field", "facts": weather_summary},
    ]


def _local_day(instant, local_now):
    if instant.tzinfo is None:
        instant = instant.replace(tzinfo=timezone.utc)
    return instant.astimezone(local_now.tzinfo).date()


def _weekly_content(db, fields, now, local_now):
    end = datetime.combine(local_now.date(), time.min, local_now.tzinfo).astimezone(timezone.utc)
    start = datetime.combine(
        local_now.date() - timedelta(days=7), time.min, local_now.tzinfo,
    ).astimezone(timezone.utc)
    sections = [{"title": "Reporting period", "facts": facts(
        ("Start", local_timestamp(start, local_now.tzinfo)),
        ("End (exclusive)", local_timestamp(end, local_now.tzinfo)),
    )}]
    total_events = total_alerts = valid_readings = 0
    for field in fields:
        irrigation = db.query(IrrigationEvent).filter(
            IrrigationEvent.field_id == field.id, IrrigationEvent.user_id == field.user_id,
            IrrigationEvent.start_time >= start, IrrigationEvent.start_time < end,
        )
        count, measured, litres = irrigation.with_entities(
            func.count(IrrigationEvent.id), func.count(IrrigationEvent.water_volume_litres),
            func.sum(IrrigationEvent.water_volume_litres),
        ).one()
        irrigation_days = {}
        for timestamp, volume in irrigation.with_entities(IrrigationEvent.start_time, IrrigationEvent.water_volume_litres):
            day = _local_day(timestamp, local_now)
            events, known, total = irrigation_days.get(day, (0, 0, 0.0))
            irrigation_days[day] = (events + 1, known + (volume is not None), total + (volume or 0.0))
        readings = db.query(SensorReading).filter(
            SensorReading.field_id == field.id, SensorReading.recorded_at >= start, SensorReading.recorded_at < end,
            SensorReading.validation_status == "valid", SensorReading.moisture_percentage.between(0, 100),
        )
        reading_count, average, low, high = readings.with_entities(
            func.count(SensorReading.id), func.avg(SensorReading.moisture_percentage), func.min(SensorReading.moisture_percentage),
            func.max(SensorReading.moisture_percentage),
        ).one()
        by_day = readings.with_entities(SensorReading.recorded_at, SensorReading.moisture_percentage).yield_per(500)
        moisture_days = {}
        for timestamp, value in by_day:
            day = _local_day(timestamp, local_now)
            total, samples = moisture_days.get(day, (0.0, 0))
            moisture_days[day] = (total + value, samples + 1)
        alerts = db.query(AlertEvent).filter(
            AlertEvent.field_id == field.id, AlertEvent.farmer_id == field.user_id,
            AlertEvent.created_at >= start, AlertEvent.created_at < end,
        ).all()
        total_events += count
        total_alerts += len(alerts)
        valid_readings += reading_count
        weather_count, average_temp = db.query(
            func.count(WeatherRecord.id), func.avg(WeatherRecord.temperature)
        ).filter(
            WeatherRecord.field_id == field.id, WeatherRecord.recorded_at >= start,
            WeatherRecord.recorded_at < end, WeatherRecord.forecast_for.is_(None),
        ).one()
        sensors = db.query(Sensor.id).filter_by(field_id=field.id).count()
        reporting = readings.with_entities(SensorReading.sensor_id).filter(
            SensorReading.sensor_id.is_not(None),
        ).distinct().count()
        upcoming = db.query(IrrigationSchedule).filter(
            IrrigationSchedule.field_id == field.id, IrrigationSchedule.user_id == field.user_id,
            IrrigationSchedule.scheduled_date >= now.astimezone(IRRIGATION_ZONE).date(),
            IrrigationSchedule.status.in_(PLAN_STATUSES),
        ).order_by(IrrigationSchedule.scheduled_date, IrrigationSchedule.id).first()
        details = facts(
            ("Valid moisture readings", reading_count),
            ("Average observed temperature", measurement(round(average_temp, 1), "°C") if weather_count and average_temp is not None else None),
            ("Irrigation events", count), ("Measured water usage", measurement(litres, "L") or "No measured volume"),
            ("Events missing water volume", count - measured),
            ("Average soil moisture", measurement(round(average, 1), "%") if average is not None else "No valid measurements"),
            ("Minimum soil moisture", measurement(low, "%")), ("Maximum soil moisture", measurement(high, "%")),
            ("Drought incidents", sum(a.alert_type in DROUGHT_TYPES for a in alerts)),
            ("Over-watering incidents", sum(a.alert_type == "moisture_high" for a in alerts)),
            ("Sensor failure incidents", sum(a.alert_type == "sensor_stale" for a in alerts)),
            ("Registered sensors with valid readings", f"{reporting} of {sensors}"),
            ("Next recommendation", upcoming.reason if upcoming else "None recorded"),
        )
        for day, (events, known, total) in sorted(irrigation_days.items()):
            volume = f"{total:,.1f} L measured" if known else "volume unavailable"
            details.append((f"Irrigation on {day:%d %b}", f"{events} event(s), {volume}"))
        details.extend((f"Mean moisture on {day:%d %b}", f"{total / samples:.1f}%")
                       for day, (total, samples) in sorted(moisture_days.items()))
        if upcoming:
            details.extend(schedule_facts(upcoming))
        sections.append({"title": field.field_name, "facts": details})
    sections.insert(1, {"title": "Week at a glance", "facts": facts(
        ("Fields covered", len(fields)), ("Irrigation events", total_events),
        ("Field alerts recorded", total_alerts), ("Valid moisture readings", valid_readings),
    )})
    return sections


def queue_scheduled_supervisor_emails(db, now):
    """Queue at most one report per supervisor and local reporting date across worker instances."""
    if db.get_bind().dialect.name == "postgresql":
        if not db.execute(text("SELECT pg_try_advisory_xact_lock(619786402)")).scalar_one():
            return
    recipients = db.query(Profile).filter(
        Profile.role.in_(("supervisor", "admin")), Profile.email_consent.is_(True),
        Profile.email_unsubscribed.is_(False),
    ).all()
    for recipient in recipients:
        fields = assigned_fields(db, recipient.id).order_by(Field.id).all()
        if not fields:
            continue
        local_now = now.astimezone(email_timezone(db, recipient.id))
        for event_type, due, title in (
            ("daily_summary", local_now.hour >= 6, f"Your fields today — {local_now:%d %b %Y}"),
            ("weekly_report", local_now.weekday() == 0 and local_now.hour >= 7, "Weekly field performance report"),
        ):
            if not due or not supervisor_email_enabled(db, recipient, event_type):
                continue
            key = f"{event_type}:{recipient.id}:{local_now.date()}"
            if db.query(NotificationJob.id).filter_by(idempotency_key=key).first():
                continue
            weekly = event_type == "weekly_report"
            sections = _weekly_content(db, fields, now, local_now) if weekly else _daily_content(db, fields, now, local_now)
            job = queue_supervisor_email(
                db, recipient, event_type=event_type, key=key, now=now,
                payload={
                    "template_type": "weekly_report" if weekly else "daily_farm_summary",
                    "subject": title,
                    "description": (
                        f"Hello {recipient.full_name}. Here is today’s update for the fields assigned to you."
                        if not weekly else "Here are seven days of irrigation, alerts and sensor activity for your assigned fields."
                    ),
                    "action": "Review any field with an alert or irrigation scheduled today." if not weekly else "Review the field history and upcoming irrigation plans.",
                    "sections": sections, "field_ids": [field.id for field in fields],
                    "url": f"{settings.APP_BASE_URL.rstrip('/')}/supervisor",
                    "link_label": "Open supervisor dashboard",
                    "timestamp": local_timestamp(now, local_now.tzinfo),
                },
            )
            if job and weekly:
                db.flush()
                job.payload_json = {
                    **job.payload_json, "url": f"{job.payload_json['url']}?report={job.id}",
                    "link_label": "Open weekly CSV report",
                }
        if supervisor_email_enabled(db, recipient, "irrigation_updates"):
            queue_irrigation_recommendations(db, recipient, fields, now)
    db.commit()


def queue_scheduled_farmer_telegram(db, now):
    if not telegram_mode():
        return
    if db.get_bind().dialect.name == "postgresql":
        if not db.execute(text("SELECT pg_try_advisory_xact_lock(619786404)")).scalar_one():
            return
    recipients = db.query(Profile).join(TelegramConnection, TelegramConnection.user_id == Profile.id).filter(
        Profile.role == "farmer", TelegramConnection.chat_id.is_not(None),
    )
    for recipient in recipients:
        enabled = {}
        for event in ("daily_summary", "weekly_report", "irrigation_updates"):
            pref = telegram_preference(db, recipient.id, event)
            enabled[event] = bool(pref and pref.enabled)
        if not any(enabled.values()):
            continue
        fields = db.query(Field).filter_by(user_id=recipient.id).order_by(Field.id).all()
        if not fields:
            continue
        local_now = now.astimezone(notification_timezone(db, recipient.id, "telegram"))
        for event_type, due, title, content in (
            ("daily_summary", local_now.hour >= 6, "Daily field summary", _daily_content),
            ("weekly_report", local_now.weekday() == 0 and local_now.hour >= 7, "Weekly field report", _weekly_content),
        ):
            if not due or not enabled[event_type]:
                continue
            key = f"telegram:{event_type}:{recipient.id}:{local_now.date()}"
            if db.query(NotificationJob.id).filter_by(idempotency_key=key).first():
                continue
            queue_telegram(
                db, recipient, event_type=event_type, key=key, now=now,
                payload={
                    "subject": title, "timestamp": local_timestamp(now, local_now.tzinfo),
                    "sections": content(db, fields, now, local_now),
                    "field_ids": [field.id for field in fields],
                    "url": f"{settings.APP_BASE_URL.rstrip('/')}/{'fields' if event_type == 'daily_summary' else 'reports'}",
                },
            )
        if enabled["irrigation_updates"]:
            queue_irrigation_recommendations(db, recipient, fields, now, channel="telegram")
    db.commit()


def weekly_report_csv(job):
    output = io.StringIO(newline="")
    writer = csv.writer(output)
    writer.writerow(["Section", "Metric", "Value"])
    for section in job.payload_json["sections"]:
        for label, value in section["facts"]:
            row = [section["title"], label, value]
            writer.writerow(["'" + cell if cell.lstrip().startswith(("=", "+", "-", "@")) else cell for cell in row])
    return output.getvalue()
