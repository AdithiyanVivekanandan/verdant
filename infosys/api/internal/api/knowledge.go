package api

import (
	"strings"

	"github.com/gofiber/fiber/v2"

	"verdant/api/internal/services"
)

// KnowledgeSearch runs hybrid semantic + BM25 agricultural knowledge retrieval.
func (a *App) KnowledgeSearch(c *fiber.Ctx) error {
	var body services.KnowledgeQuery
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid JSON payload")
	}
	q := strings.TrimSpace(body.Query)
	if len(q) == 0 || len(q) > 500 {
		return fail(c, fiber.StatusUnprocessableEntity, "Query must be between 1 and 500 characters")
	}
	body.Query = q

	results, err := a.KnowledgeSvc.HybridSearch(c.UserContext(), body)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Knowledge search failed")
	}

	verifiedCount := 0
	for _, r := range results {
		if r.GroundingType == "verified_source" {
			verifiedCount++
		}
	}

	return c.JSON(fiber.Map{
		"request_id":      RequestID(c),
		"query":           body.Query,
		"count":           len(results),
		"verified_count":  verifiedCount,
		"has_grounding":   len(results) > 0,
		"results":         results,
	})
}

// KnowledgeSources lists active licensed agricultural knowledge sources and record counts.
func (a *App) KnowledgeSources(c *fiber.Ctx) error {
	sources, err := a.KnowledgeSvc.ListSources(c.UserContext())
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to load knowledge sources")
	}
	return c.JSON(fiber.Map{
		"request_id": RequestID(c),
		"count":      len(sources),
		"sources":    sources,
	})
}
