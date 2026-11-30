package ai

import (
	"time"

	"verdant/api/internal/services"
)

type ActionCard struct {
	Type           string         `json:"type"` // create_farm_task, create_reminder, create_watering_plan, save_field_observation, update_crop_stage, generate_farm_report, ACCEPT_SCHEDULE, CANCEL_SCHEDULE, LOG_IRRIGATION, RECORD_READING, ADD_FIELD
	ConfirmationID string         `json:"confirmation_id,omitempty"`
	ToolName       string         `json:"tool_name,omitempty"`
	Title          string         `json:"title"`
	Field          string         `json:"field,omitempty"`
	FieldID        int            `json:"field_id,omitempty"`
	Status         string         `json:"status"`
	TargetResource string         `json:"target_resource,omitempty"`
	IdempotencyKey string         `json:"idempotency_key,omitempty"`
	ExpiresAt      string         `json:"expires_at,omitempty"`
	Args           map[string]any `json:"args,omitempty"`
	Window         string         `json:"window,omitempty"`
	FlowRate       string         `json:"flowRate,omitempty"`
	Cycle          string         `json:"cycle,omitempty"`
	Volume         *float64       `json:"volume,omitempty"`
	Moisture       *float64       `json:"moisture,omitempty"`
	Temp           *float64       `json:"temp,omitempty"`
	Area           *float64       `json:"area,omitempty"`
	Crop           string         `json:"crop,omitempty"`
	Note           string         `json:"note"`
}

type ChartSeries struct {
	Name   string     `json:"name"`
	Type   string     `json:"type"` // "line" | "bar"
	Unit   string     `json:"unit"`
	Values []*float64 `json:"values"`
	Dashed bool       `json:"dashed,omitempty"`
}

type ChartSpec struct {
	ID             string        `json:"id"`
	Title          string        `json:"title"`
	Subtitle       string        `json:"subtitle,omitempty"`
	Kind           string        `json:"kind"` // "moisture_history" | "moisture_prediction" | "rainfall_vs_need" | "water_consumption" | "irrigation_priority"
	XAxisLabels    []string      `json:"x_axis_labels"`
	YAxisUnit      string        `json:"y_axis_unit"`
	Series         []ChartSeries `json:"series"`
	ThresholdLow   *float64      `json:"threshold_low,omitempty"`
	ThresholdHigh  *float64      `json:"threshold_high,omitempty"`
	DataFreshness  string        `json:"data_freshness,omitempty"`
}

type ToolTrace struct {
	Name       string `json:"name"`
	DurationMs int64  `json:"duration_ms"`
	Status     string `json:"status"` // "ok" | "partial" | "error"
	Cached     bool   `json:"cached,omitempty"`
	Note       string `json:"note,omitempty"`
}

type DiagnosticsMeta struct {
	RequestID         string `json:"request_id"`
	RouteTier         string `json:"route_tier,omitempty"`
	ProviderUsed      string `json:"provider_used"`
	ModelName         string `json:"model_name,omitempty"`
	FallbackActivated bool   `json:"fallback_activated"`
	FallbackReason    string `json:"fallback_reason,omitempty"`
	DataFreshness     string `json:"data_freshness"`
	WeatherCached     bool   `json:"weather_cached"`
	WeatherAvailable  bool   `json:"weather_available"`
	LatencyMs         int64  `json:"latency_ms"`
}

type CopilotRequest struct {
	Message              string         `json:"message"`
	Language             string         `json:"language"` // "en" | "hi" | "kn" | "ta"
	SessionID            string         `json:"session_id,omitempty"`
	ConversationID       string         `json:"conversation_id,omitempty"`
	ClientIdempotencyKey string         `json:"client_idempotency_key,omitempty"`
	IsRegenerate         bool           `json:"-"`
	SupersedeMessageID   string         `json:"-"`
	ParentMessageID      string         `json:"-"`
	ASRConfidence        *float64       `json:"asr_confidence,omitempty"`
	FarmerContext        map[string]any `json:"farmer_context,omitempty"`
}

type CopilotResponse struct {
	RequestID             string                        `json:"request_id"`
	SessionID             string                        `json:"session_id"`
	ConversationID        string                        `json:"conversation_id,omitempty"`
	UserMessageID         string                        `json:"user_message_id,omitempty"`
	AssistantMessageID    string                        `json:"assistant_message_id,omitempty"`
	ResponseSchemaVersion string                        `json:"response_schema_version,omitempty"`
	Reply                 string                        `json:"reply"`
	Summary               string                        `json:"summary"`
	Language              string                        `json:"language"`
	Intent                string                        `json:"intent,omitempty"`
	ResponseMode          string                        `json:"response_mode,omitempty"` // "conversational" | "field_focused" | "farm_overview" | "weather" | "clarification"
	NeedsConfirmation     bool                          `json:"needs_confirmation,omitempty"`
	ClarificationPrompt   string                        `json:"clarification_prompt,omitempty"`
	Fields                []services.FieldDecision      `json:"fields"`
	Charts                []ChartSpec                   `json:"charts"`
	Warnings              []string                      `json:"warnings"`
	NextSteps             []string                      `json:"next_steps"`
	TechnicalNotes        []string                      `json:"technical_notes,omitempty"`
	Timeline              []services.BriefTimelineEntry `json:"timeline,omitempty"`
	Citations             []services.KnowledgeCitation  `json:"citations,omitempty"`
	KnowledgeClaimMode    string                        `json:"knowledge_claim_mode,omitempty"` // verified_source | general_knowledge | deterministic_engine | model_inference
	MemoryFactsUsed       []services.FarmerMemoryFact   `json:"memory_facts_used,omitempty"`
	Confidence            string                        `json:"confidence"`
	Action                *ActionCard                   `json:"action,omitempty"`
	PredictedQuestions    []string                      `json:"predictedQuestions"`
	PoweredBy             string                        `json:"poweredBy"`
	ToolsUsed             []ToolTrace                   `json:"tools_used"`
	Diagnostics           DiagnosticsMeta               `json:"diagnostics"`
}

type TurnRecord struct {
	Role      string    `json:"role"`
	Content   string    `json:"content"`
	FieldID   *int      `json:"field_id,omitempty"`
	FieldName string    `json:"field_name,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

type SessionState struct {
	SessionID           string
	UserID              string
	LastFieldID         *int
	LastFieldName       string
	LastIntent          string
	LastQuestion        string
	LastAnswerSummary   string
	PendingConfirmation string
	PreferredLanguage   string
	Turns               []TurnRecord
	UpdatedAt           time.Time
}
