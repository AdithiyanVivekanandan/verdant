package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgtype"

	"verdant/api/internal/ml"
	"verdant/api/internal/models"
	"verdant/api/internal/pyfmt"
	"verdant/api/internal/services"
)

func (a *App) GetFieldPrediction(c *fiber.Ctx) error {
	ctx := c.UserContext()
	profile := c.Locals("profile").(*models.Profile)
	fieldID, err := strconv.Atoi(c.Params("field_id"))
	if err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid field id")
	}
	field, err := a.fieldForUser(c, fieldID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Database error")
	}
	if field == nil {
		return fail(c, fiber.StatusNotFound, "Field not found")
	}

	readings := []models.Reading{}
	readingRows, err := a.Pool.Query(ctx,
		`SELECT r.id, r.field_id, r.sensor_id, s.sensor_identifier, f.field_name, r.growth_stage, r.moisture_percentage,
		 r.soil_temperature, r.source, r.recorded_at, r.ingested_at, r.validation_status
		 FROM sensor_readings r
		 LEFT JOIN sensors s ON s.id = r.sensor_id
		 LEFT JOIN fields f ON f.id = r.field_id
		 WHERE r.field_id = $1 ORDER BY r.recorded_at`, field.ID)
	if err == nil {
		defer readingRows.Close()
		for readingRows.Next() {
			var r models.Reading
			if err := readingRows.Scan(&r.ID, &r.FieldID, &r.SensorID, &r.SensorIdentifier, &r.FieldName,
				&r.GrowthStage, &r.MoisturePercentage, &r.SoilTemperature, &r.Source, &r.RecordedAt,
				&r.IngestedAt, &r.ValidationStatus); err == nil {
				readings = append(readings, r)
			}
		}
	}

	weathers := []models.WeatherRow{}
	weatherRows, err := a.Pool.Query(ctx,
		`SELECT temperature, humidity, wind_speed, rainfall_probability, rainfall, provider, recorded_at
		 FROM weather_records WHERE field_id = $1 ORDER BY recorded_at`, field.ID)
	if err == nil {
		defer weatherRows.Close()
		for weatherRows.Next() {
			var w models.WeatherRow
			if err := weatherRows.Scan(&w.Temperature, &w.Humidity, &w.WindSpeed, &w.RainfallProbability,
				&w.Rainfall, &w.Provider, &w.RecordedAt); err == nil {
				weathers = append(weathers, w)
			}
		}
	}

	events := []models.IrrigationEventRow{}
	eventRows, err := a.Pool.Query(ctx,
		`SELECT start_time, water_volume_litres FROM irrigation_events WHERE field_id = $1 ORDER BY start_time`, field.ID)
	if err == nil {
		defer eventRows.Close()
		for eventRows.Next() {
			var e models.IrrigationEventRow
			if err := eventRows.Scan(&e.StartTime, &e.WaterVolumeLitres); err == nil {
				events = append(events, e)
			}
		}
	}

	now := time.Now().UTC()
	// Enrich with cached/live weather if field has coordinates and recent weather is missing
	if field.Latitude != nil && field.Longitude != nil {
		cur := a.WeatherSvc.GetCurrent(ctx, *field, false)
		if cur.Available && cur.Temperature != nil {
			weathers = append(weathers, models.WeatherRow{
				Temperature:         cur.Temperature,
				Humidity:            cur.Humidity,
				WindSpeed:           cur.WindSpeed,
				RainfallProbability: &cur.RainfallProbability,
				Rainfall:            &cur.Rainfall,
				Provider:            cur.Source,
				RecordedAt:          now,
			})
		}
	}
	mlReadings := make([]ml.Reading, len(readings))
	for i, r := range readings {
		mlReadings[i] = ml.Reading{
			ID:                 r.ID,
			MoisturePercentage: r.MoisturePercentage,
			SoilTemperature:    r.SoilTemperature,
			RecordedAt:         r.RecordedAt,
			SensorID:           r.SensorID,
			Source:             r.Source,
		}
	}
	mlWeather := make([]ml.Weather, len(weathers))
	for i, w := range weathers {
		mlWeather[i] = ml.Weather{
			RecordedAt:          w.RecordedAt,
			Temperature:         w.Temperature,
			Humidity:            w.Humidity,
			WindSpeed:           w.WindSpeed,
			RainfallProbability: w.RainfallProbability,
			Rainfall:            w.Rainfall,
			Provider:            w.Provider,
		}
	}
	mlEvents := make([]ml.IrrigationEvent, len(events))
	for i, e := range events {
		mlEvents[i] = ml.IrrigationEvent{StartTime: e.StartTime, WaterVolumeLitres: e.WaterVolumeLitres}
	}

	outcome := services.PredictField(services.PredictionInput{
		Readings:       mlReadings,
		Weather:        mlWeather,
		Irrigation:     mlEvents,
		Field:          *field,
		Now:            now,
		TargetMoisture: nil,
	})

	// Persist with 30-minute dedup.
	var predictionID *int
	var latestID int
	var latestAt time.Time
	err = a.Pool.QueryRow(ctx,
		`SELECT id, predicted_at FROM irrigation_predictions WHERE field_id = $1 ORDER BY predicted_at DESC LIMIT 1`, field.ID).
		Scan(&latestID, &latestAt)
	if err == nil && now.Sub(latestAt).Seconds() < 30*60 {
		predictionID = &latestID
	} else {
		refs, _ := json.Marshal(outcome.InputRefs)
		var id int
		err = a.Pool.QueryRow(ctx,
			`INSERT INTO irrigation_predictions (user_id, field_id, predicted_at, target_time, current_moisture,
			 predicted_moisture, moisture_trend, irrigation_requirement_mm, estimated_volume_litres,
			 model_name, model_version, calculation_version, confidence, uncertainty, status,
			 data_freshness, reason, input_refs)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
			 RETURNING id`,
			profile.ID, field.ID, outcome.PredictedAt, outcome.TargetTime, outcome.CurrentMoisture,
			outcome.PredictedMoisture, outcome.MoistureTrend,
			requirementDMM(outcome.Requirement), requirementDVL(outcome.Requirement),
			outcome.ModelName, optStr(outcome.ModelVersion), reqCV(outcome.Requirement),
			outcome.Confidence, outcome.Uncertainty,
			func() string {
				if outcome.Provisional {
					return "provisional"
				}
				return "validated"
			}(),
			outcome.DataFreshness, outcome.Reason, refs).
			Scan(&id)
		if err != nil {
			log.Printf("pred insert error: %v", err)
			return fail(c, fiber.StatusInternalServerError, "Database error")
		}
		predictionID = &id
	}

	requirement := outcome.Requirement
	netDepth := reqPtr(requirement.NetRequirementMM)
	volume := reqPtr(requirement.GrossVolumeLitres)
	recommendedDate := (*string)(nil)
	if netDepth != nil && *netDepth > 0 {
		value := outcome.PredictedAt.Format("2006-01-02")
		recommendedDate = &value
	}

	return c.JSON(fiber.Map{
		"field_id":                  field.ID,
		"field_name":                field.FieldName,
		"predicted_at":              pyfmt.Iso(outcome.PredictedAt),
		"target_time":               optTimeIso(outcome.TargetTime),
		"current_moisture":          outcome.CurrentMoisture,
		"predicted_moisture":        outcome.PredictedMoisture,
		"moisture_trend_pp_per_day": outcome.MoistureTrend,
		"irrigation_requirement_mm": netDepth,
		"estimated_volume_litres":   volume,
		"estimated_volume_unit":     "litres",
		"recommended_date":          recommendedDate,
		"model_name":                outcome.ModelName,
		"model_version":             outcome.ModelVersion,
		"model_status":              outcome.ModelStatus,
		"confidence":                outcome.Confidence,
		"uncertainty":               outcome.Uncertainty,
		"provisional":               outcome.Provisional,
		"reason":                    outcome.Reason,
		"data_freshness":            outcome.DataFreshness,
		"calculation_version":       reqCV(requirement),
		"requirement":               requirement,
		"input_refs":                outcome.InputRefs,
		"limitations":               outcome.Limitations,
		"prediction_id":             predictionID,
	})
}

func requirementDMM(r *services.WaterBalanceResult) *float64 {
	if r == nil {
		return nil
	}
	return r.NetRequirementMM
}

func requirementDVL(r *services.WaterBalanceResult) *float64 {
	if r == nil {
		return nil
	}
	return r.GrossVolumeLitres
}

func reqCV(r *services.WaterBalanceResult) *string {
	if r == nil {
		return nil
	}
	return &r.CalculationVersion
}

func reqPtr(v *float64) *float64 { return v }

func optStr(s *string) *string { return s }

func optTimeIso(t *time.Time) *string {
	if t == nil {
		return nil
	}
	value := pyfmt.Iso(*t)
	return &value
}

func (a *App) PredictionHistory(c *fiber.Ctx) error {
	ctx := c.UserContext()
	fieldID, err := strconv.Atoi(c.Params("field_id"))
	if err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid field id")
	}
	field, fErr := a.fieldForUser(c, fieldID)
	if fErr != nil {
		return fail(c, fiber.StatusInternalServerError, "Database error")
	}
	if field == nil {
		return fail(c, fiber.StatusNotFound, "Field not found")
	}
	limit, _ := queryInt(c, "limit", 50)
	offset, _ := queryInt(c, "offset", 0)

	type predRow struct {
		ID                      int
		FieldID                 int
		PredictedAt             time.Time
		TargetTime              pgtype.Timestamptz
		CurrentMoisture         *float64
		PredictedMoisture       *float64
		IrrigationRequirementMM *float64
		EstimatedVolumeLitres   *float64
		ModelName               *string
		ModelVersion            *string
		Confidence              *float64
		Status                  string
		DataFreshness           *string
	}
	rows, err := a.Pool.Query(ctx,
		`SELECT id, field_id, predicted_at, target_time, current_moisture, predicted_moisture,
		 irrigation_requirement_mm, estimated_volume_litres, model_name, model_version,
		 confidence, status, data_freshness
		 FROM irrigation_predictions WHERE field_id = $1 ORDER BY predicted_at DESC LIMIT $2 OFFSET $3`,
		fieldID, limit, offset)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Database error")
	}
	defer rows.Close()
	out := []any{}
	for rows.Next() {
		var r predRow
		if err := rows.Scan(&r.ID, &r.FieldID, &r.PredictedAt, &r.TargetTime, &r.CurrentMoisture,
			&r.PredictedMoisture, &r.IrrigationRequirementMM, &r.EstimatedVolumeLitres,
			&r.ModelName, &r.ModelVersion, &r.Confidence, &r.Status, &r.DataFreshness); err != nil {
			return fail(c, fiber.StatusInternalServerError, "Database error")
		}
		out = append(out, fiber.Map{
			"id": r.ID, "field_id": r.FieldID,
			"predicted_at":              pyfmt.Iso(r.PredictedAt),
			"target_time":               optTST(r.TargetTime),
			"current_moisture":          r.CurrentMoisture,
			"predicted_moisture":        r.PredictedMoisture,
			"irrigation_requirement_mm": r.IrrigationRequirementMM,
			"estimated_volume_litres":   r.EstimatedVolumeLitres,
			"model_name":                r.ModelName,
			"model_version":             r.ModelVersion,
			"confidence":                r.Confidence,
			"status":                    r.Status,
			"data_freshness":            r.DataFreshness,
		})
	}
	return c.JSON(out)
}

func optTST(t pgtype.Timestamptz) *string {
	if !t.Valid {
		return nil
	}
	value := pyfmt.Iso(t.Time)
	return &value
}

func (a *App) TodaySchedule(c *fiber.Ctx) error {
	ctx := c.UserContext()
	profile := c.Locals("profile").(*models.Profile)
	tz := resolveTimezoneParam(c.Query("tz"))
	now := time.Now().UTC()
	yt, mt, dt := now.In(tz).Date()
	today := time.Date(yt, mt, dt, 0, 0, 0, 0, tz)

	forceRefresh := c.Query("refresh") == "true" || c.Query("refresh") == "1"

	// Check if today's schedules already exist in DB to serve quickly
	if !forceRefresh {
		existingRows, err := a.Pool.Query(ctx,
			`SELECT s.id, s.status, s.field_id, COALESCE(f.field_name, ''), s.scheduled_date,
			 to_char(s.recommended_start_time, 'HH24:MI'), to_char(s.recommended_window_end, 'HH24:MI'),
			 s.estimated_volume_litres, s.estimated_duration_minutes, s.estimated_depth_mm,
			 s.priority, s.reason, s.reason_code, s.model_version, s.confidence, s.uncertainty_litres,
			 s.actual_volume_litres, s.actual_duration_minutes, s.actual_start_time, s.actual_end_time,
			 s.prediction_id, s.created_at, s.completed_at
			 FROM irrigation_schedules s
			 LEFT JOIN fields f ON f.id = s.field_id
			 WHERE s.user_id = $1::uuid AND s.scheduled_date = $2
			 ORDER BY s.id`, profile.ID, today)
		if err == nil {
			defer existingRows.Close()
			var existingEntries []any
			existTotal := 0.0
			hasBuggyRow := false
			for existingRows.Next() {
				var r models.ScheduleRow
				if err := existingRows.Scan(&r.ID, &r.Status, &r.FieldID, &r.FieldName, &r.ScheduledDate,
					&r.RecommendedStartTime, &r.RecommendedWindowEnd,
					&r.EstimatedVolumeLitres, &r.EstimatedDurationMinutes, &r.EstimatedDepthMM,
					&r.Priority, &r.Reason, &r.ReasonCode, &r.ModelVersion, &r.Confidence,
					&r.UncertaintyLitres, &r.ActualVolumeLitres, &r.ActualDurationMinutes,
					&r.ActualStartTime, &r.ActualEndTime, &r.PredictionID, &r.CreatedAt, &r.CompletedAt); err == nil {
					if r.Status == "pending" && r.ReasonCode != nil && *r.ReasonCode == "stale_or_missing_data" && r.EstimatedVolumeLitres != nil {
						hasBuggyRow = true
					}
					dict := scheduleToDict(r, nil)
					existingEntries = append(existingEntries, dict)
					if (r.Status == "pending" || r.Status == "accepted") && r.EstimatedVolumeLitres != nil {
						existTotal += *r.EstimatedVolumeLitres
					}
				}
			}
			if len(existingEntries) > 0 && !hasBuggyRow {
				return c.JSON(fiber.Map{
					"date":                    today.Format("2006-01-02"),
					"timezone":                tz.String(),
					"entries":                 existingEntries,
					"total_estimated_litres":  pyfmt.Round(existTotal, 1),
					"decision_support_notice": "This schedule is decision support. Verdant does not control irrigation equipment; you decide whether and when to irrigate.",
					"generated_at":            pyfmt.Iso(now),
				})
			}
		}
	}

	fields, err := fieldsForUser(ctx, a.Pool, profile.ID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Database error")
	}
	prefs := a.getPreferences(ctx, profile.ID)

	entries := []any{}
	total := 0.0
	for _, field := range fields {
		settings := a.getSettings(ctx, field.ID)
		outcome := a.predictForField(ctx, field, now)
		entry := buildScheduleEntry(field, outcome, prefs, settings)
		entry["scheduled_date"] = today.Format("2006-01-02")
		row := a.upsertSchedule(ctx, profile.ID, field.ID, today, outcome, entry)
		dict := scheduleToDict(row, entry)
		entries = append(entries, dict)
		if (row.Status == "pending" || row.Status == "accepted") && row.EstimatedVolumeLitres != nil {
			total += *row.EstimatedVolumeLitres
		}
	}
	return c.JSON(fiber.Map{
		"date":                    today.Format("2006-01-02"),
		"timezone":                tz.String(),
		"entries":                 entries,
		"total_estimated_litres":  pyfmt.Round(total, 1),
		"decision_support_notice": "This schedule is decision support. Verdant does not control irrigation equipment; you decide whether and when to irrigate.",
		"generated_at":            pyfmt.Iso(now),
	})
}

func (a *App) predictForField(ctx context.Context, field models.Field, now time.Time) services.PredictionOutcome {
	readings := []models.Reading{}
	readingRows, err := a.Pool.Query(ctx,
		`SELECT r.id, r.field_id, r.sensor_id, s.sensor_identifier, f.field_name, r.growth_stage, r.moisture_percentage,
		 r.soil_temperature, r.source, r.recorded_at, r.ingested_at, r.validation_status
		 FROM sensor_readings r
		 LEFT JOIN sensors s ON s.id = r.sensor_id
		 LEFT JOIN fields f ON f.id = r.field_id
		 WHERE r.field_id = $1 ORDER BY r.recorded_at DESC LIMIT 50`, field.ID)
	if err == nil {
		defer readingRows.Close()
		for readingRows.Next() {
			var r models.Reading
			if err := readingRows.Scan(&r.ID, &r.FieldID, &r.SensorID, &r.SensorIdentifier, &r.FieldName,
				&r.GrowthStage, &r.MoisturePercentage, &r.SoilTemperature, &r.Source, &r.RecordedAt,
				&r.IngestedAt, &r.ValidationStatus); err == nil {
				readings = append(readings, r)
			}
		}
		for i, j := 0, len(readings)-1; i < j; i, j = i+1, j-1 {
			readings[i], readings[j] = readings[j], readings[i]
		}
	}
	weathers := []models.WeatherRow{}
	weatherRows, err := a.Pool.Query(ctx,
		`SELECT temperature, humidity, wind_speed, rainfall_probability, rainfall, provider, recorded_at
		 FROM weather_records WHERE field_id = $1 ORDER BY recorded_at DESC LIMIT 50`, field.ID)
	if err == nil {
		defer weatherRows.Close()
		for weatherRows.Next() {
			var w models.WeatherRow
			if err := weatherRows.Scan(&w.Temperature, &w.Humidity, &w.WindSpeed, &w.RainfallProbability,
				&w.Rainfall, &w.Provider, &w.RecordedAt); err == nil {
				weathers = append(weathers, w)
			}
		}
		for i, j := 0, len(weathers)-1; i < j; i, j = i+1, j-1 {
			weathers[i], weathers[j] = weathers[j], weathers[i]
		}
	}
	events := []models.IrrigationEventRow{}
	eventRows, err := a.Pool.Query(ctx,
		`SELECT start_time, water_volume_litres FROM irrigation_events WHERE field_id = $1 ORDER BY start_time DESC LIMIT 50`, field.ID)
	if err == nil {
		defer eventRows.Close()
		for eventRows.Next() {
			var e models.IrrigationEventRow
			if err := eventRows.Scan(&e.StartTime, &e.WaterVolumeLitres); err == nil {
				events = append(events, e)
			}
		}
		for i, j := 0, len(events)-1; i < j; i, j = i+1, j-1 {
			events[i], events[j] = events[j], events[i]
		}
	}
	mlReadings := make([]ml.Reading, len(readings))
	for i, r := range readings {
		mlReadings[i] = ml.Reading{ID: r.ID, MoisturePercentage: r.MoisturePercentage, SoilTemperature: r.SoilTemperature, RecordedAt: r.RecordedAt, SensorID: r.SensorID, Source: r.Source}
	}
	if field.Latitude != nil && field.Longitude != nil {
		cur := a.WeatherSvc.GetCurrent(ctx, field, false)
		if cur.Available && cur.Temperature != nil {
			weathers = append(weathers, models.WeatherRow{
				Temperature:         cur.Temperature,
				Humidity:            cur.Humidity,
				WindSpeed:           cur.WindSpeed,
				RainfallProbability: &cur.RainfallProbability,
				Rainfall:            &cur.Rainfall,
				Provider:            cur.Source,
				RecordedAt:          now,
			})
		}
	}
	mlWeather := make([]ml.Weather, len(weathers))
	for i, w := range weathers {
		mlWeather[i] = ml.Weather{RecordedAt: w.RecordedAt, Temperature: w.Temperature, Humidity: w.Humidity, WindSpeed: w.WindSpeed, RainfallProbability: w.RainfallProbability, Rainfall: w.Rainfall, Provider: w.Provider}
	}
	mlEvents := make([]ml.IrrigationEvent, len(events))
	for i, e := range events {
		mlEvents[i] = ml.IrrigationEvent{StartTime: e.StartTime, WaterVolumeLitres: e.WaterVolumeLitres}
	}
	return services.PredictField(services.PredictionInput{
		Readings:       mlReadings,
		Weather:        mlWeather,
		Irrigation:     mlEvents,
		Field:          field,
		Now:            now,
		TargetMoisture: nil,
	})
}

func (a *App) getPreferences(ctx context.Context, userID string) *models.PreferenceRow {
	var p models.PreferenceRow
	err := a.Pool.QueryRow(ctx,
		`SELECT to_char(preferred_start_time, 'HH24:MI'), to_char(preferred_end_time, 'HH24:MI'),
		 max_daily_volume_litres, irrigation_days, notes
		 FROM farmer_irrigation_preferences WHERE user_id = $1::uuid`, userID).
		Scan(&p.PreferredStartTime, &p.PreferredEndTime, &p.MaxDailyVolumeLitres, &p.IrrigationDays, &p.Notes)
	if err != nil {
		return nil
	}
	return &p
}

func (a *App) getSettings(ctx context.Context, fieldID int) *models.SettingsRow {
	var s models.SettingsRow
	err := a.Pool.QueryRow(ctx,
		`SELECT application_method, application_rate_litres_per_hour, application_efficiency, water_source, notes
		 FROM field_irrigation_settings WHERE field_id = $1`, fieldID).
		Scan(&s.ApplicationMethod, &s.ApplicationRateLitresPerHour, &s.ApplicationEfficiency, &s.WaterSource, &s.Notes)
	if err != nil {
		return nil
	}
	return &s
}

func buildScheduleEntry(field models.Field, outcome services.PredictionOutcome, prefs *models.PreferenceRow, settings *models.SettingsRow) map[string]any {
	thresholds := services.ThresholdsFor(field.CropType, field.SoilType)
	requirement := outcome.Requirement
	var depth, volume *float64
	if requirement != nil {
		depth = reqPtr(requirement.NetRequirementMM)
		volume = reqPtr(requirement.GrossVolumeLitres)
	}

	if outcome.DataFreshness == "stale" || outcome.DataFreshness == "missing" {
		depth = nil
		volume = nil
	} else if settings != nil && settings.ApplicationEfficiency != nil && requirement != nil && requirement.NetRequirementMM != nil {
		eff := *settings.ApplicationEfficiency
		if eff > 0 && eff <= 1 {
			grossDepth := *requirement.NetRequirementMM / eff
			areaHa := 0.0
			if requirement.AreaHA != nil {
				areaHa = *requirement.AreaHA
			}
			vol := grossDepth * areaHa * 10000.0
			volume = &vol
		}
	}
	rate := (*float64)(nil)
	if settings != nil {
		rate = settings.ApplicationRateLitresPerHour
	}
	duration := services.DurationMinutesForVolume(volume, rate)

	predicted := outcome.PredictedMoisture
	below := predicted != nil && *predicted < thresholds.Low
	critical := predicted != nil && *predicted <= thresholds.Low-5

	priority := "low"
	reasonCode := "within_target_band"
	reason := ""
	if outcome.DataFreshness == "stale" || outcome.DataFreshness == "missing" || predicted == nil {
		priority = "uncertain"
		reasonCode = "stale_or_missing_data"
		if outcome.DataFreshness == "missing" {
			reason = "No soil moisture reading exists for this field yet, so no irrigation volume is recommended. Record a reading first."
		} else {
			reason = "The latest soil moisture reading is not current, so no volume is recommended. Check the field or sensor before deciding to irrigate."
		}
	} else if critical {
		priority = "critical"
		reasonCode = "below_target_band"
		reason = fmt.Sprintf("Predicted moisture (%.1f%%) is below the %s band (%.1f–%.1f%%) for %s. "+
			"The soil water balance gives %.1f mm, about %.0f litres.",
			*predicted, field.CropType, thresholds.Low, thresholds.High, field.SoilType,
			func() float64 {
				if depth != nil {
					return *depth
				}
				return 0
			}(),
			func() float64 {
				if volume != nil {
					return *volume
				}
				return 0
			}())
	} else if *predicted < thresholds.Low-3 {
		priority = "high"
		reasonCode = "below_target_band"
		reason = fmt.Sprintf("Predicted moisture (%.1f%%) is below the %s band (%.1f–%.1f%%) for %s.", *predicted, field.CropType, thresholds.Low, thresholds.High, field.SoilType)
	} else if below {
		priority = "medium"
		reasonCode = "below_target_band"
		reason = fmt.Sprintf("Predicted moisture (%.1f%%) is below the %s band (%.1f–%.1f%%) for %s. "+
			"The soil water balance gives %.1f mm"+func() string {
			if volume != nil {
				return fmt.Sprintf(", about %.0f litres.", *volume)
			}
			return "."
		}(),
			*predicted, field.CropType, thresholds.Low, thresholds.High, field.SoilType,
			func() float64 {
				if depth != nil {
					return *depth
				}
				return 0
			}())
	} else {
		priority = "low"
		reasonCode = "within_target_band"
		reason = fmt.Sprintf("Predicted moisture (%.1f%%) is inside the %s band (%.1f–%.1f%%). "+
			"Irrigation is not required today; re-check after the next reading.",
			*predicted, field.CropType, thresholds.Low, thresholds.High)
	}

	startTime := (*string)(nil)
	if prefs != nil && prefs.PreferredStartTime != nil {
		startTime = prefs.PreferredStartTime
	}
	endTime := (*string)(nil)
	if prefs != nil && prefs.PreferredEndTime != nil {
		endTime = prefs.PreferredEndTime
	}

	confidence := outcome.Confidence
	if outcome.Provisional && confidence > 0.5 {
		confidence = 0.5
	}
	uncertaintyLitres := (*float64)(nil)
	if volume != nil && outcome.Uncertainty != nil {
		value := pyfmt.Round(*volume**outcome.Uncertainty/100.0, 1)
		uncertaintyLitres = &value
	}

	entry := map[string]any{
		"field_id":               field.ID,
		"field_name":             field.FieldName,
		"crop_type":              field.CropType,
		"area_acres":             field.AreaAcres,
		"recommended_start_time": startTime,
		"recommended_window_end": endTime,
		"estimated_volume_litres": func() *float64 {
			if volume != nil {
				v := pyfmt.Round(*volume, 1)
				return &v
			}
			return nil
		}(),
		"estimated_duration_minutes": duration,
		"estimated_depth_mm": func() *float64 {
			if depth != nil {
				v := pyfmt.Round(*depth, 2)
				return &v
			}
			return nil
		}(),
		"priority":    priority,
		"reason":      reason,
		"reason_code": reasonCode,
		"model_version": func() *string {
			if outcome.ModelVersion != nil {
				return outcome.ModelVersion
			}
			s := outcome.ModelName
			return &s
		}(),
		"confidence":         pyfmt.Round(confidence, 2),
		"uncertainty_litres": uncertaintyLitres,
		"status":             "pending",
		"predicted_moisture": predicted,
		"current_moisture":   outcome.CurrentMoisture,
		"data_freshness":     outcome.DataFreshness,
		"provisional":        outcome.Provisional,
		"reason_note":        "This is decision support, not an automatic irrigation controller. You decide whether and when to irrigate.",
	}
	return entry
}

func (a *App) upsertSchedule(ctx context.Context, userID string, fieldID int, scheduledDate time.Time,
	outcome services.PredictionOutcome, entry map[string]any) models.ScheduleRow {
	var row models.ScheduleRow
	fnPtr := asStrPtr(entry["field_name"])

	// Query with join on fields so field_name and full existing row data are always retrieved
	err := a.Pool.QueryRow(ctx,
		`SELECT s.id, s.status, s.field_id, COALESCE(f.field_name, ''), s.scheduled_date,
		 to_char(s.recommended_start_time, 'HH24:MI'), to_char(s.recommended_window_end, 'HH24:MI'),
		 s.estimated_volume_litres, s.estimated_duration_minutes, s.estimated_depth_mm,
		 s.priority, s.reason, s.reason_code, s.model_version, s.confidence, s.uncertainty_litres,
		 s.actual_volume_litres, s.actual_duration_minutes, s.actual_start_time, s.actual_end_time,
		 s.prediction_id, s.created_at, s.completed_at
		 FROM irrigation_schedules s
		 LEFT JOIN fields f ON f.id = s.field_id
		 WHERE s.user_id = $1::uuid AND s.field_id = $2 AND s.scheduled_date = $3`,
		userID, fieldID, scheduledDate).
		Scan(&row.ID, &row.Status, &row.FieldID, &row.FieldName, &row.ScheduledDate,
			&row.RecommendedStartTime, &row.RecommendedWindowEnd,
			&row.EstimatedVolumeLitres, &row.EstimatedDurationMinutes, &row.EstimatedDepthMM,
			&row.Priority, &row.Reason, &row.ReasonCode, &row.ModelVersion, &row.Confidence,
			&row.UncertaintyLitres, &row.ActualVolumeLitres, &row.ActualDurationMinutes,
			&row.ActualStartTime, &row.ActualEndTime, &row.PredictionID, &row.CreatedAt, &row.CompletedAt)
	if err != nil {
		// No existing row: insert a new schedule entry.
		predictionID := a.persistPrediction(ctx, userID, fieldID, outcome)
		err = a.Pool.QueryRow(ctx,
			`INSERT INTO irrigation_schedules (user_id, field_id, scheduled_date, prediction_id,
			 recommended_start_time, recommended_window_end, estimated_volume_litres,
			 estimated_duration_minutes, estimated_depth_mm, priority, reason, reason_code,
			 model_version, confidence, uncertainty_litres, input_snapshot)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
			 RETURNING id, status, created_at`,
			userID, fieldID, scheduledDate, predictionID,
			entry["recommended_start_time"], entry["recommended_window_end"],
			entry["estimated_volume_litres"], entry["estimated_duration_minutes"],
			entry["estimated_depth_mm"], entry["priority"], entry["reason"], entry["reason_code"],
			entry["model_version"], entry["confidence"], entry["uncertainty_litres"],
			inputSnapshot(entry)).
			Scan(&row.ID, &row.Status, &row.CreatedAt)
		if err != nil {
			return row
		}
		row.FieldID = fieldID
		row.UserID = userID
		row.FieldName = fnPtr
		row.ScheduledDate = scheduledDate
		row.RecommendedStartTime = asStrPtr(entry["recommended_start_time"])
		row.RecommendedWindowEnd = asStrPtr(entry["recommended_window_end"])
		row.EstimatedVolumeLitres = asF64Ptr(entry["estimated_volume_litres"])
		row.EstimatedDurationMinutes = asF64Ptr(entry["estimated_duration_minutes"])
		row.EstimatedDepthMM = asF64Ptr(entry["estimated_depth_mm"])
		row.Priority = asStr(entry["priority"])
		row.Reason = asStrPtr(entry["reason"])
		row.ReasonCode = asStrPtr(entry["reason_code"])
		row.ModelVersion = asStrPtr(entry["model_version"])
		row.Confidence = asF64Ptr(entry["confidence"])
		row.UncertaintyLitres = asF64Ptr(entry["uncertainty_litres"])
		row.Status = "pending"
		row.PredictionID = predictionID
		return row
	}

	if row.FieldName == nil || *row.FieldName == "" {
		row.FieldName = fnPtr
	}
	row.FieldID = fieldID
	row.UserID = userID
	row.ScheduledDate = scheduledDate

	acted := row.Status == "accepted" || row.Status == "completed" || row.Status == "skipped" || row.Status == "cancelled"
	if acted {
		return row
	}
	// Existing row the farmer has not acted on: refresh the recommendation.
	predictionID := a.persistPrediction(ctx, userID, fieldID, outcome)
	_, err = a.Pool.Exec(ctx,
		`UPDATE irrigation_schedules SET
		 prediction_id = $1, recommended_start_time = $2, recommended_window_end = $3,
		 estimated_volume_litres = $4, estimated_duration_minutes = $5, estimated_depth_mm = $6,
		 priority = $7, reason = $8, reason_code = $9, model_version = $10,
		 confidence = $11, uncertainty_litres = $12, input_snapshot = $13,
		 updated_at = now()
		 WHERE id = $14`,
		predictionID,
		entry["recommended_start_time"], entry["recommended_window_end"],
		entry["estimated_volume_litres"], entry["estimated_duration_minutes"],
		entry["estimated_depth_mm"], entry["priority"], entry["reason"], entry["reason_code"],
		entry["model_version"], entry["confidence"], entry["uncertainty_litres"],
		inputSnapshot(entry), row.ID)
	if err != nil {
		return row
	}
	row.PredictionID = predictionID
	row.RecommendedStartTime = asStrPtr(entry["recommended_start_time"])
	row.RecommendedWindowEnd = asStrPtr(entry["recommended_window_end"])
	row.EstimatedVolumeLitres = asF64Ptr(entry["estimated_volume_litres"])
	row.EstimatedDurationMinutes = asF64Ptr(entry["estimated_duration_minutes"])
	row.EstimatedDepthMM = asF64Ptr(entry["estimated_depth_mm"])
	row.Priority = asStr(entry["priority"])
	row.Reason = asStrPtr(entry["reason"])
	row.ReasonCode = asStrPtr(entry["reason_code"])
	row.ModelVersion = asStrPtr(entry["model_version"])
	row.Confidence = asF64Ptr(entry["confidence"])
	row.UncertaintyLitres = asF64Ptr(entry["uncertainty_litres"])
	row.Status = "pending"
	return row
}

func inputSnapshot(entry map[string]any) []byte {
	snapshot := map[string]any{
		"predicted_moisture": entry["predicted_moisture"],
		"current_moisture":   entry["current_moisture"],
		"data_freshness":     entry["data_freshness"],
		"provisional":        entry["provisional"],
	}
	b, _ := json.Marshal(snapshot)
	return b
}

func scheduleToDict(row models.ScheduleRow, entry map[string]any) fiber.Map {
	fieldName := row.FieldName
	if (fieldName == nil || *fieldName == "") && entry != nil {
		if fn, ok := entry["field_name"].(string); ok && fn != "" {
			fieldName = &fn
		}
	}
	estimatedVolume := row.EstimatedVolumeLitres
	if estimatedVolume == nil && entry != nil {
		if ev, ok := entry["estimated_volume_litres"].(*float64); ok && ev != nil {
			estimatedVolume = ev
		} else if evf, ok := entry["estimated_volume_litres"].(float64); ok {
			estimatedVolume = &evf
		}
	}
	schedDate := row.ScheduledDate.Format("2006-01-02")
	if (schedDate == "0001-01-01" || schedDate == "") && entry != nil {
		if sd, ok := entry["scheduled_date"].(string); ok && sd != "" {
			schedDate = sd
		}
	}

	return fiber.Map{
		"id":                         row.ID,
		"field_id":                   row.FieldID,
		"field_name":                 fieldName,
		"scheduled_date":             schedDate,
		"recommended_start_time":     row.RecommendedStartTime,
		"recommended_window_end":     row.RecommendedWindowEnd,
		"estimated_volume_litres":    estimatedVolume,
		"estimated_duration_minutes": row.EstimatedDurationMinutes,
		"estimated_depth_mm":         row.EstimatedDepthMM,
		"priority":                   row.Priority,
		"reason":                     row.Reason,
		"reason_code":                row.ReasonCode,
		"model_version":              row.ModelVersion,
		"confidence":                 row.Confidence,
		"uncertainty_litres":         row.UncertaintyLitres,
		"status":                     row.Status,
		"actual_volume_litres":       row.ActualVolumeLitres,
		"actual_duration_minutes":    row.ActualDurationMinutes,
		"completed_at":               optTimeIsoPtr(row.CompletedAt),
		"created_at":                 pyfmt.Iso(row.CreatedAt),
		"prediction_id":              row.PredictionID,
		"is_decision_support":        true,
	}
}

func optTimeIsoPtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	value := pyfmt.Iso(*t)
	return &value
}

func asStr(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func asStrPtr(v any) *string {
	if s, ok := v.(string); ok {
		return &s
	}
	return nil
}

func asF64Ptr(v any) *float64 {
	if f, ok := v.(float64); ok {
		return &f
	}
	return nil
}

func (a *App) persistPrediction(ctx context.Context, userID string, fieldID int, outcome services.PredictionOutcome) *int {
	refs, _ := json.Marshal(outcome.InputRefs)
	requirement := outcome.Requirement
	var id int
	err := a.Pool.QueryRow(ctx,
		`INSERT INTO irrigation_predictions (user_id, field_id, predicted_at, target_time, current_moisture,
		 predicted_moisture, moisture_trend, irrigation_requirement_mm, estimated_volume_litres,
		 model_name, model_version, calculation_version, confidence, uncertainty, status,
		 data_freshness, reason, input_refs)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
		 RETURNING id`,
		userID, fieldID, outcome.PredictedAt, outcome.TargetTime, outcome.CurrentMoisture,
		outcome.PredictedMoisture, outcome.MoistureTrend,
		requirementDMM(requirement), requirementDVL(requirement),
		outcome.ModelName, optStr(outcome.ModelVersion), reqCV(requirement),
		outcome.Confidence, outcome.Uncertainty,
		func() string {
			if outcome.Provisional {
				return "provisional"
			}
			return "validated"
		}(),
		outcome.DataFreshness, outcome.Reason, refs).
		Scan(&id)
	if err != nil {
		return nil
	}
	return &id
}

func (a *App) AcceptSchedule(c *fiber.Ctx) error {
	return a.scheduleAction(c, "accepted", "This schedule entry is already %s.")
}

func (a *App) SkipSchedule(c *fiber.Ctx) error {
	ctx := c.UserContext()
	profile := c.Locals("profile").(*models.Profile)
	scheduleID, err := strconv.Atoi(c.Params("schedule_id"))
	if err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid schedule id")
	}
	var status string
	var reason *string
	err = a.Pool.QueryRow(ctx,
		`SELECT status, reason FROM irrigation_schedules WHERE id = $1 AND user_id = $2::uuid`, scheduleID, profile.ID).
		Scan(&status, &reason)
	if err != nil {
		return fail(c, fiber.StatusNotFound, "Schedule entry not found")
	}
	if status == "completed" {
		return fail(c, fiber.StatusConflict, "This schedule entry is already completed.")
	}
	var note *string
	var body map[string]json.RawMessage
	if err := json.Unmarshal(c.Body(), &body); err == nil {
		if raw, ok := present(body, "reason"); ok && raw != nil {
			var value string
			if err := json.Unmarshal(raw, &value); err == nil && value != "" {
				note = &value
			}
		}
	}
	newReason := reason
	if note != nil {
		text := *note
		if reason != nil {
			text = *reason + " (skipped: " + text + ")"
		} else {
			text = "Skipped: " + text
		}
		newReason = &text
	}
	_, err = a.Pool.Exec(ctx, `UPDATE irrigation_schedules SET status = 'skipped', reason = $1 WHERE id = $2`, newReason, scheduleID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Database error")
	}
	services.InvalidateUserBrief(ctx, a.Pool, profile.ID)
	return a.getSchedule(c, scheduleID)
}

func (a *App) scheduleAction(c *fiber.Ctx, newStatus, alreadyMsg string) error {
	ctx := c.UserContext()
	profile := c.Locals("profile").(*models.Profile)
	scheduleID, err := strconv.Atoi(c.Params("schedule_id"))
	if err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid schedule id")
	}
	var status string
	err = a.Pool.QueryRow(ctx,
		`SELECT status FROM irrigation_schedules WHERE id = $1 AND user_id = $2::uuid`, scheduleID, profile.ID).
		Scan(&status)
	if err != nil {
		return fail(c, fiber.StatusNotFound, "Schedule entry not found")
	}
	if status == newStatus || (newStatus == "accepted" && (status == "skipped" || status == "cancelled")) {
		return fail(c, fiber.StatusConflict, fmt.Sprintf(alreadyMsg, status))
	}
	if status == "completed" {
		return fail(c, fiber.StatusConflict, "This schedule entry is already completed.")
	}
	_, err = a.Pool.Exec(ctx, `UPDATE irrigation_schedules SET status = $1 WHERE id = $2`, newStatus, scheduleID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Database error")
	}
	services.InvalidateUserBrief(ctx, a.Pool, profile.ID)
	return a.getSchedule(c, scheduleID)
}

func (a *App) getSchedule(c *fiber.Ctx, scheduleID int) error {
	ctx := c.UserContext()
	profile := c.Locals("profile").(*models.Profile)
	var row models.ScheduleRow
	err := a.Pool.QueryRow(ctx,
		`SELECT s.id, s.field_id, f.field_name, s.scheduled_date,
		 to_char(s.recommended_start_time, 'HH24:MI'), to_char(s.recommended_window_end, 'HH24:MI'),
		 s.estimated_volume_litres, s.estimated_duration_minutes, s.estimated_depth_mm, s.priority, s.reason,
		 s.reason_code, s.model_version, s.confidence, s.uncertainty_litres, s.status,
		 s.actual_volume_litres, s.actual_duration_minutes, s.actual_start_time, s.actual_end_time,
		 s.prediction_id, s.created_at, s.completed_at
		 FROM irrigation_schedules s LEFT JOIN fields f ON f.id = s.field_id
		 WHERE s.id = $1 AND s.user_id = $2::uuid`, scheduleID, profile.ID).
		Scan(&row.ID, &row.FieldID, &row.FieldName, &row.ScheduledDate,
			&row.RecommendedStartTime, &row.RecommendedWindowEnd, &row.EstimatedVolumeLitres,
			&row.EstimatedDurationMinutes, &row.EstimatedDepthMM, &row.Priority, &row.Reason,
			&row.ReasonCode, &row.ModelVersion, &row.Confidence, &row.UncertaintyLitres, &row.Status,
			&row.ActualVolumeLitres, &row.ActualDurationMinutes, &row.ActualStartTime,
			&row.ActualEndTime, &row.PredictionID, &row.CreatedAt, &row.CompletedAt)
	if err != nil {
		return fail(c, fiber.StatusNotFound, "Schedule entry not found")
	}
	entry := map[string]any{}
	return c.JSON(scheduleToDict(row, entry))
}

func (a *App) UpdateSchedule(c *fiber.Ctx) error {
	ctx := c.UserContext()
	profile := c.Locals("profile").(*models.Profile)
	scheduleID, err := strconv.Atoi(c.Params("schedule_id"))
	if err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid schedule id")
	}
	var status string
	var snapshot []byte
	err = a.Pool.QueryRow(ctx,
		`SELECT status, input_snapshot FROM irrigation_schedules WHERE id = $1 AND user_id = $2::uuid`, scheduleID, profile.ID).
		Scan(&status, &snapshot)
	if err != nil {
		return fail(c, fiber.StatusNotFound, "Schedule entry not found")
	}
	if status == "completed" {
		return fail(c, fiber.StatusConflict, "A completed schedule entry can no longer be edited.")
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid request body")
	}
	updates := []string{}
	args := []any{}
	add := func(col, key string) {
		raw, ok := present(body, key)
		if !ok || raw == nil {
			return
		}
		updates = append(updates, col+" = $"+strconv.Itoa(len(args)+1))
		args = append(args, raw)
	}
	add("recommended_start_time", "recommended_start_time")
	add("recommended_window_end", "recommended_window_end")
	add("estimated_volume_litres", "estimated_volume_litres")
	add("estimated_duration_minutes", "estimated_duration_minutes")
	add("priority", "priority")
	if len(updates) > 0 {
		args = append(args, scheduleID)
		_, err = a.Pool.Exec(ctx, `UPDATE irrigation_schedules SET `+strings.Join(updates, ", ")+` WHERE id = $`+strconv.Itoa(len(args)), args...)
		if err != nil {
			return fail(c, fiber.StatusInternalServerError, "Database error")
		}
	}
	if raw, ok := present(body, "notes"); ok && raw != nil {
		var notes string
		if err := json.Unmarshal(raw, &notes); err == nil && notes != "" {
			meta := map[string]any{}
			if len(snapshot) > 0 {
				_ = json.Unmarshal(snapshot, &meta)
			}
			meta["farmer_notes"] = notes
			data, _ := json.Marshal(meta)
			_, _ = a.Pool.Exec(ctx, `UPDATE irrigation_schedules SET input_snapshot = $1 WHERE id = $2`, data, scheduleID)
		}
	}
	return a.getSchedule(c, scheduleID)
}

func (a *App) CompleteSchedule(c *fiber.Ctx) error {
	ctx := c.UserContext()
	profile := c.Locals("profile").(*models.Profile)
	scheduleID, err := strconv.Atoi(c.Params("schedule_id"))
	if err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid schedule id")
	}
	var row models.ScheduleRow
	err = a.Pool.QueryRow(ctx,
		`SELECT field_id, status FROM irrigation_schedules WHERE id = $1 AND user_id = $2::uuid`, scheduleID, profile.ID).
		Scan(&row.FieldID, &row.Status)
	if err != nil {
		return fail(c, fiber.StatusNotFound, "Schedule entry not found")
	}
	if row.Status == "completed" {
		return fail(c, fiber.StatusConflict, "This schedule entry is already completed.")
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid request body")
	}
	actualVolume := (*float64)(nil)
	actualDuration := (*float64)(nil)
	actualStart := (*time.Time)(nil)
	actualEnd := (*time.Time)(nil)
	var notes, applicationMethod, waterSource *string
	if raw, ok := present(body, "actual_volume_litres"); ok && raw != nil {
		json.Unmarshal(raw, &actualVolume)
	}
	if raw, ok := present(body, "actual_duration_minutes"); ok && raw != nil {
		json.Unmarshal(raw, &actualDuration)
	}
	if raw, ok := present(body, "actual_start_time"); ok && raw != nil {
		var value string
		if err := json.Unmarshal(raw, &value); err == nil {
			if parsed, err := parseTime(value); err == nil {
				actualStart = &parsed
			}
		}
	}
	if raw, ok := present(body, "actual_end_time"); ok && raw != nil {
		var value string
		if err := json.Unmarshal(raw, &value); err == nil {
			if parsed, err := parseTime(value); err == nil {
				actualEnd = &parsed
			}
		}
	}
	if raw, ok := present(body, "notes"); ok && raw != nil {
		json.Unmarshal(raw, &notes)
	}
	if raw, ok := present(body, "application_method"); ok && raw != nil {
		json.Unmarshal(raw, &applicationMethod)
	}
	if raw, ok := present(body, "water_source"); ok && raw != nil {
		json.Unmarshal(raw, &waterSource)
	}
	now := time.Now().UTC()
	start := now
	if actualStart != nil {
		start = *actualStart
	}
	end := start
	if actualDuration != nil {
		end = start.Add(time.Duration(*actualDuration) * time.Minute)
	}
	if actualEnd != nil {
		end = *actualEnd
	}
	now = time.Now().UTC()
	_, err = a.Pool.Exec(ctx,
		`INSERT INTO irrigation_events (user_id, field_id, start_time, end_time, duration_minutes, water_volume_litres,
		 application_method, water_source, recorded_by, notes)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'manual', $9)`,
		profile.ID, row.FieldID, start, end, actualDuration, actualVolume, applicationMethod, waterSource, notes)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Database error")
	}
	_, err = a.Pool.Exec(ctx,
		`UPDATE irrigation_schedules SET status = 'completed', completed_at = $1, actual_volume_litres = $2,
		 actual_duration_minutes = $3, actual_start_time = $4, actual_end_time = $5 WHERE id = $6`,
		now, actualVolume, actualDuration, start, end, scheduleID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Database error")
	}
	services.InvalidateUserBrief(ctx, a.Pool, profile.ID)
	return a.getSchedule(c, scheduleID)
}

func (a *App) CreateEvent(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	ctx := c.UserContext()
	var body map[string]json.RawMessage
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid request body")
	}
	fieldIDRaw, ok := present(body, "field_id")
	if !ok || fieldIDRaw == nil {
		return fail(c, fiber.StatusUnprocessableEntity, "field_id is required")
	}
	var fieldID int
	if err := json.Unmarshal(fieldIDRaw, &fieldID); err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid field id")
	}
	field, fErr := a.fieldForUser(c, fieldID)
	if fErr != nil {
		return fail(c, fiber.StatusInternalServerError, "Database error")
	}
	if field == nil {
		return fail(c, fiber.StatusNotFound, "Field not found")
	}
	startRaw, _ := present(body, "start_time")
	var startTime time.Time
	if err := json.Unmarshal(startRaw, &startTime); err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid start_time")
	}
	if startTime.UTC() != startTime {
		startTime = startTime.UTC()
	}
	var endTime *time.Time
	if raw, ok := present(body, "end_time"); ok && raw != nil {
		var value string
		json.Unmarshal(raw, &value)
		if parsed, err := parseTime(value); err == nil {
			endTime = &parsed
		}
	}
	var duration, volume *float64
	if raw, ok := present(body, "duration_minutes"); ok && raw != nil {
		json.Unmarshal(raw, &duration)
	}
	if raw, ok := present(body, "water_volume_litres"); ok && raw != nil {
		json.Unmarshal(raw, &volume)
	}
	var method, source, notes *string
	if raw, ok := present(body, "application_method"); ok && raw != nil {
		json.Unmarshal(raw, &method)
	}
	if raw, ok := present(body, "water_source"); ok && raw != nil {
		json.Unmarshal(raw, &source)
	}
	if raw, ok := present(body, "notes"); ok && raw != nil {
		json.Unmarshal(raw, &notes)
	}
	var event models.IrrigationEventRow
	err := a.Pool.QueryRow(ctx,
		`INSERT INTO irrigation_events (user_id, field_id, start_time, end_time, duration_minutes, water_volume_litres,
		 application_method, water_source, recorded_by, notes)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'manual', $9)
		 RETURNING id, field_id, start_time, end_time, duration_minutes, water_volume_litres, application_method,
		 water_source, recorded_by, notes, created_at`,
		profile.ID, fieldID, startTime, endTime, duration, volume, method, source, notes).
		Scan(&event.ID, &event.FieldID, &event.StartTime, &event.EndTime, &event.DurationMinutes,
			&event.WaterVolumeLitres, &event.ApplicationMethod, &event.WaterSource, &event.RecordedBy,
			&event.Notes, &event.CreatedAt)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Database error")
	}
	event.RecordedBy = "manual"
	services.InvalidateUserBrief(ctx, a.Pool, profile.ID)
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"id":                  event.ID,
		"field_id":            event.FieldID,
		"field_name":          (*string)(nil),
		"start_time":          pyfmt.Iso(event.StartTime),
		"end_time":            optTimeIsoPtr(event.EndTime),
		"duration_minutes":    event.DurationMinutes,
		"water_volume_litres": event.WaterVolumeLitres,
		"volume_measured":     event.WaterVolumeLitres != nil,
		"application_method":  event.ApplicationMethod,
		"water_source":        event.WaterSource,
		"recorded_by":         event.RecordedBy,
		"notes":               event.Notes,
		"created_at":          pyfmt.Iso(event.CreatedAt),
	})
}

func (a *App) ListEvents(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	ctx := c.UserContext()
	var fieldID *int
	if raw := c.Query("field_id"); raw != "" {
		id, err := strconv.Atoi(raw)
		if err != nil {
			return fail(c, fiber.StatusUnprocessableEntity, "Invalid field id")
		}
		fieldID = &id
		field, fErr := a.fieldForUser(c, id)
		if fErr != nil {
			return fail(c, fiber.StatusInternalServerError, "Database error")
		}
		if field == nil {
			return fail(c, fiber.StatusNotFound, "Field not found")
		}
	}
	var start, end *time.Time
	if raw := c.Query("start_date"); raw != "" {
		if parsed, err := parseTime(raw); err == nil {
			start = &parsed
		}
	}
	if raw := c.Query("end_date"); raw != "" {
		if parsed, err := parseTime(raw); err == nil {
			end = &parsed
		}
	}
	limit, _ := queryInt(c, "limit", 100)
	offset, _ := queryInt(c, "offset", 0)
	query := `SELECT e.id, e.field_id, f.field_name, e.start_time, e.end_time, e.duration_minutes, e.water_volume_litres,
	 e.application_method, e.water_source, e.recorded_by, e.notes, e.created_at
	 FROM irrigation_events e LEFT JOIN fields f ON f.id = e.field_id WHERE e.user_id = $1::uuid`
	args := []any{profile.ID}
	arg := 2
	if fieldID != nil {
		query += fmt.Sprintf(" AND e.field_id = $%d", arg)
		args = append(args, *fieldID)
		arg++
	}
	if start != nil {
		query += fmt.Sprintf(" AND e.start_time >= $%d", arg)
		args = append(args, *start)
		arg++
	}
	if end != nil {
		query += fmt.Sprintf(" AND e.start_time <= $%d", arg)
		args = append(args, *end)
		arg++
	}
	query += fmt.Sprintf(" ORDER BY e.start_time DESC LIMIT $%d OFFSET $%d", arg, arg+1)
	args = append(args, limit, offset)
	rows, err := a.Pool.Query(ctx, query, args...)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Database error")
	}
	defer rows.Close()
	items := []any{}
	total := 0
	_ = a.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM irrigation_events WHERE user_id = $1::uuid`, profile.ID).Scan(&total)
	for rows.Next() {
		var e models.IrrigationEventRow
		if err := rows.Scan(&e.ID, &e.FieldID, &e.FieldName, &e.StartTime, &e.EndTime, &e.DurationMinutes,
			&e.WaterVolumeLitres, &e.ApplicationMethod, &e.WaterSource, &e.RecordedBy, &e.Notes, &e.CreatedAt); err != nil {
			return fail(c, fiber.StatusInternalServerError, "Database error")
		}
		items = append(items, fiber.Map{
			"id": e.ID, "field_id": e.FieldID, "field_name": e.FieldName,
			"start_time": pyfmt.Iso(e.StartTime), "end_time": optTimeIsoPtr(e.EndTime),
			"duration_minutes": e.DurationMinutes, "water_volume_litres": e.WaterVolumeLitres,
			"volume_measured": e.WaterVolumeLitres != nil, "application_method": e.ApplicationMethod,
			"water_source": e.WaterSource, "recorded_by": e.RecordedBy, "notes": e.Notes,
			"created_at": pyfmt.Iso(e.CreatedAt),
		})
	}
	return c.JSON(fiber.Map{"items": items, "total": total, "limit": limit, "offset": offset})
}

func (a *App) GetSettings(c *fiber.Ctx) error {
	return a.upsertSettings(c, false)
}

func (a *App) PutSettings(c *fiber.Ctx) error {
	return a.upsertSettings(c, true)
}

func (a *App) upsertSettings(c *fiber.Ctx, isPut bool) error {
	ctx := c.UserContext()
	fieldID, err := strconv.Atoi(c.Params("field_id"))
	if err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid field id")
	}
	field, fErr := a.fieldForUser(c, fieldID)
	if fErr != nil {
		return fail(c, fiber.StatusInternalServerError, "Database error")
	}
	if field == nil {
		return fail(c, fiber.StatusNotFound, "Field not found")
	}
	var s models.SettingsRow
	err = a.Pool.QueryRow(ctx,
		`SELECT id, application_method, application_rate_litres_per_hour, application_efficiency, water_source, notes
		 FROM field_irrigation_settings WHERE field_id = $1`, fieldID).
		Scan(&s.ID, &s.ApplicationMethod, &s.ApplicationRateLitresPerHour, &s.ApplicationEfficiency, &s.WaterSource, &s.Notes)
	if err != nil {
		s = models.SettingsRow{FieldID: fieldID}
	} else {
		s.FieldID = fieldID
	}
	if isPut {
		var body map[string]json.RawMessage
		if err := json.Unmarshal(c.Body(), &body); err != nil {
			return fail(c, fiber.StatusUnprocessableEntity, "Invalid request body")
		}
		if raw, ok := present(body, "application_method"); ok && raw != nil {
			json.Unmarshal(raw, &s.ApplicationMethod)
		}
		if raw, ok := present(body, "application_rate_litres_per_hour"); ok && raw != nil {
			json.Unmarshal(raw, &s.ApplicationRateLitresPerHour)
		}
		if raw, ok := present(body, "application_efficiency"); ok && raw != nil {
			json.Unmarshal(raw, &s.ApplicationEfficiency)
		}
		if raw, ok := present(body, "water_source"); ok && raw != nil {
			json.Unmarshal(raw, &s.WaterSource)
		}
		if raw, ok := present(body, "notes"); ok && raw != nil {
			json.Unmarshal(raw, &s.Notes)
		}
		_, err = a.Pool.Exec(ctx,
			`INSERT INTO field_irrigation_settings (field_id, application_method, application_rate_litres_per_hour,
			 application_efficiency, water_source, notes)
			 VALUES ($1, $2, $3, $4, $5, $6)
			 ON CONFLICT (field_id) DO UPDATE SET
			 application_method = EXCLUDED.application_method,
			 application_rate_litres_per_hour = EXCLUDED.application_rate_litres_per_hour,
			 application_efficiency = EXCLUDED.application_efficiency,
			 water_source = EXCLUDED.water_source,
			 notes = EXCLUDED.notes,
			 updated_at = now()`,
			fieldID, s.ApplicationMethod, s.ApplicationRateLitresPerHour, s.ApplicationEfficiency, s.WaterSource, s.Notes)
		if err != nil {
			return fail(c, fiber.StatusInternalServerError, "Database error")
		}
	}
	return c.JSON(fiber.Map{
		"field_id":                         s.FieldID,
		"application_method":               s.ApplicationMethod,
		"application_rate_litres_per_hour": s.ApplicationRateLitresPerHour,
		"application_efficiency":           s.ApplicationEfficiency,
		"water_source":                     s.WaterSource,
		"notes":                            s.Notes,
	})
}

func (a *App) GetPreferences(c *fiber.Ctx) error {
	return a.upsertPreferences(c, false)
}

func (a *App) PutPreferences(c *fiber.Ctx) error {
	return a.upsertPreferences(c, true)
}

func (a *App) upsertPreferences(c *fiber.Ctx, isPut bool) error {
	ctx := c.UserContext()
	profile := c.Locals("profile").(*models.Profile)
	var p models.PreferenceRow
	err := a.Pool.QueryRow(ctx,
		`SELECT id, to_char(preferred_start_time, 'HH24:MI'), to_char(preferred_end_time, 'HH24:MI'),
		 max_daily_volume_litres, irrigation_days, notes
		 FROM farmer_irrigation_preferences WHERE user_id = $1::uuid`, profile.ID).
		Scan(&p.ID, &p.PreferredStartTime, &p.PreferredEndTime, &p.MaxDailyVolumeLitres, &p.IrrigationDays, &p.Notes)
	if err != nil {
		p = models.PreferenceRow{UserID: profile.ID, IrrigationDays: "all"}
	}
	if isPut {
		var body map[string]json.RawMessage
		if err := json.Unmarshal(c.Body(), &body); err != nil {
			return fail(c, fiber.StatusUnprocessableEntity, "Invalid request body")
		}
		if raw, ok := present(body, "preferred_start_time"); ok && raw != nil {
			json.Unmarshal(raw, &p.PreferredStartTime)
		}
		if raw, ok := present(body, "preferred_end_time"); ok && raw != nil {
			json.Unmarshal(raw, &p.PreferredEndTime)
		}
		if raw, ok := present(body, "max_daily_volume_litres"); ok && raw != nil {
			json.Unmarshal(raw, &p.MaxDailyVolumeLitres)
		}
		if raw, ok := present(body, "irrigation_days"); ok && raw != nil {
			json.Unmarshal(raw, &p.IrrigationDays)
		}
		if raw, ok := present(body, "notes"); ok && raw != nil {
			json.Unmarshal(raw, &p.Notes)
		}
		_, err = a.Pool.Exec(ctx,
			`INSERT INTO farmer_irrigation_preferences (user_id, preferred_start_time, preferred_end_time,
			 max_daily_volume_litres, irrigation_days, notes)
			 VALUES ($1::uuid, $2, $3, $4, $5, $6)
			 ON CONFLICT (user_id) DO UPDATE SET
			 preferred_start_time = EXCLUDED.preferred_start_time,
			 preferred_end_time = EXCLUDED.preferred_end_time,
			 max_daily_volume_litres = EXCLUDED.max_daily_volume_litres,
			 irrigation_days = EXCLUDED.irrigation_days,
			 notes = EXCLUDED.notes,
			 updated_at = now()`,
			profile.ID, p.PreferredStartTime, p.PreferredEndTime, p.MaxDailyVolumeLitres, p.IrrigationDays, p.Notes)
		if err != nil {
			return fail(c, fiber.StatusInternalServerError, "Database error")
		}
	}

	return c.JSON(fiber.Map{
		"preferred_start_time":    p.PreferredStartTime,
		"preferred_end_time":      p.PreferredEndTime,
		"max_daily_volume_litres": p.MaxDailyVolumeLitres,
		"irrigation_days":         p.IrrigationDays,
		"notes":                   p.Notes,
	})
}

func (a *App) ListSchedules(c *fiber.Ctx) error {
	ctx := c.UserContext()
	profile := c.Locals("profile").(*models.Profile)
	var fieldID *int
	var startDate, endDate *time.Time
	var statusFilter string
	if raw := c.Query("field_id"); raw != "" {
		id, err := strconv.Atoi(raw)
		if err != nil {
			return fail(c, fiber.StatusUnprocessableEntity, "Invalid field id")
		}
		fieldID = &id
		field, fErr := a.fieldForUser(c, id)
		if fErr != nil {
			return fail(c, fiber.StatusInternalServerError, "Database error")
		}
		if field == nil {
			return fail(c, fiber.StatusNotFound, "Field not found")
		}
	}
	if raw := c.Query("start_date"); raw != "" {
		if parsed, err := parseTime(raw); err == nil {
			startDate = &parsed
		}
	}
	if raw := c.Query("end_date"); raw != "" {
		if parsed, err := parseTime(raw); err == nil {
			endDate = &parsed
		}
	}
	statusFilter = c.Query("status")
	limit, _ := queryInt(c, "limit", 100)
	offset, _ := queryInt(c, "offset", 0)
	query := `SELECT s.id, s.field_id, f.field_name, s.scheduled_date,
	 to_char(s.recommended_start_time, 'HH24:MI'), to_char(s.recommended_window_end, 'HH24:MI'),
	 s.estimated_volume_litres, s.estimated_duration_minutes, s.estimated_depth_mm, s.priority, s.reason,
	 s.reason_code, s.model_version, s.confidence, s.uncertainty_litres, s.status,
	 s.actual_volume_litres, s.actual_duration_minutes, s.actual_start_time, s.actual_end_time,
	 s.prediction_id, s.created_at, s.completed_at
	 FROM irrigation_schedules s LEFT JOIN fields f ON f.id = s.field_id
	 WHERE s.user_id = $1::uuid`
	args := []any{profile.ID}
	arg := 2
	if fieldID != nil {
		query += fmt.Sprintf(" AND s.field_id = $%d", arg)
		args = append(args, *fieldID)
		arg++
	}
	if startDate != nil {
		query += fmt.Sprintf(" AND s.scheduled_date >= $%d", arg)
		args = append(args, (*startDate).Format("2006-01-02"))
		arg++
	}
	if endDate != nil {
		query += fmt.Sprintf(" AND s.scheduled_date <= $%d", arg)
		args = append(args, (*endDate).Format("2006-01-02"))
		arg++
	}
	if statusFilter != "" {
		query += fmt.Sprintf(" AND s.status = $%d", arg)
		args = append(args, statusFilter)
		arg++
	}
	query += fmt.Sprintf(" ORDER BY s.scheduled_date DESC LIMIT $%d OFFSET $%d", arg, arg+1)
	args = append(args, limit, offset)
	rows, err := a.Pool.Query(ctx, query, args...)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Database error")
	}
	defer rows.Close()
	out := []any{}
	for rows.Next() {
		var row models.ScheduleRow
		if err := rows.Scan(&row.ID, &row.FieldID, &row.FieldName, &row.ScheduledDate,
			&row.RecommendedStartTime, &row.RecommendedWindowEnd, &row.EstimatedVolumeLitres,
			&row.EstimatedDurationMinutes, &row.EstimatedDepthMM, &row.Priority, &row.Reason,
			&row.ReasonCode, &row.ModelVersion, &row.Confidence, &row.UncertaintyLitres, &row.Status,
			&row.ActualVolumeLitres, &row.ActualDurationMinutes, &row.ActualStartTime,
			&row.ActualEndTime, &row.PredictionID, &row.CreatedAt, &row.CompletedAt); err != nil {
			return fail(c, fiber.StatusInternalServerError, "Database error")
		}
		out = append(out, scheduleToDict(row, map[string]any{}))
	}
	return c.JSON(out)
}
