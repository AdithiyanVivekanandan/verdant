package services

import (
	"testing"
	"time"
)

func TestPhase7DriftEvaluationAndFreshnessClassification(t *testing.T) {
	// 1. Healthy residuals
	maeOK := 3.1
	zOK := 0.8
	r1 := EvaluateDriftStatus(DriftReport{
		PairedPredictions24h: 12,
		LivePredictionMAEPP:  &maeOK,
		Recent7dSamples:      10,
		DistributionShiftZ:   &zOK,
	})
	if r1.DriftDetected || r1.Status != "healthy" {
		t.Fatalf("expected healthy status, got %+v", r1)
	}

	// 2. High MAE residual triggers drift alert
	maeBad := 9.2
	r2 := EvaluateDriftStatus(DriftReport{
		PairedPredictions24h: 8,
		LivePredictionMAEPP:  &maeBad,
	})
	if !r2.DriftDetected || r2.Status != "warning_drift" {
		t.Fatalf("expected drift alert for MAE=9.2, got %+v", r2)
	}

	// 3. Distribution Z-score > 2.2 triggers regime shift alert
	zBad := 2.75
	r3 := EvaluateDriftStatus(DriftReport{
		Recent7dSamples:    8,
		Baseline30dSamples: 25,
		DistributionShiftZ: &zBad,
	})
	if !r3.DriftDetected || r3.Status != "warning_drift" {
		t.Fatalf("expected drift alert for Z=2.75, got %+v", r3)
	}

	// 4. Knowledge source freshness tiers
	now := time.Now().UTC()
	freshT := now.Add(-15 * 24 * time.Hour)
	agingT := now.Add(-140 * 24 * time.Hour)
	staleT := now.Add(-220 * 24 * time.Hour)
	if tier, _ := ClassifySourceFreshness(&freshT, now); tier != "fresh" {
		t.Fatalf("expected fresh, got %s", tier)
	}
	if tier, _ := ClassifySourceFreshness(&agingT, now); tier != "aging" {
		t.Fatalf("expected aging, got %s", tier)
	}
	if tier, _ := ClassifySourceFreshness(&staleT, now); tier != "stale" {
		t.Fatalf("expected stale, got %s", tier)
	}
	if tier, _ := ClassifySourceFreshness(nil, now); tier != "unverified" {
		t.Fatalf("expected unverified, got %s", tier)
	}
}
