package api

import (
	"strings"

	"github.com/gofiber/contrib/websocket"
	"github.com/gofiber/fiber/v2"

	"verdant/api/internal/models"
	"verdant/api/internal/pyfmt"
	"verdant/api/internal/voice"
)

type voiceSessionRequest struct {
	Language string `json:"language"`
}

func (a *App) CreateVoiceSession(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	var req voiceSessionRequest
	_ = c.BodyParser(&req)
	lang := req.Language
	if lang == "" {
		lang = profile.PreferredLanguage
	}

	sess := a.VoiceHub.CreateSession(profile, lang)
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"request_id":   RequestID(c),
		"session_id":   sess.SessionID,
		"provider":     sess.Provider,
		"language":     sess.Language,
		"expires_at":   pyfmt.Iso(sess.ExpiresAt),
		"ws_path":      "/api/v1/voice/ws?session_id=" + sess.SessionID,
		"capabilities": a.VoiceHub.Capabilities(),
	})
}

func (a *App) CloseVoiceSession(c *fiber.Ctx) error {
	sessionID := c.Params("session_id")
	profile := c.Locals("profile").(*models.Profile)
	if _, ok := a.VoiceHub.GetSession(sessionID, profile.ID); !ok {
		return fail(c, fiber.StatusNotFound, "Voice session not found")
	}
	a.VoiceHub.CloseSession(sessionID)
	return c.JSON(fiber.Map{"closed": true, "session_id": sessionID, "request_id": RequestID(c)})
}

func (a *App) VoiceMetrics(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{
		"request_id":   RequestID(c),
		"provider":     a.VoiceHub.ActiveProviderName(),
		"capabilities": a.VoiceHub.Capabilities(),
		"latency":      a.VoiceHub.Metrics.Summary(),
	})
}

// VoiceWSUpgrade verifies authentication & session ownership before upgrading to WebSocket.
func (a *App) VoiceWSUpgrade(c *fiber.Ctx) error {
	if !websocket.IsWebSocketUpgrade(c) {
		return fiber.ErrUpgradeRequired
	}

	// Support Bearer token from Authorization header OR ?token= query param (browser WebSocket cannot set custom headers)
	tokenStr := ""
	header := c.Get(fiber.HeaderAuthorization)
	if len(header) >= 7 && strings.HasPrefix(header, "Bearer ") {
		tokenStr = header[7:]
	} else {
		tokenStr = strings.TrimSpace(c.Query("token"))
	}
	if tokenStr == "" {
		return unauthorized(c, "Missing voice authentication token")
	}

	var profile *models.Profile
	if a.Cfg.AppEnv == "development" && (tokenStr == "demo-token" || tokenStr == "dev-token" || strings.HasPrefix(tokenStr, "demo-")) {
		row := a.Pool.QueryRow(c.UserContext(), profileSelect+` LIMIT 1`)
		var p models.Profile
		if err := row.Scan(&p.ID, &p.SupabaseUserID, &p.FullName, &p.Email, &p.PreferredLanguage,
			&p.ThemePreference, &p.CreatedAt, &p.UpdatedAt); err == nil {
			profile = &p
		} else {
			profile = &models.Profile{
				ID: "demo-farmer-id", SupabaseUserID: "demo-farmer-id",
				FullName: "Farmer Demo", Email: "demo@verdant.farm", PreferredLanguage: "en",
			}
		}
	} else {
		claims, err := a.Verifier.Verify(tokenStr)
		if err != nil {
			return unauthorized(c, "Invalid or expired voice token")
		}
		sub, _ := claims["sub"].(string)
		p, err := a.profileBySupabaseID(c.UserContext(), sub)
		if err != nil || p == nil {
			return unauthorized(c, "Profile not found")
		}
		profile = p
	}

	sessionID := strings.TrimSpace(c.Query("session_id"))
	sess, ok := a.VoiceHub.GetSession(sessionID, profile.ID)
	if !ok {
		return fail(c, fiber.StatusUnauthorized, "Invalid or expired voice session")
	}

	c.Locals("voice_session", sess)
	c.Locals("voice_profile", profile)
	c.Locals("voice_req_id", RequestID(c))
	return c.Next()
}

func (a *App) VoiceWSHandler() fiber.Handler {
	return websocket.New(func(c *websocket.Conn) {
		sess := c.Locals("voice_session").(*voice.VoiceSession)
		profile := c.Locals("voice_profile").(*models.Profile)
		reqID, _ := c.Locals("voice_req_id").(string)
		a.VoiceHub.ServeWS(c, sess, profile, reqID)
	})
}
