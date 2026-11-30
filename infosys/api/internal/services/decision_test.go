package services

import (
	"testing"
	"time"

	"verdant/api/internal/ml"
	"verdant/api/internal/models"
)

func fptr(v float64) *float64 { return &v }

func TestApplyDecisionLogicWeatherAware(t *testing.T) {
	// Case 1: Moisture below threshold, but significant rain forecast (>8mm, >=60% pop) -> can_postpone / no_watering_needed
	d := FieldDecision{
		FieldID:              1,
		FieldName:            "North Tomato",
		CropType:             "Tomato",
		SoilType:             "Loamy soil",
		ThresholdLow:         40,
		ThresholdHigh:        70,
		CurrentMoisture:      fptr(38.0),
		PredictedMoisture24h: fptr(36.5),
		DataFreshness:        "fresh",
		SensorHealthy:        true,
		WeatherAvailable:     true,
		Forecast24hRainMM:    fptr(18.0),
		Forecast24hRainProb:  fptr(85.0),
		ETcMMPerDay:          fptr(4.5),
		ConfidenceScore:      0.65,
	}
	d.applyDecisionLogic(0)
	if d.DecisionCategory != DecisionCanPostpone || d.StatusCode != StatusNoWateringNeeded {
		t.Fatalf("expected can_postpone / no_watering_needed when forecast rain offsets mild deficit, got %s / %s", d.DecisionCategory, d.StatusCode)
	}

	// Case 2: Moisture below threshold, fresh reading, no significant rain -> irrigation_needed / irrigation_recommended
	d2 := d
	d2.Forecast24hRainMM = fptr(0.0)
	d2.Forecast24hRainProb = fptr(10.0)
	d2.Reasons = nil
	d2.NextSteps = nil
	d2.applyDecisionLogic(0)
	if d2.DecisionCategory != DecisionIrrigationNeeded || d2.StatusCode != StatusIrrigationRecommended {
		t.Fatalf("expected irrigation_needed / irrigation_recommended without rain, got %s / %s", d2.DecisionCategory, d2.StatusCode)
	}

	// Case 3: Stale reading (>48h manual or >24h sensor) -> insufficient_data / sensor_needs_attention
	d3 := d
	d3.DataFreshness = "stale"
	d3.SensorHealthy = false
	d3.ReadingAgeHours = fptr(56.0)
	d3.Reasons = nil
	d3.NextSteps = nil
	d3.applyDecisionLogic(0)
	if d3.DecisionCategory != DecisionInsufficientData || d3.StatusCode != StatusSensorAttention {
		t.Fatalf("expected insufficient_data / sensor_needs_attention for stale sensor, got %s / %s", d3.DecisionCategory, d3.StatusCode)
	}

	// Case 4: Missing reading -> insufficient_data / measurement_needed
	d4 := d
	d4.DataFreshness = "missing"
	d4.CurrentMoisture = nil
	d4.SensorHealthy = false
	d4.Reasons = nil
	d4.NextSteps = nil
	d4.applyDecisionLogic(0)
	if d4.DecisionCategory != DecisionInsufficientData || d4.StatusCode != StatusMeasurementNeeded {
		t.Fatalf("expected measurement_needed for missing readings, got %s / %s", d4.DecisionCategory, d4.StatusCode)
	}

	// Case 5: Over threshold with fresh sensor -> excess_moisture_risk / possible_excess_moisture (never claiming proven over-irrigation blindly)
	d5 := d
	d5.CurrentMoisture = fptr(78.0)
	d5.Reasons = nil
	d5.NextSteps = nil
	d5.applyDecisionLogic(0)
	if d5.DecisionCategory != DecisionExcessMoistureRisk || d5.StatusCode != StatusPossibleExcessMoisture {
		t.Fatalf("expected excess_moisture_risk / possible_excess_moisture, got %s / %s", d5.DecisionCategory, d5.StatusCode)
	}

	// Case 6: Delayed (aging) reading below threshold -> check_before_watering (not blind irrigation command)
	d6 := d2
	d6.DataFreshness = "delayed"
	d6.ReadingAgeHours = fptr(16.0)
	d6.Reasons = nil
	d6.NextSteps = nil
	d6.applyDecisionLogic(0)
	if d6.StatusCode != StatusCheckBeforeWatering {
		t.Fatalf("expected check_before_watering for aging delayed reading, got %s", d6.StatusCode)
	}
}

func TestPredictFieldOutOfDistributionGuardAndFreshness(t *testing.T) {
	now := time.Now().UTC()
	// 56h old manual reading must be classified as stale (>48h), not delayed
	rec56 := now.Add(-56 * time.Hour)
	freshness, _ := ReadingFreshness(&rec56, false, now)
	if freshness != "stale" {
		t.Fatalf("expected 56h manual reading to be stale, got %s", freshness)
	}

	// High-moisture orchard plot (69.7%) outside Rice-only ~30% RF domain must not collapse to 31.4%
	outcome := PredictField(PredictionInput{
		Readings: []ml.Reading{
			{ID: 1, MoisturePercentage: 70.0, RecordedAt: now.Add(-6 * time.Hour), Source: "manual"},
			{ID: 2, MoisturePercentage: 69.7, RecordedAt: now.Add(-1 * time.Hour), Source: "manual"},
		},
		Field: models.Field{
			ID:          3,
			FieldName:   "East Orchard",
			CropType:    "Tomato",
			SoilType:    "Loamy soil",
			GrowthStage: "Vegetative",
			AreaAcres:   4.0,
		},
		Now: now,
	})
	if !outcome.OutOfDistribution {
		t.Fatalf("expected OutOfDistribution=true for 69.7%% field on Rice-30%% artifact")
	}
	if outcome.PredictedMoisture == nil || *outcome.PredictedMoisture < 60.0 {
		t.Fatalf("expected guarded local trend prediction >= 60%%, got %v", outcome.PredictedMoisture)
	}
	if outcome.Requirement != nil && outcome.Requirement.NetRequirementMM != nil && *outcome.Requirement.NetRequirementMM > 0 {
		t.Fatalf("expected 0 FAO-56 deficit for 69.7%% moist field, got %.2f mm", *outcome.Requirement.NetRequirementMM)
	}
}
