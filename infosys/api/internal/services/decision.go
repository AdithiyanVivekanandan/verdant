package services

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"verdant/api/internal/ml"
	"verdant/api/internal/models"
	"verdant/api/internal/pyfmt"
)

type DecisionCategory string

const (
	DecisionIrrigationNeeded   DecisionCategory = "irrigation_needed"
	DecisionMonitorClosely     DecisionCategory = "monitor_closely"
	DecisionCanPostpone        DecisionCategory = "can_postpone"
	DecisionExcessMoistureRisk DecisionCategory = "excess_moisture_risk"
	DecisionInsufficientData   DecisionCategory = "insufficient_data"
)

// FarmerStatus expresses the truthful, plain-language 6-state field status.
type FarmerStatus string

const (
	StatusIrrigationRecommended  FarmerStatus = "irrigation_recommended"
	StatusCheckBeforeWatering    FarmerStatus = "check_before_watering"
	StatusNoWateringNeeded       FarmerStatus = "no_watering_needed"
	StatusPossibleExcessMoisture FarmerStatus = "possible_excess_moisture"
	StatusMeasurementNeeded      FarmerStatus = "measurement_needed"
	StatusSensorAttention        FarmerStatus = "sensor_needs_attention"
)

type ReadingPoint struct {
	RecordedAt string   `json:"recorded_at"`
	Moisture   float64  `json:"moisture_percentage"`
	SoilTemp   *float64 `json:"soil_temperature,omitempty"`
	Source     string   `json:"source"`
}

// FieldDecision is the authoritative, deterministic irrigation assessment for a single field.
type FieldDecision struct {
	FieldID          int              `json:"field_id"`
	FieldName        string           `json:"field_name"`
	CropType         string           `json:"crop_type"`
	SoilType         string           `json:"soil_type"`
	GrowthStage      string           `json:"growth_stage"`
	AreaAcres        float64          `json:"area_acres"`
	Location         string           `json:"location"`
	HasCoordinates   bool             `json:"has_coordinates"`
	DecisionCategory DecisionCategory `json:"decision_category"`
	DecisionLabel    string           `json:"decision_label"`
	StatusCode       FarmerStatus     `json:"status_code"`
	StatusLabel      string           `json:"status_label"`
	PriorityRank     int              `json:"priority_rank"`
	UrgencyScore     float64          `json:"urgency_score"`

	// Plain-language & progressive-disclosure communication
	PlainSummary             string `json:"plain_summary"`
	ExpandedExplanation      string `json:"expanded_explanation"`
	ActionPrompt             string `json:"action_prompt"`
	ActionKind               string `json:"action_kind"` // record_reading | check_sensor | add_location | irrigate | inspect_drainage | view_field
	OverIrrigationAssessment string `json:"over_irrigation_assessment,omitempty"`

	// Soil & Sensor measurements + independent data quality
	CurrentMoisture        *float64 `json:"current_moisture"`
	PredictedMoisture24h   *float64 `json:"predicted_moisture_24h"`
	RawModelPrediction     *float64 `json:"raw_model_prediction,omitempty"`
	ModelOutOfDistribution bool     `json:"model_out_of_distribution"`
	PredictionBaselineAt   *string  `json:"prediction_baseline_at,omitempty"`
	MoistureTrendPPPerDay  *float64 `json:"moisture_trend_pp_per_day"`
	SoilTemperatureC       *float64 `json:"soil_temperature_c,omitempty"`
	ThresholdLow           float64  `json:"threshold_low"`
	ThresholdHigh          float64  `json:"threshold_high"`
	ThresholdCropBand      bool     `json:"threshold_crop_band"`
	ThresholdSoilAdjusted  bool     `json:"threshold_soil_adjusted"`
	ThresholdNote          string   `json:"threshold_note,omitempty"`
	FieldCapacity          *float64 `json:"field_capacity,omitempty"`
	WiltingPoint           *float64 `json:"wilting_point,omitempty"`
	DataFreshness          string   `json:"data_freshness"`
	DataQualityStatus      string   `json:"data_quality_status"` // current | aging | stale | missing
	DataQualityLabel       string   `json:"data_quality_label"`
	ReliableForDecision    bool     `json:"reliable_for_decision"`
	ReadingAgeHours        *float64 `json:"reading_age_hours,omitempty"`
	LastReadingAt          *string  `json:"last_reading_at,omitempty"`
	ReadingSource          *string  `json:"reading_source,omitempty"`
	SensorIdentifiers      []string `json:"sensor_identifiers"`
	SensorHealthy          bool     `json:"sensor_healthy"`
	SensorHealthNote       string   `json:"sensor_health_note"`

	// Weather observations vs forecasts
	WeatherAvailable    bool     `json:"weather_available"`
	WeatherCached       bool     `json:"weather_cached"`
	WeatherSourceLabel  string   `json:"weather_source_label"`
	WeatherRecordedAt   *string  `json:"weather_recorded_at,omitempty"`
	TemperatureC        *float64 `json:"temperature_c,omitempty"`
	HumidityPct         *float64 `json:"humidity_pct,omitempty"`
	WindSpeedMS         *float64 `json:"wind_speed_ms,omitempty"`
	Conditions          *string  `json:"conditions,omitempty"`
	ObservedRainMM      *float64 `json:"observed_rain_mm,omitempty"`
	Forecast24hRainMM   *float64 `json:"forecast_24h_rain_mm,omitempty"`
	Forecast24hRainProb *float64 `json:"forecast_24h_rain_prob,omitempty"`
	Forecast72hRainMM   *float64 `json:"forecast_72h_rain_mm,omitempty"`
	ET0MMPerDay         *float64 `json:"et0_mm_per_day,omitempty"`
	ETcMMPerDay         *float64 `json:"etc_mm_per_day,omitempty"`
	KC                  *float64 `json:"kc,omitempty"`

	// FAO-56 & Irrigation
	FAO56NetMM             *float64 `json:"fao56_net_mm,omitempty"`
	FAO56GrossLitres       *float64 `json:"fao56_gross_litres,omitempty"`
	EffectiveRainfallMM    *float64 `json:"effective_rainfall_mm,omitempty"`
	DepletionMM            *float64 `json:"depletion_mm,omitempty"`
	RecommendedDurationMin *float64 `json:"recommended_duration_min,omitempty"`
	LastIrrigationAt       *string  `json:"last_irrigation_at,omitempty"`
	HoursSinceIrrigation   *float64 `json:"hours_since_irrigation,omitempty"`
	WaterUsed7dLitres      float64  `json:"water_used_7d_litres"`
	IrrigationEvents7d     int      `json:"irrigation_events_7d"`
	UnmeasuredEvents7d     int      `json:"unmeasured_events_7d"`

	// Confidence & Evidence
	Confidence             string   `json:"confidence"` // high | medium | low
	ConfidenceText         string   `json:"confidence_text"`
	ConfidenceScore        float64  `json:"confidence_score"`
	ModelUsed              string   `json:"model_used"`
	ModelStatus            string   `json:"model_status"`
	Reasons                []string `json:"reasons"`
	WeatherInfluence       string   `json:"weather_influence"`
	MissingOrStaleWarnings []string `json:"missing_or_stale_warnings"`
	NextSteps              []string `json:"next_steps"`

	// Chart-ready series (not always serialized in summary unless needed)
	RecentReadings []ReadingPoint `json:"recent_readings,omitempty"`
	ForecastDays   []ForecastDay  `json:"forecast_days,omitempty"`
	ForecastSlots  []ForecastSlot `json:"forecast_slots,omitempty"`

	// Explainable Irrigation Intelligence (AWC, 4-part reasoning, provenance, eligibility)
	EligibleForRecommendation bool                          `json:"eligible_for_recommendation"`
	EligibilityReason         string                        `json:"eligibility_reason,omitempty"`
	AWC                       *AWCBreakdown                 `json:"awc,omitempty"`
	ReasoningBreakdown        *ScientificReasoningBreakdown `json:"reasoning_breakdown,omitempty"`
	Provenance                *DecisionProvenance           `json:"provenance,omitempty"`
}

type FarmEvaluation struct {
	UserID                     string          `json:"user_id"`
	EvaluatedAt                string          `json:"evaluated_at"`
	HorizonDays                int             `json:"horizon_days"`
	TotalFields                int             `json:"total_fields"`
	IrrigationNeededCount      int             `json:"irrigation_needed_count"`
	MonitorCloselyCount        int             `json:"monitor_closely_count"`
	CanPostponeCount           int             `json:"can_postpone_count"`
	ExcessMoistureCount        int             `json:"excess_moisture_count"`
	InsufficientDataCount      int             `json:"insufficient_data_count"`
	IrrigationRecommendedCount int             `json:"irrigation_recommended_count"`
	CheckBeforeWateringCount   int             `json:"check_before_watering_count"`
	NoWateringNeededCount      int             `json:"no_watering_needed_count"`
	PossibleExcessCount        int             `json:"possible_excess_count"`
	MeasurementNeededCount     int             `json:"measurement_needed_count"`
	SensorNeedsAttentionCount  int             `json:"sensor_needs_attention_count"`
	WaterUsedThisWeekL         float64         `json:"water_used_this_week_litres"`
	WaterUsedPrevWeekL         float64         `json:"water_used_prev_week_litres"`
	Decisions                  []FieldDecision `json:"decisions"`
}

func StatusLabelFor(status FarmerStatus) string {
	switch status {
	case StatusIrrigationRecommended:
		return "Irrigation recommended"
	case StatusCheckBeforeWatering:
		return "Check before watering"
	case StatusNoWateringNeeded:
		return "No watering needed now"
	case StatusPossibleExcessMoisture:
		return "Possible excess moisture"
	case StatusMeasurementNeeded:
		return "Measurement needed"
	case StatusSensorAttention:
		return "Sensor needs attention"
	default:
		return "Check before watering"
	}
}

func DecisionLabelFor(cat DecisionCategory) string {
	switch cat {
	case DecisionIrrigationNeeded:
		return "Irrigation recommended"
	case DecisionMonitorClosely:
		return "Check before watering"
	case DecisionCanPostpone:
		return "No watering needed now"
	case DecisionExcessMoistureRisk:
		return "Possible excess moisture"
	default:
		return "Measurement needed"
	}
}

type preloadedFieldData struct {
	sensors     map[int][]string
	readings    map[int][]models.Reading
	events      map[int][]models.IrrigationEventRow
	settings    map[int]models.SettingsRow
	hasSettings map[int]bool
	weather     map[int][]ml.Weather
}

func batchPreloadFieldData(ctx context.Context, pool *pgxpool.Pool, userID string, fieldIDs []int, now time.Time) preloadedFieldData {
	pre := preloadedFieldData{
		sensors:     make(map[int][]string),
		readings:    make(map[int][]models.Reading),
		events:      make(map[int][]models.IrrigationEventRow),
		settings:    make(map[int]models.SettingsRow),
		hasSettings: make(map[int]bool),
		weather:     make(map[int][]ml.Weather),
	}
	if len(fieldIDs) == 0 || pool == nil {
		return pre
	}
	ids := make([]int32, len(fieldIDs))
	for i, id := range fieldIDs {
		ids[i] = int32(id)
	}

	var wg sync.WaitGroup
	var mu sync.Mutex

	// 1. Batch sensors across all fields
	wg.Add(1)
	go func() {
		defer wg.Done()
		if sRows, err := pool.Query(ctx, `SELECT field_id, sensor_identifier FROM sensors WHERE field_id = ANY($1::int[]) ORDER BY field_id, sensor_identifier`, ids); err == nil {
			defer sRows.Close()
			local := make(map[int][]string)
			for sRows.Next() {
				var fid int
				var sid string
				if sRows.Scan(&fid, &sid) == nil {
					local[fid] = append(local[fid], sid)
				}
			}
			mu.Lock()
			pre.sensors = local
			mu.Unlock()
		}
	}()

	// 2. Batch top-60 recent readings per field via window function
	wg.Add(1)
	go func() {
		defer wg.Done()
		q := `SELECT id, field_id, sensor_id, sensor_identifier, moisture_percentage, soil_temperature,
		             source, recorded_at, ingested_at, validation_status
		      FROM (
		          SELECT r.id, r.field_id, r.sensor_id, s.sensor_identifier, r.moisture_percentage, r.soil_temperature,
		                 r.source, r.recorded_at, r.ingested_at, r.validation_status,
		                 ROW_NUMBER() OVER (PARTITION BY r.field_id ORDER BY r.recorded_at DESC) AS rn
		          FROM sensor_readings r
		          LEFT JOIN sensors s ON s.id = r.sensor_id
		          WHERE r.field_id = ANY($1::int[])
		      ) ranked WHERE rn <= 60 ORDER BY field_id, recorded_at DESC`
		if rRows, err := pool.Query(ctx, q, ids); err == nil {
			defer rRows.Close()
			local := make(map[int][]models.Reading)
			for rRows.Next() {
				var r models.Reading
				if rRows.Scan(&r.ID, &r.FieldID, &r.SensorID, &r.SensorIdentifier, &r.MoisturePercentage,
					&r.SoilTemperature, &r.Source, &r.RecordedAt, &r.IngestedAt, &r.ValidationStatus) == nil {
					local[r.FieldID] = append(local[r.FieldID], r)
				}
			}
			mu.Lock()
			pre.readings = local
			mu.Unlock()
		}
	}()

	// 3. Batch top-40 irrigation events per field
	wg.Add(1)
	go func() {
		defer wg.Done()
		q := `SELECT field_id, start_time, duration_minutes, water_volume_litres
		      FROM (
		          SELECT field_id, start_time, duration_minutes, water_volume_litres,
		                 ROW_NUMBER() OVER (PARTITION BY field_id ORDER BY start_time DESC) AS rn
		          FROM irrigation_events
		          WHERE field_id = ANY($1::int[]) AND user_id = $2::uuid
		      ) ranked WHERE rn <= 40 ORDER BY field_id, start_time DESC`
		if eRows, err := pool.Query(ctx, q, ids, userID); err == nil {
			defer eRows.Close()
			local := make(map[int][]models.IrrigationEventRow)
			for eRows.Next() {
				var fid int
				var e models.IrrigationEventRow
				if eRows.Scan(&fid, &e.StartTime, &e.DurationMinutes, &e.WaterVolumeLitres) == nil {
					local[fid] = append(local[fid], e)
				}
			}
			mu.Lock()
			pre.events = local
			mu.Unlock()
		}
	}()

	// 4. Batch irrigation settings across all fields
	wg.Add(1)
	go func() {
		defer wg.Done()
		if stRows, err := pool.Query(ctx, `SELECT field_id, application_method, application_rate_litres_per_hour, application_efficiency, water_source FROM field_irrigation_settings WHERE field_id = ANY($1::int[])`, ids); err == nil {
			defer stRows.Close()
			local := make(map[int]models.SettingsRow)
			has := make(map[int]bool)
			for stRows.Next() {
				var fid int
				var sr models.SettingsRow
				if stRows.Scan(&fid, &sr.ApplicationMethod, &sr.ApplicationRateLitresPerHour, &sr.ApplicationEfficiency, &sr.WaterSource) == nil {
					local[fid] = sr
					has[fid] = true
				}
			}
			mu.Lock()
			pre.settings = local
			pre.hasSettings = has
			mu.Unlock()
		}
	}()

	// 5. Batch 72h historical weather across all fields
	wg.Add(1)
	go func() {
		defer wg.Done()
		if wRows, err := pool.Query(ctx, `SELECT field_id, temperature, humidity, wind_speed, rainfall_probability, rainfall, provider, recorded_at FROM weather_records WHERE field_id = ANY($1::int[]) AND recorded_at >= $2 ORDER BY field_id, recorded_at`, ids, now.Add(-72*time.Hour)); err == nil {
			defer wRows.Close()
			local := make(map[int][]ml.Weather)
			for wRows.Next() {
				var fid int
				var w models.WeatherRow
				if wRows.Scan(&fid, &w.Temperature, &w.Humidity, &w.WindSpeed, &w.RainfallProbability, &w.Rainfall, &w.Provider, &w.RecordedAt) == nil {
					local[fid] = append(local[fid], ml.Weather{
						RecordedAt: w.RecordedAt, Temperature: w.Temperature, Humidity: w.Humidity,
						WindSpeed: w.WindSpeed, RainfallProbability: w.RainfallProbability, Rainfall: w.Rainfall, Provider: w.Provider,
					})
				}
			}
			mu.Lock()
			pre.weather = local
			mu.Unlock()
		}
	}()

	wg.Wait()
	return pre
}

func EvaluateFarmDecisions(ctx context.Context, pool *pgxpool.Pool, weatherSvc *WeatherService, userID string, horizonDays int, now time.Time) (FarmEvaluation, error) {
	rows, err := pool.Query(ctx,
		`SELECT id, user_id::text, field_name, farmer_name, location, village, district, state,
		 latitude, longitude, area_acres, crop_type, soil_type, growth_stage, sowing_date, created_at, updated_at
		 FROM fields WHERE user_id = $1::uuid ORDER BY id`, userID)
	if err != nil {
		return FarmEvaluation{}, err
	}
	defer rows.Close()

	var fields []models.Field
	var fieldIDs []int
	for rows.Next() {
		var f models.Field
		if scanErr := rows.Scan(&f.ID, &f.UserID, &f.FieldName, &f.FarmerName, &f.Location, &f.Village,
			&f.District, &f.State, &f.Latitude, &f.Longitude, &f.AreaAcres, &f.CropType, &f.SoilType,
			&f.GrowthStage, &f.SowingDate, &f.CreatedAt, &f.UpdatedAt); scanErr == nil {
			fields = append(fields, f)
			fieldIDs = append(fieldIDs, f.ID)
		}
	}

	pre := batchPreloadFieldData(ctx, pool, userID, fieldIDs, now)

	decisions := make([]FieldDecision, len(fields))
	var wg sync.WaitGroup
	for i, f := range fields {
		wg.Add(1)
		go func(idx int, field models.Field) {
			defer wg.Done()
			decisions[idx] = evaluateFieldDecisionWithPreload(ctx, pool, weatherSvc, field, horizonDays, now, &pre)
		}(i, f)
	}
	wg.Wait()

	sort.SliceStable(decisions, func(i, j int) bool {
		if decisions[i].UrgencyScore != decisions[j].UrgencyScore {
			return decisions[i].UrgencyScore > decisions[j].UrgencyScore
		}
		return decisions[i].FieldID < decisions[j].FieldID
	})

	eval := FarmEvaluation{
		UserID:      userID,
		EvaluatedAt: pyfmt.Iso(now),
		HorizonDays: horizonDays,
		TotalFields: len(decisions),
	}
	for i := range decisions {
		decisions[i].PriorityRank = i + 1
		switch decisions[i].DecisionCategory {
		case DecisionIrrigationNeeded:
			eval.IrrigationNeededCount++
		case DecisionMonitorClosely:
			eval.MonitorCloselyCount++
		case DecisionCanPostpone:
			eval.CanPostponeCount++
		case DecisionExcessMoistureRisk:
			eval.ExcessMoistureCount++
		case DecisionInsufficientData:
			eval.InsufficientDataCount++
		}
		switch decisions[i].StatusCode {
		case StatusIrrigationRecommended:
			eval.IrrigationRecommendedCount++
		case StatusCheckBeforeWatering:
			eval.CheckBeforeWateringCount++
		case StatusNoWateringNeeded:
			eval.NoWateringNeededCount++
		case StatusPossibleExcessMoisture:
			eval.PossibleExcessCount++
		case StatusMeasurementNeeded:
			eval.MeasurementNeededCount++
		case StatusSensorAttention:
			eval.SensorNeedsAttentionCount++
		}
	}
	eval.Decisions = decisions

	// Compute 7d vs prev-7d measured farm water consumption
	weekStart := now.Add(-7 * 24 * time.Hour)
	prevWeekStart := now.Add(-14 * 24 * time.Hour)
	var thisWeek, prevWeek float64
	_ = pool.QueryRow(ctx,
		`SELECT
		 COALESCE(SUM(CASE WHEN start_time >= $2 THEN water_volume_litres ELSE 0 END), 0),
		 COALESCE(SUM(CASE WHEN start_time >= $3 AND start_time < $2 THEN water_volume_litres ELSE 0 END), 0)
		 FROM irrigation_events WHERE user_id = $1::uuid AND water_volume_litres IS NOT NULL AND start_time >= $3`,
		userID, weekStart, prevWeekStart).Scan(&thisWeek, &prevWeek)
	eval.WaterUsedThisWeekL = PyRound(thisWeek, 1)
	eval.WaterUsedPrevWeekL = PyRound(prevWeek, 1)

	return eval, nil
}

func EvaluateFieldDecision(ctx context.Context, pool *pgxpool.Pool, weatherSvc *WeatherService, field models.Field, horizonDays int, now time.Time) FieldDecision {
	return evaluateFieldDecisionWithPreload(ctx, pool, weatherSvc, field, horizonDays, now, nil)
}

func evaluateFieldDecisionWithPreload(ctx context.Context, pool *pgxpool.Pool, weatherSvc *WeatherService, field models.Field, horizonDays int, now time.Time, pre *preloadedFieldData) FieldDecision {
	thresholds := ThresholdsFor(field.CropType, field.SoilType)
	d := FieldDecision{
		FieldID:                field.ID,
		FieldName:              field.FieldName,
		CropType:               field.CropType,
		SoilType:               field.SoilType,
		GrowthStage:            field.GrowthStage,
		AreaAcres:              field.AreaAcres,
		Location:               field.Location,
		HasCoordinates:         field.Latitude != nil && field.Longitude != nil,
		ThresholdLow:           thresholds.Low,
		ThresholdHigh:          thresholds.High,
		ThresholdCropBand:      thresholds.CropBand,
		ThresholdSoilAdjusted:  thresholds.SoilAdjusted,
		ThresholdNote:          thresholds.Note,
		SensorIdentifiers:      []string{},
		Reasons:                []string{},
		MissingOrStaleWarnings: []string{},
		NextSteps:              []string{},
	}

	// 1. Sensors linked to this field
	if pre != nil {
		if sids := pre.sensors[field.ID]; len(sids) > 0 {
			d.SensorIdentifiers = append(d.SensorIdentifiers, sids...)
		}
	} else if sRows, err := pool.Query(ctx, `SELECT sensor_identifier FROM sensors WHERE field_id = $1 ORDER BY sensor_identifier`, field.ID); err == nil {
		defer sRows.Close()
		for sRows.Next() {
			var sid string
			if err := sRows.Scan(&sid); err == nil {
				d.SensorIdentifiers = append(d.SensorIdentifiers, sid)
			}
		}
	}

	// 2. Recent sensor readings (up to 60 in last 14 days for RF + chart + anomaly quarantine)
	var rawReadings []models.Reading
	if pre != nil {
		rawReadings = pre.readings[field.ID]
	} else if rRows, err := pool.Query(ctx,
		`SELECT r.id, r.field_id, r.sensor_id, s.sensor_identifier, r.moisture_percentage, r.soil_temperature,
		 r.source, r.recorded_at, r.ingested_at, r.validation_status
		 FROM sensor_readings r LEFT JOIN sensors s ON s.id = r.sensor_id
		 WHERE r.field_id = $1 ORDER BY r.recorded_at DESC LIMIT 60`, field.ID); err == nil {
		defer rRows.Close()
		for rRows.Next() {
			var r models.Reading
			if err := rRows.Scan(&r.ID, &r.FieldID, &r.SensorID, &r.SensorIdentifier, &r.MoisturePercentage,
				&r.SoilTemperature, &r.Source, &r.RecordedAt, &r.IngestedAt, &r.ValidationStatus); err == nil {
				rawReadings = append(rawReadings, r)
			}
		}
	}

	// 3. Irrigation events + settings (loaded before quarantine so spike checks know about recent watering)
	var events []models.IrrigationEventRow
	cutoff7d := now.Add(-7 * 24 * time.Hour)
	if pre != nil {
		events = pre.events[field.ID]
		for _, e := range events {
			if !e.StartTime.Before(cutoff7d) {
				d.IrrigationEvents7d++
				if e.WaterVolumeLitres != nil {
					d.WaterUsed7dLitres += *e.WaterVolumeLitres
				} else {
					d.UnmeasuredEvents7d++
				}
			}
		}
	} else if eRows, err := pool.Query(ctx,
		`SELECT start_time, duration_minutes, water_volume_litres FROM irrigation_events
		 WHERE field_id = $1 AND user_id = $2::uuid ORDER BY start_time DESC LIMIT 40`, field.ID, field.UserID); err == nil {
		defer eRows.Close()
		for eRows.Next() {
			var e models.IrrigationEventRow
			if err := eRows.Scan(&e.StartTime, &e.DurationMinutes, &e.WaterVolumeLitres); err == nil {
				events = append(events, e)
				if !e.StartTime.Before(cutoff7d) {
					d.IrrigationEvents7d++
					if e.WaterVolumeLitres != nil {
						d.WaterUsed7dLitres += *e.WaterVolumeLitres
					} else {
						d.UnmeasuredEvents7d++
					}
				}
			}
		}
	}
	d.WaterUsed7dLitres = PyRound(d.WaterUsed7dLitres, 1)
	if len(events) > 0 {
		lastIso := pyfmt.Iso(events[0].StartTime)
		d.LastIrrigationAt = &lastIso
		hrs := PyRound(now.Sub(events[0].StartTime.UTC()).Hours(), 1)
		d.HoursSinceIrrigation = &hrs
	}

	var settings models.SettingsRow
	var hasSettings bool
	if pre != nil {
		settings = pre.settings[field.ID]
		hasSettings = pre.hasSettings[field.ID]
	} else {
		hasSettings = pool.QueryRow(ctx,
			`SELECT application_method, application_rate_litres_per_hour, application_efficiency, water_source
			 FROM field_irrigation_settings WHERE field_id = $1`, field.ID).
			Scan(&settings.ApplicationMethod, &settings.ApplicationRateLitresPerHour, &settings.ApplicationEfficiency, &settings.WaterSource) == nil
	}

	// 4. Weather observation + forecast (provider-independent cached service)
	var curWeather CurrentWeatherResult
	var fcWeather ForecastWeatherResult
	var mlWeather []ml.Weather
	if weatherSvc != nil && field.Latitude != nil && field.Longitude != nil {
		var wWg sync.WaitGroup
		wWg.Add(2)
		go func() {
			defer wWg.Done()
			curWeather = weatherSvc.GetCurrent(ctx, field, false)
		}()
		go func() {
			defer wWg.Done()
			fcWeather = weatherSvc.GetForecast(ctx, field, false)
		}()
		wWg.Wait()
		d.WeatherAvailable = curWeather.Available || fcWeather.Available
		d.WeatherCached = curWeather.Cached || fcWeather.Cached
		if curWeather.Available {
			d.WeatherRecordedAt = curWeather.RecordedAt
			d.TemperatureC = curWeather.Temperature
			d.HumidityPct = curWeather.Humidity
			d.WindSpeedMS = curWeather.WindSpeed
			d.Conditions = curWeather.Conditions
			d.ObservedRainMM = &curWeather.Rainfall
			recAt := now
			if curWeather.RecordedAt != nil {
				if parsed, err := time.Parse(time.RFC3339Nano, *curWeather.RecordedAt); err == nil {
					recAt = parsed
				}
			}
			mlWeather = append(mlWeather, ml.Weather{
				RecordedAt:          recAt,
				Temperature:         curWeather.Temperature,
				Humidity:            curWeather.Humidity,
				WindSpeed:           curWeather.WindSpeed,
				RainfallProbability: &curWeather.RainfallProbability,
				Rainfall:            &curWeather.Rainfall,
				Provider:            curWeather.Source,
			})
		}
		if fcWeather.Available {
			d.ForecastDays = fcWeather.Forecast
			d.ForecastSlots = fcWeather.Hourly
			d.Forecast24hRainMM = &fcWeather.Next24hRainMM
			d.Forecast24hRainProb = &fcWeather.Next24hMaxRainPop
			d.Forecast72hRainMM = &fcWeather.Next72hRainMM
			if len(fcWeather.Hourly) > 0 {
				slot := fcWeather.Hourly[0]
				if ts, err := time.Parse(time.RFC3339Nano, slot.Timestamp); err == nil {
					t := slot.Temperature
					h := slot.Humidity
					w := slot.WindSpeed
					p := slot.RainfallProbability
					r := fcWeather.Next24hRainMM
					mlWeather = append(mlWeather, ml.Weather{
						RecordedAt:          ts,
						Temperature:         &t,
						Humidity:            &h,
						WindSpeed:           &w,
						RainfallProbability: &p,
						Rainfall:            &r,
						Provider:            fcWeather.Source,
					})
				}
			}
		}
	}
	if !d.HasCoordinates {
		d.WeatherSourceLabel = "No location saved for this field"
		d.MissingOrStaleWarnings = append(d.MissingOrStaleWarnings,
			"Field location (GPS coordinates) is not added yet, so local weather and rain forecast are unavailable.")
	} else if !d.WeatherAvailable {
		d.WeatherSourceLabel = "Local weather unavailable"
		d.MissingOrStaleWarnings = append(d.MissingOrStaleWarnings,
			"Live weather service is currently unreachable and no recent cached forecast exists.")
	} else if curWeather.ObservationType == "historical_db" || fcWeather.ObservationType == "historical_db" {
		d.WeatherSourceLabel = fmt.Sprintf("Saved weather history for %s", d.FieldName)
		d.MissingOrStaleWarnings = append(d.MissingOrStaleWarnings,
			"Showing older saved weather records while live forecast could not be updated.")
	} else if d.WeatherCached {
		d.WeatherSourceLabel = fmt.Sprintf("Cached %s data for %s", weatherProviderDisplay(curWeather.Source, fcWeather.Source), d.FieldName)
	} else {
		d.WeatherSourceLabel = fmt.Sprintf("Live %s data for %s", weatherProviderDisplay(curWeather.Source, fcWeather.Source), d.FieldName)
	}

	if pre != nil {
		if pw := pre.weather[field.ID]; len(pw) > 0 {
			mlWeather = append(mlWeather, pw...)
		}
	} else if wRows, err := pool.Query(ctx,
		`SELECT temperature, humidity, wind_speed, rainfall_probability, rainfall, provider, recorded_at
		 FROM weather_records WHERE field_id = $1 AND recorded_at >= $2 ORDER BY recorded_at`, field.ID, now.Add(-72*time.Hour)); err == nil {
		defer wRows.Close()
		for wRows.Next() {
			var w models.WeatherRow
			if err := wRows.Scan(&w.Temperature, &w.Humidity, &w.WindSpeed, &w.RainfallProbability, &w.Rainfall, &w.Provider, &w.RecordedAt); err == nil {
				mlWeather = append(mlWeather, ml.Weather{
					RecordedAt: w.RecordedAt, Temperature: w.Temperature, Humidity: w.Humidity,
					WindSpeed: w.WindSpeed, RainfallProbability: w.RainfallProbability, Rainfall: w.Rainfall, Provider: w.Provider,
				})
			}
		}
	}

	// 5. Sensor anomaly quarantine + freshness + flatline gate
	qRes := QuarantineSensorReadings(rawReadings, events, mlWeather)
	readings := qRes.CleanReadings

	chronoReadings := make([]models.Reading, len(readings))
	for i := range readings {
		chronoReadings[i] = readings[len(readings)-1-i]
	}
	for _, r := range chronoReadings {
		d.RecentReadings = append(d.RecentReadings, ReadingPoint{
			RecordedAt: pyfmt.Iso(r.RecordedAt),
			Moisture:   PyRound(r.MoisturePercentage, 1),
			SoilTemp:   r.SoilTemperature,
			Source:     r.Source,
		})
	}

	if len(readings) == 0 {
		d.DataFreshness = "missing"
		d.DataQualityStatus = "missing"
		if qRes.QuarantineReason != "" {
			d.DataQualityStatus = "quarantined"
			d.DataQualityLabel = "Sensor reading quarantined"
			d.SensorHealthNote = qRes.QuarantineReason
			d.MissingOrStaleWarnings = append(d.MissingOrStaleWarnings, qRes.QuarantineReason)
		} else {
			d.DataQualityLabel = "No soil reading yet"
			d.SensorHealthNote = "No soil moisture measurement recorded yet."
		}
		d.ReliableForDecision = false
		d.SensorHealthy = false
	} else {
		latest := readings[0]
		usesSensor := len(d.SensorIdentifiers) > 0 || latest.SensorID != nil || latest.Source == "iot_sensor" || latest.Source == "iot_probe"
		freshness, ageH := ReadingFreshness(&latest.RecordedAt, usesSensor, now)
		d.DataFreshness = freshness
		d.ReadingAgeHours = ageH
		iso := pyfmt.Iso(latest.RecordedAt)
		d.LastReadingAt = &iso
		d.ReadingSource = &latest.Source
		mVal := PyRound(latest.MoisturePercentage, 1)
		d.CurrentMoisture = &mVal
		d.SoilTemperatureC = latest.SoilTemperature

		if qRes.QuarantineReason != "" {
			d.DataQualityStatus = "quarantined"
			d.DataQualityLabel = "Sensor anomaly detected"
			d.ReliableForDecision = false
			d.SensorHealthy = false
			d.SensorHealthNote = qRes.QuarantineReason
			d.MissingOrStaleWarnings = append(d.MissingOrStaleWarnings, qRes.QuarantineReason)
		} else if freshness == "stale" {
			d.DataQualityStatus = "stale"
			d.DataQualityLabel = fmt.Sprintf("Last soil reading is old (%s)", formatAgeWords(*ageH))
			d.ReliableForDecision = false
			d.SensorHealthy = false
			d.SensorHealthNote = fmt.Sprintf("Last soil reading was %s (%s). It is too old to rely on.", iso[:10], formatAgeWords(*ageH))
			d.MissingOrStaleWarnings = append(d.MissingOrStaleWarnings, d.SensorHealthNote)
		} else if qRes.Flatline {
			d.DataQualityStatus = "stale"
			d.DataQualityLabel = "Sensor readings unchanged"
			d.ReliableForDecision = false
			d.SensorHealthy = false
			d.SensorHealthNote = "Sensor values did not change across several readings; check sensor probe or battery."
			d.MissingOrStaleWarnings = append(d.MissingOrStaleWarnings, d.SensorHealthNote)
		} else if freshness == "delayed" {
			d.DataQualityStatus = "aging"
			d.DataQualityLabel = fmt.Sprintf("Reading is getting old (%s)", formatAgeWords(*ageH))
			d.ReliableForDecision = false
			d.SensorHealthy = true
			d.SensorHealthNote = fmt.Sprintf("Last reading taken %s; confirm in the field before watering.", formatAgeWords(*ageH))
		} else {
			d.DataQualityStatus = "current"
			d.DataQualityLabel = fmt.Sprintf("Current reading (%s)", formatAgeWords(*ageH))
			d.ReliableForDecision = true
			d.SensorHealthy = true
			d.SensorHealthNote = fmt.Sprintf("Sensor measurement is current (%s).", formatAgeWords(*ageH))
		}
	}

	// 6. Run authoritative Random Forest + FAO-56 model
	mlReadings := make([]ml.Reading, len(chronoReadings))
	for i, r := range chronoReadings {
		mlReadings[i] = ml.Reading{
			ID: r.ID, MoisturePercentage: r.MoisturePercentage, SoilTemperature: r.SoilTemperature,
			RecordedAt: r.RecordedAt, SensorID: r.SensorID, Source: r.Source,
		}
	}
	mlEvents := make([]ml.IrrigationEvent, len(events))
	for i, e := range events {
		mlEvents[i] = ml.IrrigationEvent{StartTime: e.StartTime, WaterVolumeLitres: e.WaterVolumeLitres}
	}

	outcome := PredictField(PredictionInput{
		Readings:   mlReadings,
		Weather:    mlWeather,
		Irrigation: mlEvents,
		Field:      field,
		Now:        now,
	})

	d.PredictedMoisture24h = outcome.PredictedMoisture
	d.RawModelPrediction = outcome.RawModelPrediction
	d.ModelOutOfDistribution = outcome.OutOfDistribution
	d.MoistureTrendPPPerDay = outcome.MoistureTrend
	d.ModelUsed = outcome.ModelName
	d.ModelStatus = outcome.ModelStatus
	d.ConfidenceScore = outcome.Confidence
	if outcome.TargetTime != nil {
		baseline := pyfmt.Iso(*outcome.TargetTime)
		d.PredictionBaselineAt = &baseline
	}

	if outcome.Requirement != nil {
		req := outcome.Requirement
		d.FieldCapacity = req.FieldCapacity
		d.WiltingPoint = req.WiltingPoint
		d.KC = req.KC
		d.ET0MMPerDay = req.ET0MM
		if req.ET0MM != nil && req.KC != nil {
			etc := PyRound(*req.ET0MM**req.KC, 2)
			d.ETcMMPerDay = &etc
		}
		d.DepletionMM = req.DepletionMM
		d.EffectiveRainfallMM = req.EffectiveRainfallMM
		if d.DataFreshness != "stale" && d.DataFreshness != "missing" {
			d.FAO56NetMM = req.NetRequirementMM
			d.FAO56GrossLitres = req.GrossVolumeLitres

			if hasSettings && settings.ApplicationEfficiency != nil && *settings.ApplicationEfficiency > 0 && req.NetRequirementMM != nil && req.AreaHA != nil {
				grossLitres := PyRound((*req.NetRequirementMM / *settings.ApplicationEfficiency) * *req.AreaHA * 10000.0, 0)
				d.FAO56GrossLitres = &grossLitres
			}
			if hasSettings && settings.ApplicationRateLitresPerHour != nil && *settings.ApplicationRateLitresPerHour > 0 && d.FAO56GrossLitres != nil {
				d.RecommendedDurationMin = DurationMinutesForVolume(d.FAO56GrossLitres, settings.ApplicationRateLitresPerHour)
			}
		}
	}

	// If ET0 wasn't available from DB weather range, try forecast day 0 Hargreaves ET0
	if d.ET0MMPerDay == nil && len(d.ForecastDays) > 0 && d.ForecastDays[0].ET0MM != nil {
		d.ET0MMPerDay = d.ForecastDays[0].ET0MM
		if d.KC != nil {
			etc := PyRound(*d.ET0MMPerDay**d.KC, 2)
			d.ETcMMPerDay = &etc
		}
	}

	// 7. Weather-aware deterministic decision engine
	d.applyDecisionLogic(horizonDays)

	// Fetch latest soil EC / soil analysis note if available (non-blocking)
	var soilEC *float64
	var fertNote string
	if pool != nil {
		var ecVal float64
		if err := pool.QueryRow(ctx,
			`SELECT electrical_conductivity FROM sensor_readings WHERE field_id = $1 AND electrical_conductivity IS NOT NULL ORDER BY recorded_at DESC LIMIT 1`,
			field.ID,
		).Scan(&ecVal); err == nil {
			soilEC = &ecVal
		}
		var phVal *float64
		var ecSoil *float64
		if err := pool.QueryRow(ctx,
			`SELECT ph, ec_ds_m FROM soil_analyses WHERE field_id = $1 ORDER BY analyzed_at DESC LIMIT 1`,
			field.ID,
		).Scan(&phVal, &ecSoil); err == nil {
			if soilEC == nil && ecSoil != nil {
				soilEC = ecSoil
			}
			if phVal != nil {
				fertNote = fmt.Sprintf("Latest lab soil pH: %.1f.", *phVal)
			}
		}
	}
	d.populateIrrigationIntelligence(soilEC, fertNote)
	return d
}

func formatAgeWords(hours float64) string {
	if hours < 1 {
		mins := math.Max(1, math.Round(hours*60))
		return fmt.Sprintf("%.0f min ago", mins)
	}
	if hours < 36 {
		return fmt.Sprintf("%.0f hours ago", math.Round(hours))
	}
	days := math.Round(hours / 24.0)
	if days == 1 {
		return "1 day ago"
	}
	return fmt.Sprintf("%.0f days ago", days)
}

func (d *FieldDecision) assessOverIrrigation() string {
	if d.CurrentMoisture == nil {
		return "No moisture reading exists, so wet conditions cannot be checked."
	}
	cur := *d.CurrentMoisture
	if cur <= d.ThresholdHigh {
		return fmt.Sprintf("Recorded soil water (%.1f%%) is not above the upper limit (%.1f%%).", cur, d.ThresholdHigh)
	}
	// Above threshold_high -> carefully separate high reading vs active over-irrigation
	if d.DataFreshness == "stale" {
		ageTxt := "earlier"
		if d.ReadingAgeHours != nil {
			ageTxt = formatAgeWords(*d.ReadingAgeHours)
		}
		return fmt.Sprintf("The last recorded moisture (%.1f%%, %s) was above the target upper limit (%.1f%%), but current soil wetness is unknown until a fresh check is made. Active over-irrigation cannot be confirmed.", cur, ageTxt, d.ThresholdHigh)
	}
	recentWater := ""
	if d.HoursSinceIrrigation != nil && *d.HoursSinceIrrigation <= 48 {
		recentWater = fmt.Sprintf(" Irrigation was applied %.0f hours ago.", *d.HoursSinceIrrigation)
	}
	recentRain := ""
	if d.WeatherAvailable && d.Forecast24hRainMM != nil && *d.Forecast24hRainMM > 2 {
		recentRain = fmt.Sprintf(" Rain of %.1f mm is also forecast in the next 24 hours.", *d.Forecast24hRainMM)
	}
	return fmt.Sprintf("Current soil water (%.1f%%) is above the target range (%.0f–%.0f%%), showing possible excess wetness.%s%s A single high reading does not prove over-watering by itself—check surface drainage and hold irrigation until moisture settles back below %.0f%%.",
		cur, d.ThresholdLow, d.ThresholdHigh, recentWater, recentRain, d.ThresholdHigh)
}

func (d *FieldDecision) applyDecisionLogic(horizonDays int) {
	d.OverIrrigationAssessment = d.assessOverIrrigation()

	if d.DataFreshness == "missing" || d.CurrentMoisture == nil {
		d.DecisionCategory = DecisionInsufficientData
		d.StatusCode = StatusMeasurementNeeded
		d.DecisionLabel = StatusLabelFor(StatusMeasurementNeeded)
		d.StatusLabel = d.DecisionLabel
		d.UrgencyScore = 55
		d.Confidence = "low"
		d.ConfidenceText = "Not enough information yet — no soil water measurement exists for this field."
		d.PlainSummary = "No soil water reading has been recorded here yet. Add the first reading to see whether watering is needed."
		d.ExpandedExplanation = fmt.Sprintf("%s (%s on %s) has zero soil moisture measurements on record.", d.FieldName, d.CropType, d.SoilType)
		d.ActionPrompt = "Add first soil reading"
		d.ActionKind = "record_reading"
		d.Reasons = append(d.Reasons, "No soil moisture measurement is recorded for this field.")
		d.WeatherInfluence = "Weather alone cannot tell whether the soil holds enough water."
		d.NextSteps = append(d.NextSteps, "Take a quick manual soil reading or connect a sensor for this field.")
		return
	}

	if d.DataFreshness == "stale" || !d.SensorHealthy {
		d.DecisionCategory = DecisionInsufficientData
		d.StatusCode = StatusSensorAttention
		d.DecisionLabel = StatusLabelFor(StatusSensorAttention)
		d.StatusLabel = d.DecisionLabel
		d.UrgencyScore = 62
		d.Confidence = "low"
		ageWords := "over 2 days ago"
		if d.ReadingAgeHours != nil {
			ageWords = formatAgeWords(*d.ReadingAgeHours)
		}
		d.ConfidenceText = fmt.Sprintf("Low certainty — the last soil reading was taken %s.", ageWords)
		if *d.CurrentMoisture > d.ThresholdHigh {
			d.PlainSummary = fmt.Sprintf("Last reading (%s) showed high soil water (%.1f%%), above the usual %.0f–%.0f%% range, but it is too old to confirm current conditions. Check the soil before watering.",
				ageWords, *d.CurrentMoisture, d.ThresholdLow, d.ThresholdHigh)
		} else {
			d.PlainSummary = fmt.Sprintf("Soil may be dry or changed since the last reading (%.1f%%, %s). Please check the soil or sensor before watering.",
				*d.CurrentMoisture, ageWords)
		}
		d.ExpandedExplanation = fmt.Sprintf("Last recorded soil water was %.1f%% (%s). Because the reading is old, verdancy stops issuing automated watering volumes and asks for a quick soil check first.",
			*d.CurrentMoisture, ageWords)
		if len(d.SensorIdentifiers) > 0 {
			d.ActionPrompt = "Check sensor or record reading"
			d.ActionKind = "check_sensor"
		} else {
			d.ActionPrompt = "Record fresh soil check"
			d.ActionKind = "record_reading"
		}
		d.Reasons = append(d.Reasons,
			fmt.Sprintf("Last soil reading (%.1f%%) was %s and is too old for a safe watering decision.", *d.CurrentMoisture, ageWords))
		d.WeatherInfluence = "Forecast weather alone cannot tell how much water remains in the soil."
		d.NextSteps = append(d.NextSteps,
			"Check soil moisture in this field and save a fresh reading before turning on water.")
		if len(d.SensorIdentifiers) > 0 {
			d.NextSteps = append(d.NextSteps, "Verify power and signal on sensor "+d.SensorIdentifiers[0]+".")
		}
		return
	}

	cur := *d.CurrentMoisture
	pred := cur
	if d.PredictedMoisture24h != nil {
		pred = *d.PredictedMoisture24h
	}
	evalMoisture := cur
	if horizonDays >= 1 {
		evalMoisture = pred
	}

	rainMM := 0.0
	rainPop := 0.0
	if d.Forecast24hRainMM != nil {
		rainMM = *d.Forecast24hRainMM
	}
	if d.Forecast24hRainProb != nil {
		rainPop = *d.Forecast24hRainProb
	}
	if horizonDays >= 2 && d.Forecast72hRainMM != nil {
		rainMM = *d.Forecast72hRainMM
	}
	significantRainForecast := d.WeatherAvailable && rainMM >= 8.0 && rainPop >= 60.0
	effectiveForecastRain := SCSEffectiveRainfall(rainMM)

	// Possible excess moisture (fresh reading > threshold_high)
	if cur > d.ThresholdHigh {
		d.DecisionCategory = DecisionExcessMoistureRisk
		d.StatusCode = StatusPossibleExcessMoisture
		d.DecisionLabel = StatusLabelFor(StatusPossibleExcessMoisture)
		d.StatusLabel = d.DecisionLabel
		d.UrgencyScore = 58
		d.Confidence = confidenceLabel(d.ConfidenceScore, d.WeatherAvailable)
		d.ConfidenceText = "Based on a current reading above the crop's upper moisture band."
		d.PlainSummary = fmt.Sprintf("Water in the soil is high (%.1f%%, above %.0f%%). Hold watering and check drainage—this alone does not prove over-watering.",
			cur, d.ThresholdHigh)
		d.ExpandedExplanation = d.OverIrrigationAssessment
		d.ActionPrompt = "Inspect drainage & hold water"
		d.ActionKind = "inspect_drainage"
		d.Reasons = append(d.Reasons,
			fmt.Sprintf("Current soil water (%.1f%%) is above the usual upper target (%.0f%%) for %s in %s.",
				cur, d.ThresholdHigh, d.CropType, d.SoilType))
		if d.WeatherAvailable && rainMM > 0 {
			d.WeatherInfluence = fmt.Sprintf("Up to %.1f mm of rain is also possible (%.0f%% chance), so avoid extra watering.", rainMM, rainPop)
		} else {
			d.WeatherInfluence = "Skip irrigation so roots have enough air and nutrients do not wash away."
		}
		d.NextSteps = append(d.NextSteps, "Do not water today.", "Check low spots in the field for standing water.")
		return
	}

	belowCurrent := cur < d.ThresholdLow
	belowPredicted := pred < d.ThresholdLow
	severeDeficit := cur < d.ThresholdLow-4.0
	agingReading := d.DataFreshness == "delayed"

	if belowCurrent || belowPredicted || evalMoisture < d.ThresholdLow {
		if significantRainForecast && !severeDeficit {
			etc := 4.0
			if d.ETcMMPerDay != nil {
				etc = *d.ETcMMPerDay
			}
			if effectiveForecastRain >= etc {
				d.DecisionCategory = DecisionCanPostpone
				d.StatusCode = StatusNoWateringNeeded
				d.DecisionLabel = StatusLabelFor(StatusNoWateringNeeded)
				d.StatusLabel = d.DecisionLabel
				d.UrgencyScore = 35
				d.Confidence = "medium"
				d.ConfidenceText = "Medium certainty — depends on whether forecast rain reaches the field."
				d.PlainSummary = fmt.Sprintf("Soil is near dry (%.1f%%), but rain (around %.1f mm) is expected soon. Wait before watering.",
					cur, rainMM)
				d.ExpandedExplanation = fmt.Sprintf("Water in the soil is %.1f%% (target %.0f–%.0f%%). Forecast rain (~%.1f mm, %.0f%% chance) should cover about 1 day of crop water use (~%.1f mm).",
					cur, d.ThresholdLow, d.ThresholdHigh, rainMM, rainPop, etc)
				d.ActionPrompt = "Wait & check after rain"
				d.ActionKind = "view_field"
				d.Reasons = append(d.Reasons,
					fmt.Sprintf("Soil water (%.1f%%) is near the lower limit (%.0f%%), while expected rainfall (~%.1f mm) may cover crop water use (~%.1f mm/day).",
						cur, d.ThresholdLow, rainMM, etc))
				d.WeatherInfluence = fmt.Sprintf("Expected rain: %.1f mm (%.0f%% chance). Rain probability is not guaranteed.", rainMM, rainPop)
				d.NextSteps = append(d.NextSteps,
					"Wait to see if rain falls today or tonight.",
					"If no rain arrives by tomorrow, check soil moisture and water then.")
				return
			}
		}

		// If measurement is aging ("delayed", 6-24h sensor or 24-48h manual), ask to check before watering instead of issuing confident command
		if agingReading {
			d.DecisionCategory = DecisionMonitorClosely
			d.StatusCode = StatusCheckBeforeWatering
			d.DecisionLabel = StatusLabelFor(StatusCheckBeforeWatering)
			d.StatusLabel = d.DecisionLabel
			d.UrgencyScore = 60
			d.Confidence = "medium"
			ageWords := "several hours ago"
			if d.ReadingAgeHours != nil {
				ageWords = formatAgeWords(*d.ReadingAgeHours)
			}
			d.ConfidenceText = fmt.Sprintf("Moderate certainty — the reading is %s (%s).", ageWords, d.DataQualityLabel)
			d.PlainSummary = fmt.Sprintf("Soil may need water (last reading %.1f%%, %s). Feel the root zone or log a fresh reading before watering.",
				cur, ageWords)
			d.ExpandedExplanation = fmt.Sprintf("Measured %.1f%% (%s). Because conditions change over a day, confirm moisture in the soil before running irrigation.",
				cur, ageWords)
			d.ActionPrompt = "Check soil before watering"
			d.ActionKind = "record_reading"
			d.Reasons = append(d.Reasons,
				fmt.Sprintf("Soil water (%.1f%%, measured %s) is near or below the %.0f%% lower target.", cur, ageWords, d.ThresholdLow))
			d.WeatherInfluence = "Confirm soil wetness on site before starting pumps."
			d.NextSteps = append(d.NextSteps, "Check top 15 cm of soil and record a fresh reading.")
			return
		}

		d.DecisionCategory = DecisionIrrigationNeeded
		d.StatusCode = StatusIrrigationRecommended
		d.DecisionLabel = StatusLabelFor(StatusIrrigationRecommended)
		d.StatusLabel = d.DecisionLabel
		deficitDepth := d.ThresholdLow - math.Min(cur, pred)
		d.UrgencyScore = math.Min(100, 72+deficitDepth*3.0)
		d.Confidence = confidenceLabel(d.ConfidenceScore, d.WeatherAvailable)
		d.ConfidenceText = "Supported by a current soil measurement and crop water balance."
		d.ActionPrompt = "Plan watering today"
		d.ActionKind = "irrigate"

		if belowCurrent {
			d.PlainSummary = fmt.Sprintf("Watering is needed. Soil water (%.1f%%) has dropped below the healthy band (%.0f–%.0f%%).",
				cur, d.ThresholdLow, d.ThresholdHigh)
			d.Reasons = append(d.Reasons,
				fmt.Sprintf("Water in the soil (%.1f%%) is below the %s lower target (%.0f%%).",
					cur, d.CropType, d.ThresholdLow))
		} else {
			d.PlainSummary = fmt.Sprintf("Watering is recommended soon. Soil is %.1f%% now and expected to reach %.1f%% over the next 24 hours.",
				cur, pred)
		}
		if d.PredictedMoisture24h != nil {
			d.Reasons = append(d.Reasons,
				fmt.Sprintf("Estimated soil water in 24 hours is %.1f%%.", *d.PredictedMoisture24h))
		}
		if d.FAO56NetMM != nil && *d.FAO56NetMM > 0 && d.FAO56GrossLitres != nil {
			d.Reasons = append(d.Reasons,
				fmt.Sprintf("Crop water balance indicates %.1f mm depth (~%.0f L for %.2f acres).", *d.FAO56NetMM, *d.FAO56GrossLitres, d.AreaAcres))
		}
		d.ExpandedExplanation = strings.Join(d.Reasons, " ")
		if !d.WeatherAvailable {
			d.WeatherInfluence = "Local weather forecast is missing because this field has no saved location."
		} else if rainMM > 0 {
			d.WeatherInfluence = fmt.Sprintf("Light expected rain (%.1f mm, %.0f%% chance) will not refill the soil enough.", rainMM, rainPop)
		} else {
			d.WeatherInfluence = "Little or no rain is expected over the next 24 hours."
		}
		d.NextSteps = append(d.NextSteps, "Schedule irrigation for early morning or evening.")
		if d.FAO56GrossLitres != nil && *d.FAO56GrossLitres > 0 {
			d.NextSteps = append(d.NextSteps, fmt.Sprintf("Estimated amount: %.0f L (%.1f mm net) — record the actual watering when finished.", *d.FAO56GrossLitres, *d.FAO56NetMM))
		}
		return
	}

	// Approaching threshold or steep drop
	approaching := agingReading || cur <= d.ThresholdLow+4.0 || pred <= d.ThresholdLow+3.0 || (d.MoistureTrendPPPerDay != nil && *d.MoistureTrendPPPerDay <= -2.0)
	if approaching {
		d.DecisionCategory = DecisionMonitorClosely
		d.StatusCode = StatusCheckBeforeWatering
		d.DecisionLabel = StatusLabelFor(StatusCheckBeforeWatering)
		d.StatusLabel = d.DecisionLabel
		d.UrgencyScore = 48
		d.Confidence = confidenceLabel(d.ConfidenceScore, d.WeatherAvailable)
		d.ConfidenceText = "Soil water is still safe now, though nearing the lower threshold."
		d.PlainSummary = fmt.Sprintf("Soil water (%.1f%%) is getting close to dry (%.0f%%). Check again within a day before watering.", cur, d.ThresholdLow)
		d.ExpandedExplanation = fmt.Sprintf("Measured %.1f%%, 24h estimate %.1f%%, target range %.0f–%.0f%%.", cur, pred, d.ThresholdLow, d.ThresholdHigh)
		d.ActionPrompt = "Recheck in 12–24 hours"
		d.ActionKind = "record_reading"
		d.Reasons = append(d.Reasons,
			fmt.Sprintf("Soil water (%.1f%%, 24h estimate %.1f%%) is getting close to the lower limit (%.0f%%).",
				cur, pred, d.ThresholdLow))
		if d.WeatherAvailable {
			d.WeatherInfluence = fmt.Sprintf("Forecast shows %.1f mm rain (%.0f%% chance); watch before deciding.", rainMM, rainPop)
		} else {
			d.WeatherInfluence = "Add field location for local rain updates, and recheck soil within a day."
		}
		d.NextSteps = append(d.NextSteps, "Check soil moisture again tomorrow.")
		return
	}

	// Healthy / no watering needed now
	d.DecisionCategory = DecisionCanPostpone
	d.StatusCode = StatusNoWateringNeeded
	d.DecisionLabel = StatusLabelFor(StatusNoWateringNeeded)
	d.StatusLabel = d.DecisionLabel
	d.UrgencyScore = 15
	d.Confidence = confidenceLabel(d.ConfidenceScore, d.WeatherAvailable)
	d.ConfidenceText = "Supported by current soil readings inside the healthy band."
	d.PlainSummary = fmt.Sprintf("No watering needed now. Soil water (%.1f%%) is comfortably inside the healthy band (%.0f–%.0f%%).",
		cur, d.ThresholdLow, d.ThresholdHigh)
	d.ExpandedExplanation = fmt.Sprintf("Current soil water is %.1f%% (24h estimate %.1f%%), inside the %.0f–%.0f%% target for %s.",
		cur, pred, d.ThresholdLow, d.ThresholdHigh, d.CropType)
	d.ActionPrompt = "No watering needed"
	d.ActionKind = "view_field"
	d.Reasons = append(d.Reasons,
		fmt.Sprintf("Soil water (%.1f%%) and 24h estimate (%.1f%%) stay safely within the %.0f–%.0f%% range.",
			cur, pred, d.ThresholdLow, d.ThresholdHigh))
	if d.WeatherAvailable {
		tVal := 0.0
		if d.TemperatureC != nil {
			tVal = *d.TemperatureC
		}
		d.WeatherInfluence = fmt.Sprintf("Local conditions: %.1f°C with %.1f mm expected rain (%.0f%% chance).", tVal, rainMM, rainPop)
	} else {
		d.WeatherInfluence = "Add this field's location to see local temperature and rain updates."
	}
	d.NextSteps = append(d.NextSteps, "Hold watering and check again on the next reading.")
}

func weatherProviderDisplay(curSrc, fcSrc string) string {
	src := fcSrc
	if src == "" || src == "unavailable" {
		src = curSrc
	}
	switch src {
	case "open-meteo":
		return "Open-Meteo"
	case "openweathermap+open-meteo":
		return "OpenWeatherMap & Open-Meteo"
	default:
		return "OpenWeatherMap"
	}
}

func confidenceLabel(score float64, weatherAvail bool) string {
	if score >= 0.6 && weatherAvail {
		return "high"
	}
	if score >= 0.4 {
		return "medium"
	}
	return "low"
}

type QuarantineResult struct {
	CleanReadings    []models.Reading
	QuarantinedCount int
	Flatline         bool
	QuarantineReason string
}

// QuarantineSensorReadings filters out-of-bounds (<0% or >100%), duplicate-burst (<=30s),
// impossible abrupt spikes (>30 pp jump within 2h with no irrigation/rain), unit/scale anomalies,
// and detects flatlined IoT sensors so unreliable values cannot trigger blind irrigation volumes.
func QuarantineSensorReadings(raw []models.Reading, events []models.IrrigationEventRow, weather []ml.Weather) QuarantineResult {
	res := QuarantineResult{}
	if len(raw) == 0 {
		return res
	}

	// Input is newest-first
	deduped := make([]models.Reading, 0, len(raw))
	for _, r := range raw {
		// 1. Range quarantine
		if r.MoisturePercentage < 0 || r.MoisturePercentage > 100 || math.IsNaN(r.MoisturePercentage) {
			res.QuarantinedCount++
			if res.QuarantineReason == "" {
				res.QuarantineReason = fmt.Sprintf("Out-of-range soil reading (%.1f%%) was quarantined; check probe calibration.", r.MoisturePercentage)
			}
			continue
		}
		// 2. Quarantine readings pre-flagged in DB
		if strings.HasPrefix(r.ValidationStatus, "quarantined") {
			res.QuarantinedCount++
			if res.QuarantineReason == "" {
				res.QuarantineReason = "Sensor reading marked quarantined and excluded from automated watering calculations."
			}
			continue
		}
		// 3. Deduplicate same-sensor burst within 30 seconds
		if len(deduped) > 0 {
			prev := deduped[len(deduped)-1]
			if math.Abs(prev.RecordedAt.Sub(r.RecordedAt).Seconds()) <= 30 && math.Abs(prev.MoisturePercentage-r.MoisturePercentage) < 0.2 {
				continue
			}
		}
		deduped = append(deduped, r)
	}

	if len(deduped) == 0 {
		return res
	}

	// 4. Unit/scale mismatch heuristic: 3+ consecutive readings <= 1.0% on an IoT probe likely indicates fractional (0..1) output
	usesSensor := deduped[0].SensorID != nil || deduped[0].Source == "iot_sensor" || deduped[0].Source == "iot_probe"
	if usesSensor && len(deduped) >= 3 {
		fracCount := 0
		for i := 0; i < len(deduped) && i < 4; i++ {
			if deduped[i].MoisturePercentage > 0 && deduped[i].MoisturePercentage <= 1.0 {
				fracCount++
			}
		}
		if fracCount >= 3 {
			res.QuarantinedCount++
			res.QuarantineReason = "Sensor readings appear scaled as 0–1 fractions instead of 0–100% volumetric moisture; quarantined pending calibration."
		}
	}

	// 5. Sudden impossible jump check on the newest reading compared to immediate predecessor (<2h, >30pp) without rain or watering
	if len(deduped) >= 2 {
		cur := deduped[0]
		prev := deduped[1]
		hrsDiff := math.Abs(cur.RecordedAt.Sub(prev.RecordedAt).Hours())
		jump := math.Abs(cur.MoisturePercentage - prev.MoisturePercentage)
		if hrsDiff <= 2.0 && jump > 30.0 {
			hasWatering := false
			for _, ev := range events {
				if ev.StartTime.After(prev.RecordedAt.Add(-1*time.Hour)) && ev.StartTime.Before(cur.RecordedAt.Add(1*time.Hour)) {
					hasWatering = true
					break
				}
			}
			hasRain := false
			for _, w := range weather {
				if w.Rainfall != nil && *w.Rainfall >= 5.0 &&
					w.RecordedAt.After(prev.RecordedAt.Add(-3*time.Hour)) && w.RecordedAt.Before(cur.RecordedAt.Add(1*time.Hour)) {
					hasRain = true
					break
				}
			}
			if !hasWatering && !hasRain {
				res.QuarantinedCount++
				res.QuarantineReason = fmt.Sprintf("Abrupt unexplained jump (%.1f%% -> %.1f%% in %.1fh without rain or irrigation) quarantined; verify field probe.",
					prev.MoisturePercentage, cur.MoisturePercentage, hrsDiff)
				deduped = deduped[1:]
			}
		}
	}

	// 6. Flatline detection (>= 4 identical consecutive sensor values within 48h)
	if len(deduped) >= 4 && usesSensor {
		latest := deduped[0]
		sameCount := 1
		for i := 1; i < len(deduped) && i < 6; i++ {
			if math.Abs(deduped[i].MoisturePercentage-latest.MoisturePercentage) < 0.01 &&
				latest.RecordedAt.Sub(deduped[i].RecordedAt).Hours() <= 48 {
				sameCount++
			}
		}
		if sameCount >= 4 {
			res.Flatline = true
		}
	}

	res.CleanReadings = deduped
	return res
}
