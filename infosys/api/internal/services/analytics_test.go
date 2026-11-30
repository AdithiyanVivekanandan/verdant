package services

import (
	"testing"
	"time"

	"verdant/api/internal/models"
)

func TestWaterUsageEmpty(t *testing.T) {
	tz := time.UTC
	fields := []models.Field{
		{ID: 1, FieldName: "Field A", CropType: "tomato", AreaAcres: 2.5},
	}
	events := []models.IrrigationEventRow{}

	summary := WaterUsage(events, fields, tz, nil, nil, nil)
	if summary.TotalLitres != 0 {
		t.Errorf("expected 0 litres, got %f", summary.TotalLitres)
	}
	if summary.MeasuredEventCount != 0 {
		t.Errorf("expected 0 measured, got %d", summary.MeasuredEventCount)
	}
	if summary.AveragePerEventLitres != nil {
		t.Errorf("expected nil average per event, got %v", summary.AveragePerEventLitres)
	}
	if len(summary.ByField) != 0 {
		t.Errorf("expected 0 fields with events, got %d", len(summary.ByField))
	}
}

func TestWaterUsageWithEvents(t *testing.T) {
	tz := time.UTC
	fields := []models.Field{
		{ID: 1, FieldName: "North Tomato", CropType: "tomato", AreaAcres: 2.0},
		{ID: 2, FieldName: "South Maize", CropType: "maize", AreaAcres: 3.0},
	}
	vol100 := 100.0
	vol200 := 200.0
	dur30 := 30.0

	t0 := time.Now().In(tz).Add(-48 * time.Hour)
	t1 := time.Now().In(tz).Add(-24 * time.Hour)
	t2 := time.Now().In(tz)

	events := []models.IrrigationEventRow{
		{
			ID:                1,
			FieldID:           1,
			StartTime:         t0,
			DurationMinutes:   &dur30,
			WaterVolumeLitres: &vol100,
		},
		{
			ID:                2,
			FieldID:           1,
			StartTime:         t1,
			DurationMinutes:   &dur30,
			WaterVolumeLitres: &vol200,
		},
		{
			ID:                3,
			FieldID:           2,
			StartTime:         t2,
			DurationMinutes:   &dur30,
			WaterVolumeLitres: nil, // unmeasured
		},
	}

	summary := WaterUsage(events, fields, tz, nil, nil, nil)
	if summary.TotalLitres != 300.0 {
		t.Errorf("expected 300 total litres, got %f", summary.TotalLitres)
	}
	if summary.MeasuredEventCount != 2 {
		t.Errorf("expected 2 measured events, got %d", summary.MeasuredEventCount)
	}
	if summary.UnmeasuredEventCount != 1 {
		t.Errorf("expected 1 unmeasured event, got %d", summary.UnmeasuredEventCount)
	}
	if summary.AveragePerEventLitres == nil || *summary.AveragePerEventLitres != 150.0 {
		t.Errorf("expected 150.0 avg litres, got %v", summary.AveragePerEventLitres)
	}

	// Verify Per Field
	if len(summary.ByField) != 1 {
		t.Errorf("expected 1 field with measured events, got %d", len(summary.ByField))
	} else {
		fEntry := summary.ByField[0]
		if fEntry["total_litres"].(float64) != 300.0 {
			t.Errorf("expected 300 for field 1, got %v", fEntry["total_litres"])
		}
		if fEntry["litres_per_acre"].(float64) != 150.0 {
			t.Errorf("expected 150 litres/acre, got %v", fEntry["litres_per_acre"])
		}
	}

	// Verify Per Crop
	if len(summary.ByCrop) != 1 {
		t.Errorf("expected 1 crop with measured events, got %d", len(summary.ByCrop))
	} else {
		cEntry := summary.ByCrop[0]
		if cEntry["crop_type"] != "tomato" {
			t.Errorf("expected tomato crop, got %v", cEntry["crop_type"])
		}
	}

	// Test PeriodTotals
	periods := PeriodTotals(events, tz)
	if periods["today"] == nil || periods["this_week"] == nil || periods["this_month"] == nil {
		t.Errorf("expected today, this_week, and this_month in periods, got %v", periods)
	}

	// Test PreviousPeriodComparison
	comp := PreviousPeriodComparison(events, tz, 7)
	if _, ok := comp["current_litres"]; !ok {
		t.Errorf("expected current_litres in comp, got %v", comp)
	}

	// Test PlannedVsActual
	volPlanned := 120.0
	volActual := 110.0
	schedules := []models.ScheduleRow{
		{
			ID:                    10,
			FieldID:               1,
			ScheduledDate:         t0,
			EstimatedVolumeLitres: &volPlanned,
			ActualVolumeLitres:    &volActual,
		},
	}
	plannedVsActual := PlannedVsActual(schedules, tz, nil)
	if len(plannedVsActual) != 1 {
		t.Errorf("expected 1 entry in plannedVsActual, got %d", len(plannedVsActual))
	}
}
