package api

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"

	"verdant/api/internal/ml"
	"verdant/api/internal/models"
	"verdant/api/internal/services"
)

func (a *App) CurrentWeather(c *fiber.Ctx) error {
	ctx := c.UserContext()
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
	forceRefresh := c.Query("refresh") == "true" || c.Query("refresh") == "1"
	res := a.WeatherSvc.GetCurrent(ctx, *field, forceRefresh)
	return c.JSON(res)
}

func (a *App) ForecastWeather(c *fiber.Ctx) error {
	ctx := c.UserContext()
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
	forceRefresh := c.Query("refresh") == "true" || c.Query("refresh") == "1"
	res := a.WeatherSvc.GetForecast(ctx, *field, forceRefresh)
	return c.JSON(res)
}

// ForecastSnapshots handles GET /weather/snapshots/:field_id?as_of=<RFC3339> for zero-leakage point-in-time queries.
func (a *App) ForecastSnapshots(c *fiber.Ctx) error {
	ctx := c.UserContext()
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

	asOf := time.Now().UTC()
	if rawAsOf := c.Query("as_of"); rawAsOf != "" {
		parsed, pErr := time.Parse(time.RFC3339, rawAsOf)
		if pErr != nil {
			return fail(c, fiber.StatusBadRequest, "as_of must be RFC3339 timestamp")
		}
		asOf = parsed.UTC()
	}
	limit, _ := strconv.Atoi(c.Query("limit", "40"))
	snaps, err := a.WeatherSvc.QueryForecastSnapshotsAsOf(ctx, fieldID, asOf, limit)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to query point-in-time forecast snapshots")
	}
	return c.JSON(fiber.Map{
		"field_id":   fieldID,
		"as_of":      asOf.Format(time.RFC3339),
		"snapshots":  snaps,
	})
}

// WeatherProvidersInfo handles GET /weather/providers documenting active failover chain and rate-limit configuration.
func (a *App) WeatherProvidersInfo(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{
		"primary_provider":   "openweathermap",
		"secondary_provider": "tomorrow_io",
		"regional_fallback":  "open-meteo",
		"cache_ttl_minutes":  fiber.Map{"current": 15, "forecast": 30},
		"rate_limit_cooldown_minutes": 5,
		"configured": fiber.Map{
			"openweathermap": a.Cfg.OpenWeatherMapAPIKey != "",
			"tomorrow_io":    a.Cfg.TomorrowIOAPIKey != "",
			"open_meteo":     true,
		},
		"snapshot_leakage_guard": "issued_at <= decision_timestamp",
	})
}

func (a *App) GuidanceList(c *fiber.Ctx) error {
	ctx := c.UserContext()
	profile := c.Locals("profile").(*models.Profile)
	fields, err := fieldsForUser(ctx, a.Pool, profile.ID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Database error")
	}
	now := time.Now().UTC()
	out := make([]services.Guidance, 0, len(fields))
	for _, field := range fields {
		g, err := a.buildGuidanceForField(ctx, field, now)
		if err != nil {
			return fail(c, fiber.StatusInternalServerError, "Database error")
		}
		out = append(out, g)
	}
	return c.JSON(out)
}

func (a *App) GuidanceField(c *fiber.Ctx) error {
	ctx := c.UserContext()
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
	g, err := a.buildGuidanceForField(ctx, *field, time.Now().UTC())
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Database error")
	}
	return c.JSON(g)
}

func (a *App) buildGuidanceForField(ctx context.Context, field models.Field, now time.Time) (services.Guidance, error) {
	var latest models.Reading
	err := a.Pool.QueryRow(ctx,
		`SELECT r.id, r.field_id, r.sensor_id, s.sensor_identifier, r.moisture_percentage, r.soil_temperature,
		 r.source, r.recorded_at, r.ingested_at, r.validation_status, COALESCE(r.growth_stage, '')
		 FROM sensor_readings r LEFT JOIN sensors s ON s.id = r.sensor_id
		 WHERE r.field_id = $1 ORDER BY r.recorded_at DESC LIMIT 1`, field.ID).
		Scan(&latest.ID, &latest.FieldID, &latest.SensorID, &latest.SensorIdentifier,
			&latest.MoisturePercentage, &latest.SoilTemperature, &latest.Source, &latest.RecordedAt,
			&latest.IngestedAt, &latest.ValidationStatus, &latest.GrowthStage)

	var latestReading *services.GuidanceReading
	if err == nil {
		latestReading = &services.GuidanceReading{
			MoisturePercentage: latest.MoisturePercentage,
			RecordedAt:         latest.RecordedAt,
			SensorID:           latest.SensorID,
			Source:             latest.Source,
			SensorIdentifier:   latest.SensorIdentifier,
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return services.Guidance{}, err
	}

	sensors := []string{}
	if rows, qErr := a.Pool.Query(ctx, `SELECT sensor_identifier FROM sensors WHERE field_id = $1 ORDER BY sensor_identifier`, field.ID); qErr == nil {
		defer rows.Close()
		for rows.Next() {
			var sId string
			if scanErr := rows.Scan(&sId); scanErr == nil {
				sensors = append(sensors, sId)
			}
		}
	}

	var liveWeather *services.GuidanceWeather
	if field.Latitude != nil && field.Longitude != nil {
		cur := a.WeatherSvc.GetCurrent(ctx, field, false)
		if cur.Available {
			recTime := now
			if cur.RecordedAt != nil {
				if parsed, parseErr := parseTime(*cur.RecordedAt); parseErr == nil {
					recTime = parsed
				}
			}
			rainProb := cur.RainfallProbability
			rainVal := cur.Rainfall
			// Also check 24h forecast rainfall probability if current pop is 0
			fc := a.WeatherSvc.GetForecast(ctx, field, false)
			if fc.Available && fc.Next24hMaxRainPop > rainProb {
				rainProb = fc.Next24hMaxRainPop
			}
			if fc.Available && fc.Next24hRainMM > rainVal {
				rainVal = fc.Next24hRainMM
			}
			liveWeather = &services.GuidanceWeather{
				Temperature:         cur.Temperature,
				RainfallProbability: &rainProb,
				Rainfall:            &rainVal,
				RecordedAt:          recTime,
				Provider:            cur.Source,
			}
		}
	}

	gField := services.GuidanceField{
		ID:          field.ID,
		FieldName:   field.FieldName,
		CropType:    field.CropType,
		SoilType:    field.SoilType,
		GrowthStage: field.GrowthStage,
	}
	return services.BuildGuidance(gField, latestReading, sensors, liveWeather, now), nil
}

func (a *App) MLStatus(c *fiber.Ctx) error {
	ctx := c.UserContext()
	_ = c.Locals("profile")
	model, modelErr := ml.Default()
	bundle, statsErr := services.BuildDatasetStatsFromDB(a.Pool, ctx)
	if statsErr != nil {
		bundle = services.DatasetStats{
			SampleCount: 0,
			FieldCount:  0,
			SpanDays:    0,
			Limitations: []string{"Dataset statistics unavailable from database."},
		}
	}
	if modelErr != nil || model == nil {
		versions := []any{}
		return c.JSON(fiber.Map{
			"model_name":                      (*string)(nil),
			"model_version":                   (*string)(nil),
			"status":                          "baseline_only",
			"active_predictor":                "baseline",
			"provisional":                     true,
			"note":                            "No model has been promoted for this deployment. Verdant is using the transparent baseline (recent soil moisture trend plus the soil water balance). Train a model with the training script to evaluate one.",
			"available_versions":              versions,
			"minimum_production_requirements": services.RequirementReport(bundle),
			"data_limitations":                bundle.Limitations,
		})
	}
	requirements := model.Metadata.MinimumProductionRequirement
	if requirements == nil {
		requirements = map[string]any{}
	}
	meets := false
	if v, ok := requirements["meets_requirements"].(bool); ok {
		meets = v
	}
	provisional := !meets
	status := "provisional"
	if !provisional {
		status = "validated"
	}
	activePredictor := "baseline"
	if model.Metadata.Selected {
		activePredictor = model.Metadata.ModelName
	}
	note := "The model beat the transparent baseline on the time-aware validation split, but the available data set is still below the production requirement, so its predictions are reported as provisional."
	if !provisional {
		note = "The model beat the transparent baseline on the time-aware validation split and the data set meets the production requirement."
	}
	return c.JSON(fiber.Map{
		"model_name":                      model.Metadata.ModelName,
		"model_version":                   model.Metadata.ModelVersion,
		"status":                          status,
		"trained_at":                      model.Metadata.TrainedAt,
		"training_samples":                model.Metadata.TrainingSamples,
		"validation_samples":              model.Metadata.ValidationSamples,
		"training_period_start":           model.Metadata.TrainingPeriodStart,
		"training_period_end":             model.Metadata.TrainingPeriodEnd,
		"validation_period_start":         model.Metadata.ValidationPeriodStart,
		"validation_period_end":           model.Metadata.ValidationPeriodEnd,
		"features":                        model.Features,
		"metrics":                         model.Metadata.Metrics,
		"baseline_metrics":                model.Metadata.BaselineMetrics,
		"comparison":                      model.Metadata.Comparison,
		"data_limitations":                model.Metadata.DataLimitations,
		"minimum_production_requirements": requirements,
		"active_predictor":                activePredictor,
		"provisional":                     provisional,
		"note":                            note,
		"available_versions": []any{map[string]any{
			"model_name":    model.Metadata.ModelName,
			"model_version": model.Metadata.ModelVersion,
		}},
	})
}

func (a *App) MLTrain(c *fiber.Ctx) error {
	return fail(c, fiber.StatusNotImplemented, "Model training is not exposed over HTTP; run scripts.train_irrigation_model to train and promote an artifact.")
}
