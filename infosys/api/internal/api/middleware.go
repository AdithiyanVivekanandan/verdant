package api

import (
	"context"
	"errors"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"verdant/api/internal/ai"
	"verdant/api/internal/auth"
	"verdant/api/internal/config"
	"verdant/api/internal/models"
	"verdant/api/internal/services"
	"verdant/api/internal/voice"
)

const profileColumns = `id::text, supabase_user_id::text, full_name, email,
	preferred_language, theme_preference, location_label, water_source,
	daily_water_budget_litres, farming_practice, budget_tier, created_at, updated_at`

const profileSelect = `SELECT ` + profileColumns + ` FROM profiles`

func scanProfile(row pgx.Row, p *models.Profile) error {
	return row.Scan(
		&p.ID, &p.SupabaseUserID, &p.FullName, &p.Email,
		&p.PreferredLanguage, &p.ThemePreference,
		&p.LocationLabel, &p.WaterSource, &p.DailyWaterBudgetLitres,
		&p.FarmingPractice, &p.BudgetTier, &p.CreatedAt, &p.UpdatedAt,
	)
}

type App struct {
	Cfg          *config.Config
	Pool         *pgxpool.Pool
	Verifier     *auth.Verifier
	WeatherSvc   *services.WeatherService
	SensorSvc    *services.SensorIngestionService
	KnowledgeSvc *services.KnowledgeService
	ConvSvc      *services.ConversationService
	AgentSvc     *services.AgentToolService
	PlannerSvc   *services.AgronomyPlannerService
	VisionSvc    *services.VisionService
	OpsSvc       *services.ContinuousOpsService
	Orchestrator *ai.Orchestrator
	VoiceHub     *voice.Hub
}

func New(cfg *config.Config, pool *pgxpool.Pool) *App {
	weatherProvider := services.NewOpenWeatherMapProvider(cfg.OpenWeatherMapBaseURL, cfg.OpenWeatherMapAPIKey)
	weatherSvc := services.NewWeatherService(weatherProvider, pool)
	if cfg.TomorrowIOAPIKey != "" {
		weatherSvc.SecondaryProvider = services.NewTomorrowIOProvider(cfg.TomorrowIOBaseURL, cfg.TomorrowIOAPIKey)
	}
	sensorSvc := services.NewSensorIngestionService(pool)
	services.StartMQTTSubscriber(context.Background(), cfg.MQTTBrokerURL, cfg.MQTTTopicPrefix, sensorSvc)
	knowledgeSvc := services.NewKnowledgeService(pool)
	convSvc := services.NewConversationService(pool)
	agentSvc := services.NewAgentToolService(pool)
	plannerSvc := services.NewAgronomyPlannerService(pool)
	visionSvc := services.NewVisionService(cfg, pool, knowledgeSvc)
	opsSvc := services.NewContinuousOpsService(pool)
	orch := ai.NewOrchestrator(cfg, pool, weatherSvc, knowledgeSvc, convSvc, agentSvc)
	hub := voice.NewHub(cfg, pool, orch)
	return &App{
		Cfg:          cfg,
		Pool:         pool,
		Verifier:     auth.NewVerifier(cfg.SupabaseURL),
		WeatherSvc:   weatherSvc,
		SensorSvc:    sensorSvc,
		KnowledgeSvc: knowledgeSvc,
		ConvSvc:      convSvc,
		AgentSvc:     agentSvc,
		PlannerSvc:   plannerSvc,
		VisionSvc:    visionSvc,
		OpsSvc:       opsSvc,
		Orchestrator: orch,
		VoiceHub:     hub,
	}
}

func fail(c *fiber.Ctx, status int, detail string) error {
	return c.Status(status).JSON(fiber.Map{"detail": detail})
}

func unauthorized(c *fiber.Ctx, detail string) error {
	c.Set(fiber.HeaderWWWAuthenticate, "Bearer")
	return fail(c, fiber.StatusUnauthorized, detail)
}

func (a *App) profileBySupabaseID(ctx context.Context, supabaseUserID string) (*models.Profile, error) {
	row := a.Pool.QueryRow(ctx, profileSelect+` WHERE supabase_user_id = $1::uuid`, supabaseUserID)
	var p models.Profile
	err := scanProfile(row, &p)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (a *App) profileByEmail(ctx context.Context, email string) (*models.Profile, error) {
	row := a.Pool.QueryRow(ctx, profileSelect+` WHERE email = $1`, email)
	var p models.Profile
	err := scanProfile(row, &p)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// RequireAuth verifies the Supabase bearer token and loads the caller's
// profile, mirroring app/api/deps.py.
func (a *App) RequireAuth() fiber.Handler {
	return func(c *fiber.Ctx) error {
		header := c.Get(fiber.HeaderAuthorization)
		if len(header) < 7 || header[:7] != "Bearer " {
			return unauthorized(c, "Missing or invalid authorization header")
		}

		tokenStr := header[7:]
		if a.Cfg.AppEnv == "development" && (tokenStr == "demo-token" || tokenStr == "dev-token" || strings.HasPrefix(tokenStr, "demo-")) {
			row := a.Pool.QueryRow(c.UserContext(), profileSelect+` ORDER BY (SELECT count(*) FROM fields f WHERE f.user_id = profiles.id) DESC, created_at ASC LIMIT 1`)
			var p models.Profile
			err := scanProfile(row, &p)
			if err != nil {
				p = models.Profile{
					ID:                "demo-farmer-id",
					SupabaseUserID:    "demo-farmer-id",
					FullName:          "Farmer Demo",
					Email:             "demo@verdant.farm",
					PreferredLanguage: "en",
					ThemePreference:   "light",
				}
			}
			c.Locals("profile", &p)
			c.Locals("claims", map[string]any{"sub": p.SupabaseUserID})
			return c.Next()
		}

		claims, err := a.Verifier.Verify(tokenStr)
		if err != nil {
			return unauthorized(c, "Invalid or expired token")
		}
		sub, _ := claims["sub"].(string)

		profile, err := a.profileBySupabaseID(c.UserContext(), sub)
		if err != nil {
			return err
		}
		if profile == nil {
			return unauthorized(c, "Profile not found for the authenticated user")
		}

		c.Locals("profile", profile)
		c.Locals("claims", claims)
		return c.Next()
	}
}
