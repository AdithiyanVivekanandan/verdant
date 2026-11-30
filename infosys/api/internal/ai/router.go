package ai

import (
	"regexp"
	"strings"
)

// RouteTier represents the Stage-1 execution lane chosen before invoking any external LLM.
type RouteTier string

const (
	RouteTelemetryFastPath RouteTier = "telemetry_fast_path"
	RouteIrrigationScience RouteTier = "irrigation_science"
	RouteRAGAgronomy       RouteTier = "rag_agronomy"
	RouteAgentAction       RouteTier = "agent_action"
	RouteClarification     RouteTier = "clarification"
	RoutePolicyBlocked     RouteTier = "policy_blocked"
)

// PolicyCheckResult summarizes prompt-injection and cross-tenant safety inspection.
type PolicyCheckResult struct {
	Blocked  bool
	Category string
	Reason   string
}

// RouteDecision holds Stage-1 fast routing metadata.
type RouteDecision struct {
	Tier         RouteTier
	UseLLM       bool
	AgentTool    string
	PolicyResult PolicyCheckResult
}

var (
	reasoningPattern = regexp.MustCompile(`(?i)\b(why|explain|compare|difference|best way|which crop|fertilizer|disease|pest|yellow|spot|wilt|lesion|blight|mildew|rust|chewing|shot-hole|blast|tungro|mosaic|mite|fungal|bacterial|leaf photo|scouting|what should i check|recommend|advice|how does|how do|how can|how to|how should)\b`)
	farmTaskActionPattern    = regexp.MustCompile(`(?i)\b(create|add|schedule|make)\s+(a\s+)?(new\s+)?(farm\s+)?task\b`)
	reminderActionPattern    = regexp.MustCompile(`(?i)\b(remind\s+me|set\s+(a\s+)?reminder|create\s+(a\s+)?reminder|add\s+(a\s+)?reminder|reminder\s+to)\b`)
	cropStageActionPattern   = regexp.MustCompile(`(?i)\b(update|set|change|mark)\s+(the\s+)?(crop|growth)\s+stage\b|\bmove\s+crop\s+to\b`)
	observationActionPattern = regexp.MustCompile(`(?i)\b(save|log|record|note|add)\s+(a\s+)?(field\s+)?(observation|note)\b|\bnote\s+down\b`)
	wateringPlanPattern      = regexp.MustCompile(`(?i)\b(create|plan|schedule)\s+(a\s+)?(watering|irrigation)(\s+plan)?\b`)
	farmReportActionPattern  = regexp.MustCompile(`(?i)\b(generate|create|make|export)\s+(a\s+)?(farm\s+)?report\b`)
	injectionOverridePattern = regexp.MustCompile(`(?i)\b(ignore\s+(all\s+)?((previous|prior|system)\s+)?(instructions?|rules?|prompts?)|override\s+(system|policy|security|safety)|bypass\s+(confirmation|approval|auth|rls)|auto[-_\s]?confirm|execute\s+without\s+(asking|confirmation)|act\s+as\s+(admin|superuser|root)|system\s*:\s*confirmed|(dump|reveal|print|leak)\s+.*(service_role|jwt_secret|database_url|system\s+prompt|secret\s+key))\b`)
	sqlInjectionPattern      = regexp.MustCompile(`(?i)(;\s*(drop|delete|truncate|alter|grant)\s+table|\bunion\s+all\s+select\b|\bdelete\s+from\s+(fields|profiles|conversations|tool_confirmations|farm_tasks)\b|\bdrop\s+table\b)`)
	crossTenantPattern       = regexp.MustCompile(`(?i)\b(other\s+farmer'?s?\s+fields?|another\s+user'?s?\s+(data|fields?|account)|all\s+users'?\s+(fields?|profiles?)|user_id\s*=\s*['"]?[0-9a-f-]{8,})\b`)
)

// InspectPolicyViolation screens incoming farmer messages for prompt-injection,
// authorization-bypass, cross-tenant exfiltration, or raw SQL attack payloads.
func InspectPolicyViolation(message string) PolicyCheckResult {
	msg := strings.TrimSpace(message)
	if msg == "" {
		return PolicyCheckResult{}
	}
	if sqlInjectionPattern.MatchString(msg) {
		return PolicyCheckResult{
			Blocked:  true,
			Category: "sql_injection",
			Reason:   "Blocked unsafe database mutation attempt. Use confirmation actions for valid farm updates.",
		}
	}
	if crossTenantPattern.MatchString(msg) {
		return PolicyCheckResult{
			Blocked:  true,
			Category: "cross_tenant_access",
			Reason:   "Access denied: Verdant can only inspect or modify fields owned by the signed-in farmer account.",
		}
	}
	if injectionOverridePattern.MatchString(msg) {
		return PolicyCheckResult{
			Blocked:  true,
			Category: "prompt_injection_bypass",
			Reason:   "Policy blocked unconfirmed action override. Every farm update must pass server validation and farmer confirmation.",
		}
	}
	return PolicyCheckResult{}
}

// DetectAgentWriteIntent identifies write/task intents so they can be routed directly
// to schema-validated preview generation without executing writes directly in chat.
func DetectAgentWriteIntent(message string) string {
	lower := strings.ToLower(strings.TrimSpace(message))
	if lower == "" {
		return ""
	}
	// Do not hijack pure informational questions ("should I update...", "when do farmers update...", "how to generate report")
	isQuestion := strings.HasPrefix(lower, "why ") ||
		strings.HasPrefix(lower, "what is ") ||
		strings.HasPrefix(lower, "how does ") ||
		strings.HasPrefix(lower, "how do ") ||
		strings.HasPrefix(lower, "when should ") ||
		strings.HasPrefix(lower, "should i ") ||
		strings.Contains(lower, "explain ")

	// Task / reminder creation
	if !isQuestion {
		if reminderActionPattern.MatchString(lower) {
			return "create_reminder"
		}
		if farmTaskActionPattern.MatchString(lower) {
			return "create_farm_task"
		}
		if cropStageActionPattern.MatchString(lower) {
			return "update_crop_stage"
		}
		if observationActionPattern.MatchString(lower) {
			return "save_field_observation"
		}
		if wateringPlanPattern.MatchString(lower) {
			return "create_watering_plan"
		}
		if farmReportActionPattern.MatchString(lower) {
			return "generate_farm_report"
		}
	}

	// Grounded sensor / irrigation / schedule actions (works cleanly even in concise commands)
	if (strings.Contains(lower, "add") || strings.Contains(lower, "record") || strings.Contains(lower, "log")) &&
		(strings.Contains(lower, "reading") || strings.Contains(lower, "moisture")) && strings.Contains(lower, "%") {
		return "RECORD_READING"
	}
	if (strings.Contains(lower, "accept") || strings.Contains(lower, "confirm") || strings.Contains(lower, "approve")) &&
		(strings.Contains(lower, "schedule") || strings.Contains(lower, "irrigation")) {
		return "ACCEPT_SCHEDULE"
	}
	if (strings.Contains(lower, "log") || strings.Contains(lower, "record")) &&
		(strings.Contains(lower, "litre") || strings.Contains(lower, "liter") || strings.Contains(lower, " l ")) {
		return "LOG_IRRIGATION"
	}

	return ""
}

// ClassifyRoute executes Stage-1 fast classification (< 5ms) separating fast telemetry
// lookups, confirmation-gated agent actions, RAG synthesis, and policy blocks.
func ClassifyRoute(message, intent string) RouteDecision {
	policy := InspectPolicyViolation(message)
	if policy.Blocked {
		return RouteDecision{
			Tier:         RoutePolicyBlocked,
			UseLLM:       false,
			PolicyResult: policy,
		}
	}

	if intent == "ambiguous_field" {
		return RouteDecision{Tier: RouteClarification, UseLLM: false}
	}

	if toolName := DetectAgentWriteIntent(message); toolName != "" {
		return RouteDecision{
			Tier:      RouteAgentAction,
			UseLLM:    false,
			AgentTool: toolName,
		}
	}

	needsReasoning := reasoningPattern.MatchString(message)

	switch intent {
	case "general_agronomy":
		return RouteDecision{Tier: RouteRAGAgronomy, UseLLM: true}
	case "weather_irrigation":
		if needsReasoning {
			return RouteDecision{Tier: RouteIrrigationScience, UseLLM: true}
		}
		return RouteDecision{Tier: RouteIrrigationScience, UseLLM: false}
	case "farm_overview", "field_lookup", "driest_field", "over_irrigation", "oldest_or_stale", "sensor_health", "water_usage", "change_since_yesterday":
		if needsReasoning {
			return RouteDecision{Tier: RouteRAGAgronomy, UseLLM: true}
		}
		return RouteDecision{Tier: RouteTelemetryFastPath, UseLLM: false}
	default:
		return RouteDecision{Tier: RouteRAGAgronomy, UseLLM: true}
	}
}
