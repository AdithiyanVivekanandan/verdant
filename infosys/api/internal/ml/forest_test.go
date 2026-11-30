package ml

import (
	"math"
	"testing"
)

func TestEmbeddedArtifact(t *testing.T) {
	model, err := Default()
	if err != nil {
		t.Fatalf("load artifact: %v", err)
	}
	if model.Estimator != "RandomForestRegressor" {
		t.Fatalf("unexpected estimator %q", model.Estimator)
	}
	if len(model.Features) != 47 {
		t.Fatalf("expected 47 features, got %d", len(model.Features))
	}
	if len(model.Trees) != 300 {
		t.Fatalf("expected 300 trees, got %d", len(model.Trees))
	}
	if model.Metadata.ModelName != "soil_moisture_horizon" {
		t.Fatalf("unexpected model name %q", model.Metadata.ModelName)
	}
}

func TestPredictionsMatchScikitLearn(t *testing.T) {
	model, raw, err := parse(embeddedArtifact)
	if err != nil {
		t.Fatalf("load artifact: %v", err)
	}
	if len(raw.Fixtures) == 0 {
		t.Fatal("artifact has no parity fixtures")
	}
	worst := 0.0
	for i, fixture := range raw.Fixtures {
		got, err := model.PredictNamed(fixture.Features)
		if err != nil {
			t.Fatalf("fixture %d: %v", i, err)
		}
		diff := math.Abs(got - fixture.Prediction)
		if diff > worst {
			worst = diff
		}
		if diff > 1e-9 {
			t.Fatalf("fixture %d: got %.12f, want %.12f (diff %.3g)", i, got, fixture.Prediction, diff)
		}
	}
	t.Logf("checked %d fixtures, worst absolute error %.3g", len(raw.Fixtures), worst)
}
