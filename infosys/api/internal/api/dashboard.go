package api

import (
	"math"
	"time"

	"github.com/gofiber/fiber/v2"

	"verdant/api/internal/models"
	"verdant/api/internal/pyfmt"
	"verdant/api/internal/services"
)

type FieldMoistureSummary struct {
	ID                int      `json:"id"`
	FieldName         string   `json:"field_name"`
	CropType          string   `json:"crop_type"`
	SoilType          string   `json:"soil_type"`
	GrowthStage       string   `json:"growth_stage"`
	AreaAcres         float64  `json:"area_acres"`
	Location          string   `json:"location"`
	LatestMoisture    *float64 `json:"latest_moisture"`
	MoistureCondition string   `json:"moisture_condition"`
	LastUpdated       *string  `json:"last_updated"`
	HasSensor         bool     `json:"has_sensor"`
	SensorIdentifier  *string  `json:"sensor_identifier"`
	SensorID          *int     `json:"sensor_id"`
	Source            *string  `json:"source"`
	ValidationStatus  *string  `json:"validation_status"`
	IngestedAt        *string  `json:"ingested_at"`
	Freshness         string   `json:"freshness"`
	AgeHours          *float64 `json:"age_hours"`
	Status            string   `json:"status"`
	StatusReason      string   `json:"status_reason"`
	RequiresAttention bool     `json:"requires_attention"`
	ThresholdLow      float64  `json:"threshold_low"`
	ThresholdHigh     float64  `json:"threshold_high"`
	CropBand          bool     `json:"crop_band"`
	SoilAdjusted      bool     `json:"soil_adjusted"`
}

type DashboardSummaryResponse struct {
	TotalFields              int            `json:"total_fields"`
	AverageMoisture          float64        `json:"average_moisture"`
	FieldsRequiringAttention int            `json:"fields_requiring_attention"`
	FieldsWithNoData         int            `json:"fields_with_no_data"`
	LatestSensorUpdate       *string        `json:"latest_sensor_update"`
	StatusCounts             map[string]int `json:"status_counts"`
}

type AlertItem struct {
	FieldID       int      `json:"field_id"`
	FieldName     string   `json:"field_name"`
	Type          string   `json:"type"`
	Severity      string   `json:"severity"`
	Message       string   `json:"message"`
	Moisture      *float64 `json:"moisture,omitempty"`
	ThresholdLow  float64  `json:"threshold_low,omitempty"`
	ThresholdHigh float64  `json:"threshold_high,omitempty"`
	AgeHours      *float64 `json:"age_hours,omitempty"`
}

func (a *App) getFieldSummaries(c *fiber.Ctx) ([]FieldMoistureSummary, error) {
	ctx := c.UserContext()
	profile := c.Locals("profile").(*models.Profile)
	now := time.Now().UTC()

	fields, err := fieldsForUser(ctx, a.Pool, profile.ID)
	if err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		return []FieldMoistureSummary{}, nil
	}

	fieldIDs := make([]int, len(fields))
	for i, f := range fields {
		fieldIDs[i] = f.ID
	}

	type readingData struct {
		ID               int
		Moisture         float64
		SoilTemp         *float64
		RecordedAt       time.Time
		IngestedAt       time.Time
		ValidationStatus string
		Source           string
		SensorID         *int
	}

	latestReadings := make(map[int]readingData)
	readingRows, err := a.Pool.Query(ctx,
		`SELECT DISTINCT ON (field_id) id, field_id, moisture_percentage, soil_temperature,
		 recorded_at, ingested_at, validation_status, source, sensor_id
		 FROM sensor_readings
		 WHERE field_id = ANY($1)
		 ORDER BY field_id, recorded_at DESC`, fieldIDs)
	if err == nil {
		defer readingRows.Close()
		for readingRows.Next() {
			var r readingData
			var fID int
			if err := readingRows.Scan(&r.ID, &fID, &r.Moisture, &r.SoilTemp, &r.RecordedAt,
				&r.IngestedAt, &r.ValidationStatus, &r.Source, &r.SensorID); err == nil {
				latestReadings[fID] = r
			}
		}
	}

	type sensorData struct {
		Count int
		Ident string
	}
	sensorMap := make(map[int]sensorData)
	sensorRows, err := a.Pool.Query(ctx,
		`SELECT field_id, COUNT(*), COALESCE(MIN(sensor_identifier), '')
		 FROM sensors
		 WHERE field_id = ANY($1)
		 GROUP BY field_id`, fieldIDs)
	if err == nil {
		defer sensorRows.Close()
		for sensorRows.Next() {
			var fID, count int
			var ident string
			if err := sensorRows.Scan(&fID, &count, &ident); err == nil {
				sensorMap[fID] = sensorData{Count: count, Ident: ident}
			}
		}
	}

	summaries := make([]FieldMoistureSummary, 0, len(fields))

	for _, f := range fields {
		r, hasReading := latestReadings[f.ID]
		sData := sensorMap[f.ID]
		hasSensor := sData.Count > 0
		usesSensor := hasReading && (r.SensorID != nil || r.Source == "iot_sensor")

		var (
			mPtr        *float64
			recPtr      *time.Time
			recIso      *string
			ingestIso   *string
			sourcePtr   *string
			valPtr      *string
			sensorIdent *string
		)

		if hasReading {
			mVal := r.Moisture
			mPtr = &mVal
			recUtc := r.RecordedAt.UTC()
			recPtr = &recUtc
			s := pyfmt.Iso(r.RecordedAt)
			recIso = &s
			si := pyfmt.Iso(r.IngestedAt)
			ingestIso = &si
			sourcePtr = &r.Source
			valPtr = &r.ValidationStatus
		}

		if sData.Ident != "" {
			ident := sData.Ident
			sensorIdent = &ident
		}

		state := services.FieldStateOf(mPtr, recPtr, hasSensor, usesSensor, f.CropType, f.SoilType, now)

		loc := f.Location
		if loc == "" {
			if f.Village != nil && *f.Village != "" {
				loc = *f.Village
			}
			if f.District != nil && *f.District != "" {
				if loc != "" {
					loc += ", "
				}
				loc += *f.District
			}
			if f.State != nil && *f.State != "" {
				if loc != "" {
					loc += ", "
				}
				loc += *f.State
			}
		}
		if loc == "" {
			loc = "Field Location"
		}

		summaries = append(summaries, FieldMoistureSummary{
			ID:                f.ID,
			FieldName:         f.FieldName,
			CropType:          f.CropType,
			SoilType:          f.SoilType,
			GrowthStage:       f.GrowthStage,
			AreaAcres:         f.AreaAcres,
			Location:          loc,
			LatestMoisture:    mPtr,
			MoistureCondition: state.Status,
			LastUpdated:       recIso,
			HasSensor:         hasSensor,
			SensorIdentifier:  sensorIdent,
			SensorID:          r.SensorID,
			Source:            sourcePtr,
			ValidationStatus:  valPtr,
			IngestedAt:        ingestIso,
			Freshness:         state.Freshness,
			AgeHours:          state.AgeHours,
			Status:            state.Status,
			StatusReason:      state.Reason,
			RequiresAttention: state.RequiresAttention,
			ThresholdLow:      state.Low,
			ThresholdHigh:     state.High,
			CropBand:          state.CropBand,
			SoilAdjusted:      state.SoilAdjusted,
		})
	}

	return summaries, nil
}

func (a *App) DashboardFields(c *fiber.Ctx) error {
	summaries, err := a.getFieldSummaries(c)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to load dashboard fields")
	}
	return c.JSON(summaries)
}

func (a *App) DashboardSummary(c *fiber.Ctx) error {
	summaries, err := a.getFieldSummaries(c)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to load dashboard summary")
	}

	totalFields := len(summaries)
	moistureSum := 0.0
	moistureCount := 0
	attentionCount := 0
	noDataCount := 0
	statusCounts := map[string]int{}
	var latestUpdate *string

	for _, s := range summaries {
		statusCounts[s.Status]++
		if s.RequiresAttention {
			attentionCount++
		}
		if s.Status == "no_data" || s.Status == "sensor_unavailable" {
			noDataCount++
		}
		if s.LatestMoisture != nil {
			moistureSum += *s.LatestMoisture
			moistureCount++
		}
		if s.LastUpdated != nil {
			if latestUpdate == nil || *s.LastUpdated > *latestUpdate {
				latestUpdate = s.LastUpdated
			}
		}
	}

	avgMoisture := 0.0
	if moistureCount > 0 {
		avgMoisture = math.Round((moistureSum/float64(moistureCount))*10) / 10
	}

	return c.JSON(DashboardSummaryResponse{
		TotalFields:              totalFields,
		AverageMoisture:          avgMoisture,
		FieldsRequiringAttention: attentionCount,
		FieldsWithNoData:         noDataCount,
		LatestSensorUpdate:       latestUpdate,
		StatusCounts:             statusCounts,
	})
}

func (a *App) DashboardAlerts(c *fiber.Ctx) error {
	summaries, err := a.getFieldSummaries(c)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to load alerts")
	}

	alerts := make([]AlertItem, 0)
	for _, s := range summaries {
		if s.Status == "stale" {
			alerts = append(alerts, AlertItem{
				FieldID:   s.ID,
				FieldName: s.FieldName,
				Type:      "stale_sensor",
				Severity:  "warning",
				Message:   "Sensor telemetry delayed or stale; verify probe connection",
				Moisture:  s.LatestMoisture,
				AgeHours:  s.AgeHours,
			})
		} else if s.Status == "critical" {
			alerts = append(alerts, AlertItem{
				FieldID:       s.ID,
				FieldName:     s.FieldName,
				Type:          "critical_deficit",
				Severity:      "critical",
				Message:       "Soil moisture depleted below permanent wilting point threshold",
				Moisture:      s.LatestMoisture,
				ThresholdLow:  s.ThresholdLow,
				ThresholdHigh: s.ThresholdHigh,
				AgeHours:      s.AgeHours,
			})
		} else if s.Status == "needs_review" {
			alerts = append(alerts, AlertItem{
				FieldID:       s.ID,
				FieldName:     s.FieldName,
				Type:          "low_moisture",
				Severity:      "warning",
				Message:       "Soil moisture below management allowed depletion; schedule irrigation",
				Moisture:      s.LatestMoisture,
				ThresholdLow:  s.ThresholdLow,
				ThresholdHigh: s.ThresholdHigh,
				AgeHours:      s.AgeHours,
			})
		}
	}

	return c.JSON(alerts)
}
