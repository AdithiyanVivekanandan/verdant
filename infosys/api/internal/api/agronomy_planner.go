package api

import (
	"errors"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"verdant/api/internal/services"
)

func (a *App) ListSoilAnalyses(c *fiber.Ctx) error {
	p := CurrentProfile(c)
	fid, err := strconv.Atoi(c.Params("field_id"))
	if err != nil || fid <= 0 {
		return fail(c, fiber.StatusBadRequest, "Valid field_id is required")
	}
	list, err := a.PlannerSvc.ListSoilAnalyses(c.UserContext(), p.ID, fid)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fail(c, fiber.StatusNotFound, "Field not found")
		}
		return fail(c, fiber.StatusInternalServerError, err.Error())
	}
	return c.JSON(fiber.Map{"request_id": RequestID(c), "count": len(list), "analyses": list})
}

func (a *App) CreateSoilAnalysis(c *fiber.Ctx) error {
	p := CurrentProfile(c)
	fid, err := strconv.Atoi(c.Params("field_id"))
	if err != nil || fid <= 0 {
		return fail(c, fiber.StatusBadRequest, "Valid field_id is required")
	}
	var body services.SoilAnalysis
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid JSON body")
	}
	created, err := a.PlannerSvc.CreateSoilAnalysis(c.UserContext(), p.ID, fid, body)
	if err != nil {
		return handleAgentErr(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(created)
}

func (a *App) ListCropCycles(c *fiber.Ctx) error {
	p := CurrentProfile(c)
	fid, err := strconv.Atoi(c.Params("field_id"))
	if err != nil || fid <= 0 {
		return fail(c, fiber.StatusBadRequest, "Valid field_id is required")
	}
	list, err := a.PlannerSvc.ListCropCycles(c.UserContext(), p.ID, fid)
	if err != nil {
		return handleAgentErr(c, err)
	}
	return c.JSON(fiber.Map{"request_id": RequestID(c), "count": len(list), "crop_cycles": list})
}

func (a *App) CreateCropCycle(c *fiber.Ctx) error {
	p := CurrentProfile(c)
	fid, err := strconv.Atoi(c.Params("field_id"))
	if err != nil || fid <= 0 {
		return fail(c, fiber.StatusBadRequest, "Valid field_id is required")
	}
	var body struct {
		CropName    string   `json:"crop_name"`
		Variety     string   `json:"variety"`
		Season      string   `json:"season"`
		SowingDate  string   `json:"sowing_date"`
		Notes       string   `json:"notes"`
		TargetYield *float64 `json:"target_yield_t_ha"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid JSON body")
	}
	created, err := a.PlannerSvc.CreateCropCycle(c.UserContext(), p.ID, fid, body.CropName, body.Variety, body.Season, body.SowingDate, body.Notes, body.TargetYield)
	if err != nil {
		return handleAgentErr(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(created)
}

func (a *App) UpdateCropCycle(c *fiber.Ctx) error {
	p := CurrentProfile(c)
	cid := strings.TrimSpace(c.Params("id"))
	if _, err := uuid.Parse(cid); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid crop cycle id")
	}
	var body struct {
		CurrentStage string `json:"current_stage"`
		Status       string `json:"status"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid JSON body")
	}
	if err := a.PlannerSvc.UpdateCropCycleStatus(c.UserContext(), p.ID, cid, body.CurrentStage, body.Status); err != nil {
		return handleAgentErr(c, err)
	}
	return c.JSON(fiber.Map{"updated": true, "id": cid})
}

func (a *App) CalculateFertilizerPlan(c *fiber.Ctx) error {
	p := CurrentProfile(c)
	var body services.FertilizerInput
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid JSON body")
	}
	if strings.TrimSpace(body.CropType) == "" {
		return fail(c, fiber.StatusBadRequest, "crop_type is required")
	}
	// Enrich automatically from latest soil lab record when field_id is supplied
	if body.FieldID != nil && *body.FieldID > 0 {
		if list, err := a.PlannerSvc.ListSoilAnalyses(c.UserContext(), p.ID, *body.FieldID); err == nil && len(list) > 0 {
			latest := list[0]
			if body.SoilNKgHa == nil {
				body.SoilNKgHa = latest.NKgHa
			}
			if body.SoilPKgHa == nil {
				body.SoilPKgHa = latest.PKgHa
			}
			if body.SoilKKgHa == nil {
				body.SoilKKgHa = latest.KKgHa
			}
			if body.SoilPH == nil {
				body.SoilPH = latest.PH
			}
		}
	}
	plan := services.CalculateFertilizerPlan(body)
	return c.JSON(fiber.Map{"request_id": RequestID(c), "plan": plan})
}

func (a *App) RecommendCrops(c *fiber.Ctx) error {
	_ = CurrentProfile(c)
	var body services.CropRecommendInput
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid JSON body")
	}
	candidates := services.RecommendCrops(body)
	return c.JSON(fiber.Map{
		"request_id":  RequestID(c),
		"count":       len(candidates),
		"candidates":  candidates,
	})
}
