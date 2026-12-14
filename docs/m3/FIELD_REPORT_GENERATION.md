# Verdant Phase 1 — Field Report Generation (PDF & CSV)

## 1. Overview

Implemented in `infosys/backend/app/services/field_reports.py` and `infosys/backend/app/api/v1/endpoints/reports.py`, with UI controls on `infosys/frontend/app/reports/page.tsx`.

## 2. API Endpoints

- `GET /api/v1/reports/fields/{field_id}/export?format=pdf|csv&start_date=...&end_date=...`
- `GET /api/v1/reports/farm/export?format=pdf|csv&start_date=...&end_date=...`

Both endpoints enforce `get_current_user` authentication and `Field.user_id == current_user.id` ownership verification, and bound date ranges to a maximum of 366 days.

## 3. Data Included & Formats

- **Data Sources:** `fields`, `crop_cycles`, `sensor_readings`, `soil_analyses`, `weather_records`, `irrigation_events`, `alert_events`, `irrigation_predictions`, and deterministic sensor telemetry health.
- **PDF (ReportLab):** Report title, farmer & field context, UTC reporting period & generation timestamp, summary metrics table, embedded soil moisture trend line chart, alert history table, ML prediction summary table, explicit missing-data disclosures, and page numbers.
- **CSV (UTF-8):** Structured columns (`record_type`, `field_id`, `field_name`, `crop_type`, `growth_stage`, `timestamp_utc`, `metric`, `value`, `unit`, `status_or_severity`, `notes`) with ISO 8601 timestamps, explicit units, and proper CSV escaping. No records are fabricated when data is absent.
