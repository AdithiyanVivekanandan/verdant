"""Authorized Field & Farm Report Download Endpoints (PDF and CSV)."""

from __future__ import annotations

from datetime import datetime, timedelta, timezone
from typing import Optional

from fastapi import APIRouter, Depends, HTTPException, Query
from fastapi.responses import Response
from pydantic import BaseModel
from sqlalchemy import func
from sqlalchemy.orm import Session

from app.api.deps import get_current_user
from app.core.database import get_db
from app.models import Field, Profile, SensorReading, SoilAnalysis
from app.services.farm_evidence import water_usage_by_field
from app.services.field_reports import collect_report_data, generate_csv_report, generate_pdf_report

reports_router = APIRouter()


def _parse_date_range(start_date: Optional[str], end_date: Optional[str]) -> tuple[datetime, datetime]:
    now = datetime.now(timezone.utc)
    try:
        end_dt = datetime.fromisoformat(end_date) if end_date else now
        start_dt = datetime.fromisoformat(start_date) if start_date else end_dt - timedelta(days=30)
    except ValueError:
        raise HTTPException(status_code=422, detail="Use ISO 8601 dates or timestamps")

    if end_dt.tzinfo is None:
        end_dt = end_dt.replace(tzinfo=timezone.utc)
    if start_dt.tzinfo is None:
        start_dt = start_dt.replace(tzinfo=timezone.utc)
    if start_dt > end_dt:
        raise HTTPException(status_code=400, detail="start_date must be before end_date")
    if (end_dt - start_dt).days > 366:
        raise HTTPException(status_code=400, detail="Report date range cannot exceed 366 days")
    return start_dt, end_dt


@reports_router.get("/fields/{field_id}/export")
def download_field_report(
    field_id: int,
    format: str = Query("pdf", pattern="^(pdf|csv)$"),
    start_date: Optional[str] = Query(None),
    end_date: Optional[str] = Query(None),
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    f = db.query(Field).filter(Field.id == field_id, Field.user_id == current_user.id).first()
    if not f:
        raise HTTPException(status_code=404, detail="Field not found")

    start_dt, end_dt = _parse_date_range(start_date, end_date)
    data = collect_report_data(db, farmer=current_user, fields=[f], start_dt=start_dt, end_dt=end_dt)

    if format == "csv":
        content = generate_csv_report(data)
        return Response(
            content=content,
            media_type="text/csv; charset=utf-8",
            headers={"Content-Disposition": f'attachment; filename="verdant-field-{f.id}-report.csv"'},
        )
    content = generate_pdf_report(data, title=f"Verdant Field Report — {f.field_name}")
    return Response(
        content=content,
        media_type="application/pdf",
        headers={"Content-Disposition": f'attachment; filename="verdant-field-{f.id}-report.pdf"'},
    )


@reports_router.get("/farm/export")
def download_farm_report(
    format: str = Query("pdf", pattern="^(pdf|csv)$"),
    start_date: Optional[str] = Query(None),
    end_date: Optional[str] = Query(None),
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    fields = db.query(Field).filter(Field.user_id == current_user.id).order_by(Field.id.asc()).all()
    if not fields:
        raise HTTPException(status_code=404, detail="No fields found for this farmer")

    start_dt, end_dt = _parse_date_range(start_date, end_date)
    data = collect_report_data(db, farmer=current_user, fields=fields, start_dt=start_dt, end_dt=end_dt)

    if format == "csv":
        content = generate_csv_report(data)
        return Response(
            content=content,
            media_type="text/csv; charset=utf-8",
            headers={"Content-Disposition": 'attachment; filename="verdant-farm-report.csv"'},
        )
    content = generate_pdf_report(data, title="Verdant Farm-Wide Agricultural & Alert Report")
    return Response(
        content=content,
        media_type="application/pdf",
        headers={"Content-Disposition": 'attachment; filename="verdant-farm-report.pdf"'},
    )


class ReportFieldSummary(BaseModel):
    field_id: int
    field_name: str
    moisture_avg_pct: float | None
    soil_ph: float | None
    measured_litres: float | None
    measured_events: int
    events_with_unknown_volume: int


class ReportSummary(BaseModel):
    start_at: datetime
    end_at: datetime
    generated_at: datetime
    fields: list[ReportFieldSummary]
    measured_litres: float | None
    measured_events: int
    events_with_unknown_volume: int


@reports_router.get("/summary", response_model=ReportSummary)
def report_summary(
    field_id: int | None = Query(None),
    start_date: str | None = Query(None),
    end_date: str | None = Query(None),
    db: Session = Depends(get_db),
    current_user: Profile = Depends(get_current_user),
):
    start, end = _parse_date_range(start_date, end_date)
    fields = db.query(Field).filter(Field.user_id == current_user.id)
    if field_id is not None:
        fields = fields.filter(Field.id == field_id)
    selected = fields.order_by(Field.id).all()
    if field_id is not None and not selected:
        raise HTTPException(status_code=404, detail="Field not found")
    water = water_usage_by_field(db, current_user.id, [f.id for f in selected], start, end)
    rows = []
    for field in selected:
        moisture = db.query(func.avg(SensorReading.moisture_percentage)).filter(
            SensorReading.field_id == field.id, SensorReading.recorded_at.between(start, end),
        ).scalar()
        soil = db.query(SoilAnalysis.ph).filter(
            SoilAnalysis.field_id == field.id, SoilAnalysis.sampled_at.between(start, end), SoilAnalysis.ph.is_not(None),
        ).order_by(SoilAnalysis.sampled_at.desc(), SoilAnalysis.id.desc()).first()
        rows.append(ReportFieldSummary(
            field_id=field.id, field_name=field.field_name,
            moisture_avg_pct=round(moisture, 1) if moisture is not None else None,
            soil_ph=soil.ph if soil else None,
            **water.get(field.id, dict(measured_litres=None, measured_events=0, events_with_unknown_volume=0)),
        ))
    volumes = [row.measured_litres for row in rows if row.measured_litres is not None]
    return ReportSummary(
        start_at=start, end_at=end, generated_at=datetime.now(timezone.utc), fields=rows,
        measured_litres=round(sum(volumes), 1) if volumes else None,
        measured_events=sum(row.measured_events for row in rows),
        events_with_unknown_volume=sum(row.events_with_unknown_volume for row in rows),
    )
