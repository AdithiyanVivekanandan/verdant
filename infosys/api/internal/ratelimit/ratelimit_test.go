package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
)

func TestPrefixAndExactRateLimits(t *testing.T) {
	app := fiber.New()
	app.Use(Middleware(50, time.Minute, map[string]Rule{
		"/api/v1/copilot/": PathLimit(2, time.Minute),
		"/health":          PathLimit(1, time.Minute),
	}))
	app.Post("/api/v1/copilot/chat", func(c *fiber.Ctx) error { return c.SendStatus(http.StatusOK) })
	app.Get("/health", func(c *fiber.Ctx) error { return c.SendStatus(http.StatusOK) })

	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/copilot/chat", nil)
		resp, err := app.Test(req)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 on request %d, got err=%v code=%v", i+1, err, resp.StatusCode)
		}
	}
	req3 := httptest.NewRequest(http.MethodPost, "/api/v1/copilot/chat", nil)
	resp3, err := app.Test(req3)
	if err != nil || resp3.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on 3rd copilot/chat call via prefix rule, got err=%v code=%v", err, resp3.StatusCode)
	}
}
