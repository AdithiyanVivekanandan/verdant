package ml

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"verdant/api/internal/pyfmt"
)

const (
	HorizonHours          = 24
	HorizonToleranceHours = 12
)

var CropVocab = []string{"rice", "wheat", "maize", "cotton", "sugarcane", "tomato", "ragi", "other"}
var SoilVocab = []string{"sandy soil", "red soil", "loamy soil", "black soil", "clay soil", "other"}
var StageVocab = []string{"seedling", "vegetative", "flowering", "maturity", "other"}

var NumericFeatures = []string{
	"current_moisture",
	"moisture_lag_6h",
	"moisture_lag_12h",
	"moisture_lag_24h",
	"moisture_delta_6h",
	"moisture_delta_12h",
	"moisture_delta_24h",
	"moisture_std_24h",
	"moisture_min_24h",
	"moisture_max_24h",
	"reading_count_24h",
	"soil_temperature",
	"temperature",
	"humidity",
	"wind_speed",
	"rainfall_24h",
	"rainfall_72h",
	"rainfall_probability",
	"forecast_rainfall_mm",
	"hours_since_last_reading",
	"hours_since_last_irrigation",
	"irrigation_litres_7d",
	"area_acres",
	"crop_age_days",
	"hour_sin",
	"hour_cos",
	"doy_sin",
	"doy_cos",
}

var CategoricalFeatures = []string{"crop_type", "soil_type", "growth_stage"}

// Observation types shared by inference and dataset construction.
type Reading struct {
	ID                 int
	MoisturePercentage float64
	SoilTemperature    *float64
	RecordedAt         time.Time
	SensorID           *int
	Source             string
}

type Weather struct {
	RecordedAt          time.Time
	Temperature         *float64
	Humidity            *float64
	WindSpeed           *float64
	RainfallProbability *float64
	Rainfall            *float64
	Provider            string
}

type IrrigationEvent struct {
	StartTime         time.Time
	WaterVolumeLitres *float64
}

// FeatureContext is the raw, un-imputed feature set for one field at a moment.
type FeatureContext struct {
	Values       map[string]*float64
	Categoricals map[string]string
	Meta         map[string]any
}

func vocabFor(feature string) []string {
	switch feature {
	case "crop_type":
		return CropVocab
	case "soil_type":
		return SoilVocab
	}
	return StageVocab
}

func normaliseCrop(value string) string {
	text := strings.ToLower(strings.TrimSpace(value))
	for _, candidate := range CropVocab {
		if text == candidate {
			return text
		}
	}
	return "other"
}

func normaliseSoil(value string) string {
	text := strings.ToLower(strings.TrimSpace(value))
	for _, candidate := range SoilVocab {
		if text == candidate {
			return text
		}
	}
	return "other"
}

func normaliseStage(value string) string {
	text := strings.ToLower(strings.TrimSpace(value))
	for _, candidate := range StageVocab {
		if text == candidate {
			return text
		}
	}
	return "other"
}

func nearestAtOrBefore(readings []Reading, moment time.Time) *Reading {
	var best *Reading
	var bestTime time.Time
	for i := range readings {
		recorded := readings[i].RecordedAt.UTC()
		if recorded.After(moment) {
			continue
		}
		if best == nil || recorded.After(bestTime) {
			best = &readings[i]
			bestTime = recorded
		}
	}
	return best
}

func latestWeather(weather []Weather, moment time.Time) *Weather {
	var best *Weather
	var bestTime time.Time
	for i := range weather {
		recorded := weather[i].RecordedAt.UTC()
		if recorded.After(moment) {
			continue
		}
		if best == nil || recorded.After(bestTime) {
			best = &weather[i]
			bestTime = recorded
		}
	}
	return best
}

func nextWeather(weather []Weather, moment time.Time) *Weather {
	var best *Weather
	var bestTime time.Time
	for i := range weather {
		recorded := weather[i].RecordedAt.UTC()
		if recorded.Before(moment) {
			continue
		}
		if best == nil || recorded.Before(bestTime) {
			best = &weather[i]
			bestTime = recorded
		}
	}
	return best
}

func rainfallSum(weather []Weather, start, end time.Time) *float64 {
	total := 0.0
	observed := false
	for _, record := range weather {
		recorded := record.RecordedAt.UTC()
		if recorded.Before(start) || recorded.After(end) {
			continue
		}
		if record.Rainfall == nil {
			continue
		}
		observed = true
		total += *record.Rainfall
	}
	if !observed {
		return nil
	}
	return &total
}

func meanOf(values []*float64) *float64 {
	total, count := 0.0, 0
	for _, value := range values {
		if value != nil {
			total += *value
			count++
		}
	}
	if count == 0 {
		return nil
	}
	value := total / float64(count)
	return &value
}

// StdOf is the sample standard deviation (n-1), like statistics.stdev.
func StdOf(values []*float64) *float64 {
	numbers := make([]float64, 0, len(values))
	for _, value := range values {
		if value != nil {
			numbers = append(numbers, *value)
		}
	}
	if len(numbers) < 2 {
		return nil
	}
	mean := 0.0
	for _, value := range numbers {
		mean += value
	}
	mean /= float64(len(numbers))
	variance := 0.0
	for _, value := range numbers {
		variance += (value - mean) * (value - mean)
	}
	variance /= float64(len(numbers) - 1)
	result := math.Sqrt(variance)
	return &result
}

// BuildContextInput groups build_context() arguments.
type BuildContextInput struct {
	AtTime           time.Time
	Readings         []Reading
	Weather          []Weather
	IrrigationEvents []IrrigationEvent
	CropType         string
	SoilType         string
	GrowthStage      string
	AreaAcres        *float64
	SowingDate       *time.Time
}

// BuildContext mirrors build_context() from app/ml/features/engineering.py.
// Only information recorded at or before AtTime is used.
func BuildContext(in BuildContextInput) FeatureContext {
	at := in.AtTime.UTC()
	values := make(map[string]*float64, len(NumericFeatures))
	for _, name := range NumericFeatures {
		values[name] = nil
	}
	meta := map[string]any{}

	readings := make([]Reading, len(in.Readings))
	copy(readings, in.Readings)
	sort.SliceStable(readings, func(i, j int) bool {
		return readings[i].RecordedAt.Before(readings[j].RecordedAt)
	})

	current := nearestAtOrBefore(readings, at)
	var currentTime *time.Time
	var currentMoisture *float64
	if current != nil {
		recorded := current.RecordedAt.UTC()
		currentTime = &recorded
		moisture := current.MoisturePercentage
		currentMoisture = &moisture
		values["current_moisture"] = currentMoisture
		values["soil_temperature"] = current.SoilTemperature
	}
	if currentTime != nil {
		hours := pyfmt.Round(at.Sub(*currentTime).Seconds()/3600.0, 3)
		values["hours_since_last_reading"] = &hours
	} else {
		meta["no_reading_at_prediction_time"] = true
	}

	lags := map[int]*float64{}
	for _, hours := range []int{6, 12, 24} {
		moment := at.Add(-time.Duration(hours) * time.Hour)
		reading := nearestAtOrBefore(readings, moment)
		var lag *float64
		if reading != nil {
			value := reading.MoisturePercentage
			lag = &value
		}
		lags[hours] = lag
		values[featureName("moisture_lag_%dh", hours)] = lag
		deltaKey := featureName("moisture_delta_%dh", hours)
		if currentMoisture != nil && lag != nil {
			delta := pyfmt.Round(*currentMoisture-*lag, 3)
			values[deltaKey] = &delta
		} else {
			values[deltaKey] = nil
		}
	}

	windowStart := at.Add(-24 * time.Hour)
	window := make([]*float64, 0, len(readings))
	for _, reading := range readings {
		recorded := reading.RecordedAt.UTC()
		if recorded.Before(windowStart) || recorded.After(at) {
			continue
		}
		value := reading.MoisturePercentage
		window = append(window, &value)
	}
	values["moisture_std_24h"] = StdOf(window)
	present := make([]float64, 0, len(window))
	for _, value := range window {
		if value != nil {
			present = append(present, *value)
		}
	}
	if len(present) > 0 {
		low, high := present[0], present[0]
		for _, value := range present[1:] {
			low = math.Min(low, value)
			high = math.Max(high, value)
		}
		values["moisture_min_24h"] = &low
		values["moisture_max_24h"] = &high
	}
	count := float64(len(present))
	values["reading_count_24h"] = &count

	weather := make([]Weather, len(in.Weather))
	copy(weather, in.Weather)
	sort.SliceStable(weather, func(i, j int) bool {
		return weather[i].RecordedAt.Before(weather[j].RecordedAt)
	})
	latest := latestWeather(weather, at)
	if latest != nil {
		values["temperature"] = latest.Temperature
		values["humidity"] = latest.Humidity
		values["wind_speed"] = latest.WindSpeed
		values["rainfall_probability"] = latest.RainfallProbability
		meta["weather_recorded_at"] = latest.RecordedAt.UTC()
		meta["weather_provider"] = latest.Provider
	} else {
		meta["no_weather_before_prediction_time"] = true
	}
	values["rainfall_24h"] = rainfallSum(weather, at.Add(-24*time.Hour), at)
	values["rainfall_72h"] = rainfallSum(weather, at.Add(-72*time.Hour), at)
	if forecast := nextWeather(weather, at); forecast != nil {
		values["forecast_rainfall_mm"] = forecast.Rainfall
		meta["forecast_rainfall_probability"] = forecast.RainfallProbability
	}

	type pastEvent struct {
		start time.Time
		event IrrigationEvent
	}
	past := make([]pastEvent, 0, len(in.IrrigationEvents))
	for _, event := range in.IrrigationEvents {
		start := event.StartTime.UTC()
		if start.After(at) {
			continue
		}
		past = append(past, pastEvent{start: start, event: event})
	}
	sort.SliceStable(past, func(i, j int) bool { return past[i].start.Before(past[j].start) })
	if len(past) > 0 {
		lastStart := past[len(past)-1].start
		hours := pyfmt.Round(at.Sub(lastStart).Seconds()/3600.0, 3)
		values["hours_since_last_irrigation"] = &hours
		total := 0.0
		measured := false
		cutoff := at.Add(-7 * 24 * time.Hour)
		for _, item := range past {
			if item.start.Before(cutoff) {
				continue
			}
			if item.event.WaterVolumeLitres != nil {
				total += *item.event.WaterVolumeLitres
				measured = true
			}
		}
		if measured {
			values["irrigation_litres_7d"] = &total
		}
	}

	values["area_acres"] = in.AreaAcres
	if in.SowingDate != nil {
		age := pyfmt.Round(at.Sub(in.SowingDate.UTC()).Seconds()/86400.0, 2)
		values["crop_age_days"] = &age
	}

	hour := float64(at.Hour()) + float64(at.Minute())/60.0
	hourSin := pyfmt.Round(math.Sin(2*math.Pi*hour/24.0), 6)
	hourCos := pyfmt.Round(math.Cos(2*math.Pi*hour/24.0), 6)
	values["hour_sin"] = &hourSin
	values["hour_cos"] = &hourCos
	doy := float64(at.YearDay())
	doySin := pyfmt.Round(math.Sin(2*math.Pi*doy/365.25), 6)
	doyCos := pyfmt.Round(math.Cos(2*math.Pi*doy/365.25), 6)
	values["doy_sin"] = &doySin
	values["doy_cos"] = &doyCos

	return FeatureContext{
		Values: values,
		Categoricals: map[string]string{
			"crop_type":    normaliseCrop(in.CropType),
			"soil_type":    normaliseSoil(in.SoilType),
			"growth_stage": normaliseStage(in.GrowthStage),
		},
		Meta: meta,
	}
}

func featureName(format string, hours int) string {
	return fmt.Sprintf(format, hours)
}

// Vectorise flattens a context into the ordered feature map.
func Vectorise(context FeatureContext) map[string]*float64 {
	vector := make(map[string]*float64, len(NumericFeatures)+20)
	for _, name := range NumericFeatures {
		vector[name] = context.Values[name]
	}
	for _, feature := range CategoricalFeatures {
		value := context.Categoricals[feature]
		if value == "" {
			value = "other"
		}
		for _, candidate := range vocabFor(feature) {
			key := feature + "=" + candidate
			if candidate == value {
				one := 1.0
				vector[key] = &one
			} else {
				zero := 0.0
				vector[key] = &zero
			}
		}
	}
	return vector
}

// FeatureNames returns the full, ordered feature list (numeric features
// followed by one-hot categorical keys) matching Forest.Features order.
func FeatureNames() []string {
	names := make([]string, 0, len(NumericFeatures)+len(CategoricalFeatures)*8)
	names = append(names, NumericFeatures...)
	for _, feature := range CategoricalFeatures {
		for _, candidate := range vocabFor(feature) {
			names = append(names, feature+"="+candidate)
		}
	}
	return names
}

// FindHorizonTarget mirrors find_horizon_target(): the first reading at or
// after the horizon that is within the tolerance window.
func FindHorizonTarget(readings []Reading, atTime time.Time, horizonHours, toleranceHours int) (time.Time, float64, bool) {
	at := atTime.UTC()
	low := at.Add(time.Duration(horizonHours) * time.Hour)
	high := at.Add(time.Duration(horizonHours+toleranceHours) * time.Hour)
	type candidate struct {
		recorded time.Time
		moisture float64
	}
	candidates := []candidate{}
	for _, reading := range readings {
		recorded := reading.RecordedAt.UTC()
		if recorded.Before(low) || recorded.After(high) {
			continue
		}
		candidates = append(candidates, candidate{recorded: recorded, moisture: reading.MoisturePercentage})
	}
	if len(candidates) == 0 {
		return time.Time{}, 0, false
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].recorded.Before(candidates[j].recorded) })
	return candidates[0].recorded, candidates[0].moisture, true
}

// PersistenceBaseline predicts the current moisture at the horizon.
func PersistenceBaseline(context FeatureContext) *float64 {
	return context.Values["current_moisture"]
}

// LinearTrendBaseline extrapolates the average recent trend per hour.
func LinearTrendBaseline(context FeatureContext, horizonHours int) *float64 {
	current := context.Values["current_moisture"]
	if current == nil {
		return nil
	}
	deltas := []struct {
		hours int
		value *float64
	}{
		{6, context.Values["moisture_delta_6h"]},
		{12, context.Values["moisture_delta_12h"]},
		{24, context.Values["moisture_delta_24h"]},
	}
	sumDelta, count, sumHours := 0.0, 0, 0.0
	for _, delta := range deltas {
		if delta.value == nil {
			continue
		}
		sumDelta += *delta.value
		sumHours += float64(delta.hours)
		count++
	}
	if count == 0 {
		value := *current
		return &value
	}
	averageDelta := sumDelta / float64(count)
	averageHours := math.Max(1.0, sumHours/float64(count))
	value := *current + averageDelta/averageHours*float64(horizonHours)
	return &value
}
