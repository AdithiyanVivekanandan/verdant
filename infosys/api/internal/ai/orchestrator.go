package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"verdant/api/internal/config"
	"verdant/api/internal/models"
	"verdant/api/internal/pyfmt"
	"verdant/api/internal/services"
)

// Orchestrator coordinates intent understanding, allowlisted tool execution,
// deterministic agronomic/ML evaluation, LLM explanation, and session context.
type Orchestrator struct {
	Cfg          *config.Config
	Pool         *pgxpool.Pool
	WeatherSvc   *services.WeatherService
	KnowledgeSvc *services.KnowledgeService
	ConvSvc      *services.ConversationService
	AgentSvc     *services.AgentToolService

	mu       sync.Mutex
	sessions map[string]*SessionState
}

func NewOrchestrator(cfg *config.Config, pool *pgxpool.Pool, weatherSvc *services.WeatherService, knowledgeSvc *services.KnowledgeService, convSvc *services.ConversationService, agentSvc *services.AgentToolService) *Orchestrator {
	return &Orchestrator{
		Cfg:          cfg,
		Pool:         pool,
		WeatherSvc:   weatherSvc,
		KnowledgeSvc: knowledgeSvc,
		ConvSvc:      convSvc,
		AgentSvc:     agentSvc,
		sessions:     make(map[string]*SessionState),
	}
}

func (o *Orchestrator) getOrCreateSession(userID, sessionID string) *SessionState {
	o.mu.Lock()
	defer o.mu.Unlock()

	now := time.Now().UTC()
	// Prune expired sessions (>2h)
	for k, s := range o.sessions {
		if now.Sub(s.UpdatedAt) > 2*time.Hour {
			delete(o.sessions, k)
		}
	}

	if sessionID == "" {
		sessionID = "sess-" + uuid.NewString()[:12]
	}
	key := userID + ":" + sessionID
	if s, ok := o.sessions[key]; ok {
		s.UpdatedAt = now
		return s
	}
	s := &SessionState{
		SessionID: sessionID,
		UserID:    userID,
		UpdatedAt: now,
	}
	o.sessions[key] = s
	return s
}

// DetectLanguage infers Hindi/Kannada/Tamil script (or Tanglish tokens) when explicit language wasn't forced,
// or respects the selected language.
func DetectLanguage(message, requested string) string {
	for _, r := range message {
		if r >= 0x0900 && r <= 0x097F {
			return "hi"
		}
		if r >= 0x0C80 && r <= 0x0CFF {
			return "kn"
		}
		if r >= 0x0B80 && r <= 0x0BFF {
			return "ta"
		}
	}
	words := strings.Fields(strings.ToLower(message))
	for _, w := range words {
		clean := strings.Trim(w, ".,!?\"'")
		switch clean {
		case "thanni", "mazhai", "vivasayam", "payir", "nilam", "eeram", "paasanam", "uram", "vayal", "venum", "eppo", "podanum", "sollunga":
			return "ta"
		}
	}
	switch strings.ToLower(strings.TrimSpace(requested)) {
	case "hi", "kn", "ta", "en":
		return strings.ToLower(strings.TrimSpace(requested))
	default:
		return "en"
	}
}

func DetectSpeechClarification(msg string, asrConf *float64, lang string, sess *SessionState) (needsClarify bool, suggestedQuery string, reply string) {
	trimmed := strings.TrimSpace(msg)
	lower := strings.ToLower(trimmed)

	// Check common ASR phonetic mishearings first
	phoneticFixes := []struct {
		pattern string
		query   string
		en      string
		hi      string
		kn      string
		ta      string
	}{
		{
			pattern: "over educated",
			query:   "Which field may be getting too much water?",
			en:      "Did you ask which field may be getting too much water?",
			hi:      "क्या आप यह पूछना चाहते हैं कि किस खेत में ज़रूरत से ज़्यादा पानी आ रहा है?",
			kn:      "ಯಾವ ಹೊಲಕ್ಕೆ ಅತಿಯಾಗಿ ನೀರು ಸಿಗುತ್ತಿದೆ ಎಂದು ಕೇಳುತ್ತಿದ್ದೀರಾ?",
			ta:      "எந்த வயலுக்கு அதிகமாக நீர் பாய்ச்சப்படுகிறது என்று கேட்கிறீர்களா?",
		},
		{
			pattern: "over irritated",
			query:   "Which field may be getting too much water?",
			en:      "Did you ask which field may be getting too much water?",
			hi:      "क्या आप यह पूछना चाहते हैं कि किस खेत में ज़्यादा पानी आ रहा है?",
			kn:      "ಯಾವ ಹೊಲಕ್ಕೆ ಹೆಚ್ಚು ನೀರು ಬೀಳುತ್ತಿದೆ ಎಂದು ಕೇಳುತ್ತಿದ್ದೀರಾ?",
			ta:      "எந்த வயலுக்கு அதிக நீர் போகிறது என்று கேட்கிறீர்களா?",
		},
		{
			pattern: "or chard",
			query:   "Show me the orchard",
			en:      "Did you ask to check East Orchard?",
			hi:      "क्या आप ईस्ट ऑर्चर्ड (बगीचे) के बारे में पूछ रहे हैं?",
			kn:      "ನೀವು ಈಸ್ಟ್ ಆರ್ಚರ್ಡ್ (ತೋಟ) ಹೊಲದ ಬಗ್ಗೆ ಕೇಳುತ್ತಿದ್ದೀರಾ?",
			ta:      "நீங்கள் ஈஸ்ட் ஆர்ச்சர்ட் (பழத்தோட்டம்) வயலைப் பற்றி கேட்கிறீர்களா?",
		},
	}

	for _, pf := range phoneticFixes {
		if strings.Contains(lower, pf.pattern) {
			switch lang {
			case "hi":
				return true, pf.query, pf.hi
			case "kn":
				return true, pf.query, pf.kn
			case "ta":
				return true, pf.query, pf.ta
			default:
				return true, pf.query, pf.en
			}
		}
	}

	if asrConf != nil && *asrConf < 0.65 && len(strings.Fields(trimmed)) > 0 {
		suggested := trimmed
		switch lang {
		case "hi":
			return true, suggested, fmt.Sprintf("आवाज़ साफ़ नहीं थी। क्या आपने यह पूछा: \"%s\"? पुष्टि करने के लिए 'हाँ' कहें।", suggested)
		case "kn":
			return true, suggested, fmt.Sprintf("ಧ್ವನಿ ಸ್ಪಷ್ಟವಾಗಿ ಕೇಳಿಸಲಿಲ್ಲ. ನೀವು \"%s\" ಎಂದು ಕೇಳಿದಿರಾ? ದೃಢೀಕರಿಸಲು 'ಹೌದು' ಎಂದು ಹೇಳಿ.", suggested)
		case "ta":
			return true, suggested, fmt.Sprintf("குரல் தெளிவாகக் கேட்கவில்லை. நீங்கள் \"%s\" என்று கேட்டீர்களா? உறுதிப்படுத்த 'ஆம்' என்று சொல்லவும்.", suggested)
		default:
			return true, suggested, fmt.Sprintf("I want to be sure I heard you right. Did you ask: \"%s\"?", suggested)
		}
	}

	return false, "", ""
}

func isAffirmativeReply(msg string) bool {
	lower := strings.ToLower(strings.TrimSpace(msg))
	for _, w := range []string{"yes", "yeah", "yep", "correct", "right", "confirm", "ok", "haan", "han", "हाँ", "हां", "सही", "ಹೌದು", "ಸರಿ", "ஆம்", "சரி", "aama", "seri"} {
		if lower == w || strings.HasPrefix(lower, w+" ") {
			return true
		}
	}
	return false
}

func (o *Orchestrator) HandleChat(ctx context.Context, reqID string, profile *models.Profile, req CopilotRequest) CopilotResponse {
	started := time.Now()
	now := time.Now().UTC()
	lang := DetectLanguage(req.Message, req.Language)

	requestedConvID := strings.TrimSpace(req.ConversationID)
	if requestedConvID == "" {
		requestedConvID = strings.TrimSpace(req.SessionID)
	}
	var persistedConvID string
	var convSummaryText string
	if o.ConvSvc != nil && o.Pool != nil {
		if conv, cErr := o.ConvSvc.EnsureConversation(ctx, profile.ID, requestedConvID, req.Message, lang, nil); cErr == nil && conv != nil {
			persistedConvID = conv.ID
		} else if cErr == services.ErrConversationNotFound {
			return CopilotResponse{
				RequestID:             reqID,
				SessionID:             requestedConvID,
				ResponseSchemaVersion: "v1",
				Reply:                 "That conversation is unavailable for your account. Please open a new conversation.",
				Summary:               "Conversation unavailable",
				Language:              lang,
				ResponseMode:          "clarification",
				Confidence:            "low",
				PoweredBy:             "Verdant Agronomic Guide",
				Fields:                []services.FieldDecision{},
				Charts:                []ChartSpec{},
				Warnings:              []string{},
				NextSteps:             []string{},
				PredictedQuestions:    []string{"How is my farm doing?"},
				ToolsUsed:             []ToolTrace{},
				Diagnostics:           DiagnosticsMeta{RequestID: reqID, LatencyMs: time.Since(started).Milliseconds()},
			}
		}
	}

	sessKey := requestedConvID
	if persistedConvID != "" {
		sessKey = persistedConvID
	}
	session := o.getOrCreateSession(profile.ID, sessKey)
	if persistedConvID != "" && len(session.Turns) == 0 && o.ConvSvc != nil {
		if detail, dErr := o.ConvSvc.GetConversation(ctx, profile.ID, persistedConvID, 12, 0); dErr == nil && detail != nil {
			o.mu.Lock()
			if detail.Context != nil {
				session.LastFieldID = detail.Context.LastFieldID
				session.LastFieldName = detail.Context.LastFieldName
				session.PendingConfirmation = detail.Context.PendingConfirmation
				session.LastIntent = detail.Context.ActiveIntent
			}
			for _, m := range detail.Messages {
				if m.Role == "user" || m.Role == "assistant" {
					session.Turns = append(session.Turns, TurnRecord{
						Role:      m.Role,
						Content:   m.Content,
						FieldID:   session.LastFieldID,
						FieldName: session.LastFieldName,
						Timestamp: m.CreatedAt,
					})
				}
			}
			o.mu.Unlock()
			if detail.Summary != nil {
				convSummaryText = detail.Summary.SummaryText
			}
		}
	}

	effectiveMsg := strings.TrimSpace(req.Message)
	if session.PendingConfirmation != "" && isAffirmativeReply(effectiveMsg) {
		effectiveMsg = session.PendingConfirmation
		session.PendingConfirmation = ""
	} else {
		if needsClarify, suggested, clarifyReply := DetectSpeechClarification(effectiveMsg, req.ASRConfidence, lang, session); needsClarify {
			o.mu.Lock()
			session.PendingConfirmation = suggested
			session.PreferredLanguage = lang
			session.UpdatedAt = now
			o.mu.Unlock()
			return CopilotResponse{
				RequestID:           reqID,
				SessionID:           session.SessionID,
				Reply:               clarifyReply,
				Summary:             clarifyReply,
				Language:            lang,
				NeedsConfirmation:   true,
				ClarificationPrompt: clarifyReply,
				Fields:              []services.FieldDecision{},
				Charts:              []ChartSpec{},
				Warnings:            []string{},
				NextSteps:           []string{"Reply yes to confirm, or ask your question again."},
				Confidence:          "low",
				PredictedQuestions:  []string{suggested},
				PoweredBy:           "Verdant Agronomic Guide",
				ToolsUsed:           []ToolTrace{},
				Diagnostics: DiagnosticsMeta{
					RequestID:         reqID,
					ProviderUsed:      "speech_clarification",
					FallbackActivated: false,
					LatencyMs:         time.Since(started).Milliseconds(),
				},
			}
		}
		session.PendingConfirmation = ""
	}

	var dashboardFieldID *int
	if req.FarmerContext != nil {
		extractID := func(m map[string]any, key string) {
			if rawID, ok := m[key]; ok {
				switch v := rawID.(type) {
				case float64:
					id := int(v)
					if id > 0 {
						dashboardFieldID = &id
					}
				case int:
					if v > 0 {
						id := v
						dashboardFieldID = &id
					}
				}
			}
		}
		extractID(req.FarmerContext, "selected_field_id")
		extractID(req.FarmerContext, "field_id")
		if bc, ok := req.FarmerContext["brief_context"].(map[string]any); ok {
			extractID(bc, "field_id")
		}
	}

	if policy := InspectPolicyViolation(effectiveMsg); policy.Blocked {
		latency := time.Since(started).Milliseconds()
		if o.AgentSvc != nil {
			var cidPtr *string
			if persistedConvID != "" {
				cidPtr = &persistedConvID
			}
			o.AgentSvc.LogAudit(ctx, services.AIAuditEntry{
				UserID:         profile.ID,
				RequestID:      reqID,
				ConversationID: cidPtr,
				RouteTier:      string(RoutePolicyBlocked),
				Intent:         "policy_blocked",
				ActionType:     policy.Category,
				TargetResource: "security_policy",
				ProviderUsed:   "policy_guard",
				Status:         "blocked_policy",
				Detail:         policy.Reason,
				LatencyMs:      int(latency),
			})
		}
		return CopilotResponse{
			RequestID:             reqID,
			SessionID:             session.SessionID,
			ConversationID:        persistedConvID,
			ResponseSchemaVersion: "v1",
			Reply:                 policy.Reason,
			Summary:               "Request blocked by safety policy",
			Language:              lang,
			Intent:                "policy_blocked",
			ResponseMode:          "clarification",
			Confidence:            "high",
			PoweredBy:             "Verdant Safety Guard",
			Fields:                []services.FieldDecision{},
			Charts:                []ChartSpec{},
			Warnings:              []string{policy.Reason},
			NextSteps:             []string{"Ask about one of your own fields, or review any action card before confirming."},
			PredictedQuestions:    []string{"How are my fields doing today?"},
			ToolsUsed:             []ToolTrace{},
			Diagnostics: DiagnosticsMeta{
				RequestID:         reqID,
				RouteTier:         string(RoutePolicyBlocked),
				ProviderUsed:      "policy_guard",
				FallbackActivated: false,
				LatencyMs:         latency,
			},
		}
	}

	fields, err := FetchUserFields(ctx, o.Pool, profile.ID)
	if err != nil {
		fields = []models.Field{}
	}

	matchedFields, evaluateAll, fromSession := ResolveFieldReferences(effectiveMsg, fields, session, dashboardFieldID)
	// If user gives a short field selection (e.g. "my tomato") after a clarification turn,
	// carry forward the previous agronomy/disease question so we don't fall back to an irrigation status card.
	routeQuery := effectiveMsg
	if len(matchedFields) > 0 && len(strings.Fields(effectiveMsg)) <= 5 && session.LastIntent == "ambiguous_field" {
		o.mu.Lock()
		for i := len(session.Turns) - 1; i >= 0; i-- {
			if session.Turns[i].Role == "user" && len(strings.Fields(session.Turns[i].Content)) > 4 {
				routeQuery = session.Turns[i].Content + " (for " + matchedFields[0].FieldName + ")"
				break
			}
		}
		o.mu.Unlock()
	}
	intent, plan := planToolsForQuestion(routeQuery, fields, matchedFields, evaluateAll, lang, dashboardFieldID != nil)
	route := ClassifyRoute(routeQuery, intent)

	log.Printf("[req:%s] ai_orchestrator start user=%s route=%s intent=%s llm=%v matched=%d eval_all=%v skip_eval=%v from_session=%v horizon=%dd",
		reqID, profile.ID, route.Tier, intent, route.UseLLM, len(matchedFields), plan.EvaluateAll, plan.SkipFarmEval, fromSession, plan.HorizonDays)

	deps := ToolDeps{
		Pool:       o.Pool,
		WeatherSvc: o.WeatherSvc,
		Profile:    profile,
	}

	// Run Phase 1 Hybrid RAG search concurrently alongside tool execution to eliminate extra DB latency.
	type ragOutcome struct {
		hits  []services.KnowledgeCitation
		err   error
		durMs int64
	}
	ragCh := make(chan ragOutcome, 1)
	if o.KnowledgeSvc != nil && intent != "ambiguous_field" {
		kq := buildKnowledgeQuery(effectiveMsg, intent, matchedFields, nil)
		go func() {
			kStart := time.Now()
			hits, kErr := o.KnowledgeSvc.HybridSearch(ctx, kq)
			ragCh <- ragOutcome{hits: hits, err: kErr, durMs: time.Since(kStart).Milliseconds()}
		}()
	} else {
		close(ragCh)
	}

	fullEval, toolResults := ExecuteToolPlan(ctx, deps, plan, now)

	// Filter presented fields strictly to relevance so specific/general queries never dump all fields
	focusedEval := fullEval
	focusedEval.Decisions = filterRelevantDecisions(intent, fullEval.Decisions, len(matchedFields))

	// Determine response presentation mode cleanly
	responseMode := "field_focused"
	switch intent {
	case "general_agronomy":
		responseMode = "conversational"
	case "ambiguous_field":
		responseMode = "clarification"
	case "farm_overview":
		responseMode = "farm_overview"
	case "weather_irrigation":
		responseMode = "weather"
	}

	// Build tool traces list
	traces := make([]ToolTrace, 0, len(toolResults)+1)
	for _, tr := range toolResults {
		traces = append(traces, tr.Trace)
	}

	// Extract scoped timeline events if loaded
	timelineEntries := []services.BriefTimelineEntry{}
	if tlRes, ok := toolResults["get_farm_timeline"]; ok {
		if list, ok2 := tlRes.Data.([]services.BriefTimelineEntry); ok2 {
			timelineEntries = filterTimelineForDecisions(list, focusedEval.Decisions, intent)
		}
	}

	// Collect concurrent Hybrid RAG citations
	citations := []services.KnowledgeCitation{}
	claimMode := "deterministic_engine"
	if res, ok := <-ragCh; ok {
		if res.err == nil {
			citations = res.hits
			status := "ok"
			if len(res.hits) == 0 {
				status = "partial"
			}
			traces = append(traces, ToolTrace{
				Name:       "search_agricultural_knowledge",
				DurationMs: res.durMs,
				Status:     status,
				Note:       fmt.Sprintf("hits=%d", len(res.hits)),
			})
		} else {
			traces = append(traces, ToolTrace{
				Name:       "search_agricultural_knowledge",
				DurationMs: res.durMs,
				Status:     "error",
				Note:       res.err.Error(),
			})
		}
	}

	// Collect concurrent verified farmer memory facts
	var memoryFacts []services.FarmerMemoryFact
	if o.ConvSvc != nil && o.Pool != nil {
		if mf, mErr := o.ConvSvc.ListMemoryFacts(ctx, profile.ID, dashboardFieldID); mErr == nil {
			memoryFacts = mf
		}
	}

	// Build concise evidence bundle for LLM
	evidenceJSON := buildEvidenceJSON(profile, fields, focusedEval, fullEval, timelineEntries, toolResults, citations, memoryFacts, convSummaryText, intent, lang)
	systemPrompt := buildSystemPrompt(profile.FullName, lang, intent, evidenceJSON)

	// Include recent conversation turns for natural follow-ups
	messages := []map[string]string{
		{"role": "system", "content": systemPrompt},
	}
	o.mu.Lock()
	turnSlice := append([]TurnRecord(nil), session.Turns...)
	o.mu.Unlock()
	if len(turnSlice) > 4 {
		turnSlice = turnSlice[len(turnSlice)-4:]
	}
	for _, t := range turnSlice {
		messages = append(messages, map[string]string{"role": t.Role, "content": t.Content})
	}
	messages = append(messages, map[string]string{"role": "user", "content": effectiveMsg})

	var replyText, summaryText, providerUsed, modelUsed, poweredBy, fallbackReason string
	fallbackActivated := false
	var action *ActionCard

	if intent == "ambiguous_field" && route.Tier != RouteAgentAction {
		// Direct unambiguous farmer clarification listing their field names without LLM hallucination risk
		providerUsed = "deterministic_agronomic_engine"
		modelUsed = "intent_clarifier"
		poweredBy = "Verdant Agronomic Guide"
		replyText, summaryText = buildAmbiguousFieldReply(lang, fields)
	} else if route.Tier == RouteAgentAction {
		providerUsed = "agent_tool_planner"
		modelUsed = "schema_validated_preview_v1"
		poweredBy = "Verdant Action Planner"
		var previewErrMsg string
		action, previewErrMsg = o.buildAndPersistAgentAction(ctx, profile.ID, persistedConvID, route.AgentTool, effectiveMsg, req.ClientIdempotencyKey, fields, matchedFields, focusedEval)
		if action != nil {
			replyText = fmt.Sprintf("**Action ready for your confirmation:** %s\n\nNo farm data has been modified yet. Review the card below and choose **Confirm** to apply or **Cancel** to discard.", action.Note)
			summaryText = action.Title
		} else {
			replyText = previewErrMsg
			summaryText = "Action clarification needed"
			responseMode = "clarification"
		}
	} else if !route.UseLLM {
		// Stage-1 cost-aware telemetry / deterministic fast path (no external LLM latency)
		providerUsed = "deterministic_agronomic_engine"
		modelUsed = "fao56+telemetry_fast_path"
		poweredBy = "Verdant Agronomic Guide"
		replyText, summaryText = BuildDeterministicResponse(effectiveMsg, lang, intent, focusedEval, fullEval, timelineEntries, toolResults)
		replyText, claimMode = enrichReplyWithCitations(replyText, lang, intent, citations)
	} else {
		llmRes, failures, llmErr := GenerateWithFallback(ctx, o.Cfg, messages)
		if llmErr == nil && llmRes.Content != "" {
			cleaned := sanitizeMarkdownAndLinks(llmRes.Content)
			if ok, reason := validateGrounding(cleaned, fullEval, intent); ok {
				replyText = cleaned
				providerUsed = llmRes.ProviderUsed
				modelUsed = llmRes.ModelName
				if providerUsed == "sarvam_cloud" {
					poweredBy = "Sarvam AI"
				} else {
					poweredBy = "Verdant Local Assistant"
				}
				if hasVerifiedCitation(citations) {
					claimMode = "verified_source"
				} else {
					claimMode = "model_inference"
				}
				summaryText = extractShortSummary(lang, focusedEval, fullEval, intent)
			} else {
				failures = append(failures, "grounding_check: "+reason)
				fallbackActivated = true
				fallbackReason = strings.Join(failures, "; ")
				providerUsed = "deterministic_agronomic_engine"
				modelUsed = "fao56+random_forest_v1"
				poweredBy = "Verdant Agronomic Guide"
				replyText, summaryText = BuildDeterministicResponse(effectiveMsg, lang, intent, focusedEval, fullEval, timelineEntries, toolResults)
				replyText, claimMode = enrichReplyWithCitations(replyText, lang, intent, citations)
			}
		} else {
			fallbackActivated = true
			fallbackReason = strings.Join(failures, "; ")
			providerUsed = "deterministic_agronomic_engine"
			modelUsed = "fao56+random_forest_v1"
			poweredBy = "Verdant Agronomic Guide"
			replyText, summaryText = BuildDeterministicResponse(effectiveMsg, lang, intent, focusedEval, fullEval, timelineEntries, toolResults)
			replyText, claimMode = enrichReplyWithCitations(replyText, lang, intent, citations)
		}
	}
	replyText = sanitizeMarkdownAndLinks(replyText)

	warnings, nextSteps, techNotes, overallConf, overallFresh, weatherAvail, weatherCached := summarizeDiagnostics(lang, intent, focusedEval, fullEval)
	charts := buildRelevantCharts(intent, lang, focusedEval, toolResults)
	if action == nil && intent != "general_agronomy" && intent != "ambiguous_field" {
		if legacyCard := detectGroundedActionCard(effectiveMsg, focusedEval); legacyCard != nil {
			action = o.persistLegacyActionCard(ctx, profile.ID, persistedConvID, legacyCard, req.ClientIdempotencyKey)
		}
	}

	// Update conversation session context cleanly
	o.mu.Lock()
	session.LastIntent = intent
	session.LastQuestion = effectiveMsg
	session.LastAnswerSummary = summaryText
	session.PreferredLanguage = lang
	if len(focusedEval.Decisions) == 1 {
		id := focusedEval.Decisions[0].FieldID
		session.LastFieldID = &id
		session.LastFieldName = focusedEval.Decisions[0].FieldName
	} else if len(focusedEval.Decisions) > 1 && len(matchedFields) > 0 {
		id := focusedEval.Decisions[0].FieldID
		session.LastFieldID = &id
		session.LastFieldName = focusedEval.Decisions[0].FieldName
	}
	session.Turns = append(session.Turns,
		TurnRecord{Role: "user", Content: effectiveMsg, Timestamp: now},
		TurnRecord{Role: "assistant", Content: summaryText, FieldID: session.LastFieldID, FieldName: session.LastFieldName, Timestamp: now},
	)
	if len(session.Turns) > 12 {
		session.Turns = session.Turns[len(session.Turns)-12:]
	}
	session.UpdatedAt = now
	o.mu.Unlock()

	predictedQuestions := buildFollowUpSuggestions(lang, fields, focusedEval, intent)
	if o.KnowledgeSvc != nil && len(citations) > 0 {
		go func(rid, uid string, cits []services.KnowledgeCitation) {
			bgCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			o.KnowledgeSvc.RecordCitations(bgCtx, rid, uid, cits)
		}(reqID, profile.ID, citations)
	}

	var userMsgID, assistantMsgID string
	if o.ConvSvc != nil && persistedConvID != "" {
		activeIDs := make([]int32, 0, len(focusedEval.Decisions))
		for _, d := range focusedEval.Decisions {
			activeIDs = append(activeIDs, int32(d.FieldID))
		}
		var parentPtr, supPtr *string
		if req.ParentMessageID != "" {
			p := req.ParentMessageID
			parentPtr = &p
		}
		if req.SupersedeMessageID != "" {
			s := req.SupersedeMessageID
			supPtr = &s
		}
		structuredPayload := map[string]any{
			"response_schema_version": "v1",
			"summary":                 summaryText,
			"response_mode":           responseMode,
			"fields":                  focusedEval.Decisions,
			"charts":                  charts,
			"warnings":                warnings,
			"next_steps":              nextSteps,
			"technical_notes":         techNotes,
			"action":                  action,
			"predictedQuestions":      predictedQuestions,
			"knowledge_claim_mode":    claimMode,
			"confidence":              overallConf,
		}
		if uID, aID, pErr := o.ConvSvc.AppendTurn(ctx, services.TurnPersistInput{
			ConversationID:       persistedConvID,
			UserID:               profile.ID,
			UserText:             effectiveMsg,
			ClientIdempotencyKey: req.ClientIdempotencyKey,
			AssistantText:        replyText,
			StructuredPayload:    structuredPayload,
			Citations:            citations,
			ToolTraces:           traces,
			Intent:               intent,
			ProviderUsed:         providerUsed,
			ModelName:            modelUsed,
			LastFieldID:          session.LastFieldID,
			LastFieldName:        session.LastFieldName,
			ActiveFieldIDs:       activeIDs,
			IsRegenerated:        req.IsRegenerate,
			ParentMessageID:      parentPtr,
			SupersedeMessageID:   supPtr,
		}); pErr == nil {
			userMsgID = uID
			assistantMsgID = aID
			go func(uid, cid string) {
				bgCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				o.ConvSvc.RefreshSummaryIfNeeded(bgCtx, uid, cid)
			}(profile.ID, persistedConvID)
		}
	}

	totalMs := time.Since(started).Milliseconds()
	if o.AgentSvc != nil {
		var cidPtr, confPtr *string
		if persistedConvID != "" {
			cidPtr = &persistedConvID
		}
		actionType := "read_query"
		targetRes := "farm"
		if action != nil {
			actionType = "propose:" + action.ToolName
			targetRes = action.TargetResource
			if action.ConfirmationID != "" {
				cid := action.ConfirmationID
				confPtr = &cid
			}
		}
		o.AgentSvc.LogAudit(ctx, services.AIAuditEntry{
			UserID:         profile.ID,
			RequestID:      reqID,
			ConversationID: cidPtr,
			RouteTier:      string(route.Tier),
			Intent:         intent,
			ActionType:     actionType,
			TargetResource: targetRes,
			ProviderUsed:   providerUsed,
			ConfirmationID: confPtr,
			Status:         "ok",
			LatencyMs:      int(totalMs),
		})
	}
	log.Printf("[req:%s] ai_orchestrator done route=%s intent=%s mode=%s provider=%s fallback=%v fields=%d tools=%d charts=%d citations=%d dur=%dms",
		reqID, route.Tier, intent, responseMode, providerUsed, fallbackActivated, len(focusedEval.Decisions), len(traces), len(charts), len(citations), totalMs)

	return CopilotResponse{
		RequestID:             reqID,
		SessionID:             session.SessionID,
		ConversationID:        persistedConvID,
		UserMessageID:         userMsgID,
		AssistantMessageID:    assistantMsgID,
		ResponseSchemaVersion: "v1",
		Reply:                 replyText,
		Summary:               summaryText,
		Language:              lang,
		Intent:                intent,
		ResponseMode:          responseMode,
		Fields:                focusedEval.Decisions,
		Charts:                charts,
		Warnings:              warnings,
		NextSteps:             nextSteps,
		TechnicalNotes:        techNotes,
		Timeline:              timelineEntries,
		Citations:             citations,
		KnowledgeClaimMode:    claimMode,
		Confidence:            overallConf,
		Action:                action,
		PredictedQuestions:    predictedQuestions,
		PoweredBy:             poweredBy,
		ToolsUsed:             traces,
		Diagnostics: DiagnosticsMeta{
			RequestID:         reqID,
			RouteTier:         string(route.Tier),
			ProviderUsed:      providerUsed,
			ModelName:         modelUsed,
			FallbackActivated: fallbackActivated,
			FallbackReason:    fallbackReason,
			DataFreshness:     overallFresh,
			WeatherCached:     weatherCached,
			WeatherAvailable:  weatherAvail,
			LatencyMs:         totalMs,
		},
	}
}

func planToolsForQuestion(message string, allUserFields []models.Field, matchedFields []models.Field, evaluateAll bool, lang string, hasDashboardFocus bool) (string, ToolPlan) {
	lower := strings.ToLower(strings.TrimSpace(message))
	plan := ToolPlan{
		TargetFields: matchedFields,
		EvaluateAll:  evaluateAll,
		Language:     lang,
		HistoryDays:  14,
	}

	horizon := 0
	if strings.Contains(lower, "tomorrow") || strings.Contains(lower, "tonight") || strings.Contains(lower, "next 24") ||
		strings.Contains(lower, "24 hour") || strings.Contains(lower, "24h") || strings.Contains(lower, "कल") || strings.Contains(lower, "ನಾಳೆ") {
		horizon = 1
	} else if strings.Contains(lower, "three day") || strings.Contains(lower, "3 day") || strings.Contains(lower, "next 3") || strings.Contains(lower, "week") {
		horizon = 3
	}
	plan.HorizonDays = horizon

	// 1. Conceptual agronomy / greeting: conversational only, never pull private field alerts
	if IsGeneralAgronomyQuery(lower, len(matchedFields), evaluateAll) {
		plan.SkipFarmEval = true
		plan.EvaluateAll = false
		plan.TargetFields = nil
		plan.Tools = []string{}
		return "general_agronomy", plan
	}

	// 2. Ambiguous singular reference ("my field", "this field") with >1 fields & no explicit/session match
	// Never match plural "my fields" or agronomy/pathology reasoning questions (e.g. leaf photo disease/pest checks).
	ambiguousCues := []string{
		"my field", "the field", "this field", "that field", "my plot", "my crop",
		"मेरा खेत", "मेरे खेत को पानी", "ನನ್ನ ಹೊಲ", "ಈ ಹೊಲ",
	}
	asksAmbiguousSingular := false
	if !strings.Contains(lower, "my fields") && !strings.Contains(lower, "leaf photo") && !reasoningPattern.MatchString(lower) {
		for _, cue := range ambiguousCues {
			if strings.Contains(lower, cue) {
				asksAmbiguousSingular = true
				break
			}
		}
	}
	if asksAmbiguousSingular && !evaluateAll && len(matchedFields) == 0 && len(allUserFields) > 1 && !hasDashboardFocus {
		plan.SkipFarmEval = true
		plan.EvaluateAll = false
		plan.Tools = []string{}
		return "ambiguous_field", plan
	}

	tools := map[string]bool{
		"get_farmer_context":            true,
		"get_field_water_status":        true,
		"get_irrigation_recommendation": true,
	}

	intent := "irrigation_need"

	switch {
	case strings.Contains(lower, "over irrigated") || strings.Contains(lower, "over-irrigated") || strings.Contains(lower, "overirrigat") ||
		strings.Contains(lower, "too wet") || strings.Contains(lower, "too much water") || strings.Contains(lower, "excess") ||
		strings.Contains(lower, "waterlog") || strings.Contains(lower, "ज़्यादा पानी") || strings.Contains(lower, "अधिक पानी") || strings.Contains(lower, "ಅತಿ ನೀರು"):
		intent = "over_irrigation"
		tools["get_sensor_health"] = true
		tools["get_irrigation_history"] = true
		if len(matchedFields) == 0 {
			plan.EvaluateAll = true
		}

	case strings.Contains(lower, "driest") || strings.Contains(lower, "most dry") || strings.Contains(lower, "lowest moisture") ||
		strings.Contains(lower, "सबसे सूखा") || strings.Contains(lower, "ಒಣಗಿದ"):
		intent = "driest_field"
		tools["get_latest_sensor_readings"] = true
		plan.EvaluateAll = true

	case len(matchedFields) == 0 && (strings.Contains(lower, "oldest") || strings.Contains(lower, "stale") || strings.Contains(lower, "outdated") ||
		strings.Contains(lower, "unreliable") || strings.Contains(lower, "not changed") || strings.Contains(lower, "पुराना") || strings.Contains(lower, "ಹಳೆಯ")):
		intent = "oldest_or_stale"
		tools["get_sensor_health"] = true
		tools["get_latest_sensor_readings"] = true
		plan.EvaluateAll = true

	case strings.Contains(lower, "changed since yesterday") || strings.Contains(lower, "since yesterday") || strings.Contains(lower, "yesterday") ||
		strings.Contains(lower, "कल से") || strings.Contains(lower, "ನಿನ್ನೆಯಿಂದ"):
		intent = "change_since_yesterday"
		tools["get_sensor_history"] = true
		tools["get_moisture_trend"] = true
		tools["get_irrigation_history"] = true
		if len(matchedFields) == 0 {
			plan.EvaluateAll = true
		}

	case strings.Contains(lower, "how much water") || strings.Contains(lower, "water did i use") ||
		strings.Contains(lower, "consum") || strings.Contains(lower, "water usage") || strings.Contains(lower, "water used") ||
		strings.Contains(lower, "total water") || strings.Contains(lower, "litres used") || strings.Contains(lower, "कितना पानी") || strings.Contains(lower, "ಎಷ್ಟು ನೀರು"):
		intent = "water_usage"
		if strings.Contains(lower, "all time") || strings.Contains(lower, "overall") || strings.Contains(lower, "ever") || strings.Contains(lower, "history") || strings.Contains(lower, "total") {
			plan.HistoryDays = 365
		} else if strings.Contains(lower, "month") || strings.Contains(lower, "30 day") || strings.Contains(lower, "90 day") {
			plan.HistoryDays = 90
		}
		tools["get_recent_water_usage"] = true
		tools["get_irrigation_history"] = true
		if len(matchedFields) == 0 {
			plan.EvaluateAll = true
		}

	case strings.Contains(lower, "last water") || strings.Contains(lower, "last irrigat") ||
		strings.Contains(lower, "when did i water") || strings.Contains(lower, "when was it watered") ||
		strings.Contains(lower, "watering history") || strings.Contains(lower, "irrigation history") ||
		strings.Contains(lower, "पिछली बार पानी") || strings.Contains(lower, "कब पानी दिया") || strings.Contains(lower, "ಕೊನೆಯ ಬಾರಿ ನೀರು"):
		intent = "irrigation_history"
		plan.HistoryDays = 90
		tools["get_irrigation_history"] = true
		tools["get_recent_water_usage"] = true
		if len(matchedFields) == 0 && len(allUserFields) > 1 {
			plan.EvaluateAll = true
		}

	case strings.Contains(lower, "schedule") || strings.Contains(lower, "watering plan") || strings.Contains(lower, "watering run") ||
		strings.Contains(lower, "planned irrigation") || strings.Contains(lower, "सिंचाई समय") || strings.Contains(lower, "ವೇಳಾಪಟ್ಟಿ"):
		intent = "schedule_query"
		tools["get_irrigation_schedule"] = true
		if len(matchedFields) == 0 && len(allUserFields) > 1 {
			plan.EvaluateAll = true
		}

	case strings.Contains(lower, "how is my farm") || strings.Contains(lower, "how's my farm") || strings.Contains(lower, "farm doing") ||
		strings.Contains(lower, "farm status") || strings.Contains(lower, "farm overview") || strings.Contains(lower, "whole farm") ||
		strings.Contains(lower, "मेरा खेत कैसा") || strings.Contains(lower, "खेतों का हाल") || strings.Contains(lower, "ನನ್ನ ತೋಟ ಹೇಗಿದೆ") || strings.Contains(lower, "ಹೊಲಗಳ ಸ್ಥಿತಿ"):
		intent = "farm_overview"
		tools["get_farm_overview"] = true
		plan.EvaluateAll = true

	case strings.Contains(lower, "24h") || strings.Contains(lower, "24 hour") || strings.Contains(lower, "predict") ||
		strings.Contains(lower, "tomorrow moisture") || strings.Contains(lower, "moisture outlook") || strings.Contains(lower, "what will moisture") ||
		strings.Contains(lower, "अगले 24") || strings.Contains(lower, "ಮುಂದಿನ 24"):
		intent = "forecast_24h"
		plan.HorizonDays = 1
		tools["get_field_details"] = true
		tools["get_sensor_history"] = true
		if len(matchedFields) == 0 && len(allUserFields) > 1 {
			plan.EvaluateAll = true
		}

	case strings.Contains(lower, "what crop") || strings.Contains(lower, "which crop") || strings.Contains(lower, "crop is") ||
		strings.Contains(lower, "soil type") || strings.Contains(lower, "which soil") || strings.Contains(lower, "how big") ||
		strings.Contains(lower, "acres") || strings.Contains(lower, "area of") || strings.Contains(lower, "where is") ||
		strings.Contains(lower, "location of") || strings.Contains(lower, "which sensor") || strings.Contains(lower, "sensor id") ||
		strings.Contains(lower, "soil temp") || strings.Contains(lower, "suitable range") || strings.Contains(lower, "ideal moisture") ||
		strings.Contains(lower, "कौन सी फसल") || strings.Contains(lower, "कितने एकड़") || strings.Contains(lower, "ಬೆಳೆ ಯಾವುದು") || strings.Contains(lower, "ಎಷ್ಟು ಎಕರೆ"):
		intent = "field_facts"
		tools["get_field_details"] = true
		tools["get_sensor_health"] = true
		if len(matchedFields) == 0 && len(allUserFields) == 1 {
			plan.TargetFields = allUserFields
		} else if len(matchedFields) == 0 && len(allUserFields) > 1 {
			plan.EvaluateAll = true
		}

	case strings.Contains(lower, "rain") || strings.Contains(lower, "weather") || strings.Contains(lower, "forecast") ||
		strings.Contains(lower, "बरसात") || strings.Contains(lower, "बारिश") || strings.Contains(lower, "ಮಳೆ") || strings.Contains(lower, "ಹವಾಮಾನ") || strings.Contains(lower, "barish"):
		intent = "weather_irrigation"
		tools["get_current_weather"] = true
		tools["get_weather_forecast"] = true
		tools["get_rainfall_forecast"] = true
		if len(matchedFields) == 0 {
			// Only evaluate coordinate-verified fields so rain queries do not dump unlocated sensor cards
			var located []models.Field
			for _, f := range allUserFields {
				if f.Latitude != nil && f.Longitude != nil {
					located = append(located, f)
				}
			}
			if len(located) > 0 {
				plan.TargetFields = located
				if len(located) > 1 {
					plan.EvaluateAll = true
				}
			} else if len(allUserFields) > 0 {
				plan.TargetFields = allUserFields[:1]
			}
		}

	case strings.Contains(lower, "warning") || strings.Contains(lower, "alert") || strings.Contains(lower, "attention") ||
		strings.Contains(lower, "क्यों") || strings.Contains(lower, "ಏಕೆ") || strings.Contains(lower, "ध्यान") || strings.Contains(lower, "ಗಮನ"):
		intent = "field_warning"
		tools["get_sensor_health"] = true
		tools["get_active_agricultural_alerts"] = true
		if len(matchedFields) == 0 {
			plan.EvaluateAll = true
		}

	case strings.Contains(lower, "check first") || strings.Contains(lower, "attention first") || strings.Contains(lower, "priorit") ||
		strings.Contains(lower, "water first") || strings.Contains(lower, "सबसे पहले"):
		intent = "priority_first"
		tools["get_irrigation_priority"] = true
		plan.EvaluateAll = true

	case len(matchedFields) > 1 || strings.Contains(lower, "compare") || strings.Contains(lower, " vs ") ||
		strings.Contains(lower, "तुलना") || strings.Contains(lower, "ಹೋಲಿಕೆ"):
		intent = "compare_fields"
		tools["list_fields"] = true
		tools["compare_fields"] = true
		if len(matchedFields) <= 1 {
			plan.EvaluateAll = true
		}

	case strings.Contains(lower, "why is") || strings.Contains(lower, "postpone") || strings.Contains(lower, "tomorrow") || strings.Contains(lower, "show me") || (len(matchedFields) == 1 && !plan.EvaluateAll):
		intent = "field_lookup"
		tools["get_field_details"] = true
		tools["get_sensor_history"] = true
		if len(matchedFields) == 0 && len(allUserFields) == 1 {
			plan.TargetFields = allUserFields
		} else if len(matchedFields) == 0 && len(allUserFields) > 1 {
			plan.EvaluateAll = true
		}

	case strings.Contains(lower, "which field") || strings.Contains(lower, "which plot") || strings.Contains(lower, "should i water") ||
		strings.Contains(lower, "needs water") || strings.Contains(lower, "need water") || strings.Contains(lower, "needs irrigation") ||
		strings.Contains(lower, "सिंचाई") || strings.Contains(lower, "ನೀರಾವರಿ"):
		intent = "irrigation_need"
		tools["get_irrigation_priority"] = true
		tools["compare_irrigation_requirements"] = true
		if len(matchedFields) == 0 {
			plan.EvaluateAll = true
		}

	default:
		if len(matchedFields) == 0 && len(allUserFields) == 1 {
			plan.TargetFields = allUserFields
			plan.EvaluateAll = false
		} else if len(matchedFields) == 0 && len(allUserFields) > 1 {
			plan.EvaluateAll = true
		}
	}

	if intent == "change_since_yesterday" || intent == "irrigation_history" || intent == "farm_overview" ||
		intent == "field_warning" || intent == "priority_first" || intent == "irrigation_need" || intent == "field_lookup" {
		tools["get_farm_timeline"] = true
	}

	if strings.Contains(lower, "schedule") {
		tools["get_irrigation_schedule"] = true
	}

	plan.Tools = make([]string, 0, len(tools))
	for k := range tools {
		plan.Tools = append(plan.Tools, k)
	}
	return intent, plan
}

func filterRelevantDecisions(intent string, decisions []services.FieldDecision, matchedCount int) []services.FieldDecision {
	if intent == "general_agronomy" || intent == "ambiguous_field" {
		return []services.FieldDecision{}
	}
	if len(decisions) <= 1 || matchedCount == 1 || (matchedCount > 1 && intent != "water_usage" && intent != "driest_field" && intent != "over_irrigation") {
		return decisions
	}
	switch intent {
	case "over_irrigation":
		var wet []services.FieldDecision
		var highest *services.FieldDecision
		for i := range decisions {
			d := decisions[i]
			if d.CurrentMoisture != nil {
				if highest == nil || *d.CurrentMoisture > *highest.CurrentMoisture {
					copyD := d
					highest = &copyD
				}
				if *d.CurrentMoisture > d.ThresholdHigh {
					wet = append(wet, d)
				}
			}
		}
		if len(wet) > 0 {
			return wet
		}
		if highest != nil {
			return []services.FieldDecision{*highest}
		}
		return decisions[:1]

	case "driest_field":
		var driest []services.FieldDecision
		for _, d := range decisions {
			if d.CurrentMoisture != nil {
				driest = append(driest, d)
			}
		}
		if len(driest) == 0 {
			return decisions[:1]
		}
		for i := 0; i < len(driest); i++ {
			for j := i + 1; j < len(driest); j++ {
				if *driest[j].CurrentMoisture < *driest[i].CurrentMoisture {
					driest[i], driest[j] = driest[j], driest[i]
				}
			}
		}
		return driest[:1]

	case "oldest_or_stale":
		var withAge []services.FieldDecision
		var missing []services.FieldDecision
		for _, d := range decisions {
			if d.ReadingAgeHours != nil && (d.DataFreshness == "stale" || d.DataFreshness == "delayed" || d.DataFreshness == "aging") {
				withAge = append(withAge, d)
			} else if d.DataFreshness == "missing" || d.CurrentMoisture == nil {
				missing = append(missing, d)
			}
		}
		for i := 0; i < len(withAge); i++ {
			for j := i + 1; j < len(withAge); j++ {
				if *withAge[j].ReadingAgeHours > *withAge[i].ReadingAgeHours {
					withAge[i], withAge[j] = withAge[j], withAge[i]
				}
			}
		}
		combined := append(withAge, missing...)
		if len(combined) > 0 {
			if len(combined) > 3 {
				return combined[:3]
			}
			return combined
		}
		return decisions[:1]

	case "weather_irrigation":
		var located []services.FieldDecision
		for _, d := range decisions {
			if d.HasCoordinates || d.WeatherAvailable {
				located = append(located, d)
			}
		}
		if len(located) > 2 {
			return located[:2]
		}
		if len(located) > 0 {
			return located
		}
		return decisions[:1]

	case "water_usage":
		var withUsage []services.FieldDecision
		for _, d := range decisions {
			if d.WaterUsed7dLitres > 0 || d.IrrigationEvents7d > 0 {
				withUsage = append(withUsage, d)
			}
		}
		if len(withUsage) > 0 {
			if len(withUsage) > 3 {
				return withUsage[:3]
			}
			return withUsage
		}
		return []services.FieldDecision{}

	case "field_warning", "priority_first":
		var needing []services.FieldDecision
		for _, d := range decisions {
			if d.StatusCode != services.StatusNoWateringNeeded {
				needing = append(needing, d)
			}
		}
		if len(needing) > 3 {
			return needing[:3]
		}
		if len(needing) > 0 {
			return needing
		}
		return decisions[:1]

	case "farm_overview":
		var top []services.FieldDecision
		for _, d := range decisions {
			if d.StatusCode == services.StatusIrrigationRecommended || d.Forecast24hRainMM != nil && *d.Forecast24hRainMM >= 5 {
				top = append(top, d)
			}
		}
		if len(top) == 0 {
			for _, d := range decisions {
				if d.StatusCode != services.StatusNoWateringNeeded {
					top = append(top, d)
				}
			}
		}
		if len(top) > 3 {
			return top[:3]
		}
		if len(top) > 0 {
			return top
		}
		if len(decisions) > 2 {
			return decisions[:2]
		}
		return decisions

	case "irrigation_need":
		var urgent []services.FieldDecision
		for _, d := range decisions {
			if d.StatusCode == services.StatusIrrigationRecommended || d.StatusCode == services.StatusCheckBeforeWatering {
				urgent = append(urgent, d)
			}
		}
		if len(urgent) > 0 {
			if len(urgent) > 3 {
				return urgent[:3]
			}
			return urgent
		}
		if len(decisions) > 2 {
			return decisions[:2]
		}
		return decisions

	case "compare_fields":
		if len(decisions) > 6 {
			return decisions[:6]
		}
		return decisions

	default:
		if len(decisions) > 2 {
			return decisions[:2]
		}
		return decisions
	}
}

func filterTimelineForDecisions(entries []services.BriefTimelineEntry, focused []services.FieldDecision, intent string) []services.BriefTimelineEntry {
	if intent == "general_agronomy" || intent == "ambiguous_field" {
		return nil
	}
	allowField := map[int]bool{}
	for _, d := range focused {
		allowField[d.FieldID] = true
	}
	out := make([]services.BriefTimelineEntry, 0, len(entries))
	for _, e := range entries {
		if len(allowField) > 0 && e.FieldID != nil && !allowField[*e.FieldID] && intent != "farm_overview" {
			continue
		}
		out = append(out, e)
		if len(out) >= 6 {
			break
		}
	}
	return out
}

func timelineEventNature(eventType string) string {
	switch eventType {
	case "soil_reading_received":
		return "measured_observation"
	case "irrigation_completed", "irrigation_logged", "schedule_skipped":
		return "recorded_farmer_action"
	case "weather_rain_change":
		return "upcoming_forecast_not_observed"
	case "reading_stale", "sensor_unavailable":
		return "active_data_caution"
	default:
		return "farm_event"
	}
}

func buildEvidenceJSON(profile *models.Profile, allFields []models.Field, focusedEval, fullEval services.FarmEvaluation, timeline []services.BriefTimelineEntry, toolResults map[string]ToolResult, citations []services.KnowledgeCitation, memoryFacts []services.FarmerMemoryFact, convSummary string, intent, lang string) string {
	kbFacts := make([]map[string]any, 0, len(citations))
	for _, c := range citations {
		kbFacts = append(kbFacts, map[string]any{
			"source_org":     c.SourceOrg,
			"title":          c.Title,
			"url":            c.URL,
			"crop":           c.Crop,
			"region":         c.Region,
			"grounding_type": c.GroundingType,
			"excerpt":        c.Excerpt,
		})
	}
	memItems := make([]map[string]any, 0, len(memoryFacts))
	for _, m := range memoryFacts {
		memItems = append(memItems, map[string]any{
			"fact_key":   m.FactKey,
			"fact_label": m.FactLabel,
			"fact_value": json.RawMessage(m.FactValue),
			"provenance": m.Provenance,
			"field_id":   m.FieldID,
		})
	}
	if intent == "general_agronomy" {
		payload := map[string]any{
			"farmer_name":                     profile.FullName,
			"intent":                          intent,
			"verified_agricultural_knowledge": kbFacts,
			"verified_farmer_memory":          memItems,
			"conversation_summary":            convSummary,
			"note":                            "General agricultural question — use verified_agricultural_knowledge and cite its source_org when present without inventing external URLs or exposing private farm records.",
		}
		b, _ := json.Marshal(payload)
		return string(b)
	}

	compactDecisions := make([]map[string]any, 0, len(focusedEval.Decisions))
	for _, d := range focusedEval.Decisions {
		compactDecisions = append(compactDecisions, map[string]any{
			"field_name":                  d.FieldName,
			"crop":                        d.CropType,
			"soil":                        d.SoilType,
			"area_acres":                  d.AreaAcres,
			"location":                    d.Location,
			"growth_stage":                d.GrowthStage,
			"sensors":                     d.SensorIdentifiers,
			"sensor_health_note":          d.SensorHealthNote,
			"soil_temperature_c":          d.SoilTemperatureC,
			"last_reading_at":             d.LastReadingAt,
			"status":                      d.StatusLabel,
			"plain_summary":               d.PlainSummary,
			"next_step":                   d.ActionPrompt,
			"water_in_soil_pct":           d.CurrentMoisture,
			"suitable_band_pct":           fmt.Sprintf("%.0f%% to %.0f%%", d.ThresholdLow, d.ThresholdHigh),
			"threshold_crop_verified":     d.ThresholdCropBand,
			"threshold_soil_adjusted":     d.ThresholdSoilAdjusted,
			"threshold_note":              d.ThresholdNote,
			"reading_freshness":           d.DataQualityLabel,
			"is_reading_reliable":         d.ReliableForDecision,
			"last_irrigation_at":          d.LastIrrigationAt,
			"hours_since_last_irrigation": d.HoursSinceIrrigation,
			"estimated_next_24h_pct":      d.PredictedMoisture24h,
			"forecast_24h_is_estimate":    true,
			"over_irrigation_assessment":  d.OverIrrigationAssessment,
			"has_location":                d.HasCoordinates,
			"weather_source":              d.WeatherSourceLabel,
			"temperature_c":               d.TemperatureC,
			"expected_24h_rain_mm":        d.Forecast24hRainMM,
			"rain_chance_pct":             d.Forecast24hRainProb,
			"water_needed_litres":         d.FAO56GrossLitres,
			"water_used_last_7d_litres":   d.WaterUsed7dLitres,
		})
	}

	timelineFacts := make([]map[string]any, 0, len(timeline))
	for _, t := range timeline {
		timelineFacts = append(timelineFacts, map[string]any{
			"field_name":   t.FieldName,
			"event_nature": timelineEventNature(t.EventType),
			"title":        t.Title,
			"detail":       t.Description,
			"time":         t.TimeLabel,
			"status":       t.Status,
		})
	}

	unlocatedCount := 0
	for _, f := range allFields {
		if f.Latitude == nil || f.Longitude == nil {
			unlocatedCount++
		}
	}

	payload := map[string]any{
		"farmer_name":                 profile.FullName,
		"intent":                      intent,
		"total_fields_on_farm":        len(allFields),
		"fields_without_coordinates":  unlocatedCount,
		"water_used_last_7d_litres":   fullEval.WaterUsedThisWeekL,
		"farm_status_counts": map[string]int{
			"irrigation_recommended":   fullEval.IrrigationRecommendedCount,
			"check_before_watering":    fullEval.CheckBeforeWateringCount,
			"no_watering_needed_now":   fullEval.NoWateringNeededCount,
			"possible_excess_moisture": fullEval.PossibleExcessCount,
			"measurement_needed":       fullEval.MeasurementNeededCount,
			"sensor_needs_attention":   fullEval.SensorNeedsAttentionCount,
		},
		"relevant_fields":                 compactDecisions,
		"timeline_history":                timelineFacts,
		"scheduled_watering":              toolResults["get_irrigation_schedule"].Data,
		"water_usage_summary":             toolResults["get_recent_water_usage"].Data,
		"verified_agricultural_knowledge": kbFacts,
		"verified_farmer_memory":          memItems,
		"conversation_summary":            convSummary,
		"farmer_profile_context": map[string]any{
			"water_source":               profile.WaterSource,
			"farming_practice":           profile.FarmingPractice,
			"daily_water_budget_litres":  profile.DailyWaterBudgetLitres,
			"location_label":             profile.LocationLabel,
		},
	}
	b, _ := json.Marshal(payload)
	return string(b)
}

func buildSystemPrompt(farmerName, lang, intent, evidenceJSON string) string {
	langName := "English"
	if lang == "hi" {
		langName = "Hindi (हिन्दी) only, in simple everyday farmer language"
	} else if lang == "kn" {
		langName = "Kannada (ಕನ್ನಡ) only, in simple everyday farmer language"
	} else if lang == "ta" {
		langName = "Tamil (தமிழ்) only, in simple everyday farmer language"
	}

	return fmt.Sprintf(`You are Verdant, a calm, plain-speaking farming companion assisting %s.

FARM FACTS:
%s

HOW TO ANSWER:
1. Answer the exact question (%s) first in 1–2 short, plain sentences covering What happened and Why it matters. If only 1 field was asked about, talk ONLY about that field—never dump other fields.
2. Give ONE practical Next step right after the summary.
3. Add at most 2–3 short supporting facts from relevant_fields or timeline_history. If watered recently and a fresh reading is in range, acknowledge that watering history.
4. NEVER use unexplained technical terms like ET0, FAO-56, Random Forest, depletion, or trigger band unless asked how calculations work. Always refer to the 24h prediction as an "estimate" (never a measured fact), and strictly distinguish upcoming forecasts ("upcoming_forecast_not_observed") from past observed events.
5. NEVER invent soil moisture numbers, rainfall amounts, or irrigation volumes. If a reading is old/missing or coordinates are missing, say so plainly and recommend checking soil or adding location.
6. NEVER include raw JSON keys, localhost URLs, or emojis.
7. Reply naturally in %s.`, farmerName, evidenceJSON, intent, langName)
}

var localhostLinkRe = regexp.MustCompile(`https?://(?:localhost|127\.0\.0\.1)(?::\d+)?(/[a-zA-Z0-9_/\-?=&#.]*)?`)

func sanitizeMarkdownAndLinks(text string) string {
	cleaned := localhostLinkRe.ReplaceAllStringFunc(text, func(m string) string {
		subs := localhostLinkRe.FindStringSubmatch(m)
		if len(subs) > 1 && subs[1] != "" {
			return subs[1]
		}
		return "/fields"
	})
	cleaned = strings.TrimSpace(cleaned)
	// Close unclosed ** bold pairs cleanly
	if strings.Count(cleaned, "**")%2 == 1 {
		cleaned += "**"
	}
	return cleaned
}

// validateGrounding catches obvious LLM hallucinations, raw JSON key leaks, or contradictions against backend verdicts.
func validateGrounding(reply string, eval services.FarmEvaluation, intent string) (bool, string) {
	lower := strings.ToLower(reply)
	if strings.Contains(lower, "insufficient moisture") {
		return false, "confused old reading with dry soil"
	}
	leakedKeys := []string{
		"current_moisture_pct", "water_in_soil_pct", "is_reading_reliable",
		"sensor_data_freshness", "fao56_gross_litres", "request_id", "localhost",
	}
	for _, k := range leakedKeys {
		if strings.Contains(lower, k) {
			return false, "leaked internal identifier: " + k
		}
	}
	// Guard against dumping all 6 fields on single-topic questions
	if intent == "over_irrigation" || intent == "driest_field" || intent == "field_lookup" {
		mentionedCount := 0
		for _, d := range eval.Decisions {
			if strings.Contains(lower, strings.ToLower(d.FieldName)) {
				mentionedCount++
			}
		}
		if len(eval.Decisions) > 3 && mentionedCount >= len(eval.Decisions)-1 {
			return false, "dumped too many irrelevant fields for targeted intent"
		}
	}
	// Never claim confirmed over-irrigation when all high readings are stale
	if intent == "over_irrigation" && (strings.Contains(lower, "is over-irrigated") || strings.Contains(lower, "has been over-irrigated")) {
		for _, d := range eval.Decisions {
			if d.CurrentMoisture != nil && *d.CurrentMoisture > d.ThresholdHigh && !d.ReliableForDecision {
				return false, "claimed confirmed over-irrigation on stale data"
			}
		}
	}
	pctRE := regexp.MustCompile(`(\d+(?:\.\d+)?)\s*%`)

	// Never recommend immediate watering or fabricate moisture numbers for stale/missing fields
	for _, d := range eval.Decisions {
		fn := strings.ToLower(d.FieldName)
		idx := strings.Index(lower, fn)
		if idx == -1 {
			continue
		}
		window := lower[idx:]
		if len(window) > 200 {
			window = window[:200]
		}
		if d.CurrentMoisture == nil && d.PredictedMoisture24h == nil {
			for _, m := range pctRE.FindAllStringSubmatch(window, -1) {
				if val, err := strconv.ParseFloat(m[1], 64); err == nil {
					if math.Abs(val-d.ThresholdLow) > 0.5 && math.Abs(val-d.ThresholdHigh) > 0.5 {
						return false, "fabricated moisture figure for unmeasured field: " + d.FieldName
					}
				}
			}
		}
		if !d.ReliableForDecision && d.StatusCode != services.StatusIrrigationRecommended {
			if (strings.Contains(window, "water today") ||
				strings.Contains(window, "needs irrigation") ||
				strings.Contains(window, "irrigation needed") ||
				strings.Contains(window, "को पानी चाहिए") ||
				strings.Contains(window, "ನೀರು ಬೇಕು")) &&
				!strings.Contains(window, "before watering") &&
				!strings.Contains(window, "do not water") &&
				!strings.Contains(window, "does not need") &&
				!strings.Contains(window, "cannot confirm") {
				return false, "claimed unconfirmed field needs immediate watering: " + d.FieldName
			}
		}
	}
	return true, ""
}

func localizeWarningHI(w string, d services.FieldDecision) string {
	low := strings.ToLower(w)
	switch {
	case strings.Contains(low, "no soil") || strings.Contains(low, "zero"):
		return "अभी तक कोई मिट्टी नमी माप दर्ज नहीं है"
	case strings.Contains(low, "old") || strings.Contains(low, "stale") || strings.Contains(low, "hours") || strings.Contains(low, "days"):
		return "पिछला मिट्टी माप पुराना है — पानी देने से पहले ताज़ा जाँच करें"
	case strings.Contains(low, "sensor"):
		return "सेंसर से हाल का ताज़ा माप नहीं मिला है"
	case strings.Contains(low, "coordinate") || strings.Contains(low, "location"):
		return "स्थानीय मौसम पाने के लिए खेत का स्थान जोड़ें"
	default:
		return "पानी देने से पहले खेत की मिट्टी जाँचें"
	}
}

func localizeWarningKN(w string, d services.FieldDecision) string {
	low := strings.ToLower(w)
	switch {
	case strings.Contains(low, "no soil") || strings.Contains(low, "zero"):
		return "ಇನ್ನೂ ಮಣ್ಣಿನ ತೇವಾಂಶ ಅಳತೆ ದಾಖಲಾಗಿಲ್ಲ"
	case strings.Contains(low, "old") || strings.Contains(low, "stale") || strings.Contains(low, "hours") || strings.Contains(low, "days"):
		return "ಕೊನೆಯ ಅಳತೆ ಹಳೆಯದಾಗಿದೆ — ನೀರು ಹಾಕುವ ಮೊದಲು ತಾಜಾ ಪರಿಶೀಲನೆ ಮಾಡಿ"
	case strings.Contains(low, "sensor"):
		return "ಸೆನ್ಸರ್‌ನಿಂದ ಇತ್ತೀಚಿನ ಅಳತೆ ಬಂದಿಲ್ಲ"
	case strings.Contains(low, "coordinate") || strings.Contains(low, "location"):
		return "ಸ್ಥಳೀಯ ಮಳೆ ಮಾಹಿತಿಗೆ ಹೊಲದ ಸ್ಥಳ ಸೇರಿಸಿ"
	default:
		return "ನೀರು ಹಾಕುವ ಮೊದಲು ಹೊಲದ ಮಣ್ಣು ಪರಿಶೀಲಿಸಿ"
	}
}

func localizeWarningTA(w string, d services.FieldDecision) string {
	low := strings.ToLower(w)
	switch {
	case strings.Contains(low, "no soil") || strings.Contains(low, "zero"):
		return "இதுவரை மண் ஈரப்பத அளவீடு பதிவு செய்யப்படவில்லை"
	case strings.Contains(low, "old") || strings.Contains(low, "stale") || strings.Contains(low, "hours") || strings.Contains(low, "days"):
		return "கடைசி மண் அளவீடு பழையது — நீர் பாய்ச்சும் முன் புதிய அளவீடு எடுக்கவும்"
	case strings.Contains(low, "sensor"):
		return "சென்சாரிலிருந்து சமீபத்திய அளவீடு கிடைக்கவில்லை"
	case strings.Contains(low, "coordinate") || strings.Contains(low, "location"):
		return "உள்ளூர் மழை முன்னறிவிப்புக்கு வயல் இருப்பிடத்தைச் சேர்க்கவும்"
	default:
		return "நீர் பாய்ச்சும் முன் வயல் மண்ணை சரிபார்க்கவும்"
	}
}

func summarizeDiagnostics(lang, intent string, focusedEval, fullEval services.FarmEvaluation) (warnings []string, nextSteps []string, techNotes []string, confidence, freshness string, weatherAvail, weatherCached bool) {
	warnings = []string{}
	nextSteps = []string{}
	techNotes = []string{}
	wSeen := map[string]bool{}
	nSeen := map[string]bool{}
	confidence = "high"
	freshness = "fresh"

	if intent == "general_agronomy" || intent == "ambiguous_field" {
		return warnings, nextSteps, techNotes, "high", "fresh", false, false
	}

	addWarn := func(msg string) {
		if msg != "" && !wSeen[msg] {
			wSeen[msg] = true
			warnings = append(warnings, msg)
		}
	}

	for _, d := range focusedEval.Decisions {
		if d.WeatherAvailable {
			weatherAvail = true
		}
		if d.WeatherCached {
			weatherCached = true
		}
		if d.DataFreshness == "missing" || (d.DataFreshness == "stale" && freshness != "missing") {
			freshness = d.DataFreshness
		} else if d.DataFreshness == "delayed" && freshness == "fresh" {
			freshness = "delayed"
		}
		if d.Confidence == "low" {
			confidence = "low"
		} else if d.Confidence == "medium" && confidence == "high" {
			confidence = "medium"
		}

		// Keep warnings strictly scoped to the user's question intent
		switch intent {
		case "weather_irrigation":
			if !d.HasCoordinates {
				switch lang {
				case "hi":
					addWarn(fmt.Sprintf("%s: स्थान दर्ज न होने से सटीक मौसम उपलब्ध नहीं है", d.FieldName))
				case "kn":
					addWarn(fmt.Sprintf("%s: ಸ್ಥಳದ ವಿವರ ಇಲ್ಲದ ಕಾರಣ ಸ್ಥಳೀಯ ಮಳೆ ನಿಖರವಾಗಿ ಲಭ್ಯವಿಲ್ಲ", d.FieldName))
				case "ta":
					addWarn(fmt.Sprintf("%s: இருப்பிடம் சேர்க்காததால் உள்ளூர் மழை முன்னறிவிப்பு இல்லை", d.FieldName))
				default:
					addWarn(fmt.Sprintf("%s: Add field coordinates for local rain forecast", d.FieldName))
				}
			}
		case "water_usage":
			if d.UnmeasuredEvents7d > 0 {
				switch lang {
				case "hi":
					addWarn(fmt.Sprintf("%s: %d सिंचाई बिना लीटर माप के दर्ज हैं", d.FieldName, d.UnmeasuredEvents7d))
				case "kn":
					addWarn(fmt.Sprintf("%s: %d ನೀರಾವರಿ ದಾಖಲೆಗಳಲ್ಲಿ ಲೀಟರ್ ಪ್ರಮಾಣ ಇಲ್ಲ", d.FieldName, d.UnmeasuredEvents7d))
				case "ta":
					addWarn(fmt.Sprintf("%s: %d நீர்ப்பாசன பதிவுகளில் லிட்டர் அளவு இல்லை", d.FieldName, d.UnmeasuredEvents7d))
				default:
					addWarn(fmt.Sprintf("%s: %d unmeasured watering event(s) omitted from volume totals", d.FieldName, d.UnmeasuredEvents7d))
				}
			}
		default:
			// Show up to 2 direct, localized safety warnings per focused scope
			for _, w := range d.MissingOrStaleWarnings {
				if len(warnings) >= 2 {
					break
				}
				localized := w
				if lang == "hi" {
					localized = localizeWarningHI(w, d)
				} else if lang == "kn" {
					localized = localizeWarningKN(w, d)
				} else if lang == "ta" {
					localized = localizeWarningTA(w, d)
				}
				addWarn(fmt.Sprintf("%s: %s", d.FieldName, localized))
			}
		}

		for _, s := range d.NextSteps {
			if !nSeen[s] && len(nextSteps) < 2 {
				nSeen[s] = true
				nextSteps = append(nextSteps, s)
			}
		}

		// Keep technical agronomy / model metadata tucked inside TechnicalNotes (hidden by default UI)
		if d.FAO56GrossLitres != nil && d.ReliableForDecision {
			techNotes = append(techNotes, fmt.Sprintf("%s water balance est.: %.0f L (suitable band %.0f–%.0f%%)", d.FieldName, *d.FAO56GrossLitres, d.ThresholdLow, d.ThresholdHigh))
		} else if d.ThresholdNote != "" {
			techNotes = append(techNotes, fmt.Sprintf("%s (%s on %s): %s (%.0f–%.0f%%)", d.FieldName, d.CropType, d.SoilType, d.ThresholdNote, d.ThresholdLow, d.ThresholdHigh))
		}
		if d.PredictedMoisture24h != nil {
			oodNote := ""
			if d.ModelOutOfDistribution {
				oodNote = " · out-of-range flagged"
			}
			techNotes = append(techNotes, fmt.Sprintf("%s 24h model estimate: %.1f%%%s", d.FieldName, *d.PredictedMoisture24h, oodNote))
		}
	}
	if len(focusedEval.Decisions) == 0 {
		confidence = "low"
		freshness = "missing"
	}
	return warnings, nextSteps, techNotes, confidence, freshness, weatherAvail, weatherCached
}

func buildRelevantCharts(intent, lang string, eval services.FarmEvaluation, toolResults map[string]ToolResult) []ChartSpec {
	charts := []ChartSpec{}
	if len(eval.Decisions) == 0 || intent == "general_agronomy" || intent == "ambiguous_field" || intent == "farm_overview" {
		return charts
	}

	// 1. Water Consumption by Field (when asking about water usage)
	if intent == "water_usage" {
		labels := []string{}
		vals := []*float64{}
		for _, d := range eval.Decisions {
			if d.WaterUsed7dLitres > 0 {
				labels = append(labels, d.FieldName)
				v := d.WaterUsed7dLitres
				vals = append(vals, &v)
			}
		}
		if len(labels) > 0 {
			title, sub, ser := "Measured Water Used (Last 7 Days)", "Actual logged deliveries only", "Delivered (L)"
			if lang == "hi" {
				title, sub, ser = "पिछले 7 दिनों में मापा गया पानी", "केवल दर्ज की गई मात्रा", "दिया गया पानी (L)"
			} else if lang == "kn" {
				title, sub, ser = "ಕಳೆದ 7 ದಿನಗಳಲ್ಲಿ ಬಳಸಿದ ನೀರು", "ದಾಖಲಾದ ಪ್ರಮಾಣ ಮಾತ್ರ", "ನೀಡಿದ ನೀರು (L)"
			} else if lang == "ta" {
				title, sub, ser = "கடந்த 7 நாட்களில் அளவிடப்பட்ட நீர்", "பதிவான அளவீடுகள் மட்டும்", "பாய்ச்சிய நீர் (L)"
			}
			charts = append(charts, ChartSpec{
				ID:          "water_consumption_7d",
				Title:       title,
				Subtitle:    sub,
				Kind:        "water_consumption",
				XAxisLabels: labels,
				YAxisUnit:   " L",
				Series: []ChartSeries{
					{Name: ser, Type: "bar", Unit: " L", Values: vals},
				},
			})
		}
		return charts
	}

	top := eval.Decisions[0]

	// 2. Rainfall Forecast when weather/rain was specifically asked
	if intent == "weather_irrigation" && len(top.ForecastDays) > 0 {
		labels := []string{}
		rainMM := []*float64{}
		for _, day := range top.ForecastDays {
			labels = append(labels, day.Date)
			r := day.ExpectedRainfallMM
			rainMM = append(rainMM, &r)
		}
		title := fmt.Sprintf("%s — 5-Day Expected Rain", top.FieldName)
		sub := "Forecast for your field location (not yet observed)"
		ser := "Expected rain"
		if lang == "hi" {
			title = fmt.Sprintf("%s — 5 दिनों का बारिश अनुमान", top.FieldName)
			sub = "खेत के स्थान के लिए मौसम अनुमान"
			ser = "अनुमानित बारिश"
		} else if lang == "kn" {
			title = fmt.Sprintf("%s — 5 ದಿನಗಳ ಮಳೆ ನಿರೀಕ್ಷೆ", top.FieldName)
			sub = "ಹೊಲದ ಸ್ಥಳದ ಹವಾಮಾನ ಮುನ್ಸೂಚನೆ"
			ser = "ನಿರೀಕ್ಷಿತ ಮಳೆ"
		} else if lang == "ta" {
			title = fmt.Sprintf("%s — 5 நாள் மழை முன்னறிவிப்பு", top.FieldName)
			sub = "உங்கள் வயல் இருப்பிடத்திற்கான முன்னறிவிப்பு"
			ser = "எதிர்வரும் மழை"
		}
		charts = append(charts, ChartSpec{
			ID:          "rainfall_forecast",
			Title:       title,
			Subtitle:    sub,
			Kind:        "rainfall_vs_need",
			XAxisLabels: labels,
			YAxisUnit:   " mm",
			Series: []ChartSeries{
				{Name: ser, Type: "bar", Unit: " mm", Values: rainMM},
			},
		})
		return charts
	}

	// 3. Multi-field moisture comparison ONLY when comparing multiple fields
	if (intent == "priority_first" || intent == "compare_fields" || (intent == "irrigation_need" && len(eval.Decisions) > 1)) && len(eval.Decisions) > 1 {
		labels := []string{}
		curVals := []*float64{}
		predVals := []*float64{}
		for _, d := range eval.Decisions {
			if d.CurrentMoisture == nil && d.PredictedMoisture24h == nil {
				continue
			}
			labels = append(labels, d.FieldName)
			curVals = append(curVals, d.CurrentMoisture)
			predVals = append(predVals, d.PredictedMoisture24h)
		}
		if len(labels) > 0 {
			title, sub, s1, s2 := "Field Soil Water vs Next-Day Estimate", "Measured readings compared with 24h estimate", "Measured", "24h estimate"
			if lang == "hi" {
				title, sub, s1, s2 = "खेतों में मिट्टी का पानी व कल का अनुमान", "ताज़ा या पिछला माप और 24 घंटे का अनुमान", "मापा गया पानी", "24 घंटे का अनुमान"
			} else if lang == "kn" {
				title, sub, s1, s2 = "ಹೊಲಗಳ ಮಣ್ಣಿನ ನೀರು ಮತ್ತು ನಾಳಿನ ಅಂದಾಜು", "ದಾಖಲಾದ ಅಳತೆ ಮತ್ತು 24 ಗಂಟೆಯ ಅಂದಾಜು", "ಅಳೆದ ತೇವಾಂಶ", "24 ಗಂಟೆಯ ಅಂದಾಜು"
			} else if lang == "ta" {
				title, sub, s1, s2 = "வயல் மண் ஈரப்பதம் vs நாளைய கணிப்பு", "அளவிடப்பட்ட ஈரப்பதம் மற்றும் 24மணி நேர கணிப்பு", "அளவிடப்பட்டது", "24மணி கணிப்பு"
			}
			charts = append(charts, ChartSpec{
				ID:          "field_moisture_comparison",
				Title:       title,
				Subtitle:    sub,
				Kind:        "irrigation_priority",
				XAxisLabels: labels,
				YAxisUnit:   "%",
				Series: []ChartSeries{
					{Name: s1, Type: "bar", Unit: "%", Values: curVals},
					{Name: s2, Type: "bar", Unit: "%", Values: predVals},
				},
			})
		}
		return charts
	}

	// 4. Single-field Moisture History + 24h Estimate (for field lookup / change / warning / single irrigation need)
	if len(top.RecentReadings) >= 2 && (intent == "field_lookup" || intent == "change_since_yesterday" || intent == "field_warning" || intent == "irrigation_need" || intent == "over_irrigation" || intent == "driest_field" || intent == "oldest_or_stale") {
		n := len(top.RecentReadings)
		start := 0
		if n > 14 {
			start = n - 14
		}
		slice := top.RecentReadings[start:]
		labels := make([]string, 0, len(slice)+1)
		obs := make([]*float64, 0, len(slice)+1)
		pred := make([]*float64, 0, len(slice)+1)
		for _, r := range slice {
			tsLabel := r.RecordedAt
			if parsed, err := time.Parse(time.RFC3339Nano, r.RecordedAt); err == nil {
				tsLabel = parsed.Local().Format("02 Jan 15:04")
			}
			labels = append(labels, tsLabel)
			v := r.Moisture
			obs = append(obs, &v)
			pred = append(pred, nil)
		}
		if top.PredictedMoisture24h != nil {
			estLabel := "+24h estimate"
			if lang == "hi" {
				estLabel = "कल का अनुमान"
			} else if lang == "kn" {
				estLabel = "ನಾಳಿನ ಅಂದಾಜು"
			} else if lang == "ta" {
				estLabel = "நாளைய கணிப்பு"
			}
			labels = append(labels, estLabel)
			obs = append(obs, nil)
			if len(pred) > 0 && top.CurrentMoisture != nil {
				cVal := *top.CurrentMoisture
				pred[len(pred)-1] = &cVal
			}
			pVal := *top.PredictedMoisture24h
			pred = append(pred, &pVal)
		}
		low := top.ThresholdLow
		high := top.ThresholdHigh
		freshLabel := top.DataQualityLabel
		if freshLabel == "" {
			freshLabel = top.DataFreshness
		}
		title := fmt.Sprintf("%s — Soil Water History", top.FieldName)
		sub := fmt.Sprintf("Suitable range for %s: %.0f%% – %.0f%%", top.CropType, low, high)
		sMeas, sEst := "Measured soil water", "Estimated next 24h"
		if lang == "hi" {
			title = fmt.Sprintf("%s — मिट्टी में पानी का इतिहास", top.FieldName)
			sub = fmt.Sprintf("%s के लिए अच्छी सीमा: %.0f%% – %.0f%%", top.CropType, low, high)
			sMeas, sEst = "मापा गया पानी", "अगले 24 घंटे का अनुमान"
		} else if lang == "kn" {
			title = fmt.Sprintf("%s — ಮಣ್ಣಿನ ನೀರಿನ ಇತಿಹಾಸ", top.FieldName)
			sub = fmt.Sprintf("%s ಬೆಳೆಗೆ ಸೂಕ್ತ ಮಿತಿ: %.0f%% – %.0f%%", top.CropType, low, high)
			sMeas, sEst = "ಅಳೆದ ತೇವಾಂಶ", "ಮುಂದಿನ 24 ಗಂಟೆಯ ಅಂದಾಜು"
		} else if lang == "ta" {
			title = fmt.Sprintf("%s — மண் ஈரப்பத வரலாறு", top.FieldName)
			sub = fmt.Sprintf("%s பயிருக்கு உகந்த வரம்பு: %.0f%% – %.0f%%", top.CropType, low, high)
			sMeas, sEst = "அளவிடப்பட்ட ஈரப்பதம்", "அடுத்த 24மணி கணிப்பு"
		}
		charts = append(charts, ChartSpec{
			ID:            "moisture_history_prediction",
			Title:         title,
			Subtitle:      sub,
			Kind:          "moisture_prediction",
			XAxisLabels:   labels,
			YAxisUnit:     "%",
			ThresholdLow:  &low,
			ThresholdHigh: &high,
			DataFreshness: freshLabel,
			Series: []ChartSeries{
				{Name: sMeas, Type: "line", Unit: "%", Values: obs},
				{Name: sEst, Type: "line", Unit: "%", Values: pred, Dashed: true},
			},
		})
	}

	return charts
}

func detectGroundedActionCard(message string, eval services.FarmEvaluation) *ActionCard {
	if len(eval.Decisions) == 0 {
		return nil
	}
	lower := strings.ToLower(message)
	target := eval.Decisions[0]

	if (strings.Contains(lower, "add") || strings.Contains(lower, "record") || strings.Contains(lower, "log")) &&
		(strings.Contains(lower, "reading") || strings.Contains(lower, "moisture")) {
		reM := regexp.MustCompile(`(\d+(?:\.\d+)?)\s*%`)
		if matches := reM.FindStringSubmatch(message); len(matches) > 1 {
			if mVal, err := strconv.ParseFloat(matches[1], 64); err == nil && mVal >= 0 && mVal <= 100 {
				return &ActionCard{
					Type:     "RECORD_READING",
					Title:    "Confirm Sensor Reading",
					Field:    target.FieldName,
					FieldID:  target.FieldID,
					Status:   "Ready to Submit",
					Moisture: &mVal,
					Note:     fmt.Sprintf("Submit %.1f%% soil moisture reading for %s.", mVal, target.FieldName),
				}
			}
		}
	}

	if (strings.Contains(lower, "accept") || strings.Contains(lower, "confirm") || strings.Contains(lower, "approve")) &&
		(strings.Contains(lower, "schedule") || strings.Contains(lower, "irrigation")) {
		return &ActionCard{
			Type:    "ACCEPT_SCHEDULE",
			Title:   "Confirm Today's Irrigation Schedule",
			Field:   target.FieldName,
			FieldID: target.FieldID,
			Status:  "Ready to Confirm",
			Volume:  target.FAO56GrossLitres,
			Note:    fmt.Sprintf("Confirm today's advisory schedule for %s.", target.FieldName),
		}
	}

	if (strings.Contains(lower, "schedule") || strings.Contains(lower, "log irrigation")) &&
		(strings.Contains(lower, "litre") || strings.Contains(lower, "liter") || strings.Contains(lower, " l ")) {
		reV := regexp.MustCompile(`(\d+[\d,]*)\s*(?:litres?|l|liters?)`)
		if matches := reV.FindStringSubmatch(lower); len(matches) > 1 {
			cleaned := strings.ReplaceAll(matches[1], ",", "")
			if vol, err := strconv.ParseFloat(cleaned, 64); err == nil && vol > 0 {
				return &ActionCard{
					Type:    "LOG_IRRIGATION",
					Title:   "Log Irrigation Event",
					Field:   target.FieldName,
					FieldID: target.FieldID,
					Status:  "Ready to Log",
					Volume:  &vol,
					Note:    fmt.Sprintf("Log %.0f L irrigation event for %s.", vol, target.FieldName),
				}
			}
		}
	}
	return nil
}

func buildAmbiguousFieldReply(lang string, fields []models.Field) (string, string) {
	var names []string
	for i, f := range fields {
		if i >= 6 {
			break
		}
		names = append(names, fmt.Sprintf("%s (%s)", f.FieldName, f.CropType))
	}
	list := strings.Join(names, ", ")
	switch lang {
	case "hi":
		return fmt.Sprintf("आप किस खेत के बारे में पूछ रहे हैं?\n\nआपके खेत: %s\n\nनीचे किसी खेत का नाम चुनें या लिखें।", list), "खेत का नाम चुनें"
	case "kn":
		return fmt.Sprintf("ನೀವು ಯಾವ ಹೊಲದ ಬಗ್ಗೆ ಕೇಳುತ್ತಿದ್ದೀರಿ?\n\nನಿಮ್ಮ ಹೊಲಗಳು: %s\n\nಕೆಳಗಿನ ಒಂದು ಹೊಲವನ್ನು ಆಯ್ಕೆಮಾಡಿ.", list), "ಹೊಲವನ್ನು ಆಯ್ಕೆಮಾಡಿ"
	case "ta":
		return fmt.Sprintf("நீங்கள் எந்த வயலைப் பற்றி கேட்கிறீர்கள்?\n\nஉங்கள் வயல்கள்: %s\n\nகீழே உள்ள வயலில் ஒன்றைத் தேர்ந்தெடுக்கவும்.", list), "வயலைத் தேர்ந்தெடுக்கவும்"
	default:
		return fmt.Sprintf("Which field would you like me to check?\n\nYour fields: %s\n\nTap one below or name the crop or sector.", list), "Select a field to check"
	}
}

func extractShortSummary(lang string, focusedEval, fullEval services.FarmEvaluation, intent string) string {
	if intent == "general_agronomy" {
		return "General farming advice"
	}
	if intent == "ambiguous_field" {
		return "Clarify which field"
	}
	if len(focusedEval.Decisions) == 0 && len(fullEval.Decisions) == 0 {
		return "No fields registered"
	}
	if intent == "water_usage" {
		return fmt.Sprintf("Measured 7-day usage: %.0f L across farm", fullEval.WaterUsedThisWeekL)
	}
	if intent == "farm_overview" {
		return fmt.Sprintf("%d fields tracked · %d need check · %d need water",
			fullEval.TotalFields, fullEval.SensorNeedsAttentionCount+fullEval.MeasurementNeededCount, fullEval.IrrigationRecommendedCount)
	}
	if len(focusedEval.Decisions) == 0 {
		return "Farm check"
	}
	top := focusedEval.Decisions[0]
	if fullEval.IrrigationRecommendedCount > 0 && intent == "priority_first" {
		return fmt.Sprintf("%d field(s) need watering · Top priority: %s", fullEval.IrrigationRecommendedCount, top.FieldName)
	}
	return fmt.Sprintf("%s: %s", top.FieldName, top.DecisionLabel)
}

func buildFollowUpSuggestions(lang string, allFields []models.Field, eval services.FarmEvaluation, intent string) []string {
	if intent == "ambiguous_field" && len(allFields) > 0 {
		var prompts []string
		for i, f := range allFields {
			if i >= 3 {
				break
			}
			switch lang {
			case "hi":
				prompts = append(prompts, fmt.Sprintf("क्या मुझे आज %s में पानी देना चाहिए?", f.FieldName))
			case "kn":
				prompts = append(prompts, fmt.Sprintf("ಇಂದು %s ಹೊಲಕ್ಕೆ ನೀರು ಹಾಕಬೇಕೇ?", f.FieldName))
			case "ta":
				prompts = append(prompts, fmt.Sprintf("இன்று %s வயலுக்கு நீர் பாய்ச்சலாமா?", f.FieldName))
			default:
				prompts = append(prompts, fmt.Sprintf("Should I water %s today?", f.FieldName))
			}
		}
		return prompts
	}
	if intent == "general_agronomy" || len(eval.Decisions) == 0 {
		switch lang {
		case "hi":
			return []string{"मेरा खेत कैसा है?", "किस खेत में सबसे पहले ध्यान देना चाहिए?"}
		case "kn":
			return []string{"ನನ್ನ ತೋಟ ಹೇಗಿದೆ?", "ಯಾವ ಹೊಲಕ್ಕೆ ಮೊದಲು ಗಮನ ನೀಡಬೇಕು?"}
		case "ta":
			return []string{"என் பண்ணை நிலவரம் எப்படி உள்ளது?", "முதலில் எந்த வயலைக் கவனிக்க வேண்டும்?"}
		default:
			return []string{"How is my farm doing?", "Which field needs attention first?"}
		}
	}
	top := eval.Decisions[0]
	if lang == "hi" {
		return []string{
			fmt.Sprintf("%s के लिए कल बारिश की कितनी संभावना है?", top.FieldName),
			"मेरा खेत कैसा है?",
			"इस सप्ताह कितना पानी इस्तेमाल हुआ?",
		}
	}
	if lang == "kn" {
		return []string{
			fmt.Sprintf("%s ಹೊಲಕ್ಕೆ ನಾಳೆ ಮಳೆ ನಿರೀಕ್ಷೆ ಇದೆಯೇ?", top.FieldName),
			"ನನ್ನ ತೋಟ ಹೇಗಿದೆ?",
			"ಈ ವಾರ ಎಷ್ಟು ನೀರು ಬಳಸಲಾಗಿದೆ?",
		}
	}
	if lang == "ta" {
		return []string{
			fmt.Sprintf("%s வயலுக்கு நாளை மழை வருமா?", top.FieldName),
			"என் பண்ணை நிலவரம் எப்படி உள்ளது?",
			"இந்த வாரம் எவ்வளவு நீர் பயன்படுத்தப்பட்டது?",
		}
	}
	if intent == "water_usage" {
		return []string{
			"Which field needs attention first?",
			"How is my farm doing?",
			"Is rain expected tomorrow?",
		}
	}
	return []string{
		fmt.Sprintf("Why does %s need this action?", top.FieldName),
		"Is rain expected tomorrow?",
		"How is my farm doing?",
	}
}

func buildKnowledgeQuery(query, intent string, matched []models.Field, decisions []services.FieldDecision) services.KnowledgeQuery {
	kq := services.KnowledgeQuery{
		Query: query,
		Limit: 3,
	}
	if len(matched) == 1 {
		kq.Crop = matched[0].CropType
		if matched[0].State != nil && strings.TrimSpace(*matched[0].State) != "" {
			kq.Region = *matched[0].State
		} else if matched[0].Location != "" {
			kq.Region = matched[0].Location
		}
		kq.GrowthStage = matched[0].GrowthStage
		kq.SoilType = matched[0].SoilType
	} else if len(decisions) == 1 {
		kq.Crop = decisions[0].CropType
		kq.Region = decisions[0].Location
		kq.GrowthStage = decisions[0].GrowthStage
		kq.SoilType = decisions[0].SoilType
	}
	switch intent {
	case "weather_irrigation", "irrigation_advice", "forecast_24h":
		kq.Domain = ""
	case "soil_moisture":
		kq.Domain = ""
	}
	return kq
}

func hasVerifiedCitation(citations []services.KnowledgeCitation) bool {
	for _, c := range citations {
		if c.GroundingType == "verified_source" {
			return true
		}
	}
	return false
}

func enrichReplyWithCitations(reply, lang, intent string, citations []services.KnowledgeCitation) (string, string) {
	if len(citations) == 0 {
		return reply, "deterministic_engine"
	}
	top := citations[0]
	mode := "general_knowledge"
	if hasVerifiedCitation(citations) {
		mode = "verified_source"
	}
	// Surface the retrieved agronomic reference cleanly for general queries and domain answers
	if intent == "general_agronomy" && top.RelevanceScore >= 0.35 && top.Excerpt != "" {
		excerpt := top.Excerpt
		if len(excerpt) > 320 {
			excerpt = strings.TrimSpace(excerpt[:320]) + "..."
		}
		switch lang {
		case "hi":
			return fmt.Sprintf("%s\n\n**सत्यापित कृषि संदर्भ (%s):** %s\n\nस्रोत: [%s](%s)", reply, top.SourceOrg, excerpt, top.Title, top.URL), mode
		case "kn":
			return fmt.Sprintf("%s\n\n**ದೃಢೀಕೃತ ಕೃಷಿ ಉಲ್ಲೇಖ (%s):** %s\n\nಮೂಲ: [%s](%s)", reply, top.SourceOrg, excerpt, top.Title, top.URL), mode
		case "ta":
			return fmt.Sprintf("%s\n\n**சரிபார்க்கப்பட்ட வேளாண் குறிப்பு (%s):** %s\n\nஆதாரம்: [%s](%s)", reply, top.SourceOrg, excerpt, top.Title, top.URL), mode
		default:
			return fmt.Sprintf("%s\n\n**Verified Agronomy Reference (%s):** %s\n\nSource: [%s](%s)", reply, top.SourceOrg, excerpt, top.Title, top.URL), mode
		}
	}
	return reply, mode
}

var _ = pyfmt.Iso
var _ = math.Round

func (o *Orchestrator) persistLegacyActionCard(ctx context.Context, userID, convID string, card *ActionCard, clientIdem string) *ActionCard {
	if card == nil {
		return nil
	}
	card.ToolName = card.Type
	if o.AgentSvc == nil {
		return card
	}
	args := map[string]any{
		"field_id": card.FieldID,
	}
	if card.Moisture != nil {
		args["moisture"] = *card.Moisture
	}
	if card.Volume != nil {
		args["volume"] = *card.Volume
	}
	var cidPtr *string
	if convID != "" {
		cidPtr = &convID
	}
	idem := ""
	if clientIdem != "" {
		idem = "act_" + clientIdem
	}
	conf, err := o.AgentSvc.CreatePendingConfirmation(ctx, userID, cidPtr, nil, card.Type, args, idem)
	if err != nil {
		return card
	}
	card.ConfirmationID = conf.ID
	card.TargetResource = conf.TargetResource
	card.IdempotencyKey = conf.IdempotencyKey
	card.ExpiresAt = conf.ExpiresAt.UTC().Format(time.RFC3339)
	card.Args = conf.Args
	card.Status = "pending"
	return card
}

func (o *Orchestrator) buildAndPersistAgentAction(
	ctx context.Context,
	userID, convID, toolName, message, clientIdem string,
	allFields, matchedFields []models.Field,
	eval services.FarmEvaluation,
) (*ActionCard, string) {
	if card := detectGroundedActionCard(message, eval); card != nil &&
		(toolName == "RECORD_READING" || toolName == "LOG_IRRIGATION" || toolName == "ACCEPT_SCHEDULE") {
		return o.persistLegacyActionCard(ctx, userID, convID, card, clientIdem), ""
	}

	var targetField *models.Field
	if len(matchedFields) == 1 {
		targetField = &matchedFields[0]
	} else if len(allFields) == 1 {
		targetField = &allFields[0]
	} else if len(eval.Decisions) == 1 {
		id := eval.Decisions[0].FieldID
		for i := range allFields {
			if allFields[i].ID == id {
				targetField = &allFields[i]
				break
			}
		}
	}

	args := map[string]any{}
	if targetField != nil {
		args["field_id"] = targetField.ID
	}

	lower := strings.ToLower(strings.TrimSpace(message))
	titleForCard := "Confirm Farm Action"

	switch toolName {
	case "create_farm_task", "create_reminder":
		titleForCard = "Confirm New Farm Task"
		taskType := "general"
		if toolName == "create_reminder" {
			titleForCard = "Confirm Farm Reminder"
			taskType = "reminder"
		} else if strings.Contains(lower, "water") || strings.Contains(lower, "irrigat") {
			taskType = "irrigation"
		} else if strings.Contains(lower, "fertiliz") {
			taskType = "fertilizer"
		} else if strings.Contains(lower, "scout") || strings.Contains(lower, "inspect") || strings.Contains(lower, "check") {
			taskType = "scouting"
		}
		cleanTitle := strings.TrimSpace(message)
		if len(cleanTitle) > 120 {
			cleanTitle = strings.TrimSpace(cleanTitle[:120])
		}
		args["title"] = cleanTitle
		args["task_type"] = taskType
		if strings.Contains(lower, "urgent") || strings.Contains(lower, "immediately") {
			args["priority"] = "high"
		} else {
			args["priority"] = "normal"
		}
		if strings.Contains(lower, "tomorrow") {
			args["due_at"] = time.Now().Add(24 * time.Hour).Format("2006-01-02")
		} else if strings.Contains(lower, "today") {
			args["due_at"] = time.Now().Format("2006-01-02")
		}

	case "update_crop_stage":
		if targetField == nil {
			return nil, "Which field would you like to update? Please mention the field name (for example, North Tomato Field) and the new crop stage."
		}
		titleForCard = "Confirm Crop Stage Update"
		var chosenStage string
		for key, canonical := range services.AllowedCropStages {
			if strings.Contains(lower, key) {
				chosenStage = canonical
				break
			}
		}
		if chosenStage == "" {
			return nil, fmt.Sprintf("What growth stage should **%s** be updated to? (Initial, Vegetative, Tillering, Flowering, Fruiting, Maturity, or Harvest)", targetField.FieldName)
		}
		args["growth_stage"] = chosenStage

	case "save_field_observation":
		if targetField == nil {
			return nil, "Which field is this observation for? Please include the field name."
		}
		titleForCard = "Confirm Field Observation"
		args["observation"] = strings.TrimSpace(message)
		reM := regexp.MustCompile(`(\d+(?:\.\d+)?)\s*%`)
		if m := reM.FindStringSubmatch(message); len(m) > 1 {
			if mv, err := strconv.ParseFloat(m[1], 64); err == nil {
				args["moisture_pct"] = mv
			}
		}

	case "create_watering_plan":
		if targetField == nil {
			return nil, "Which field would you like to schedule watering for? Please mention the field name."
		}
		titleForCard = "Confirm Watering Plan"
		reV := regexp.MustCompile(`(?i)(\d+[\d,]*)\s*(?:litres?|l|liters?)`)
		reD := regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*mm`)
		if m := reV.FindStringSubmatch(lower); len(m) > 1 {
			if v, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", ""), 64); err == nil && v > 0 {
				args["volume_litres"] = v
			}
		}
		if m := reD.FindStringSubmatch(lower); len(m) > 1 {
			if d, err := strconv.ParseFloat(m[1], 64); err == nil && d > 0 {
				args["depth_mm"] = d
			}
		}
		if _, okV := args["volume_litres"]; !okV {
			if _, okD := args["depth_mm"]; !okD {
				if len(eval.Decisions) > 0 && eval.Decisions[0].FAO56GrossLitres != nil && *eval.Decisions[0].FAO56GrossLitres > 0 {
					args["volume_litres"] = *eval.Decisions[0].FAO56GrossLitres
				} else {
					args["depth_mm"] = 12.0
				}
			}
		}
		if strings.Contains(lower, "tomorrow") {
			args["scheduled_date"] = time.Now().Add(24 * time.Hour).Format("2006-01-02")
		} else {
			args["scheduled_date"] = time.Now().Format("2006-01-02")
		}
		args["reason"] = strings.TrimSpace(message)

	case "generate_farm_report":
		titleForCard = "Confirm Farm Report"
		args["period_days"] = 30
		if strings.Contains(lower, "7 day") || strings.Contains(lower, "week") {
			args["period_days"] = 7
		} else if strings.Contains(lower, "14 day") {
			args["period_days"] = 14
		}
	}

	if o.AgentSvc == nil {
		return &ActionCard{
			Type:     toolName,
			ToolName: toolName,
			Title:    titleForCard,
			Status:   "pending",
			Args:     args,
			Note:     fmt.Sprintf("Preview %s.", toolName),
		}, ""
	}

	var cidPtr *string
	if convID != "" {
		cidPtr = &convID
	}
	idem := ""
	if clientIdem != "" {
		idem = "act_" + clientIdem
	}
	conf, err := o.AgentSvc.CreatePendingConfirmation(ctx, userID, cidPtr, nil, toolName, args, idem)
	if err != nil {
		return nil, err.Error()
	}

	card := &ActionCard{
		Type:           toolName,
		ConfirmationID: conf.ID,
		ToolName:       conf.ToolName,
		Title:          titleForCard,
		Status:         conf.Status,
		TargetResource: conf.TargetResource,
		IdempotencyKey: conf.IdempotencyKey,
		ExpiresAt:      conf.ExpiresAt.UTC().Format(time.RFC3339),
		Args:           conf.Args,
		Note:           conf.PreviewSummary,
	}
	if targetField != nil {
		card.FieldID = targetField.ID
		card.Field = targetField.FieldName
	}
	return card, ""
}
