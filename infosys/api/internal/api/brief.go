package api

import (
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"verdant/api/internal/models"
	"verdant/api/internal/services"
)

func (a *App) GetTodayBrief(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	lang := strings.TrimSpace(c.Query("lang", ""))
	if lang == "" {
		lang = profile.PreferredLanguage
	}
	refresh := c.Query("refresh") == "true" || c.Query("refresh") == "1"

	brief, err := services.GetOrBuildFarmBrief(
		c.UserContext(),
		a.Pool,
		a.WeatherSvc,
		profile,
		lang,
		refresh,
		time.Now().UTC(),
	)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to generate farm brief")
	}
	brief.RequestID = RequestID(c)
	return c.JSON(brief)
}

func (a *App) GetBriefTimeline(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	lang := strings.TrimSpace(c.Query("lang", ""))
	if lang == "" {
		lang = profile.PreferredLanguage
	}
	days, _ := strconv.Atoi(c.Query("days", "7"))
	if days <= 0 || days > 30 {
		days = 7
	}

	now := time.Now().UTC()
	entries, prefs, err := services.GetBriefTimeline(
		c.UserContext(),
		a.Pool,
		a.WeatherSvc,
		profile,
		lang,
		days,
		now,
	)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to load timeline events")
	}
	return c.JSON(fiber.Map{
		"request_id": RequestID(c),
		"timezone":   prefs.Timezone,
		"language":   lang,
		"days":       days,
		"events":     entries,
	})
}

func (a *App) GetBriefPreferences(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	prefs, err := services.GetBriefPreferences(c.UserContext(), a.Pool, profile.ID, profile.PreferredLanguage)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to load brief preferences")
	}
	return c.JSON(prefs)
}

func (a *App) PutBriefPreferences(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	existing, _ := services.GetBriefPreferences(c.UserContext(), a.Pool, profile.ID, profile.PreferredLanguage)

	var body struct {
		Timezone            *string `json:"timezone"`
		MorningBriefTime    *string `json:"morning_brief_time"`
		EveningBriefEnabled *bool   `json:"evening_brief_enabled"`
		EveningBriefTime    *string `json:"evening_brief_time"`
		PreferredFieldIDs   []int   `json:"preferred_field_ids"`
		EventUpdatesEnabled *bool   `json:"event_updates_enabled"`
		VoiceReadoutEnabled *bool   `json:"voice_readout_enabled"`
		DetailLevel         *string `json:"detail_level"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid request body")
	}

	if body.Timezone != nil && strings.TrimSpace(*body.Timezone) != "" {
		existing.Timezone = strings.TrimSpace(*body.Timezone)
	}
	if body.MorningBriefTime != nil {
		existing.MorningBriefTime = strings.TrimSpace(*body.MorningBriefTime)
	}
	if body.EveningBriefEnabled != nil {
		existing.EveningBriefEnabled = *body.EveningBriefEnabled
	}
	if body.EveningBriefTime != nil {
		existing.EveningBriefTime = strings.TrimSpace(*body.EveningBriefTime)
	}
	if body.PreferredFieldIDs != nil {
		// Verify user owns every referenced field ID cleanly
		fields, fErr := fieldsForUser(c.UserContext(), a.Pool, profile.ID)
		if fErr != nil {
			return fail(c, fiber.StatusInternalServerError, "Database error")
		}
		owned := make(map[int]bool, len(fields))
		for _, f := range fields {
			owned[f.ID] = true
		}
		cleaned := make([]int, 0, len(body.PreferredFieldIDs))
		for _, id := range body.PreferredFieldIDs {
			if owned[id] {
				cleaned = append(cleaned, id)
			}
		}
		existing.PreferredFieldIDs = cleaned
	}
	if body.EventUpdatesEnabled != nil {
		existing.EventUpdatesEnabled = *body.EventUpdatesEnabled
	}
	if body.VoiceReadoutEnabled != nil {
		existing.VoiceReadoutEnabled = *body.VoiceReadoutEnabled
	}
	if body.DetailLevel != nil {
		existing.DetailLevel = strings.TrimSpace(*body.DetailLevel)
	}

	existing.UserID = profile.ID
	saved, err := services.UpsertBriefPreferences(c.UserContext(), a.Pool, existing)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to update brief preferences")
	}
	return c.JSON(saved)
}
