package api

import (
	"context"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"verdant/api/internal/models"
)

type ctxKey string

const requestIDContextKey ctxKey = "verdant_request_id"

var validReqID = regexp.MustCompile(`^[A-Za-z0-9._-]{8,64}$`)

// CorrelationMiddleware assigns or propagates X-Request-ID and logs request diagnostics.
func CorrelationMiddleware() fiber.Handler {
	return func(c *fiber.Ctx) error {
		start := time.Now()
		reqID := strings.TrimSpace(c.Get("X-Request-ID"))
		if reqID == "" {
			reqID = strings.TrimSpace(c.Get("X-Correlation-ID"))
		}
		if !validReqID.MatchString(reqID) {
			reqID = uuid.NewString()
		}

		c.Locals("request_id", reqID)
		c.Set("X-Request-ID", reqID)
		c.Set("X-Correlation-ID", reqID)
		c.SetUserContext(context.WithValue(c.UserContext(), requestIDContextKey, reqID))

		err := c.Next()

		durationMs := time.Since(start).Milliseconds()
		status := c.Response().StatusCode()
		userID := "-"
		if p, ok := c.Locals("profile").(*models.Profile); ok && p != nil {
			userID = p.ID
		}
		if err != nil {
			log.Printf("[req:%s] %s %s status=%d dur=%dms user=%s err=%v",
				reqID, c.Method(), c.Path(), status, durationMs, userID, err)
		} else {
			log.Printf("[req:%s] %s %s status=%d dur=%dms user=%s",
				reqID, c.Method(), c.Path(), status, durationMs, userID)
		}
		return err
	}
}

func RequestID(c *fiber.Ctx) string {
	if v, ok := c.Locals("request_id").(string); ok && v != "" {
		return v
	}
	return ""
}

func RequestIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if v, ok := ctx.Value(requestIDContextKey).(string); ok {
		return v
	}
	return ""
}
