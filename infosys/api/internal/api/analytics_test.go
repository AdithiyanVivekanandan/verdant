package api

import (
	"math"
	"testing"
	"time"

	"verdant/api/internal/models"
	"verdant/api/internal/services"
)

func floatVal(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	default:
		return 0
	}
}

func TestResolvePeriodRangeBounds(t *testing.T) {
	tz := time.FixedZone("IST", 5*3600+30*60)

	cases := []struct {
		period    string
		wantBound bool
		minDays   int
	}{
		{"daily", true, 0},
		{"weekly", true, 6},
		{"monthly", true, 29},
		{"90d", true, 89},
		{"all", false, 0},
	}

	for _, tc := range cases {
		start, end, label := resolvePeriodRange(tc.period, tz)
		if label == "" {
			t.Fatalf("expected non-empty label for period %s", tc.period)
		}
		if tc.wantBound {
			if start == nil || end == nil {
				t.Fatalf("expected bounded start/end for %s", tc.period)
			}
			if !end.After(*start) {
				t.Fatalf("expected end > start for %s", tc.period)
			}
			gotDays := int(end.Sub(*start).Hours() / 24)
			if gotDays < tc.minDays {
				t.Fatalf("period %s spanned %d days, want at least %d", tc.period, gotDays, tc.minDays)
			}
		} else if start != nil || end != nil {
			t.Fatalf("expected nil start/end for %s", tc.period)
		}
	}
}

func TestWaterUsageAndTrendsWindowConsistency(t *testing.T) {
	tz := time.UTC
	now := time.Now().UTC()
	fname1 := "North Tomato Field"
	fname2 := "Rice Field 4"

	fields := []models.Field{
		{ID: 1, FieldName: fname1, CropType: "Tomato", AreaAcres: 2.0},
		{ID: 4, FieldName: fname2, CropType: "Rice", AreaAcres: 4.0},
	}

	vToday := 690.8
	vTenDays := 12500.0
	vFortyDays := 887173.6

	events := []models.IrrigationEventRow{
		{
			ID:                1,
			FieldID:           1,
			FieldName:         &fname1,
			StartTime:         now.Add(-2 * time.Hour),
			WaterVolumeLitres: &vToday,
		},
		{
			ID:                2,
			FieldID:           4,
			FieldName:         &fname2,
			StartTime:         now.AddDate(0, 0, -10),
			WaterVolumeLitres: &vTenDays,
		},
		{
			ID:                3,
			FieldID:           4,
			FieldName:         &fname2,
			StartTime:         now.AddDate(0, 0, -40),
			WaterVolumeLitres: &vFortyDays,
		},
		{
			ID:                4,
			FieldID:           1,
			FieldName:         &fname1,
			StartTime:         now.AddDate(0, 0, -3),
			WaterVolumeLitres: nil, // unmeasured event must never fabricate litres
		},
	}

	periods := []struct {
		name               string
		wantTotal          float64
		wantMeasuredCount  int
		wantUnmeasuredMin  int
	}{
		{"weekly", 690.8, 1, 1},
		{"monthly", 13190.8, 2, 1},
		{"90d", 900364.4, 3, 1},
		{"all", 900364.4, 3, 1},
	}

	for _, p := range periods {
		start, end, _ := resolvePeriodRange(p.name, tz)
		summary := services.WaterUsage(events, fields, tz, nil, start, end)

		if math.Abs(summary.TotalLitres-p.wantTotal) > 0.2 {
			t.Fatalf("period %s total_litres = %.1f, want %.1f", p.name, summary.TotalLitres, p.wantTotal)
		}
		if summary.MeasuredEventCount != p.wantMeasuredCount {
			t.Fatalf("period %s measured_event_count = %d, want %d", p.name, summary.MeasuredEventCount, p.wantMeasuredCount)
		}
		if summary.UnmeasuredEventCount < p.wantUnmeasuredMin {
			t.Fatalf("period %s unmeasured_event_count = %d, want >= %d", p.name, summary.UnmeasuredEventCount, p.wantUnmeasuredMin)
		}

		var cropSum float64
		for _, item := range summary.ByCrop {
			cropSum += floatVal(item["total_litres"])
		}
		if math.Abs(cropSum-summary.TotalLitres) > 0.2 {
			t.Fatalf("period %s crop sum %.1f != summary.TotalLitres %.1f", p.name, cropSum, summary.TotalLitres)
		}

		var fieldSum float64
		for _, item := range summary.ByField {
			fieldSum += floatVal(item["total_litres"])
		}
		if math.Abs(fieldSum-summary.TotalLitres) > 0.2 {
			t.Fatalf("period %s field sum %.1f != summary.TotalLitres %.1f", p.name, fieldSum, summary.TotalLitres)
		}

		var dailySum float64
		for _, item := range summary.DailySeries {
			dailySum += floatVal(item["litres"])
		}
		if math.Abs(dailySum-summary.TotalLitres) > 0.2 {
			t.Fatalf("period %s daily series sum %.1f != summary.TotalLitres %.1f", p.name, dailySum, summary.TotalLitres)
		}
	}
}
