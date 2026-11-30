package api

import (
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v2"

	"verdant/api/internal/models"
	"verdant/api/internal/services"
)

func (a *App) GetOpsConsent(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	consent, err := a.OpsSvc.GetConsent(c.UserContext(), profile.ID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to read feedback consent")
	}
	return c.JSON(fiber.Map{"telemetry_feedback_consent": consent})
}

func (a *App) PutOpsConsent(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	var body struct {
		Consent bool `json:"telemetry_feedback_consent"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid consent payload")
	}
	consent, err := a.OpsSvc.SetConsent(c.UserContext(), profile.ID, body.Consent)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to update consent preference")
	}
	return c.JSON(fiber.Map{"telemetry_feedback_consent": consent})
}

func (a *App) SubmitOpsFeedback(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	var in services.FeedbackOutcomeInput
	if err := c.BodyParser(&in); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid feedback payload")
	}
	rec, err := a.OpsSvc.SubmitFeedback(c.UserContext(), profile.ID, in)
	if err != nil {
		if errors.Is(err, services.ErrFieldNotOwned) {
			return fail(c, fiber.StatusNotFound, "Field not found")
		}
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	return c.Status(fiber.StatusCreated).JSON(rec)
}

func (a *App) ListOpsFeedback(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	limit, _ := strconv.Atoi(c.Query("limit", "30"))
	items, err := a.OpsSvc.ListFeedback(c.UserContext(), profile.ID, limit)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to list feedback")
	}
	return c.JSON(fiber.Map{"feedback": items})
}

func (a *App) GetOpsDrift(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	rep := a.OpsSvc.ComputeDrift(c.UserContext(), profile.ID)
	return c.JSON(rep)
}

func (a *App) GetKnowledgeFreshness(c *fiber.Ctx) error {
	audit, err := a.OpsSvc.AuditKnowledgeFreshness(c.UserContext())
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to run knowledge freshness audit")
	}
	return c.JSON(audit)
}

func (a *App) RunOpsAudit(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	sum, err := a.OpsSvc.RunAndSaveAudit(c.UserContext(), profile.ID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to execute continuous ops audit")
	}
	return c.Status(fiber.StatusCreated).JSON(sum)
}

func (a *App) GetOpsSummary(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	sum, err := a.OpsSvc.BuildSummary(c.UserContext(), profile.ID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to build continuous ops summary")
	}
	return c.JSON(sum)
}
