package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"verdant/api/internal/ai"
	"verdant/api/internal/models"
	"verdant/api/internal/services"
)

func (a *App) CopilotChat(c *fiber.Ctx) error {
	var req ai.CopilotRequest
	if err := c.BodyParser(&req); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid JSON payload")
	}
	if strings.TrimSpace(req.Message) == "" {
		return fail(c, fiber.StatusBadRequest, "Message cannot be empty")
	}

	ctx := c.UserContext()
	profile := c.Locals("profile").(*models.Profile)
	reqID := RequestID(c)

	resp := a.Orchestrator.HandleChat(ctx, reqID, profile, req)
	return c.JSON(resp)
}

func (a *App) FarmDecisionOverview(c *fiber.Ctx) error {
	ctx := c.UserContext()
	profile := c.Locals("profile").(*models.Profile)
	horizonDays, _ := strconv.Atoi(c.Query("horizon_days", "0"))
	eval, err := services.EvaluateFarmDecisions(ctx, a.Pool, a.WeatherSvc, profile.ID, horizonDays, time.Now().UTC())
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to evaluate farm irrigation decisions")
	}
	return c.JSON(fiber.Map{
		"request_id":                   RequestID(c),
		"evaluated_at":                 eval.EvaluatedAt,
		"horizon_days":                 eval.HorizonDays,
		"total_fields":                 eval.TotalFields,
		"irrigation_needed_count":      eval.IrrigationNeededCount,
		"monitor_closely_count":        eval.MonitorCloselyCount,
		"can_postpone_count":           eval.CanPostponeCount,
		"excess_moisture_count":        eval.ExcessMoistureCount,
		"insufficient_data_count":      eval.InsufficientDataCount,
		"irrigation_recommended_count": eval.IrrigationRecommendedCount,
		"check_before_watering_count":  eval.CheckBeforeWateringCount,
		"no_watering_needed_count":     eval.NoWateringNeededCount,
		"possible_excess_count":        eval.PossibleExcessCount,
		"measurement_needed_count":     eval.MeasurementNeededCount,
		"sensor_needs_attention_count": eval.SensorNeedsAttentionCount,
		"water_used_this_week_litres":  eval.WaterUsedThisWeekL,
		"water_used_prev_week_litres":  eval.WaterUsedPrevWeekL,
		"decisions":                    eval.Decisions,
	})
}

func (a *App) FieldDecisionDetail(c *fiber.Ctx) error {
	ctx := c.UserContext()
	fieldID, err := strconv.Atoi(c.Params("field_id"))
	if err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid field_id")
	}
	field, err := a.fieldForUser(c, fieldID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to verify field ownership")
	}
	if field == nil {
		return fail(c, fiber.StatusNotFound, "Field not found")
	}
	horizonDays, _ := strconv.Atoi(c.Query("horizon_days", "0"))
	decision := services.EvaluateFieldDecision(ctx, a.Pool, a.WeatherSvc, *field, horizonDays, time.Now().UTC())
	services.RecordDecisionSnapshotIfChanged(ctx, a.Pool, field.UserID, decision, "field_evaluation")
	return c.JSON(decision)
}

func (a *App) FieldDecisionHistory(c *fiber.Ctx) error {
	ctx := c.UserContext()
	fieldID, err := strconv.Atoi(c.Params("field_id"))
	if err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid field_id")
	}
	field, err := a.fieldForUser(c, fieldID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to verify field ownership")
	}
	if field == nil {
		return fail(c, fiber.StatusNotFound, "Field not found")
	}
	items, err := services.ListDecisionHistory(ctx, a.Pool, field.UserID, fieldID, 12)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to load decision history")
	}
	return c.JSON(fiber.Map{"field_id": fieldID, "items": items})
}

func (a *App) AIDiagnostics(c *fiber.Ctx) error {
	ollamaOnline := false
	if a.Cfg.OllamaBaseURL != "" {
		client := &http.Client{Timeout: 1500 * time.Millisecond}
		if resp, err := client.Get(strings.TrimRight(a.Cfg.OllamaBaseURL, "/") + "/api/tags"); err == nil {
			ollamaOnline = resp.StatusCode == http.StatusOK
			resp.Body.Close()
		}
	}

	return c.JSON(fiber.Map{
		"request_id": RequestID(c),
		"llm_providers": fiber.Map{
			"sarvam_cloud_configured": strings.TrimSpace(a.Cfg.SarvamAPIKey) != "",
			"sarvam_model":            a.Cfg.SarvamModel,
			"ollama_online":           ollamaOnline,
			"ollama_primary_model":    a.Cfg.OllamaPrimaryModel,
			"ollama_secondary_model":  a.Cfg.OllamaSecondaryModel,
			"deterministic_fallback":  true,
		},
		"weather_provider": fiber.Map{
			"name":       a.WeatherSvc.Provider.Name(),
			"configured": strings.TrimSpace(a.Cfg.OpenWeatherMapAPIKey) != "",
		},
		"voice_provider": fiber.Map{
			"active_provider": a.VoiceHub.ActiveProviderName(),
			"capabilities":    a.VoiceHub.Capabilities(),
			"gemini_configured": strings.TrimSpace(a.Cfg.GeminiAPIKey) != "",
			"sarvam_configured": strings.TrimSpace(a.Cfg.SarvamAPIKey) != "",
			"openai_configured": strings.TrimSpace(a.Cfg.OpenAIAPIKey) != "",
		},
		"voice_latency": a.VoiceHub.Metrics.Summary(),
	})
}
