package api

import (
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgtype"

	"verdant/api/internal/models"
	"verdant/api/internal/pyfmt"
	"verdant/api/internal/services"
)

type eventRow struct {
	FieldID           int
	StartTime         time.Time
	EndTime           pgtype.Timestamptz
	DurationMinutes   *float64
	WaterVolumeLitres *float64
	ApplicationMethod *string
	WaterSource       *string
	RecordedBy        string
	Notes             *string
	CreatedAt         time.Time
}

func (a *App) DashboardAnalytics(c *fiber.Ctx) error {
	ctx := c.UserContext()
	profile := c.Locals("profile").(*models.Profile)
	tz := resolveTimezoneParam(c.Query("tz"))
	now := time.Now().UTC()
	yt, mt, dt := now.In(tz).Date()
	today := time.Date(yt, mt, dt, 0, 0, 0, 0, tz)

	fields, err := fieldsForUser(ctx, a.Pool, profile.ID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Database error")
	}

	healthy := 0
	attention := 0
	withoutData := 0
	recentSensors := 0
	moistureDistribution := map[string]int{}
	needsUpdate := []any{}

	for _, field := range fields {
		var latest models.Reading
		err := a.Pool.QueryRow(ctx,
			`SELECT id, field_id, sensor_id, sensor_identifier, moisture_percentage, soil_temperature,
			 source, recorded_at, ingested_at, validation_status, growth_stage
			 FROM sensor_readings WHERE field_id = $1 ORDER BY recorded_at DESC LIMIT 1`, field.ID).
			Scan(&latest.ID, &latest.FieldID, &latest.SensorID, &latest.SensorIdentifier,
				&latest.MoisturePercentage, &latest.SoilTemperature, &latest.Source, &latest.RecordedAt,
				&latest.IngestedAt, &latest.ValidationStatus, &latest.GrowthStage)
		hasSensor := false
		var sensorCount int
		a.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM sensors WHERE field_id = $1`, field.ID).Scan(&sensorCount)
		hasSensor = sensorCount > 0
		usesSensor := err == nil && (latest.SensorID != nil || latest.Source == "iot_sensor")
		var moisture *float64
		var recordedAt *time.Time
		if err == nil {
			moisture = &latest.MoisturePercentage
			at := latest.RecordedAt.UTC()
			recordedAt = &at
		}
		state := services.FieldStateOf(moisture, recordedAt, hasSensor, usesSensor, field.CropType, field.SoilType, now)
		moistureDistribution[state.Status]++
		switch {
		case state.Status == "healthy":
			healthy++
		case state.Status == "no_data" || state.Status == "sensor_unavailable":
			withoutData++
			attention++
		default:
			attention++
		}

		if err == nil && usesSensor {
			if age := now.Sub(latest.RecordedAt.UTC()).Hours(); age <= 6 {
				recentSensors++
			}
		}

		if state.Freshness == "stale" || state.Freshness == "missing" {
			entry := map[string]any{
				"field_id":     field.ID,
				"field_name":   field.FieldName,
				"freshness":    state.Freshness,
				"age_hours":    state.AgeHours,
				"last_updated": (*string)(nil),
				"has_sensor":   hasSensor,
			}
			if err == nil {
				entry["last_updated"] = pyfmt.Iso(latest.RecordedAt)
			}
			needsUpdate = append(needsUpdate, entry)
		}
	}

	events := []models.IrrigationEventRow{}
	eventRows, err := a.Pool.Query(ctx,
		`SELECT field_id, start_time, end_time, duration_minutes, water_volume_litres, application_method,
		 water_source, recorded_by, notes, created_at
		 FROM irrigation_events WHERE user_id = $1::uuid ORDER BY start_time DESC`, profile.ID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Database error")
	}
	defer eventRows.Close()
	fieldNameByID := map[int]string{}
	for _, f := range fields {
		fieldNameByID[f.ID] = f.FieldName
	}
	for eventRows.Next() {
		var r eventRow
		if err := eventRows.Scan(&r.FieldID, &r.StartTime, &r.EndTime, &r.DurationMinutes,
			&r.WaterVolumeLitres, &r.ApplicationMethod, &r.WaterSource, &r.RecordedBy,
			&r.Notes, &r.CreatedAt); err != nil {
			return fail(c, fiber.StatusInternalServerError, "Database error")
		}
		name := fieldNameByID[r.FieldID]
		events = append(events, models.IrrigationEventRow{
			ID:                r.FieldID,
			FieldID:           r.FieldID,
			FieldName:         fieldNamePtr(name),
			StartTime:         r.StartTime,
			EndTime:           endTimePtr(r.EndTime),
			DurationMinutes:   r.DurationMinutes,
			WaterVolumeLitres: r.WaterVolumeLitres,
			ApplicationMethod: r.ApplicationMethod,
			WaterSource:       r.WaterSource,
			RecordedBy:        r.RecordedBy,
			Notes:             r.Notes,
			CreatedAt:         r.CreatedAt,
		})
	}

	summary := services.WaterUsage(events, fields, tz, nil, nil, nil)
	periods := services.PeriodTotals(events, tz)

	type schedRow struct {
		ID                       int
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
		ActualVolumeLitres       *float64
		ActualDurationMinutes    *float64
		ActualStartTime          pgtype.Timestamptz
		ActualEndTime            pgtype.Timestamptz
		PredictionID             *int
		CreatedAt                time.Time
		CompletedAt              pgtype.Timestamptz
	}
	schedules := []models.ScheduleRow{}
	schedRows, err := a.Pool.Query(ctx,
		`SELECT s.id, s.field_id, f.field_name, s.scheduled_date,
		 to_char(s.recommended_start_time, 'HH24:MI'), to_char(s.recommended_window_end, 'HH24:MI'),
		 s.estimated_volume_litres, s.estimated_duration_minutes, s.estimated_depth_mm, s.priority, s.reason,
		 s.reason_code, s.model_version, s.confidence, s.uncertainty_litres, s.status,
		 s.actual_volume_litres, s.actual_duration_minutes, s.actual_start_time, s.actual_end_time,
		 s.prediction_id, s.created_at, s.completed_at
		 FROM irrigation_schedules s
		 LEFT JOIN fields f ON f.id = s.field_id
		 WHERE s.user_id = $1::uuid AND s.scheduled_date = $2
		 ORDER BY s.field_id`, profile.ID, today)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Database error")
	}
	defer schedRows.Close()
	for schedRows.Next() {
		var r schedRow
		if err := schedRows.Scan(&r.ID, &r.FieldID, &r.FieldName, &r.ScheduledDate,
			&r.RecommendedStartTime, &r.RecommendedWindowEnd, &r.EstimatedVolumeLitres,
			&r.EstimatedDurationMinutes, &r.EstimatedDepthMM, &r.Priority, &r.Reason,
			&r.ReasonCode, &r.ModelVersion, &r.Confidence, &r.UncertaintyLitres, &r.Status,
			&r.ActualVolumeLitres, &r.ActualDurationMinutes, &r.ActualStartTime,
			&r.ActualEndTime, &r.PredictionID, &r.CreatedAt, &r.CompletedAt); err != nil {
			return fail(c, fiber.StatusInternalServerError, "Database error")
		}
		schedules = append(schedules, models.ScheduleRow{
			ID:                       r.ID,
			UserID:                   profile.ID,
			FieldID:                  r.FieldID,
			FieldName:                r.FieldName,
			ScheduledDate:            r.ScheduledDate,
			RecommendedStartTime:     r.RecommendedStartTime,
			RecommendedWindowEnd:     r.RecommendedWindowEnd,
			EstimatedVolumeLitres:    r.EstimatedVolumeLitres,
			EstimatedDurationMinutes: r.EstimatedDurationMinutes,
			EstimatedDepthMM:         r.EstimatedDepthMM,
			Priority:                 r.Priority,
			Reason:                   r.Reason,
			ReasonCode:               r.ReasonCode,
			ModelVersion:             r.ModelVersion,
			Confidence:               r.Confidence,
			UncertaintyLitres:        r.UncertaintyLitres,
			Status:                   r.Status,
			ActualVolumeLitres:       r.ActualVolumeLitres,
			ActualDurationMinutes:    r.ActualDurationMinutes,
			ActualStartTime:          endTimePtr(r.ActualStartTime),
			ActualEndTime:            endTimePtr(r.ActualEndTime),
			PredictionID:             r.PredictionID,
			CreatedAt:                r.CreatedAt,
		})
	}

	scheduledVolume := 0.0
	scheduledFields := 0
	needingIrrigation := 0
	for _, row := range schedules {
		if row.Status == "pending" || row.Status == "accepted" {
			scheduledFields++
			if row.EstimatedVolumeLitres != nil {
				scheduledVolume += *row.EstimatedVolumeLitres
			}
		}
		if row.Priority == "high" || row.Priority == "critical" {
			needingIrrigation++
		}
	}

	distribution := []any{}
	for status, count := range moistureDistribution {
		distribution = append(distribution, map[string]any{"status": status, "count": count})
	}

	recentEvents := []any{}
	limit := 8
	if len(events) < limit {
		limit = len(events)
	}
	for _, event := range events[:limit] {
		name := ""
		if event.FieldName != nil {
			name = *event.FieldName
		}
		recentEvents = append(recentEvents, map[string]any{
			"id":                  event.ID,
			"field_id":            event.FieldID,
			"field_name":          name,
			"start_time":          pyfmt.Iso(event.StartTime),
			"duration_minutes":    event.DurationMinutes,
			"water_volume_litres": event.WaterVolumeLitres,
			"volume_measured":     event.WaterVolumeLitres != nil,
			"application_method":  event.ApplicationMethod,
		})
	}

	return c.JSON(fiber.Map{
		"total_fields":                        len(fields),
		"fields_healthy":                      healthy,
		"fields_requiring_attention":          attention,
		"fields_without_data":                 withoutData,
		"sensors_reporting_recently":          recentSensors,
		"water_usage_today_litres":            periods["today"].(map[string]any)["litres"],
		"water_usage_this_week_litres":        periods["this_week"].(map[string]any)["litres"],
		"water_usage_this_month_litres":       periods["this_month"].(map[string]any)["litres"],
		"scheduled_volume_today_litres":       pyfmt.Round(scheduledVolume, 1),
		"scheduled_fields_today":              scheduledFields,
		"fields_needing_irrigation_today":     needingIrrigation,
		"moisture_status_distribution":        distribution,
		"crop_water_usage":                    summary.ByCrop,
		"field_water_usage":                   summary.ByField,
		"fields_needing_updated_measurements": needsUpdate,
		"recent_irrigation_events":            recentEvents,
		"daily_water_series":                  summary.DailySeries,
		"weekly_water_series":                 summary.WeeklySeries,
		"monthly_water_series":                summary.MonthlySeries,
		"planned_vs_actual":                   services.PlannedVsActual(schedules, tz, nil),
		"data_notes":                          summary.DataNotes,
		"timezone":                            tz.String(),
		"generated_at":                        pyfmt.Iso(now),
	})
}

func endTimePtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	value := t.Time
	return &value
}

func resolveTimezoneParam(value string) *time.Location {
	loc, err := time.LoadLocation(value)
	if err != nil {
		loc = time.UTC
	}
	return loc
}

func fieldNamePtr(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func resolvePeriodRange(period string, tz *time.Location) (*time.Time, *time.Time, string) {
	now := time.Now().In(tz)
	todayEnd := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 999999999, tz)
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, tz)

	switch period {
	case "daily", "today", "24h":
		s := todayStart.UTC()
		e := todayEnd.UTC()
		return &s, &e, "Today"
	case "weekly", "7d":
		s := todayStart.AddDate(0, 0, -6).UTC()
		e := todayEnd.UTC()
		return &s, &e, "Last 7 days"
	case "monthly", "30d":
		s := todayStart.AddDate(0, 0, -29).UTC()
		e := todayEnd.UTC()
		return &s, &e, "Last 30 days"
	case "90d", "quarterly":
		s := todayStart.AddDate(0, 0, -89).UTC()
		e := todayEnd.UTC()
		return &s, &e, "Last 90 days"
	default:
		return nil, nil, "All recorded history"
	}
}

func (a *App) WaterUsage(c *fiber.Ctx) error {
	ctx := c.UserContext()
	profile := c.Locals("profile").(*models.Profile)
	tz := resolveTimezoneParam(c.Query("tz"))
	period := c.Query("period", "all")
	var fieldID *int
	if raw := c.Query("field_id"); raw != "" {
		id, err := strconv.Atoi(raw)
		if err != nil {
			return fail(c, fiber.StatusUnprocessableEntity, "Invalid field id")
		}
		fieldID = &id
	}
	var start, end *time.Time
	periodLabel := "Custom range"
	if raw := c.Query("start"); raw != "" {
		parsed, err := parseTime(raw)
		if err != nil {
			return fail(c, fiber.StatusUnprocessableEntity, "start must be an ISO-8601 timestamp")
		}
		start = &parsed
	}
	if raw := c.Query("end"); raw != "" {
		parsed, err := parseTime(raw)
		if err != nil {
			return fail(c, fiber.StatusUnprocessableEntity, "end must be an ISO-8601 timestamp")
		}
		end = &parsed
	}
	if start == nil && end == nil {
		start, end, periodLabel = resolvePeriodRange(period, tz)
	}
	fields, err := fieldsForUser(ctx, a.Pool, profile.ID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Database error")
	}
	events := []models.IrrigationEventRow{}
	eventRows, err := a.Pool.Query(ctx,
		`SELECT field_id, start_time, end_time, duration_minutes, water_volume_litres, application_method,
		 water_source, recorded_by, notes, created_at
		 FROM irrigation_events WHERE user_id = $1::uuid ORDER BY start_time DESC`, profile.ID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Database error")
	}
	defer eventRows.Close()
	fieldNameByID := map[int]string{}
	for _, f := range fields {
		fieldNameByID[f.ID] = f.FieldName
	}
	for eventRows.Next() {
		var r eventRow
		if err := eventRows.Scan(&r.FieldID, &r.StartTime, &r.EndTime, &r.DurationMinutes,
			&r.WaterVolumeLitres, &r.ApplicationMethod, &r.WaterSource, &r.RecordedBy,
			&r.Notes, &r.CreatedAt); err != nil {
			return fail(c, fiber.StatusInternalServerError, "Database error")
		}
		name := fieldNameByID[r.FieldID]
		events = append(events, models.IrrigationEventRow{
			ID:                r.FieldID,
			FieldID:           r.FieldID,
			FieldName:         fieldNamePtr(name),
			StartTime:         r.StartTime,
			EndTime:           endTimePtr(r.EndTime),
			DurationMinutes:   r.DurationMinutes,
			WaterVolumeLitres: r.WaterVolumeLitres,
			ApplicationMethod: r.ApplicationMethod,
			WaterSource:       r.WaterSource,
			RecordedBy:        r.RecordedBy,
			Notes:             r.Notes,
			CreatedAt:         r.CreatedAt,
		})
	}
	summary := services.WaterUsage(events, fields, tz, fieldID, start, end)
	allTimeSummary := services.WaterUsage(events, fields, tz, fieldID, nil, nil)
	s7, e7, _ := resolvePeriodRange("7d", tz)
	week7Summary := services.WaterUsage(events, fields, tz, fieldID, s7, e7)

	recentEvents := []any{}
	for _, ev := range events {
		if fieldID != nil && ev.FieldID != *fieldID {
			continue
		}
		if start != nil && ev.StartTime.Before(*start) {
			continue
		}
		if end != nil && ev.StartTime.After(*end) {
			continue
		}
		name := ""
		if ev.FieldName != nil {
			name = *ev.FieldName
		}
		recentEvents = append(recentEvents, map[string]any{
			"id":                  ev.ID,
			"field_id":            ev.FieldID,
			"field_name":          name,
			"start_time":          pyfmt.Iso(ev.StartTime),
			"duration_minutes":    ev.DurationMinutes,
			"water_volume_litres": ev.WaterVolumeLitres,
			"volume_measured":     ev.WaterVolumeLitres != nil,
			"application_method":  ev.ApplicationMethod,
		})
		if len(recentEvents) >= 50 {
			break
		}
	}

	return c.JSON(fiber.Map{
		"period":                        period,
		"period_label":                  periodLabel,
		"total_litres":                  summary.TotalLitres,
		"measured_event_count":          summary.MeasuredEventCount,
		"unmeasured_event_count":        summary.UnmeasuredEventCount,
		"events_without_measurement":    summary.EventsWithoutMeasurement,
		"events":                        recentEvents,
		"all_time_total_litres":         allTimeSummary.TotalLitres,
		"all_time_measured_events":      allTimeSummary.MeasuredEventCount,
		"recent_7d_litres":              week7Summary.TotalLitres,
		"period_start":                  summary.PeriodStart,
		"period_end":                    summary.PeriodEnd,
		"by_field":                      summary.ByField,
		"by_crop":                       summary.ByCrop,
		"by_day":                        summary.ByDay,
		"daily_series":                  summary.DailySeries,
		"weekly_series":                 summary.WeeklySeries,
		"monthly_series":                summary.MonthlySeries,
		"average_per_event_litres":      summary.AveragePerEventLitres,
		"average_per_event_days":        summary.AveragePerEventDays,
		"irrigation_frequency_per_week": summary.IrrigationFrequencyPerWeek,
		"litres_per_acre":               summary.LitresPerAcre,
		"timezone":                      tz.String(),
		"data_notes":                    summary.DataNotes,
	})
}

func (a *App) WaterUsageTrends(c *fiber.Ctx) error {
	ctx := c.UserContext()
	profile := c.Locals("profile").(*models.Profile)
	tz := resolveTimezoneParam(c.Query("tz"))
	days, _ := queryInt(c, "days", 30)
	var fieldID *int
	if raw := c.Query("field_id"); raw != "" {
		id, err := strconv.Atoi(raw)
		if err != nil {
			return fail(c, fiber.StatusUnprocessableEntity, "Invalid field id")
		}
		fieldID = &id
	}
	var start, end *time.Time
	if days > 0 {
		now := time.Now().In(tz)
		todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, tz)
		todayEnd := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 999999999, tz)
		s := todayStart.AddDate(0, 0, -(days - 1)).UTC()
		e := todayEnd.UTC()
		start = &s
		end = &e
	}
	fields, err := fieldsForUser(ctx, a.Pool, profile.ID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Database error")
	}
	events := []models.IrrigationEventRow{}
	eventRows, err := a.Pool.Query(ctx,
		`SELECT field_id, start_time, end_time, duration_minutes, water_volume_litres, application_method,
		 water_source, recorded_by, notes, created_at
		 FROM irrigation_events WHERE user_id = $1::uuid ORDER BY start_time DESC`, profile.ID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Database error")
	}
	defer eventRows.Close()
	fieldNameByID := map[int]string{}
	for _, f := range fields {
		fieldNameByID[f.ID] = f.FieldName
	}
	for eventRows.Next() {
		var r eventRow
		if err := eventRows.Scan(&r.FieldID, &r.StartTime, &r.EndTime, &r.DurationMinutes,
			&r.WaterVolumeLitres, &r.ApplicationMethod, &r.WaterSource, &r.RecordedBy,
			&r.Notes, &r.CreatedAt); err != nil {
			return fail(c, fiber.StatusInternalServerError, "Database error")
		}
		name := fieldNameByID[r.FieldID]
		events = append(events, models.IrrigationEventRow{
			ID:                r.FieldID,
			FieldID:           r.FieldID,
			FieldName:         fieldNamePtr(name),
			StartTime:         r.StartTime,
			EndTime:           endTimePtr(r.EndTime),
			DurationMinutes:   r.DurationMinutes,
			WaterVolumeLitres: r.WaterVolumeLitres,
			ApplicationMethod: r.ApplicationMethod,
			WaterSource:       r.WaterSource,
			RecordedBy:        r.RecordedBy,
			Notes:             r.Notes,
			CreatedAt:         r.CreatedAt,
		})
	}
	summary := services.WaterUsage(events, fields, tz, fieldID, start, end)
	compDays := days
	if compDays <= 0 {
		compDays = 30
	}
	comparison := services.PreviousPeriodComparison(events, tz, compDays)
	periods := services.PeriodTotals(events, tz)
	return c.JSON(fiber.Map{
		"days":                          days,
		"total_litres":                  summary.TotalLitres,
		"measured_event_count":          summary.MeasuredEventCount,
		"unmeasured_event_count":        summary.UnmeasuredEventCount,
		"daily":                         summary.DailySeries,
		"weekly":                        summary.WeeklySeries,
		"monthly":                       summary.MonthlySeries,
		"by_day":                        summary.ByDay,
		"by_crop":                       summary.ByCrop,
		"by_field":                      summary.ByField,
		"planned_vs_actual":             summary.PlannedVsActual,
		"estimated_vs_actual":           summary.EstimatedVsActual,
		"period_comparison":             comparison,
		"period_totals":                 periods,
		"average_per_event_litres":      summary.AveragePerEventLitres,
		"average_per_event_days":        summary.AveragePerEventDays,
		"irrigation_frequency_per_week": summary.IrrigationFrequencyPerWeek,
		"timezone":                      tz.String(),
		"data_notes":                    summary.DataNotes,
	})
}
