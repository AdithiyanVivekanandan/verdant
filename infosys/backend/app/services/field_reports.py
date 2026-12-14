"""Verdant Field & Farm Report Generator (PDF & CSV).

Generates downloadable, ownership-verified agricultural reports from actual
PostgreSQL records (fields, crop cycles, sensor readings, soil analyses, weather,
irrigation events, alerts, ML predictions, and sensor telemetry health).
Never fabricates missing records; explicitly discloses missing data.
"""

from __future__ import annotations

import csv
import io
from datetime import datetime, timedelta, timezone
from typing import Any, Optional
from xml.sax.saxutils import escape

from reportlab.graphics.charts.lineplots import LinePlot
from reportlab.graphics.shapes import Drawing, String
from reportlab.lib import colors
from reportlab.lib.pagesizes import A4
from reportlab.lib.styles import ParagraphStyle, getSampleStyleSheet
from reportlab.lib.units import mm
from reportlab.platypus import PageBreak, Paragraph, SimpleDocTemplate, Spacer, Table, TableStyle
from sqlalchemy import desc
from sqlalchemy.orm import Session

from app.models import (
    AlertEvent,
    CropCycle,
    Field,
    IrrigationEvent,
    IrrigationPrediction,
    Profile,
    Sensor,
    SensorReading,
    SoilAnalysis,
    WeatherRecord,
)
from app.services.alert_engine import _assess_sensor_telemetry_health


def _aware(dt: Optional[datetime]) -> Optional[datetime]:
    if dt is None:
        return None
    return dt if dt.tzinfo is not None else dt.replace(tzinfo=timezone.utc)


def collect_report_data(
    db: Session,
    *,
    farmer: Profile,
    fields: list[Field],
    start_dt: datetime,
    end_dt: datetime,
) -> dict[str, Any]:
    """Gather all real database records for the selected fields and date range."""
    now = datetime.now(timezone.utc)
    field_sections: list[dict[str, Any]] = []

    for f in fields:
        cycle = None
        try:
            cycle = (
                db.query(CropCycle)
                .filter(CropCycle.field_id == f.id, CropCycle.user_id == farmer.id, CropCycle.status == "active")
                .order_by(desc(CropCycle.created_at))
                .first()
            )
        except Exception:
            db.rollback()
            cycle = None
        sensors = db.query(Sensor).filter(Sensor.field_id == f.id).all()
        readings = (
            db.query(SensorReading)
            .filter(
                SensorReading.field_id == f.id,
                SensorReading.recorded_at >= start_dt,
                SensorReading.recorded_at <= end_dt,
            )
            .order_by(desc(SensorReading.recorded_at))
            .limit(500)
            .all()
        )
        soil_records = (
            db.query(SoilAnalysis)
            .filter(
                SoilAnalysis.field_id == f.id,
                SoilAnalysis.sampled_at >= start_dt,
                SoilAnalysis.sampled_at <= end_dt,
            )
            .order_by(desc(SoilAnalysis.sampled_at))
            .limit(50)
            .all()
        )
        weather_records = (
            db.query(WeatherRecord)
            .filter(
                WeatherRecord.field_id == f.id,
                WeatherRecord.recorded_at >= start_dt,
                WeatherRecord.recorded_at <= end_dt,
            )
            .order_by(desc(WeatherRecord.recorded_at))
            .limit(200)
            .all()
        )
        irrigation_events = (
            db.query(IrrigationEvent)
            .filter(
                IrrigationEvent.field_id == f.id,
                IrrigationEvent.user_id == farmer.id,
                IrrigationEvent.start_time >= start_dt,
                IrrigationEvent.start_time <= end_dt,
            )
            .order_by(desc(IrrigationEvent.start_time))
            .limit(200)
            .all()
        )
        alerts = (
            db.query(AlertEvent)
            .filter(
                AlertEvent.field_id == f.id,
                AlertEvent.farmer_id == farmer.id,
                AlertEvent.created_at >= start_dt,
                AlertEvent.created_at <= end_dt,
            )
            .order_by(desc(AlertEvent.created_at))
            .limit(200)
            .all()
        )
        predictions = (
            db.query(IrrigationPrediction)
            .filter(
                IrrigationPrediction.field_id == f.id,
                IrrigationPrediction.user_id == farmer.id,
                IrrigationPrediction.predicted_at >= start_dt,
                IrrigationPrediction.predicted_at <= end_dt,
            )
            .order_by(desc(IrrigationPrediction.predicted_at))
            .limit(50)
            .all()
        )

        health = _assess_sensor_telemetry_health(
            sensors=sensors,
            recent_readings=readings[:10],
            stale_limit_hours=24.0,
            now=now,
        )

        disclosures: list[str] = []
        if not readings:
            disclosures.append("No soil moisture sensor readings recorded in this period.")
        if not soil_records:
            disclosures.append("No soil pH / lab analysis records in this period.")
        if not weather_records:
            disclosures.append("No weather observation records in this period.")
        if not irrigation_events:
            disclosures.append("No irrigation events logged in this period.")
        if not predictions:
            disclosures.append("No ML irrigation predictions persisted in this period.")

        temps = [float(w.temperature) for w in weather_records if w.temperature is not None]
        rains = [w.rainfall for w in weather_records if w.rainfall is not None]
        moistures = [float(r.moisture_percentage) for r in readings if r.moisture_percentage is not None]
        volumes = [e.water_volume_litres for e in irrigation_events if e.water_volume_litres is not None]
        total_irr_litres = sum(volumes) if volumes else None
        if len(volumes) < len(irrigation_events):
            disclosures.append(f"{len(irrigation_events) - len(volumes)} irrigation events have no measured volume.")
        for rows, limit, label in ((readings, 500, "soil moisture"), (soil_records, 50, "soil analysis"),
                                   (weather_records, 200, "weather"), (irrigation_events, 200, "irrigation"),
                                   (alerts, 200, "alert"), (predictions, 50, "prediction")):
            if len(rows) == limit:
                disclosures.append(f"The latest {limit} {label} records are included. Use a shorter date range for complete detail.")


        field_sections.append(
            {
                "field": f,
                "crop_cycle": cycle,
                "sensors": sensors,
                "sensor_health": health,
                "readings": readings,
                "soil_records": soil_records,
                "weather_records": weather_records,
                "irrigation_events": irrigation_events,
                "alerts": alerts,
                "predictions": predictions,
                "disclosures": disclosures,
                "summary": {
                    "moisture_count": len(moistures),
                    "moisture_avg_pct": round(sum(moistures) / len(moistures), 1) if moistures else None,
                    "moisture_min_pct": round(min(moistures), 1) if moistures else None,
                    "moisture_max_pct": round(max(moistures), 1) if moistures else None,
                    "weather_count": len(weather_records),
                    "temp_avg_c": round(sum(temps) / len(temps), 1) if temps else None,
                    "rainfall_total_mm": round(sum(rains), 1) if rains else None,
                    "irrigation_count": len(irrigation_events),
                    "irrigation_total_litres": round(total_irr_litres, 1) if total_irr_litres is not None else None,
                    "active_alerts": sum(1 for a in alerts if a.status in {"active", "acknowledged"}),
                    "resolved_alerts": sum(1 for a in alerts if a.status == "resolved"),
                    "suppressed_alerts": sum(1 for a in alerts if a.status == "suppressed"),
                },
            }
        )

    return {
        "farmer_name": farmer.full_name,
        "farmer_email": farmer.email,
        "generated_at": now,
        "start_dt": start_dt,
        "end_dt": end_dt,
        "fields": field_sections,
    }


def generate_csv_report(report_data: dict[str, Any]) -> bytes:
    """Serialize collected report data to UTF-8 CSV with ISO 8601 timestamps and explicit units."""
    buf = io.StringIO()
    writer = csv.writer(buf)

    def write_row(values):
        writer.writerow([
            "'" + value if isinstance(value, str) and value.lstrip().startswith(("=", "+", "-", "@"))
            else value for value in values
        ])
    write_row([
        "record_type",
        "field_id",
        "field_name",
        "crop_type",
        "growth_stage",
        "timestamp_utc",
        "metric",
        "value",
        "unit",
        "status_or_severity",
        "notes",
    ])

    for sec in report_data["fields"]:
        f: Field = sec["field"]
        stage = sec["crop_cycle"].current_stage if sec["crop_cycle"] else f.growth_stage

        for r in sec["readings"]:
            ts = _aware(r.recorded_at)
            write_row([
                "soil_moisture",
                f.id,
                f.field_name,
                f.crop_type,
                stage,
                ts.isoformat() if ts else "",
                "moisture_percentage",
                r.moisture_percentage,
                "%",
                r.validation_status,
                f"source={r.source}; sensor_id={r.sensor_id or ''}",
            ])

        for s in sec["soil_records"]:
            ts = _aware(s.sampled_at)
            if s.ph is not None:
                write_row([
                    "soil_analysis",
                    f.id,
                    f.field_name,
                    f.crop_type,
                    stage,
                    ts.isoformat() if ts else "",
                    "soil_ph",
                    s.ph,
                    "pH",
                    "recorded",
                    s.lab_source or s.notes or "",
                ])

        for w in sec["weather_records"]:
            ts = _aware(w.recorded_at)
            write_row([
                "weather",
                f.id,
                f.field_name,
                f.crop_type,
                stage,
                ts.isoformat() if ts else "",
                "temperature",
                w.temperature,
                "C",
                w.provider,
                f"humidity={w.humidity}%; rainfall={w.rainfall if w.rainfall is not None else 'unavailable'}",
            ])

        for e in sec["irrigation_events"]:
            ts = _aware(e.start_time)
            write_row([
                "irrigation_event",
                f.id,
                f.field_name,
                f.crop_type,
                stage,
                ts.isoformat() if ts else "",
                "water_volume",
                e.water_volume_litres if e.water_volume_litres is not None else "",
                "litres",
                e.application_method or "recorded",
                f"duration_min={e.duration_minutes or ''}",
            ])

        for a in sec["alerts"]:
            ts = _aware(a.created_at)
            write_row([
                "alert",
                f.id,
                f.field_name,
                f.crop_type,
                stage,
                ts.isoformat() if ts else "",
                a.alert_type,
                a.observed_value if a.observed_value is not None else "",
                a.unit,
                f"{a.severity}/{a.status}",
                a.title,
            ])

        for p in sec["predictions"]:
            ts = _aware(p.predicted_at)
            write_row([
                "ml_prediction",
                f.id,
                f.field_name,
                f.crop_type,
                stage,
                ts.isoformat() if ts else "",
                "predicted_moisture",
                p.predicted_moisture if p.predicted_moisture is not None else "",
                "%",
                f"{p.model_name}:{p.model_version}",
                f"approved={p.approved_for_alerts}; conf={p.confidence}",
            ])

    return buf.getvalue().encode("utf-8")


def _build_moisture_chart(readings: list[SensorReading]) -> Optional[Drawing]:
    pts = []
    ordered = sorted(
        [r for r in readings if r.moisture_percentage is not None and r.recorded_at is not None],
        key=lambda x: _aware(x.recorded_at),
    )[-30:]
    if len(ordered) < 2:
        return None
    for idx, r in enumerate(ordered):
        pts.append((float(idx), float(r.moisture_percentage)))

    d = Drawing(460, 140)
    d.add(String(10, 126, "Soil Moisture Trend (%) — Recent Readings", fontSize=9, fillColor=colors.HexColor("#184E3B")))
    lp = LinePlot()
    lp.x = 35
    lp.y = 20
    lp.height = 95
    lp.width = 410
    lp.data = [pts]
    lp.lines[0].strokeColor = colors.HexColor("#184E3B")
    lp.lines[0].strokeWidth = 2
    lp.yValueAxis.valueMin = 0
    lp.yValueAxis.valueMax = 100
    lp.yValueAxis.valueStep = 25
    d.add(lp)
    return d


def _add_page_number(canvas, doc) -> None:
    canvas.saveState()
    canvas.setFont("Helvetica", 8)
    canvas.setFillColor(colors.HexColor("#707873"))
    canvas.drawRightString(A4[0] - 18 * mm, 12 * mm, f"Verdant Agricultural Report  |  Page {doc.page}")
    canvas.restoreState()


def generate_pdf_report(report_data: dict[str, Any], *, title: str = "Verdant Field & Alert Report") -> bytes:
    """Render a structured, paginated PDF report using ReportLab."""
    buf = io.BytesIO()
    doc = SimpleDocTemplate(
        buf,
        pagesize=A4,
        leftMargin=16 * mm,
        rightMargin=16 * mm,
        topMargin=16 * mm,
        bottomMargin=18 * mm,
    )
    styles = getSampleStyleSheet()
    h1 = ParagraphStyle("VerdantH1", parent=styles["Heading1"], textColor=colors.HexColor("#184E3B"), fontSize=18, spaceAfter=6)
    h2 = ParagraphStyle("VerdantH2", parent=styles["Heading2"], textColor=colors.HexColor("#184E3B"), fontSize=13, spaceBefore=10, spaceAfter=4)
    body = ParagraphStyle("VerdantBody", parent=styles["Normal"], fontSize=9.5, leading=13, textColor=colors.HexColor("#1F2937"))
    muted = ParagraphStyle("VerdantMuted", parent=styles["Normal"], fontSize=8.5, leading=12, textColor=colors.HexColor("#6B7280"))

    story: list[Any] = [
        Paragraph(escape(title), h1),
        Paragraph(
            f"Farmer: <b>{report_data['farmer_name']}</b> ({report_data['farmer_email']})<br/>"
            f"Reporting Period: {report_data['start_dt'].strftime('%Y-%m-%d %H:%M UTC')} to {report_data['end_dt'].strftime('%Y-%m-%d %H:%M UTC')}<br/>"
            f"Generated At: {report_data['generated_at'].strftime('%Y-%m-%d %H:%M:%S UTC')}",
            body,
        ),
        Spacer(1, 8),
    ]

    for idx, sec in enumerate(report_data["fields"]):
        if idx > 0:
            story.append(PageBreak())
        f: Field = sec["field"]
        s = sec["summary"]
        health = sec["sensor_health"]
        stage = sec["crop_cycle"].current_stage if sec["crop_cycle"] else f.growth_stage

        story.append(Paragraph(f"Field: {escape(f.field_name)} (ID #{f.id})", h2))
        story.append(
            Paragraph(
                f"Crop: <b>{f.crop_type}</b> | Growth Stage: <b>{stage}</b> | Soil: {f.soil_type} | "
                f"Area: {f.area_acres} acres | Location: {f.location}",
                body,
            )
        )
        story.append(Spacer(1, 6))

        summary_table = Table(
            [
                ["Metric", "Value", "Metric", "Value"],
                [
                    "Moisture Avg / Min / Max",
                    f"{s['moisture_avg_pct']}% / {s['moisture_min_pct']}% / {s['moisture_max_pct']}%" if s["moisture_avg_pct"] is not None else "No data",
                    "Total Irrigation",
                    f"{s['irrigation_total_litres']} L ({s['irrigation_count']} events)" if s["irrigation_total_litres"] is not None else "No measured volume",
                ],
                [
                    "Avg Temp / Total Rain",
                    f"{s['temp_avg_c']} C / {s['rainfall_total_mm']} mm" if s["temp_avg_c"] is not None else "No data",
                    "Alerts (Active / Resolved)",
                    f"{s['active_alerts']} active / {s['resolved_alerts']} resolved",
                ],
                [
                    "Sensor Telemetry Health",
                    "Healthy" if health["healthy"] else f"Issues: {', '.join(health['issues'])}",
                    "Last Reading Age",
                    f"{health['reading_age_hours']} h" if health["reading_age_hours"] is not None else "None",
                ],
            ],
            colWidths=[42 * mm, 46 * mm, 42 * mm, 46 * mm],
        )
        summary_table.setStyle(
            TableStyle([
                ("BACKGROUND", (0, 0), (-1, 0), colors.HexColor("#184E3B")),
                ("TEXTCOLOR", (0, 0), (-1, 0), colors.white),
                ("FONTNAME", (0, 0), (-1, 0), "Helvetica-Bold"),
                ("FONTSIZE", (0, 0), (-1, -1), 8.5),
                ("GRID", (0, 0), (-1, -1), 0.5, colors.HexColor("#D1D5DB")),
                ("ROWBACKGROUNDS", (0, 1), (-1, -1), [colors.HexColor("#FAF9F5"), colors.white]),
                ("PADDING", (0, 0), (-1, -1), 5),
            ])
        )
        story.append(summary_table)
        story.append(Spacer(1, 8))

        chart = _build_moisture_chart(sec["readings"])
        if chart is not None:
            story.append(chart)
            story.append(Spacer(1, 6))

        if sec["alerts"]:
            story.append(Paragraph("Alert History", h2))
            alert_rows = [["Created (UTC)", "Type", "Severity", "Status", "Observed / Threshold", "Title"]]
            for a in sec["alerts"][:25]:
                obs = f"{a.observed_value} {a.unit}" if a.observed_value is not None else "-"
                thr = f"{a.threshold_value} {a.unit}" if a.threshold_value is not None else "-"
                alert_rows.append([
                    _aware(a.created_at).strftime("%Y-%m-%d %H:%M") if a.created_at else "",
                    a.alert_type,
                    a.severity.upper(),
                    a.status.upper(),
                    f"{obs} / {thr}",
                    a.title[:42],
                ])
            atbl = Table(alert_rows, colWidths=[28 * mm, 32 * mm, 18 * mm, 22 * mm, 28 * mm, 48 * mm])
            atbl.setStyle(
                TableStyle([
                    ("BACKGROUND", (0, 0), (-1, 0), colors.HexColor("#184E3B")),
                    ("TEXTCOLOR", (0, 0), (-1, 0), colors.white),
                    ("FONTNAME", (0, 0), (-1, 0), "Helvetica-Bold"),
                    ("FONTSIZE", (0, 0), (-1, -1), 7.5),
                    ("GRID", (0, 0), (-1, -1), 0.4, colors.HexColor("#D1D5DB")),
                    ("PADDING", (0, 0), (-1, -1), 4),
                ])
            )
            story.append(atbl)
            story.append(Spacer(1, 6))

        if sec["predictions"]:
            story.append(Paragraph("ML Prediction Summary", h2))
            pred_rows = [["Predicted At", "Model & Version", "Predicted %", "Conf", "Approved"]]
            for p in sec["predictions"][:10]:
                pred_rows.append([
                    _aware(p.predicted_at).strftime("%Y-%m-%d %H:%M") if p.predicted_at else "",
                    f"{p.model_name} v{p.model_version}",
                    f"{p.predicted_moisture}%" if p.predicted_moisture is not None else "-",
                    f"{int(p.confidence * 100)}%" if p.confidence is not None else "-",
                    "Yes" if p.approved_for_alerts else "No",
                ])
            ptbl = Table(pred_rows, colWidths=[34 * mm, 52 * mm, 28 * mm, 22 * mm, 40 * mm])
            ptbl.setStyle(
                TableStyle([
                    ("BACKGROUND", (0, 0), (-1, 0), colors.HexColor("#374151")),
                    ("TEXTCOLOR", (0, 0), (-1, 0), colors.white),
                    ("FONTSIZE", (0, 0), (-1, -1), 7.5),
                    ("GRID", (0, 0), (-1, -1), 0.4, colors.HexColor("#D1D5DB")),
                    ("PADDING", (0, 0), (-1, -1), 4),
                ])
            )
            story.append(ptbl)
            story.append(Spacer(1, 6))

        if sec["disclosures"]:
            story.append(Paragraph("Data-Quality & Missing-Data Disclosures", h2))
            for d_msg in sec["disclosures"]:
                story.append(Paragraph(f"• {d_msg}", muted))

    doc.build(story, onFirstPage=_add_page_number, onLaterPages=_add_page_number)
    return buf.getvalue()
