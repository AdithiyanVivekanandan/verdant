package ml

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sync"
)

//go:embed artifacts/soil_moisture_horizon.json
var embeddedArtifact []byte

// Tree is one fitted regression tree in scikit-learn's array layout.
type Tree struct {
	Feature   []int32   `json:"feature"`
	Threshold []float64 `json:"threshold"`
	Left      []int32   `json:"left"`
	Right     []int32   `json:"right"`
	Value     []float64 `json:"value"`
}

// Metadata mirrors the artifact metadata written by the Python training job.
type Metadata struct {
	ModelName                    string         `json:"model_name"`
	ModelVersion                 string         `json:"model_version"`
	TrainedAt                    string         `json:"trained_at"`
	Target                       string         `json:"target"`
	HorizonHours                 int            `json:"horizon_hours"`
	TrainingSamples              int            `json:"training_samples"`
	ValidationSamples            int            `json:"validation_samples"`
	TrainingPeriodStart          *string        `json:"training_period_start"`
	TrainingPeriodEnd            *string        `json:"training_period_end"`
	ValidationPeriodStart        *string        `json:"validation_period_start"`
	ValidationPeriodEnd          *string        `json:"validation_period_end"`
	FieldsInTraining             []string       `json:"fields_in_training"`
	Metrics                      map[string]any `json:"metrics"`
	BaselineMetrics              map[string]any `json:"baseline_metrics"`
	Comparison                   map[string]any `json:"comparison"`
	DataLimitations              []string       `json:"data_limitations"`
	MinimumProductionRequirement map[string]any `json:"minimum_production_requirements"`
	Selected                     bool           `json:"selected"`
	SelectionReason              string         `json:"selection_reason"`
	Hyperparameters              map[string]any `json:"hyperparameters"`
}

type Fixture struct {
	Features   map[string]*float64 `json:"features"`
	Prediction float64             `json:"prediction"`
}

type artifact struct {
	Estimator string   `json:"estimator"`
	Features  []string `json:"features"`
	Medians   map[string]float64
	Trees     []Tree    `json:"trees"`
	Metadata  Metadata  `json:"metadata"`
	Fixtures  []Fixture `json:"fixtures"`
}

// Forest is a loaded random forest with its feature schema and imputation
// medians. It is safe for concurrent use after construction.
type Forest struct {
	Estimator string
	Features  []string
	Medians   map[string]float64
	Trees     []Tree
	Metadata  Metadata
	index     map[string]int
}

func parse(data []byte) (*Forest, *artifact, error) {
	var raw artifact
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, nil, err
	}
	if len(raw.Features) == 0 {
		return nil, nil, fmt.Errorf("artifact has no feature order")
	}
	f := &Forest{
		Estimator: raw.Estimator,
		Features:  raw.Features,
		Medians:   raw.Medians,
		Trees:     raw.Trees,
		Metadata:  raw.Metadata,
		index:     make(map[string]int, len(raw.Features)),
	}
	for i, name := range raw.Features {
		f.index[name] = i
	}
	return f, &raw, nil
}

var (
	defaultOnce  sync.Once
	defaultModel *Forest
	defaultErr   error
)

// Default returns the model artifact embedded in the binary.
func Default() (*Forest, error) {
	defaultOnce.Do(func() {
		defaultModel, _, defaultErr = parse(embeddedArtifact)
	})
	return defaultModel, defaultErr
}

// Parse loads a forest from artifact JSON bytes.
func Parse(data []byte) (*Forest, error) {
	model, _, err := parse(data)
	return model, err
}

// Vector converts named features (including one-hot categorical columns) into
// the ordered row the estimator was trained on, applying the stored medians to
// missing values.
func (f *Forest) Vector(raw map[string]*float64) []float64 {
	vector := make([]float64, len(f.Features))
	for i, name := range f.Features {
		value, ok := raw[name]
		if !ok || value == nil {
			vector[i] = f.Medians[name]
			continue
		}
		vector[i] = *value
	}
	return vector
}

// Predict applies every tree and averages the leaf values, exactly as
// RandomForestRegressor.predict does.
func (f *Forest) Predict(vector []float64) (float64, error) {
	if len(vector) != len(f.Features) {
		return 0, fmt.Errorf("expected %d features, got %d", len(f.Features), len(vector))
	}
	if len(f.Trees) == 0 {
		return 0, fmt.Errorf("artifact has no trees")
	}
	total := 0.0
	for _, tree := range f.Trees {
		node := int32(0)
		for tree.Left[node] != -1 {
			feature := tree.Feature[node]
			if int(feature) < 0 || int(feature) >= len(vector) {
				return 0, fmt.Errorf("tree references out-of-range feature %d", feature)
			}
			if vector[feature] <= tree.Threshold[node] {
				node = tree.Left[node]
			} else {
				node = tree.Right[node]
			}
		}
		total += tree.Value[node]
	}
	return total / float64(len(f.Trees)), nil
}

// PredictNamed is a convenience wrapper around Vector and Predict.
func (f *Forest) PredictNamed(raw map[string]*float64) (float64, error) {
	return f.Predict(f.Vector(raw))
}
