package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/recover"

	"verdant/api/internal/api"
	"verdant/api/internal/config"
	"verdant/api/internal/database"
	"verdant/api/internal/ratelimit"
)

func main() {
	cfg := config.Load()
	if errMsg := cfg.ValidateStartup(); errMsg != "" {
		log.Fatalf("security startup check failed: %s", errMsg)
	}

	ctx := context.Background()
	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("invalid database configuration: %v", err)
	}
	defer pool.Close()

	schemaCtx, schemaCancel := context.WithTimeout(ctx, 45*time.Second)
	if err := database.EnsureSchema(schemaCtx, pool); err != nil {
		log.Printf("warning: schema migration check failed: %v", err)
	}
	schemaCancel()

	app := fiber.New(fiber.Config{
		AppName:         cfg.AppName,
		BodyLimit:       10 * 1024 * 1024,
		ReadTimeout:     30 * time.Second,
		WriteTimeout:    60 * time.Second,
		ReadBufferSize:  64 * 1024,
		WriteBufferSize: 32 * 1024,
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			code := fiber.StatusInternalServerError
			detail := "Internal server error"
			if fe, ok := err.(*fiber.Error); ok {
				code = fe.Code
				if code < 500 && fe.Message != "" {
					detail = fe.Message
				}
			}
			reqID := api.RequestID(c)
			if code >= 500 {
				log.Printf("[req:%s] %s %s: %v", reqID, c.Method(), c.Path(), err)
			}
			return c.Status(code).JSON(fiber.Map{
				"detail":     detail,
				"request_id": reqID,
			})
		},
	})

	app.Use(recover.New())
	app.Use(api.CorrelationMiddleware())

	origins := cfg.CORSOriginList()
	allowCredentials := !contains(origins, "*")
	app.Use(cors.New(cors.Config{
		AllowOrigins:     strings.Join(origins, ","),
		AllowCredentials: allowCredentials,
		AllowMethods:     "GET,POST,PUT,PATCH,DELETE,OPTIONS,HEAD",
		AllowHeaders:     "Origin, Content-Type, Accept, Authorization, X-Request-ID, X-Correlation-ID",
		ExposeHeaders:    "X-Request-ID, X-Correlation-ID",
	}))

	// Security Headers & CSRF Mitigation Middleware
	app.Use(func(c *fiber.Ctx) error {
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("X-Frame-Options", "DENY")
		c.Set("X-XSS-Protection", "1; mode=block")
		c.Set("Referrer-Policy", "strict-origin-when-cross-origin")

		method := c.Method()
		if method == "POST" || method == "PUT" || method == "PATCH" || method == "DELETE" {
			origin := c.Get("Origin")
			if origin != "" && !contains(origins, "*") && !contains(origins, origin) {
				return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"detail": "Cross-site request forbidden"})
			}
		}
		err := c.Next()
		api.RecordHTTPMetric(c.Response().StatusCode())
		return err
	})

	app.Use(ratelimit.Middleware(180, time.Minute, map[string]ratelimit.Rule{
		"/api/v1/auth/profile": ratelimit.PathLimit(10, time.Minute),
		"/api/v1/auth/logout":  ratelimit.PathLimit(10, time.Minute),
		"/api/v1/sensors/":     ratelimit.PathLimit(60, time.Minute),
		"/api/v1/fields/":      ratelimit.PathLimit(60, time.Minute),
		"/api/v1/copilot/":     ratelimit.PathLimit(40, time.Minute),
		"/api/v1/agent/":       ratelimit.PathLimit(40, time.Minute),
		"/api/v1/tasks/":       ratelimit.PathLimit(60, time.Minute),
		"/api/v1/vision/":      ratelimit.PathLimit(20, time.Minute),
	}))

	application := api.New(cfg, pool)
	application.Register(app)

	app.Use(func(c *fiber.Ctx) error {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"detail":     "Not Found",
			"request_id": api.RequestID(c),
		})
	})

	go func() {
		if err := app.Listen(":" + cfg.Port); err != nil {
			log.Fatalf("server error: %v", err)
		}
	}()
	log.Printf("%s listening on :%s", cfg.AppName, cfg.Port)

	signal.Ignore(syscall.SIGHUP)
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	_ = app.ShutdownWithTimeout(5 * time.Second)
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
