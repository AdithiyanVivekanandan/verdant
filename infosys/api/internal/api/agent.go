package api

import (
	"errors"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"verdant/api/internal/models"
	"verdant/api/internal/services"
)

func CurrentProfile(c *fiber.Ctx) *models.Profile {
	return c.Locals("profile").(*models.Profile)
}

func handleAgentErr(c *fiber.Ctx, err error) error {
	var valErr *services.ToolValidationError
	if errors.As(err, &valErr) {
		return fail(c, fiber.StatusUnprocessableEntity, valErr.Message)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fail(c, fiber.StatusNotFound, "Requested record was not found for your account")
	}
	return fail(c, fiber.StatusInternalServerError, err.Error())
}

// GET /api/v1/tasks
func (a *App) ListFarmTasks(c *fiber.Ctx) error {
	p := CurrentProfile(c)
	statusFilter := strings.TrimSpace(c.Query("status"))
	var fieldIDPtr *int
	if rawF := strings.TrimSpace(c.Query("field_id")); rawF != "" {
		if fid, err := strconv.Atoi(rawF); err == nil && fid > 0 {
			fieldIDPtr = &fid
		}
	}
	tasks, err := a.AgentSvc.ListFarmTasks(c.UserContext(), p.ID, statusFilter, fieldIDPtr)
	if err != nil {
		return handleAgentErr(c, err)
	}
	if tasks == nil {
		tasks = []services.FarmTask{}
	}
	return c.JSON(fiber.Map{
		"request_id": RequestID(c),
		"count":      len(tasks),
		"tasks":      tasks,
	})
}

// POST /api/v1/tasks
func (a *App) CreateFarmTask(c *fiber.Ctx) error {
	p := CurrentProfile(c)
	var body map[string]any
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid JSON body")
	}
	task, err := a.AgentSvc.CreateFarmTaskDirect(c.UserContext(), p.ID, body)
	if err != nil {
		return handleAgentErr(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(task)
}

// PATCH /api/v1/tasks/:id
func (a *App) UpdateFarmTask(c *fiber.Ctx) error {
	p := CurrentProfile(c)
	taskID := strings.TrimSpace(c.Params("id"))
	if _, err := uuid.Parse(taskID); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid task id")
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid JSON body")
	}
	task, err := a.AgentSvc.UpdateFarmTaskStatus(c.UserContext(), p.ID, taskID, body.Status)
	if err != nil {
		return handleAgentErr(c, err)
	}
	return c.JSON(task)
}

// DELETE /api/v1/tasks/:id
func (a *App) DeleteFarmTask(c *fiber.Ctx) error {
	p := CurrentProfile(c)
	taskID := strings.TrimSpace(c.Params("id"))
	if _, err := uuid.Parse(taskID); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid task id")
	}
	if err := a.AgentSvc.DeleteFarmTask(c.UserContext(), p.ID, taskID); err != nil {
		return handleAgentErr(c, err)
	}
	return c.JSON(fiber.Map{"deleted": true, "id": taskID})
}

// GET /api/v1/agent/confirmations
func (a *App) ListAgentConfirmations(c *fiber.Ctx) error {
	p := CurrentProfile(c)
	statusFilter := strings.TrimSpace(c.Query("status"))
	items, err := a.AgentSvc.ListConfirmations(c.UserContext(), p.ID, statusFilter, c.QueryInt("limit", 20))
	if err != nil {
		return handleAgentErr(c, err)
	}
	if items == nil {
		items = []services.ToolConfirmation{}
	}
	return c.JSON(fiber.Map{
		"request_id":    RequestID(c),
		"count":         len(items),
		"confirmations": items,
	})
}

// POST /api/v1/agent/confirm
func (a *App) ConfirmAgentAction(c *fiber.Ctx) error {
	p := CurrentProfile(c)
	var body struct {
		ConfirmationID string `json:"confirmation_id"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid JSON body")
	}
	cid := strings.TrimSpace(body.ConfirmationID)
	if _, err := uuid.Parse(cid); err != nil {
		return fail(c, fiber.StatusBadRequest, "Valid confirmation_id UUID is required")
	}
	res, err := a.AgentSvc.ConfirmToolExecution(c.UserContext(), p.ID, cid, RequestID(c))
	if err != nil {
		return handleAgentErr(c, err)
	}
	return c.JSON(fiber.Map{
		"request_id":   RequestID(c),
		"confirmation": res,
	})
}

// POST /api/v1/agent/reject
func (a *App) RejectAgentAction(c *fiber.Ctx) error {
	p := CurrentProfile(c)
	var body struct {
		ConfirmationID string `json:"confirmation_id"`
		Reason         string `json:"reason"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid JSON body")
	}
	cid := strings.TrimSpace(body.ConfirmationID)
	if _, err := uuid.Parse(cid); err != nil {
		return fail(c, fiber.StatusBadRequest, "Valid confirmation_id UUID is required")
	}
	res, err := a.AgentSvc.RejectToolExecution(c.UserContext(), p.ID, cid, body.Reason, RequestID(c))
	if err != nil {
		return handleAgentErr(c, err)
	}
	return c.JSON(fiber.Map{
		"request_id":   RequestID(c),
		"confirmation": res,
	})
}

// GET /api/v1/agent/audit
func (a *App) ListAIAuditLogs(c *fiber.Ctx) error {
	p := CurrentProfile(c)
	logs, err := a.AgentSvc.ListAuditLogs(c.UserContext(), p.ID, c.QueryInt("limit", 40))
	if err != nil {
		return handleAgentErr(c, err)
	}
	if logs == nil {
		logs = []services.AIAuditEntry{}
	}
	return c.JSON(fiber.Map{
		"request_id": RequestID(c),
		"count":      len(logs),
		"logs":       logs,
	})
}
