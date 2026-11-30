package api

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"verdant/api/internal/ai"
	"verdant/api/internal/models"
	"verdant/api/internal/services"
)

func (a *App) ListConversations(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	q := c.Query("q", "")
	archived := c.Query("archived") == "true" || c.Query("archived") == "1"
	limit, _ := strconv.Atoi(c.Query("limit", "30"))
	offset, _ := strconv.Atoi(c.Query("offset", "0"))

	list, err := a.ConvSvc.ListConversations(c.UserContext(), profile.ID, q, archived, limit, offset)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to load conversations")
	}
	return c.JSON(fiber.Map{
		"request_id":    RequestID(c),
		"count":         len(list),
		"conversations": list,
	})
}

func (a *App) CreateConversation(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	var body struct {
		Title          string `json:"title"`
		Language       string `json:"language"`
		PrimaryFieldID *int   `json:"primary_field_id"`
	}
	_ = c.BodyParser(&body)
	if body.Language == "" {
		body.Language = profile.PreferredLanguage
	}
	rec, err := a.ConvSvc.CreateConversation(c.UserContext(), profile.ID, body.PrimaryFieldID, body.Title, body.Language)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to create conversation")
	}
	return c.Status(fiber.StatusCreated).JSON(rec)
}

func (a *App) GetConversation(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	convID := c.Params("id")
	limit, _ := strconv.Atoi(c.Query("limit", "100"))
	offset, _ := strconv.Atoi(c.Query("offset", "0"))

	detail, err := a.ConvSvc.GetConversation(c.UserContext(), profile.ID, convID, limit, offset)
	if errors.Is(err, services.ErrConversationNotFound) {
		return fail(c, fiber.StatusNotFound, "Conversation not found")
	}
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to retrieve conversation")
	}
	return c.JSON(detail)
}

func (a *App) UpdateConversation(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	convID := c.Params("id")
	var body struct {
		Title          *string `json:"title"`
		Pinned         *bool   `json:"pinned"`
		Archived       *bool   `json:"archived"`
		PrimaryFieldID *int    `json:"primary_field_id"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid JSON payload")
	}
	rec, err := a.ConvSvc.UpdateConversation(c.UserContext(), profile.ID, convID, body.Title, body.Pinned, body.Archived, body.PrimaryFieldID)
	if errors.Is(err, services.ErrConversationNotFound) {
		return fail(c, fiber.StatusNotFound, "Conversation not found")
	}
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to update conversation")
	}
	return c.JSON(rec)
}

func (a *App) DeleteConversation(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	convID := c.Params("id")
	err := a.ConvSvc.DeleteConversation(c.UserContext(), profile.ID, convID)
	if errors.Is(err, services.ErrConversationNotFound) {
		return fail(c, fiber.StatusNotFound, "Conversation not found")
	}
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to delete conversation")
	}
	return c.JSON(fiber.Map{"deleted": true, "id": convID})
}

func (a *App) ExportConversation(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	convID := c.Params("id")
	format := c.Query("format", "md")
	payload, mime, err := a.ConvSvc.ExportConversation(c.UserContext(), profile.ID, convID, format)
	if errors.Is(err, services.ErrConversationNotFound) {
		return fail(c, fiber.StatusNotFound, "Conversation not found")
	}
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to export conversation")
	}
	c.Set(fiber.HeaderContentType, mime)
	return c.SendString(payload)
}

func (a *App) RegenerateConversationMessage(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	convID := c.Params("id")
	var body struct {
		AssistantMessageID string `json:"assistant_message_id"`
		Language           string `json:"language"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid JSON payload")
	}
	detail, err := a.ConvSvc.GetConversation(c.UserContext(), profile.ID, convID, 200, 0)
	if errors.Is(err, services.ErrConversationNotFound) {
		return fail(c, fiber.StatusNotFound, "Conversation not found")
	}
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to inspect conversation")
	}

	var targetAssistant *services.MessageRecord
	var parentUser *services.MessageRecord
	for i := len(detail.Messages) - 1; i >= 0; i-- {
		m := detail.Messages[i]
		if targetAssistant == nil && (body.AssistantMessageID == "" && m.Role == "assistant" || m.ID == body.AssistantMessageID) {
			targetAssistant = &detail.Messages[i]
			continue
		}
		if targetAssistant != nil && m.Role == "user" {
			parentUser = &detail.Messages[i]
			break
		}
	}
	if targetAssistant == nil || parentUser == nil {
		return fail(c, fiber.StatusUnprocessableEntity, "No assistant turn available to regenerate")
	}
	lang := body.Language
	if lang == "" {
		lang = detail.Conversation.Language
	}

	req := ai.CopilotRequest{
		Message:            parentUser.Content,
		Language:           lang,
		ConversationID:     convID,
		SessionID:          convID,
		IsRegenerate:       true,
		SupersedeMessageID: targetAssistant.ID,
		ParentMessageID:    parentUser.ID,
	}
	resp := a.Orchestrator.HandleChat(c.UserContext(), RequestID(c), profile, req)
	return c.JSON(resp)
}

// StreamConversationMessage emits Server-Sent Events (status -> chunk -> done) for low-latency chat UX.
func (a *App) StreamConversationMessage(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	convID := c.Params("id")

	var req ai.CopilotRequest
	if err := c.BodyParser(&req); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid JSON payload")
	}
	if strings.TrimSpace(req.Message) == "" {
		return fail(c, fiber.StatusBadRequest, "Message cannot be empty")
	}
	req.ConversationID = convID
	req.SessionID = convID

	// Verify ownership synchronously before opening SSE stream
	if _, err := a.ConvSvc.GetConversation(c.UserContext(), profile.ID, convID, 1, 0); err != nil {
		if errors.Is(err, services.ErrConversationNotFound) {
			return fail(c, fiber.StatusNotFound, "Conversation not found")
		}
		return fail(c, fiber.StatusInternalServerError, "Failed to load conversation")
	}

	reqID := RequestID(c)
	resp := a.Orchestrator.HandleChat(c.Context(), reqID, profile, req)

	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")
	c.Set("X-Accel-Buffering", "no")

	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		writeEvt := func(evt string, payload any) {
			b, _ := json.Marshal(payload)
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", evt, string(b))
			_ = w.Flush()
		}
		writeEvt("status", fiber.Map{"stage": "grounded", "tools": len(resp.ToolsUsed)})
		// Stream chunks smoothly on word boundaries
		words := strings.Fields(resp.Reply)
		if len(words) > 0 {
			const chunkWords = 8
			for i := 0; i < len(words); i += chunkWords {
				end := i + chunkWords
				if end > len(words) {
					end = len(words)
				}
				piece := strings.Join(words[i:end], " ")
				if end < len(words) {
					piece += " "
				}
				writeEvt("chunk", fiber.Map{"delta": piece})
				time.Sleep(12 * time.Millisecond)
			}
		}
		writeEvt("done", resp)
	})
	return nil
}

// --- Persistent Verified Farmer Memory Endpoints ---

func (a *App) ListMemory(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	var fieldID *int
	if raw := c.Query("field_id"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			fieldID = &parsed
		}
	}
	facts, err := a.ConvSvc.ListMemoryFacts(c.UserContext(), profile.ID, fieldID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to load farm memory")
	}
	return c.JSON(fiber.Map{
		"request_id": RequestID(c),
		"count":      len(facts),
		"facts":      facts,
	})
}

func (a *App) UpsertMemory(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	var body struct {
		FieldID    *int    `json:"field_id"`
		FactKey    string  `json:"fact_key"`
		FactLabel  string  `json:"fact_label"`
		FactValue  any     `json:"fact_value"`
		Provenance string  `json:"provenance"`
		Confidence float64 `json:"confidence"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid JSON payload")
	}
	if body.Provenance == "" {
		body.Provenance = "user_entered"
	}
	if !services.AllowedMemoryProvenance[body.Provenance] {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid memory provenance; unverified AI assumptions cannot be persisted")
	}
	fact, err := a.ConvSvc.UpsertMemoryFact(c.UserContext(), profile.ID, body.FieldID, body.FactKey, body.FactLabel, body.FactValue, body.Provenance, body.Confidence)
	if err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, err.Error())
	}
	return c.Status(fiber.StatusCreated).JSON(fact)
}

func (a *App) CorrectMemory(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	factID := c.Params("id")
	var body struct {
		FactValue any     `json:"fact_value"`
		FactLabel *string `json:"fact_label"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid JSON payload")
	}
	fact, err := a.ConvSvc.CorrectMemoryFact(c.UserContext(), profile.ID, factID, body.FactValue, body.FactLabel)
	if errors.Is(err, services.ErrMemoryFactNotFound) {
		return fail(c, fiber.StatusNotFound, "Memory fact not found")
	}
	if err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, err.Error())
	}
	return c.JSON(fact)
}

func (a *App) DeleteMemory(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	factID := c.Params("id")
	err := a.ConvSvc.DeleteMemoryFact(c.UserContext(), profile.ID, factID)
	if errors.Is(err, services.ErrMemoryFactNotFound) {
		return fail(c, fiber.StatusNotFound, "Memory fact not found")
	}
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to delete memory fact")
	}
	return c.JSON(fiber.Map{"deleted": true, "id": factID})
}
