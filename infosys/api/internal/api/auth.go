package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"verdant/api/internal/models"
	"verdant/api/internal/services"
)

var (
	allowedLanguages = map[string]bool{"en": true, "hi": true, "kn": true, "ta": true}
	allowedThemes    = map[string]bool{"light": true, "dark": true, "system": true}
)

// Health mirrors GET /health.
func (a *App) Health(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"status": "ok", "app": a.Cfg.AppName})
}

// Me returns the authenticated profile.
func (a *App) Me(c *fiber.Ctx) error {
	return c.JSON(c.Locals("profile").(*models.Profile))
}

// UpdateMe applies a partial profile update (PATCH /auth/me).
func (a *App) UpdateMe(c *fiber.Ctx) error {
	current := c.Locals("profile").(*models.Profile)

	var body map[string]json.RawMessage
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid request body")
	}

	fullName := current.FullName
	language := current.PreferredLanguage
	theme := current.ThemePreference
	locationLabel := current.LocationLabel
	waterSource := current.WaterSource
	dailyBudget := current.DailyWaterBudgetLitres
	farmingPractice := current.FarmingPractice
	budgetTier := current.BudgetTier

	if raw, ok := body["full_name"]; ok && !isJSONNull(raw) {
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return fail(c, fiber.StatusUnprocessableEntity, "Invalid full_name")
		}
		length := utf8.RuneCountInString(value)
		if length < 1 || length > 200 {
			return fail(c, fiber.StatusUnprocessableEntity, "full_name must be between 1 and 200 characters")
		}
		fullName = value
	}
	if raw, ok := body["preferred_language"]; ok && !isJSONNull(raw) {
		var value string
		if err := json.Unmarshal(raw, &value); err != nil || !allowedLanguages[value] {
			return fail(c, fiber.StatusUnprocessableEntity, "preferred_language must be one of en, hi, kn, ta")
		}
		language = value
	}
	if raw, ok := body["theme_preference"]; ok && !isJSONNull(raw) {
		var value string
		if err := json.Unmarshal(raw, &value); err != nil || !allowedThemes[value] {
			return fail(c, fiber.StatusUnprocessableEntity, "theme_preference must be one of light, dark, system")
		}
		theme = value
	}
	if raw, ok := body["location_label"]; ok && !isJSONNull(raw) {
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return fail(c, fiber.StatusUnprocessableEntity, "Invalid location_label")
		}
		locationLabel = strings.TrimSpace(value)
	}
	if raw, ok := body["water_source"]; ok && !isJSONNull(raw) {
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return fail(c, fiber.StatusUnprocessableEntity, "Invalid water_source")
		}
		waterSource = strings.TrimSpace(value)
	}
	if raw, ok := body["daily_water_budget_litres"]; ok {
		if isJSONNull(raw) {
			dailyBudget = nil
		} else {
			var value float64
			if err := json.Unmarshal(raw, &value); err != nil || value < 0 {
				return fail(c, fiber.StatusUnprocessableEntity, "daily_water_budget_litres must be non-negative")
			}
			dailyBudget = &value
		}
	}
	if raw, ok := body["farming_practice"]; ok && !isJSONNull(raw) {
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return fail(c, fiber.StatusUnprocessableEntity, "Invalid farming_practice")
		}
		farmingPractice = strings.TrimSpace(value)
	}
	if raw, ok := body["budget_tier"]; ok && !isJSONNull(raw) {
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return fail(c, fiber.StatusUnprocessableEntity, "Invalid budget_tier")
		}
		budgetTier = strings.TrimSpace(value)
	}

	row := a.Pool.QueryRow(c.UserContext(),
		`UPDATE profiles SET full_name = $1, preferred_language = $2, theme_preference = $3,
		 location_label = $4, water_source = $5, daily_water_budget_litres = $6,
		 farming_practice = $7, budget_tier = $8, updated_at = now()
		 WHERE id = $9::uuid
		 RETURNING `+profileColumns,
		fullName, language, theme, locationLabel, waterSource, dailyBudget, farmingPractice, budgetTier, current.ID)

	var p models.Profile
	if err := scanProfile(row, &p); err != nil {
		return err
	}
	services.InvalidateUserBrief(c.UserContext(), a.Pool, p.ID)
	return c.JSON(&p)
}

// EnsureProfile creates the caller's profile from the Supabase JWT on first
// use (POST /auth/profile).
func (a *App) EnsureProfile(c *fiber.Ctx) error {
	header := c.Get(fiber.HeaderAuthorization)
	if len(header) < 7 || header[:7] != "Bearer " {
		return unauthorized(c, "Missing or invalid authorization header")
	}
	token := header[7:]

	claims, err := a.Verifier.Verify(token)
	if err != nil {
		return unauthorized(c, "Invalid or expired token")
	}
	sub, _ := claims["sub"].(string)
	if _, err := uuid.Parse(sub); err != nil {
		return unauthorized(c, "Invalid or expired token")
	}

	profile, err := a.profileBySupabaseID(c.UserContext(), sub)
	if err != nil {
		return err
	}
	if profile != nil {
		return c.JSON(profile)
	}

	unverified, _, err := jwt.NewParser().ParseUnverified(token, jwt.MapClaims{})
	if err != nil {
		return unauthorized(c, "Invalid or expired token")
	}
	rawClaims, _ := unverified.Claims.(jwt.MapClaims)
	email, _ := rawClaims["email"].(string)
	metadata, _ := rawClaims["user_metadata"].(map[string]any)

	fullName, _ := metadata["full_name"].(string)
	if strings.TrimSpace(fullName) == "" {
		if at := strings.Index(email, "@"); at > 0 {
			fullName = email[:at]
		} else {
			fullName = "User"
		}
	}
	preferred, _ := metadata["preferred_language"].(string)
	if !allowedLanguages[preferred] {
		preferred = "en"
	}

	now := time.Now().UTC()
	row := a.Pool.QueryRow(c.UserContext(),
		`INSERT INTO profiles (id, supabase_user_id, full_name, email, preferred_language,
		 theme_preference, created_at, updated_at)
		 VALUES ($1::uuid, $2::uuid, $3, $4, $5, 'system', $6, $6)
		 RETURNING `+profileColumns,
		uuid.NewString(), sub, fullName, email, preferred, now)

	var created models.Profile
	if err := scanProfile(row, &created); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			// A concurrent request created the profile first.
			if existing, lookupErr := a.profileBySupabaseID(c.UserContext(), sub); lookupErr == nil && existing != nil {
				return c.JSON(existing)
			}
		}
		return err
	}
	return c.JSON(&created)
}

// Logout is a stateless acknowledgement (POST /auth/logout).
func (a *App) Logout(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"detail": "Logged out"})
}

// AuthLogin authenticates email/password against Supabase Auth without exposing Supabase keys to browser.
func (a *App) AuthLogin(c *fiber.Ctx) error {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid JSON payload")
	}
	email := strings.TrimSpace(body.Email)
	if email == "" || body.Password == "" {
		return fail(c, fiber.StatusUnprocessableEntity, "Email and password are required")
	}
	if a.Cfg.SupabaseURL == "" || a.Cfg.SupabaseAnonKey == "" {
		return fail(c, fiber.StatusServiceUnavailable, "Authentication provider not configured")
	}
	payload, _ := json.Marshal(map[string]string{
		"email":    email,
		"password": body.Password,
	})
	req, err := http.NewRequestWithContext(c.UserContext(), http.MethodPost,
		strings.TrimRight(a.Cfg.SupabaseURL, "/")+"/auth/v1/token?grant_type=password",
		bytes.NewReader(payload))
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Auth request error")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("apikey", a.Cfg.SupabaseAnonKey)

	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return fail(c, fiber.StatusBadGateway, "Authentication service unreachable")
	}
	defer resp.Body.Close()

	var authRes map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&authRes); err != nil {
		return fail(c, fiber.StatusBadGateway, "Invalid authentication response")
	}
	if resp.StatusCode != http.StatusOK {
		msg, _ := authRes["error_description"].(string)
		if msg == "" {
			msg, _ = authRes["msg"].(string)
		}
		if msg == "" {
			msg = "Invalid email or password"
		}
		return fail(c, fiber.StatusUnauthorized, msg)
	}
	return c.JSON(authRes)
}

// AuthRegister creates a user in Supabase Auth.
func (a *App) AuthRegister(c *fiber.Ctx) error {
	var body struct {
		Email             string `json:"email"`
		Password          string `json:"password"`
		FullName          string `json:"full_name"`
		PreferredLanguage string `json:"preferred_language"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid JSON payload")
	}
	email := strings.TrimSpace(body.Email)
	if email == "" || len(body.Password) < 6 {
		return fail(c, fiber.StatusUnprocessableEntity, "Valid email and password (min 6 chars) are required")
	}
	lang := body.PreferredLanguage
	if !allowedLanguages[lang] {
		lang = "en"
	}
	if a.Cfg.SupabaseURL == "" || a.Cfg.SupabaseAnonKey == "" {
		return fail(c, fiber.StatusServiceUnavailable, "Authentication provider not configured")
	}
	payload, _ := json.Marshal(map[string]any{
		"email":    email,
		"password": body.Password,
		"data": map[string]string{
			"full_name":          strings.TrimSpace(body.FullName),
			"preferred_language": lang,
		},
	})
	req, err := http.NewRequestWithContext(c.UserContext(), http.MethodPost,
		strings.TrimRight(a.Cfg.SupabaseURL, "/")+"/auth/v1/signup",
		bytes.NewReader(payload))
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Signup request error")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("apikey", a.Cfg.SupabaseAnonKey)

	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return fail(c, fiber.StatusBadGateway, "Authentication service unreachable")
	}
	defer resp.Body.Close()

	var authRes map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&authRes); err != nil {
		return fail(c, fiber.StatusBadGateway, "Invalid signup response")
	}
	if resp.StatusCode >= 400 {
		msg, _ := authRes["msg"].(string)
		if msg == "" {
			msg, _ = authRes["error_description"].(string)
		}
		if msg == "" {
			msg = "Registration failed"
		}
		return fail(c, resp.StatusCode, msg)
	}
	return c.Status(fiber.StatusCreated).JSON(authRes)
}

func isJSONNull(raw json.RawMessage) bool {
	return strings.TrimSpace(string(raw)) == "null"
}
