package voice

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/contrib/websocket"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"verdant/api/internal/ai"
	"verdant/api/internal/config"
	"verdant/api/internal/models"
	"verdant/api/internal/pyfmt"
	"verdant/api/internal/services"
)

// Hub manages authenticated, short-lived real-time voice sessions and provider routing.
type Hub struct {
	Cfg          *config.Config
	Pool         *pgxpool.Pool
	Orchestrator *ai.Orchestrator
	Metrics      *MetricsStore

	mu       sync.Mutex
	sessions map[string]*VoiceSession
}

func NewHub(cfg *config.Config, pool *pgxpool.Pool, orch *ai.Orchestrator) *Hub {
	return &Hub{
		Cfg:          cfg,
		Pool:         pool,
		Orchestrator: orch,
		Metrics:      NewMetricsStore(),
		sessions:     make(map[string]*VoiceSession),
	}
}

func (h *Hub) ActiveProviderName() string {
	if strings.TrimSpace(h.Cfg.GeminiAPIKey) != "" {
		return "gemini_live"
	}
	if strings.TrimSpace(h.Cfg.SarvamAPIKey) != "" {
		return "sarvam_streaming"
	}
	return "verdant_local_streaming"
}

func (h *Hub) Capabilities() ProviderCapabilities {
	provider := h.ActiveProviderName()
	return ProviderCapabilities{
		NativeSpeechToSpeech: provider == "gemini_live",
		SupportsBargeIn:      true,
		SupportsAsyncTools:   true,
		SupportedLanguages:   []string{"en", "hi", "kn", "ta"},
		Transport:            "websocket",
	}
}

func (h *Hub) CreateSession(profile *models.Profile, language string) *VoiceSession {
	h.mu.Lock()
	defer h.mu.Unlock()

	now := time.Now().UTC()
	for id, s := range h.sessions {
		if now.After(s.ExpiresAt) || now.Sub(s.LastActivityAt) > 10*time.Minute {
			delete(h.sessions, id)
		}
	}

	if language != "hi" && language != "kn" && language != "ta" {
		language = "en"
	}
	sess := &VoiceSession{
		SessionID:      "vs-" + uuid.NewString(),
		UserID:         profile.ID,
		FarmerName:     profile.FullName,
		Language:       language,
		Provider:       h.ActiveProviderName(),
		CreatedAt:      now,
		ExpiresAt:      now.Add(30 * time.Minute),
		LastActivityAt: now,
	}
	h.sessions[sess.SessionID] = sess
	return sess
}

func (h *Hub) GetSession(sessionID, userID string) (*VoiceSession, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	sess, ok := h.sessions[sessionID]
	if !ok {
		return nil, false
	}
	if sess.UserID != userID || time.Now().UTC().After(sess.ExpiresAt) {
		delete(h.sessions, sessionID)
		return nil, false
	}
	sess.LastActivityAt = time.Now().UTC()
	return sess, true
}

func (h *Hub) CloseSession(sessionID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if sess, ok := h.sessions[sessionID]; ok {
		sess.CancelActiveTurn()
		delete(h.sessions, sessionID)
	}
}

type clientMsg struct {
	Type          string   `json:"type"`
	Text          string   `json:"text,omitempty"`
	Language      string   `json:"language,omitempty"`
	Data          string   `json:"data,omitempty"`
	MimeType      string   `json:"mime_type,omitempty"`
	ASRConfidence *float64 `json:"asr_confidence,omitempty"`
	EOUDelayMs    int64    `json:"eou_delay_ms,omitempty"`
	MicToServerMs int64    `json:"mic_to_server_ms,omitempty"`
	RequestID     string   `json:"request_id,omitempty"`
}

// ServeWS handles the authenticated full-duplex voice WebSocket session.
func (h *Hub) ServeWS(c *websocket.Conn, sess *VoiceSession, profile *models.Profile, reqID string) {
	defer h.CloseSession(sess.SessionID)

	var writeMu sync.Mutex
	sendJSON := func(v any) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		return c.WriteJSON(v)
	}

	_ = sendJSON(map[string]any{
		"type":         "session_ready",
		"session_id":   sess.SessionID,
		"request_id":   reqID,
		"provider":     sess.Provider,
		"language":     sess.Language,
		"capabilities": h.Capabilities(),
	})

	for {
		_, raw, err := c.ReadMessage()
		if err != nil {
			log.Printf("[req:%s] voice_ws closed session=%s err=%v", reqID, sess.SessionID, err)
			return
		}

		var msg clientMsg
		if err := json.Unmarshal(raw, &msg); err != nil {
			_ = sendJSON(map[string]any{"type": "error", "message": "Invalid voice message frame"})
			continue
		}

		sess.LastActivityAt = time.Now().UTC()

		switch msg.Type {
		case "ping":
			_ = sendJSON(map[string]any{"type": "pong", "ts": pyfmt.Iso(time.Now().UTC())})

		case "set_language":
			if msg.Language == "en" || msg.Language == "hi" || msg.Language == "kn" || msg.Language == "ta" {
				sess.Language = msg.Language
				_ = sendJSON(map[string]any{"type": "language_updated", "language": sess.Language})
			}

		case "barge_in":
			cancelledTurn := sess.CancelActiveTurn()
			log.Printf("[req:%s] voice_barge_in session=%s cancelled_turn=%s", reqID, sess.SessionID, cancelledTurn)
			_ = sendJSON(map[string]any{
				"type":     "interrupted",
				"turn_id":  cancelledTurn,
				"state":    "listening",
				"message":  "Playback interrupted",
			})

		case "audio_turn":
			// Binary/base64 audio turn (used when Sarvam STT or Gemini Live is active)
			turnStarted := time.Now()
			turnID := "turn-" + uuid.NewString()[:8]
			turnCtx, cancel := context.WithCancel(context.Background())
			sess.SetActiveTurn(turnID, cancel)

			go func(m clientMsg, tID string, ctx context.Context, started time.Time) {
				defer cancel()
				_ = sendJSON(map[string]any{"type": "state", "state": "processing", "turn_id": tID})
				transcript := strings.TrimSpace(m.Text)
				if transcript == "" && m.Data != "" && strings.TrimSpace(h.Cfg.SarvamAPIKey) != "" {
					if sttText, sttErr := h.sarvamSTT(ctx, m.Data, sess.Language); sttErr == nil {
						transcript = sttText
					} else {
						log.Printf("[req:%s] sarvam_stt error: %v", reqID, sttErr)
					}
				}
				if transcript == "" {
					_ = sendJSON(map[string]any{
						"type":    "error",
						"turn_id": tID,
						"message": "Could not transcribe audio; please speak clearly or type your question.",
					})
					return
				}
				_ = sendJSON(map[string]any{"type": "transcript", "turn_id": tID, "text": transcript, "is_final": true})
				h.processVoiceTurn(ctx, sendJSON, sess, profile, reqID, tID, transcript, m.ASRConfidence, m.EOUDelayMs, m.MicToServerMs, started)
			}(msg, turnID, turnCtx, turnStarted)

		case "user_transcript":
			transcript := strings.TrimSpace(msg.Text)
			if transcript == "" {
				continue
			}
			turnStarted := time.Now()
			turnID := "turn-" + uuid.NewString()[:8]
			turnCtx, cancel := context.WithCancel(context.Background())
			sess.SetActiveTurn(turnID, cancel)

			go func(m clientMsg, tID string, text string, ctx context.Context, started time.Time) {
				defer cancel()
				h.processVoiceTurn(ctx, sendJSON, sess, profile, reqID, tID, text, m.ASRConfidence, m.EOUDelayMs, m.MicToServerMs, started)
			}(msg, turnID, transcript, turnCtx, turnStarted)
		}
	}
}

func (h *Hub) processVoiceTurn(
	ctx context.Context,
	sendJSON func(any) error,
	sess *VoiceSession,
	profile *models.Profile,
	reqID, turnID, transcript string,
	asrConfidence *float64,
	eouMs, micMs int64,
	started time.Time,
) {
	lang := ai.DetectLanguage(transcript, sess.Language)
	sess.Language = lang

	// Immediate natural acknowledgement while backend tools execute in parallel
	ackText := acknowledgementPhrase(lang)
	_ = sendJSON(map[string]any{
		"type":     "state",
		"state":    "calling_tools",
		"turn_id":  turnID,
		"ack_text": ackText,
	})
	firstAudioMs := time.Since(started).Milliseconds()

	if ctx.Err() != nil {
		return
	}

	turnReqID := reqID + "-" + turnID
	toolStart := time.Now()
	resp := h.Orchestrator.HandleChat(ctx, turnReqID, profile, ai.CopilotRequest{
		Message:       transcript,
		Language:      lang,
		SessionID:     sess.SessionID,
		ASRConfidence: asrConfidence,
	})
	toolExecMs := time.Since(toolStart).Milliseconds()

	if ctx.Err() != nil {
		// Farmer interrupted or ended session while tools were executing
		h.Metrics.Record(TurnLatency{
			TurnID:        turnID,
			MicToServerMs: micMs,
			EOUDelayMs:    eouMs,
			ToolExecMs:    toolExecMs,
			FirstAudioMs:  firstAudioMs,
			TotalTurnMs:   time.Since(started).Milliseconds(),
			Interrupted:   true,
			Provider:      sess.Provider,
			Timestamp:     pyfmt.Iso(time.Now().UTC()),
		})
		return
	}

	_ = sendJSON(map[string]any{
		"type":    "tool_event",
		"turn_id": turnID,
		"tools":   resp.ToolsUsed,
	})

	needsConfirm := resp.NeedsConfirmation || resp.Action != nil
	spokenSummary := buildSpokenSummary(lang, resp)
	if resp.Action != nil {
		spokenSummary = ensureVoiceActionConfirmationPrompt(lang, spokenSummary)
	}

	// Optional Sarvam Bulbul TTS audio synthesis when SARVAM_API_KEY is configured
	var audioB64, audioMime string
	if strings.TrimSpace(h.Cfg.SarvamAPIKey) != "" {
		if wavB64, err := h.sarvamTTS(ctx, spokenSummary, lang); err == nil {
			audioB64 = wavB64
			audioMime = "audio/wav"
		} else {
			log.Printf("[req:%s] sarvam_tts fallback to browser synthesis: %v", turnReqID, err)
		}
	}

	if ctx.Err() != nil {
		return
	}

	totalMs := time.Since(started).Milliseconds()
	lat := TurnLatency{
		TurnID:        turnID,
		MicToServerMs: micMs,
		EOUDelayMs:    eouMs,
		ToolExecMs:    toolExecMs,
		FirstAudioMs:  firstAudioMs,
		TotalTurnMs:   totalMs,
		Interrupted:   false,
		Provider:      sess.Provider,
		Timestamp:     pyfmt.Iso(time.Now().UTC()),
	}
	h.Metrics.Record(lat)

	_ = sendJSON(map[string]any{
		"type":                 "assistant_response",
		"turn_id":              turnID,
		"request_id":           turnReqID,
		"language":             lang,
		"reply":                resp.Reply,
		"spoken_summary":       spokenSummary,
		"summary":              resp.Summary,
		"needs_confirmation":   needsConfirm,
		"clarification_prompt": resp.ClarificationPrompt,
		"action":               resp.Action,
		"fields":               resp.Fields,
		"charts":               resp.Charts,
		"warnings":             resp.Warnings,
		"next_steps":           resp.NextSteps,
		"confidence":           resp.Confidence,
		"predicted_questions":  resp.PredictedQuestions,
		"powered_by":           resp.PoweredBy,
		"audio_base64":         audioB64,
		"audio_mime":           audioMime,
		"latency":              lat,
	})
}

func acknowledgementPhrase(lang string) string {
	switch lang {
	case "hi":
		return "मैं आपके खेतों और मौसम के ताज़ा आंकड़ों की जाँच कर रहा हूँ।"
	case "kn":
		return "ನಿಮ್ಮ ಹೊಲಗಳ ತೇವಾಂಶ ಮತ್ತು ಹವಾಮಾನ ಮಾಹಿತಿಯನ್ನು ಪರಿಶೀಲಿಸುತ್ತಿದ್ದೇನೆ."
	case "ta":
		return "உங்கள் வயல்களின் ஈரப்பதம் மற்றும் மழை முன்னறிவிப்பை சரிபார்க்கிறேன்."
	default:
		return "Checking your fields, soil moisture, and latest rainfall forecast."
	}
}

func ensureVoiceActionConfirmationPrompt(lang, spoken string) string {
	switch lang {
	case "hi":
		if strings.Contains(spoken, "पुष्टि") {
			return spoken
		}
		return strings.TrimSpace(spoken) + " यह बदलाव दर्ज करने से पहले कृपया पुष्टि करें।"
	case "kn":
		if strings.Contains(spoken, "ದೃಢೀಕರಿಸಿ") {
			return spoken
		}
		return strings.TrimSpace(spoken) + " ಈ ಬದಲಾವಣೆಯನ್ನು ದಾಖಲಿಸುವ ಮೊದಲು ದಯವಿಟ್ಟು ದೃಢೀಕರಿಸಿ."
	case "ta":
		if strings.Contains(spoken, "உறுதிப்படுத்த") {
			return spoken
		}
		return strings.TrimSpace(spoken) + " இதை பதிவு செய்வதற்கு முன் உறுதிப்படுத்தவும்."
	default:
		if strings.Contains(strings.ToLower(spoken), "confirm") {
			return spoken
		}
		return strings.TrimSpace(spoken) + " Please confirm before I record this change."
	}
}

func buildSpokenSummary(lang string, resp ai.CopilotResponse) string {
	// Keep spoken answer natural, concise, and free of markdown symbols
	plain := resp.Reply
	replacer := strings.NewReplacer("###", "", "##", "", "**", "", "*", "", "`", "", "•", "")
	plain = strings.TrimSpace(replacer.Replace(plain))
	// Limit spoken output to ~4 sentences so voice stays conversational (farmer can ask "why?" for more)
	if len(plain) > 420 {
		if idx := strings.Index(plain[220:], "."); idx != -1 && 220+idx < 450 {
			plain = plain[:220+idx+1]
		} else {
			plain = plain[:420] + "..."
		}
	}
	if plain == "" && resp.Summary != "" {
		return resp.Summary
	}
	_ = lang
	return plain
}

func (h *Hub) sarvamSTT(ctx context.Context, audioBase64, lang string) (string, error) {
	rawBytes, err := base64.StdEncoding.DecodeString(audioBase64)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("file", "audio.wav")
	if err != nil {
		return "", err
	}
	if _, err := part.Write(rawBytes); err != nil {
		return "", err
	}
	langCode := "en-IN"
	if lang == "hi" {
		langCode = "hi-IN"
	} else if lang == "kn" {
		langCode = "kn-IN"
	} else if lang == "ta" {
		langCode = "ta-IN"
	}
	_ = writer.WriteField("model", "saaras:v2")
	_ = writer.WriteField("language_code", langCode)
	_ = writer.Close()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.sarvam.ai/speech-to-text", &buf)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("api-subscription-key", h.Cfg.SarvamAPIKey)

	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("sarvam stt HTTP %d: %s", resp.StatusCode, string(body))
	}
	var res struct {
		Transcript string `json:"transcript"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return "", err
	}
	return res.Transcript, nil
}

func (h *Hub) sarvamTTS(ctx context.Context, text, lang string) (string, error) {
	langCode := "en-IN"
	if lang == "hi" {
		langCode = "hi-IN"
	} else if lang == "kn" {
		langCode = "kn-IN"
	} else if lang == "ta" {
		langCode = "ta-IN"
	}
	payload := map[string]any{
		"inputs":               []string{text},
		"target_language_code": langCode,
		"speaker":              "meera",
		"model":                "bulbul:v2",
		"enable_preprocessing": true,
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.sarvam.ai/text-to-speech", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("api-subscription-key", h.Cfg.SarvamAPIKey)

	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("sarvam tts HTTP %d", resp.StatusCode)
	}
	var res struct {
		Audios []string `json:"audios"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return "", err
	}
	if len(res.Audios) == 0 {
		return "", fmt.Errorf("no audio returned")
	}
	return res.Audios[0], nil
}

var _ = services.DecisionIrrigationNeeded
