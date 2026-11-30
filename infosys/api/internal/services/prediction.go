package services

import (
	"fmt"
	"math"
	"strings"
	"time"

	"verdant/api/internal/ml"
	"verdant/api/internal/models"
	"verdant/api/internal/pyfmt"
)

func readingsFromModels(rows []models.Reading) []ml.Reading {
	out := make([]ml.Reading, len(rows))
	for i, row := range rows {
		out[i] = ml.Reading{
			ID:                 row.ID,
			MoisturePercentage: row.MoisturePercentage,
			SoilTemperature:    row.SoilTemperature,
			RecordedAt:         row.RecordedAt,
			SensorID:           row.SensorID,
			Source:             row.Source,
		}
	}
	return out
}

func weatherFromModels(rows []models.WeatherRow) []ml.Weather {
	out := make([]ml.Weather, len(rows))
	for i, row := range rows {
		out[i] = ml.Weather{
			RecordedAt:          row.RecordedAt,
			Temperature:         row.Temperature,
			Humidity:            row.Humidity,
			WindSpeed:           row.WindSpeed,
			RainfallProbability: row.RainfallProbability,
			Rainfall:            row.Rainfall,
			Provider:            row.Provider,
		}
	}
	return out
}

func eventsFromModels(rows []models.IrrigationEventRow) []ml.IrrigationEvent {
	out := make([]ml.IrrigationEvent, len(rows))
	for i, row := range rows {
		out[i] = ml.IrrigationEvent{
			StartTime:         row.StartTime,
			WaterVolumeLitres: row.WaterVolumeLitres,
		}
	}
	return out
}

// PredictionInput groups everything predictField needs besides the field.
type PredictionInput struct {
	Readings       []ml.Reading
	Weather        []ml.Weather
	Irrigation     []ml.IrrigationEvent
	Field          models.Field
	Now            time.Time
	TargetMoisture *float64
}

// PredictionOutcome mirrors app/ml/inference/predictor.PredictionOutcome.
type PredictionOutcome struct {
	FieldID              int
	PredictedAt          time.Time
	TargetTime           *time.Time
	CurrentMoisture      *float64
	PredictedMoisture    *float64
	RawModelPrediction   *float64
	OutOfDistribution    bool
	MoistureTrend        *float64
	ModelName            string
	ModelVersion         *string
	ModelStatus          string
	Confidence           float64
	Uncertainty          *float64
	Provisional          bool
	Requirement          *WaterBalanceResult
	Reason               string
	DataFreshness        string
	InputRefs            map[string]any
	Limitations          []string
}

func estimateET0(field models.Field, weather []ml.Weather, now time.Time) (*float64, *string) {
	if field.Latitude == nil {
		return nil, nil
	}
	cutoff := now.Add(-72 * time.Hour)
	var recent []ml.Weather
	for _, w := range weather {
		if w.RecordedAt.After(cutoff) {
			recent = append(recent, w)
		}
	}
	if len(recent) < 2 {
		return nil, nil
	}
	temps := make([]float64, 0, len(recent))
	var humSum, windSum float64
	var humCnt, windCnt int
	for _, w := range recent {
		if w.Temperature != nil {
			temps = append(temps, *w.Temperature)
		}
		if w.Humidity != nil {
			humSum += *w.Humidity
			humCnt++
		}
		if w.WindSpeed != nil {
			windSum += *w.WindSpeed
			windCnt++
		}
	}
	if len(temps) < 2 {
		return nil, nil
	}
	tMin, tMax := temps[0], temps[0]
	for _, t := range temps[1:] {
		tMin = math.Min(tMin, t)
		tMax = math.Max(tMax, t)
	}
	var humPtr, windPtr *float64
	if humCnt > 0 {
		h := humSum / float64(humCnt)
		humPtr = &h
	}
	if windCnt > 0 {
		w := windSum / float64(windCnt)
		windPtr = &w
	}
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	et0, source := PenmanMonteithET0(&tMin, &tMax, humPtr, windPtr, field.Latitude, 200.0, day)
	if et0 == nil {
		return nil, nil
	}
	return et0, &source
}

func freshnessOf(latest *ml.Reading, now time.Time, usesSensor bool) (string, *float64) {
	if latest == nil {
		return "missing", nil
	}
	ageHours := now.Sub(latest.RecordedAt.UTC()).Hours()
	if usesSensor {
		switch {
		case ageHours <= 2:
			return "fresh", &ageHours
		case ageHours <= 24:
			return "delayed", &ageHours
		default:
			return "stale", &ageHours
		}
	}
	switch {
	case ageHours <= 24:
		return "fresh", &ageHours
	case ageHours <= 48:
		return "delayed", &ageHours
	default:
		return "stale", &ageHours
	}
}

func residualInterval(metadata ml.Metadata) *float64 {
	raw, ok := metadata.Metrics["residual_interval"]
	if !ok {
		return nil
	}
	arr, ok := raw.([]any)
	if len(arr) < 1 {
		return nil
	}
	value, ok := arr[0].(float64)
	if !ok {
		return nil
	}
	return &value
}

func PredictField(in PredictionInput) PredictionOutcome {
	now := in.Now
	field := in.Field
	readings := in.Readings
	weather := in.Weather
	events := in.Irrigation

	limitations := []string{}
	var latest *ml.Reading
	if len(readings) > 0 {
		latest = &readings[len(readings)-1]
	}
	usesSensor := latest != nil && (latest.SensorID != nil || latest.Source == "iot_sensor")
	freshness, ageHours := freshnessOf(latest, now, usesSensor)

	if latest == nil {
		return PredictionOutcome{
			FieldID:           field.ID,
			PredictedAt:       now,
			TargetTime:        nil,
			CurrentMoisture:   nil,
			PredictedMoisture: nil,
			MoistureTrend:     nil,
			ModelName:         "none",
			ModelStatus:       "no_data",
			Confidence:        0.0,
			Provisional:       true,
			Requirement:       nil,
			Reason:            "No soil moisture reading exists for this field, so no requirement can be estimated.",
			DataFreshness:     "missing",
			InputRefs: map[string]any{
				"reading_count": 0,
			},
			Limitations: []string{"A requirement cannot be estimated without a soil moisture reading."},
		}
	}

	featureTime := latest.RecordedAt
	context := ml.BuildContext(ml.BuildContextInput{
		AtTime:           featureTime,
		Readings:         readings,
		Weather:          weather,
		IrrigationEvents: events,
		CropType:         field.CropType,
		SoilType:         field.SoilType,
		GrowthStage:      field.GrowthStage,
		AreaAcres:        &field.AreaAcres,
		SowingDate:       field.SowingDate,
	})
	vector := ml.Vectorise(context)

	model, err := ml.Default()
	predictedMoisture := ml.PersistenceBaseline(context)
	modelName := "baseline:persistence"
	modelVersion := (*string)(nil)
	modelStatus := "baseline_only"
	provisional := true
	confidence := 0.35
	var uncertainty *float64
	var rawModelPred *float64
	outOfDistribution := false

	if err == nil && model != nil {
		pred, predictErr := model.Predict(model.Vector(vector))
		if predictErr == nil {
			rawRounded := pyfmt.Round(pred, 2)
			rawModelPred = &rawRounded

			// Honest ML Promotion Gate: demote negative-skill or single-crop OOD artifacts to local trend/baseline
			curVal := context.Values["current_moisture"]
			trainMed, hasMed := model.Medians["current_moisture"]
			singleFieldOnly := len(model.Metadata.FieldsInTraining) <= 1
			negSkill := false
			if skillVal, ok := model.Metadata.Metrics["skill_vs_persistence"].(float64); ok && skillVal <= 0 {
				negSkill = true
			}
			if curVal != nil && ((hasMed && singleFieldOnly && math.Abs(*curVal-trainMed) > 8.0 && math.Abs(pred-*curVal) > 8.0) || negSkill) {
				outOfDistribution = true
				fallback := ml.LinearTrendBaseline(context, ml.HorizonHours)
				if fallback != nil {
					clamped := math.Max(0.0, math.Min(100.0, math.Max(*curVal-6.0, math.Min(*curVal+6.0, *fallback))))
					predictedMoisture = &clamped
				} else {
					persist := *curVal
					predictedMoisture = &persist
				}
				modelName = "baseline:local_trend"
				modelStatus = "baseline_only"
				provisional = true
				confidence = 0.35
				limitations = append(limitations,
					fmt.Sprintf("Soil moisture ML artifact (%s) is demoted until cross-crop validation beats persistence; local moisture trend + FAO-56 water balance is used.",
						model.Metadata.ModelName))
			} else {
				value := pred
				predictedMoisture = &value
				modelName = model.Metadata.ModelName
				if model.Metadata.ModelVersion != "" {
					modelVersion = &model.Metadata.ModelVersion
				}
				requirements := model.Metadata.MinimumProductionRequirement
				meets := false
				if requirements != nil {
					if m, ok := requirements["meets_requirements"].(bool); ok {
						meets = m
					}
				}
				if meets && !singleFieldOnly && !negSkill {
					modelStatus = "validated"
					provisional = false
					confidence = 0.65
				} else {
					// Honest Gate: do not claim an unvalidated single-field artifact as promoted ML
					fallback := ml.LinearTrendBaseline(context, ml.HorizonHours)
					if fallback != nil && curVal != nil {
						clamped := math.Max(0.0, math.Min(100.0, math.Max(*curVal-6.0, math.Min(*curVal+6.0, *fallback))))
						predictedMoisture = &clamped
					} else if curVal != nil {
						persist := *curVal
						predictedMoisture = &persist
					}
					modelName = "baseline:fao56+local_trend"
					modelStatus = "baseline_only"
					provisional = true
					confidence = 0.35
					limitations = append(limitations,
						"Soil moisture ML model is provisional and did not beat persistence across all held-out crops; showing transparent FAO-56 + local moisture baseline.")
				}
				uncertainty = residualInterval(model.Metadata)
			}
		}
	}

	if predictedMoisture == nil {
		trend := ml.LinearTrendBaseline(context, ml.HorizonHours)
		if trend != nil {
			predictedMoisture = trend
			modelName = "baseline:linear_trend"
		} else {
			predictedMoisture = context.Values["current_moisture"]
			modelName = "baseline:persistence"
		}
		modelStatus = "baseline_only"
		provisional = true
		confidence = 0.35
		limitations = append(limitations,
			"No promoted model artifact is available for this deployment; the transparent "+
				"baseline (recent soil moisture trend) produced this estimate.")
	}

	current := context.Values["current_moisture"]
	base := predictedMoisture
	if current != nil {
		base = current
	}
	delta := *predictedMoisture - *base
	trend := pyfmt.Round(delta/(float64(ml.HorizonHours)/24.0), 3)

	// --- water balance ----------------------------------------------------
	et0, et0Source := estimateET0(field, weather, now)
	if et0 == nil {
		limitations = append(limitations,
			"No reference evapotranspiration could be estimated from the recorded weather for this field.")
	}
	cutoff := now.Add(-72 * time.Hour)
	var rainfallEvents []*float64
	for _, w := range weather {
		if w.RecordedAt.After(cutoff) {
			rainfallEvents = append(rainfallEvents, w.Rainfall)
		}
	}
	rainfallProvided := len(rainfallEvents) > 0

	requirement := ComputeWaterBalance(WaterBalanceInput{
		CurrentMoisture:       predictedMoisture,
		CropType:              &field.CropType,
		SoilType:              &field.SoilType,
		GrowthStage:           &field.GrowthStage,
		AreaAcres:             &field.AreaAcres,
		ET0MM:                 et0,
		ET0Source:             et0Source,
		RainfallEvents:        rainfallEvents,
		RainfallProvided:      rainfallProvided,
		HorizonDays:           1.0,
		ApplicationEfficiency: nil,
		TargetMoisture:        in.TargetMoisture,
	})

	if freshness == "stale" {
		confidence = math.Min(confidence, 0.25)
		limitations = append(limitations,
			"The latest reading is stale, so the requirement is uncertain and must be confirmed in the field.")
	} else if freshness == "missing" {
		confidence = math.Min(confidence, 0.2)
	}

	reason := buildReason(field, context.Values["current_moisture"], predictedMoisture, &trend, requirement, freshness, ageHours)

	ageRounded := pyfmt.Round(*ageHours, 2)
	target := featureTime.Add(time.Duration(ml.HorizonHours) * time.Hour)

	return PredictionOutcome{
		FieldID:            field.ID,
		PredictedAt:        now,
		TargetTime:         &target,
		CurrentMoisture:    current,
		PredictedMoisture:  func() *float64 { r := pyfmt.Round(*predictedMoisture, 2); return &r }(),
		RawModelPrediction: rawModelPred,
		OutOfDistribution:  outOfDistribution,
		MoistureTrend:      &trend,
		ModelName:         modelName,
		ModelVersion:      modelVersion,
		ModelStatus:       modelStatus,
		Confidence:        pyfmt.Round(confidence, 2),
		Uncertainty:       uncertainty,
		Provisional:       provisional,
		Requirement:       &requirement,
		Reason:            reason,
		DataFreshness:     freshness,
		InputRefs: map[string]any{
			"latest_reading_id":      latest.ID,
			"latest_recorded_at":     pyfmt.Iso(featureTime),
			"reading_count":          len(readings),
			"weather_record_count":   len(weather),
			"irrigation_event_count": len(events),
			"age_hours":              ageRounded,
			"horizon_hours":          ml.HorizonHours,
		},
		Limitations: limitations,
	}
}

func buildReason(field models.Field, currentMoisture, predictedMoisture, trend *float64,
	requirement WaterBalanceResult, freshness string, ageHours *float64) string {
	parts := []string{}
	if currentMoisture != nil {
		parts = append(parts, fmt.Sprintf("Latest measured moisture is %.1f%%.", *currentMoisture))
	}
	if predictedMoisture != nil {
		suffix := "."
		if trend != nil {
			suffix = fmt.Sprintf(" (%.1f points per day).", *trend)
		}
		parts = append(parts, fmt.Sprintf("The predicted moisture in 24 hours is %.1f%%%s", *predictedMoisture, suffix))
	}
	depth := requirement.NetRequirementMM
	if depth != nil && *depth > 0 {
		parts = append(parts, fmt.Sprintf("The soil water balance gives a net requirement of %.1f mm.", *depth))
		if requirement.GrossVolumeLitres != nil {
			parts = append(parts, fmt.Sprintf("That is about %s litres for this field.", fmt.Sprintf("%.0f", *requirement.GrossVolumeLitres)))
		}
	} else if depth != nil {
		parts = append(parts, "The soil water balance does not indicate a water deficit right now.")
	}
	if freshness == "stale" || freshness == "missing" {
		parts = append(parts,
			"The underlying measurement is not current, so this recommendation is uncertain "+
				"and should be confirmed in the field.")
	} else if ageHours != nil {
		parts = append(parts, fmt.Sprintf("The reading is %.1f hours old.", *ageHours))
	}
	parts = append(parts, fmt.Sprintf("Crop %s at the %s stage in %s.", field.CropType, field.GrowthStage, field.SoilType))
	return strings.Join(parts, " ")
}
