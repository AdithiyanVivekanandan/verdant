package models

import "time"

// IrrigationEventRow is one recorded water application.
type IrrigationEventRow struct {
	ID                int
	FieldID           int
	FieldName         *string
	StartTime         time.Time
	EndTime           *time.Time
	DurationMinutes   *float64
	WaterVolumeLitres *float64
	ApplicationMethod *string
	WaterSource       *string
	RecordedBy        string
	Notes             *string
	CreatedAt         time.Time
}

// ScheduleRow is one daily recommendation. Clock times are pre-formatted
// "HH:MM" because the Python API emits them that way.
type ScheduleRow struct {
	ID                       int
	UserID                   string
	FieldID                  int
	FieldName                *string
	ScheduledDate            time.Time
	RecommendedStartTime     *string
	RecommendedWindowEnd     *string
	EstimatedVolumeLitres    *float64
	EstimatedDurationMinutes *float64
	EstimatedDepthMM         *float64
	Priority                 string
	Reason                   *string
	ReasonCode               *string
	ModelVersion             *string
	Confidence               *float64
	UncertaintyLitres        *float64
	Status                   string
	CompletedAt              *time.Time
	ActualVolumeLitres       *float64
	ActualDurationMinutes    *float64
	ActualStartTime          *time.Time
	ActualEndTime            *time.Time
	PredictionID             *int
	InputSnapshot            []byte
	CreatedAt                time.Time
}

// PredictionRow mirrors the irrigation_predictions table.
type PredictionRow struct {
	ID                       int
	FieldID                  int
	PredictedAt              time.Time
	TargetTime               *time.Time
	CurrentMoisture          *float64
	PredictedMoisture        *float64
	MoistureTrend            *float64
	IrrigationRequirementMM  *float64
	EstimatedVolumeLitres    *float64
	ModelName                *string
	ModelVersion             *string
	CalculationVersion       *string
	Confidence               *float64
	Uncertainty              *float64
	Status                   string
	DataFreshness            *string
	Reason                   *string
	InputRefs                []byte
}

// SettingsRow mirrors field_irrigation_settings.
type SettingsRow struct {
	ID                            int
	FieldID                       int
	ApplicationMethod             *string
	ApplicationRateLitresPerHour  *float64
	ApplicationEfficiency         *float64
	WaterSource                   *string
	Notes                         *string
}

// PreferenceRow mirrors farmer_irrigation_preferences.
type PreferenceRow struct {
	ID                        int
	UserID                    string
	PreferredStartTime        *string
	PreferredEndTime          *string
	MaxDailyVolumeLitres      *float64
	IrrigationDays            string
	Notes                     *string
}

// WeatherRow mirrors a weather_records row.
type WeatherRow struct {
	ID                 int
	FieldID            int
	Temperature        *float64
	Humidity           *float64
	WindSpeed          *float64
	RainfallProbability *float64
	Rainfall           *float64
	Provider           string
	RecordedAt         time.Time
}
