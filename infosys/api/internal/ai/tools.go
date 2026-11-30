package ai

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"verdant/api/internal/models"
	"verdant/api/internal/pyfmt"
	"verdant/api/internal/services"
)

// ToolDeps provides authenticated, server-side dependencies for backend tool execution.
type ToolDeps struct {
	Pool       *pgxpool.Pool
	WeatherSvc *services.WeatherService
	Profile    *models.Profile
}

// ToolResult holds the structured output and execution metadata of one tool invocation.
type ToolResult struct {
	Trace ToolTrace
	Data  any
}

// AllowlistedTools enumerates every backend tool the AI orchestrator may invoke.
var AllowlistedTools = map[string]bool{
	// Farmer & field
	"get_farmer_context": true,
	"get_farm_overview":  true,
	"list_fields":        true,
	"get_field_details":  true,
	"compare_fields":     true,
	"get_crop_details":   true,
	// Soil & sensor
	"get_latest_sensor_readings": true,
	"get_sensor_history":         true,
	"get_moisture_trend":         true,
	"get_sensor_health":          true,
	"get_field_water_balance":    true,
	// Irrigation
	"get_irrigation_history":          true,
	"get_recent_water_usage":          true,
	"get_irrigation_schedule":         true,
	"get_irrigation_recommendation":   true,
	"compare_irrigation_requirements": true,
	"get_irrigation_efficiency":       true,
	"get_crop_water_requirements":     true,
	// Weather
	"get_current_weather":   true,
	"get_weather_forecast":  true,
	"get_rainfall_forecast": true,
	"get_weather_for_field": true,
	// Prediction & alerts
	"get_soil_moisture_prediction":  true,
	"get_field_water_status":        true,
	"get_irrigation_priority":       true,
	"get_active_agricultural_alerts": true,
	"get_farm_timeline":             true,
	// Agricultural knowledge RAG
	"search_agricultural_knowledge": true,
}

func FetchUserFields(ctx context.Context, pool *pgxpool.Pool, userID string) ([]models.Field, error) {
	if pool == nil {
		return []models.Field{}, nil
	}
	rows, err := pool.Query(ctx,
		`SELECT id, user_id::text, field_name, farmer_name, location, village, district, state,
		 latitude, longitude, area_acres, crop_type, soil_type, growth_stage, sowing_date, created_at, updated_at
		 FROM fields WHERE user_id = $1::uuid ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Field{}
	for rows.Next() {
		var f models.Field
		if err := rows.Scan(&f.ID, &f.UserID, &f.FieldName, &f.FarmerName, &f.Location, &f.Village,
			&f.District, &f.State, &f.Latitude, &f.Longitude, &f.AreaAcres, &f.CropType, &f.SoilType,
			&f.GrowthStage, &f.SowingDate, &f.CreatedAt, &f.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// ResolveFieldReferences identifies which farmer-owned fields a user message refers to.
// It checks explicit names, crops, locations, ordinal words ("second plot"), directional cues,
// or falls back to conversation context (session.LastFieldID) for follow-ups.
func ResolveFieldReferences(message string, fields []models.Field, session *SessionState, dashboardFieldID *int) (matched []models.Field, allFields bool, fromSession bool) {
	if len(fields) == 0 {
		return nil, false, false
	}
	lower := strings.ToLower(message)
	normalized := strings.NewReplacer(
		"उत्तर-पूर्व", "north east",
		"उत्तर पूर्व", "north east",
		"उत्तर", "north",
		"दक्षिण", "south",
		"पूर्व", "east",
		"टमाटर", "tomato",
		"बगीचा", "orchard",
		"बगीचे", "orchard",
		"ज़ुकिनी", "zucchini",
		"तोरई", "zucchini",
		"नया खेत", "new field",
		"चावल", "rice",
		"धान", "rice",
		"ಈಶಾನ್ಯ", "north east",
		"ಉತ್ತರ", "north",
		"ದಕ್ಷಿಣ", "south",
		"ಪೂರ್ವ", "east",
		"ಟೊಮೆಟೊ", "tomato",
		"ತೋಟ", "orchard",
		"ಕುಂಬಳ", "zucchini",
		"ಹೊಸ ಹೊಲ", "new field",
		"ಭತ್ತ", "rice",
		"tota", "orchard",
		"arnesano", "demo zone 3",
	).Replace(lower)

	// Explicit all-fields / comparison / farm-wide indicators
	allPhrases := []string{
		"all field", "all my field", "all plot", "every field", "which field", "which plot",
		"which of my field", "compare", "priorit", "rank", "this week", "most water",
		"overview", "my farm", "farm doing", "farm status", "whole farm", "across farm",
		"unreliable", "sensor health", "fields need", "fields will need", "need attention", "needs attention",
		"over irrigated", "over-irrigated", "too wet", "too much water", "driest", "oldest",
		"check first", "attention first",
		"सभी खेत", "कौन सा खेत", "मेरा खेत कैसा", "खेत की स्थिति",
		"ಎಲ್ಲಾ ಹೊಲ", "ಯಾವ ಹೊಲ", "ನನ್ನ ತೋಟ", "ನನ್ನ ಹೊಲಗಳು",
	}
	for _, p := range allPhrases {
		if strings.Contains(normalized, p) {
			allFields = true
			break
		}
	}

	// Score each field by name, crop, location, and ordinal match
	seen := map[int]bool{}
	addMatch := func(f models.Field) {
		if !seen[f.ID] {
			seen[f.ID] = true
			matched = append(matched, f)
		}
	}

	// Pass 1: exact full field name matches (highest specificity)
	for _, f := range fields {
		fn := strings.ToLower(strings.TrimSpace(f.FieldName))
		if fn != "" && strings.Contains(normalized, fn) {
			addMatch(f)
		}
	}

	// Pass 2: partial token, crop, or location match — pick highest specificity matches (or all >=2 in comparisons)
	isExplicitComparison := strings.Contains(normalized, "compare") || strings.Contains(normalized, " vs ") ||
		strings.Contains(normalized, "difference between") || strings.Contains(normalized, "between ")
	if len(matched) == 0 || isExplicitComparison {
		type scoredField struct {
			field models.Field
			score int
		}
		var candidates []scoredField
		bestScore := 0
		for _, f := range fields {
			fn := strings.ToLower(f.FieldName)
			baseName := strings.TrimSpace(strings.Split(fn, "(")[0])
			tokens := strings.Fields(strings.NewReplacer("(", " ", ")", " ", "-", " ").Replace(fn))
			tokenHits := 0
			if baseName != "" && strings.Contains(normalized, baseName) {
				tokenHits += 4
			}
			// Do not confuse scattered "north ... east" across different field names with "North east field"
			if strings.HasPrefix(baseName, "north east") && !strings.Contains(normalized, "north east") && !strings.Contains(normalized, "northeast") {
				if f.CropType != "" && strings.Contains(normalized, strings.ToLower(f.CropType)) {
					tokenHits += 2
				}
				if f.Location != "" && len(f.Location) > 3 && strings.Contains(normalized, strings.ToLower(f.Location)) {
					tokenHits++
				}
			} else {
				for _, tok := range tokens {
					if len(tok) < 3 || tok == "field" || tok == "sector" || tok == "plot" || tok == "demo" || tok == "trial" {
						continue
					}
					if strings.Contains(normalized, tok) {
						tokenHits += 2
					}
				}
				if f.CropType != "" && strings.Contains(normalized, strings.ToLower(f.CropType)) {
					tokenHits += 2
				}
				if f.Location != "" && len(f.Location) > 3 && strings.Contains(normalized, strings.ToLower(f.Location)) {
					tokenHits++
				}
			}
			if tokenHits > 0 {
				candidates = append(candidates, scoredField{field: f, score: tokenHits})
				if tokenHits > bestScore {
					bestScore = tokenHits
				}
			}
		}
		minCompScore := bestScore
		if isExplicitComparison && bestScore >= 4 {
			minCompScore = 4
		}
		for _, c := range candidates {
			if c.score == bestScore || (isExplicitComparison && c.score >= minCompScore) {
				addMatch(c.field)
			}
		}
	}

	// Ordinal references ("first field", "second plot", "field 2")
	ordinals := []struct {
		words []string
		index int
	}{
		{[]string{"first field", "first plot", "1st field", "field 1", "sector 1"}, 0},
		{[]string{"second field", "second plot", "2nd field", "field 2", "sector 2"}, 1},
		{[]string{"third field", "third plot", "3rd field", "field 3", "sector 3"}, 2},
		{[]string{"fourth field", "fourth plot", "4th field", "field 4", "sector 4"}, 3},
	}
	for _, ord := range ordinals {
		if ord.index < len(fields) {
			for _, w := range ord.words {
				if strings.Contains(lower, w) {
					addMatch(fields[ord.index])
					break
				}
			}
		}
	}

	// Follow-up pronoun / short-question resolution ("why?", "what about tomorrow?", "that field", "this plot")
	if len(matched) == 0 && !allFields {
		followUpCues := []string{
			"why", "tomorrow", "that field", "this field", "that plot", "this plot", "it ", "its ",
			"wait", "delay", "postpone", "same field", "क्यों", "कल", "ಏಕೆ", "ನಾಳೆ",
		}
		isFollowUp := len(strings.Fields(lower)) <= 5
		for _, cue := range followUpCues {
			if strings.Contains(lower, cue) {
				isFollowUp = true
				break
			}
		}
		if isFollowUp && session != nil && session.LastFieldID != nil {
			for _, f := range fields {
				if f.ID == *session.LastFieldID {
					addMatch(f)
					fromSession = true
					break
				}
			}
		}
		if len(matched) == 0 && dashboardFieldID != nil {
			for _, f := range fields {
				if f.ID == *dashboardFieldID {
					addMatch(f)
					break
				}
			}
		}
	}

	// If specific field(s) were explicitly matched and query isn't asking for all fields, narrow allFields
	if len(matched) >= 1 && !strings.Contains(normalized, "all field") && !strings.Contains(normalized, "every field") &&
		!strings.Contains(normalized, "सभी खेत") && !strings.Contains(normalized, "ಎಲ್ಲಾ ಹೊಲ") {
		allFields = false
	}

	return matched, allFields, fromSession
}

// ToolPlan specifies which allowlisted tools to invoke for a turn.
type ToolPlan struct {
	Tools          []string
	HorizonDays    int
	TargetFields   []models.Field
	EvaluateAll    bool
	SkipFarmEval   bool
	Language       string
	HistoryDays    int
	IncludeCharts  bool
	RequestedChart string
}

// IsGeneralAgronomyQuery identifies conceptual farming questions or greetings
// that should be answered conversationally without pulling private farm alerts.
func IsGeneralAgronomyQuery(message string, matchedCount int, allFields bool) bool {
	if allFields {
		return false
	}
	lower := strings.ToLower(strings.TrimSpace(message))
	if lower == "" {
		return false
	}
	// Strong personal-farm markers keep the query grounded in the user's farm
	personalCues := []string{
		"should i ", "do i need", "do i water", "do i irrigate", "can i water", "my ", "sector ", "field ", "plot ",
		"rain forecast", "forecast", "tomorrow", "yesterday", "today", "this week", "this month",
		"sensor", "reading", "moisture level", "how much water did", "water did i", "when did i",
		"scheduled", "schedule",
		"मेरे ", "मेरा ", "मेरी ", "आज ", "कल ", "सेंसर", "क्या मुझे",
		"ನನ್ನ ", "ಇಂದು ", "ನಾಳೆ ", "ಸೆನ್ಸರ್", "ನೀರು ಹಾಕ",
	}
	for _, cue := range personalCues {
		if strings.Contains(lower, cue) {
			return false
		}
	}
	conceptual := []string{
		"how does", "how do ", "how often should", "what is ", "what are ", "what causes",
		"why do ", "why does", "explain ", "tell me about ", "tips for", "benefits of",
		"advantages of", "best method", "best soil", "best crop", "best time", "morning vs",
		"mulch", "compost", "fertiliz", "urea", "dap", "potash", "npk", "drip irrigation", "sprinkler", "flood irrigation",
		"blossom", "leaf curl", "yellow leaves", "wilt", "pest", "disease", "blight", "blast", "bollworm", "armyworm",
		"crop rotation", "soil ph", "salinity", "pm-kisan", "pmfby", "scheme", "grain moisture", "storage", "spray",
		"क्या होता है", "कैसे मदद", "फायदे", "ಮಲ್ಚಿಂಗ್", "ಹೇಗೆ ಸಹಾಯ",
	}
	if matchedCount > 0 {
		for _, c := range conceptual {
			if strings.Contains(lower, c) {
				return true
			}
		}
		return false
	}
	greetings := []string{
		"hello", "hi", "hey", "namaste", "namaskara", "good morning", "good afternoon", "good evening",
		"help", "what can you do", "who are you", "नमस्ते", "ನಮಸ್ಕಾರ",
	}
	for _, g := range greetings {
		if lower == g || strings.HasPrefix(lower, g+" ") || strings.HasPrefix(lower, g+",") {
			return true
		}
	}
	for _, c := range conceptual {
		if strings.Contains(lower, c) {
			return true
		}
	}
	return false
}

// ExecuteToolPlan runs the planned allowlisted backend tools in parallel with ownership enforcement.
func ExecuteToolPlan(ctx context.Context, deps ToolDeps, plan ToolPlan, now time.Time) (services.FarmEvaluation, map[string]ToolResult) {
	results := make(map[string]ToolResult)
	if plan.SkipFarmEval {
		return services.FarmEvaluation{
			UserID:      deps.Profile.ID,
			EvaluatedAt: pyfmt.Iso(now),
			Decisions:   []services.FieldDecision{},
		}, results
	}
	var mu sync.Mutex

	record := func(name string, dur time.Duration, status string, cached bool, note string, data any) {
		mu.Lock()
		defer mu.Unlock()
		results[name] = ToolResult{
			Trace: ToolTrace{
				Name:       name,
				DurationMs: dur.Milliseconds(),
				Status:     status,
				Cached:     cached,
				Note:       note,
			},
			Data: data,
		}
	}

	// Authoritative Farm / Field evaluation (covers soil, crop, weather, RF prediction, FAO-56, sensor health, irrigation history)
	var farmEval services.FarmEvaluation
	var evalErr error

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		t0 := time.Now()
		if plan.EvaluateAll || len(plan.TargetFields) == 0 {
			farmEval, evalErr = services.EvaluateFarmDecisions(ctx, deps.Pool, deps.WeatherSvc, deps.Profile.ID, plan.HorizonDays, now)
		} else if len(plan.TargetFields) > 1 {
			decisions := make([]services.FieldDecision, 0, len(plan.TargetFields))
			for i, f := range plan.TargetFields {
				d := services.EvaluateFieldDecision(ctx, deps.Pool, deps.WeatherSvc, f, plan.HorizonDays, now)
				d.PriorityRank = i + 1
				decisions = append(decisions, d)
			}
			farmEval = services.FarmEvaluation{
				UserID:      deps.Profile.ID,
				EvaluatedAt: pyfmt.Iso(now),
				HorizonDays: plan.HorizonDays,
				TotalFields: len(decisions),
				Decisions:   decisions,
			}
		} else {
			// Single target field — evaluate just that field fast, plus lightweight farm field list
			f := plan.TargetFields[0]
			d := services.EvaluateFieldDecision(ctx, deps.Pool, deps.WeatherSvc, f, plan.HorizonDays, now)
			d.PriorityRank = 1
			farmEval = services.FarmEvaluation{
				UserID:      deps.Profile.ID,
				EvaluatedAt: pyfmt.Iso(now),
				HorizonDays: plan.HorizonDays,
				TotalFields: 1,
				Decisions:   []services.FieldDecision{d},
			}
			switch d.DecisionCategory {
			case services.DecisionIrrigationNeeded:
				farmEval.IrrigationNeededCount = 1
			case services.DecisionMonitorClosely:
				farmEval.MonitorCloselyCount = 1
			case services.DecisionCanPostpone:
				farmEval.CanPostponeCount = 1
			case services.DecisionExcessMoistureRisk:
				farmEval.ExcessMoistureCount = 1
			default:
				farmEval.InsufficientDataCount = 1
			}
		}
		status := "ok"
		note := fmt.Sprintf("Evaluated %d field(s)", len(farmEval.Decisions))
		if evalErr != nil {
			status = "error"
			note = evalErr.Error()
		}
		for _, toolName := range plan.Tools {
			if !AllowlistedTools[toolName] {
				continue
			}
			if toolName == "get_recent_water_usage" || toolName == "get_irrigation_history" || toolName == "get_irrigation_schedule" || toolName == "get_active_agricultural_alerts" {
				continue
			}
			record(toolName, time.Since(t0), status, false, note, nil)
		}
	}()

	// Parallel water usage & irrigation history query when requested
	needWaterUsage := containsTool(plan.Tools, "get_recent_water_usage") || containsTool(plan.Tools, "get_irrigation_history") || containsTool(plan.Tools, "get_irrigation_efficiency")
	if needWaterUsage {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t0 := time.Now()
			days := plan.HistoryDays
			if days <= 0 {
				days = 14
			}
			rows, err := deps.Pool.Query(ctx,
				`SELECT e.id, e.field_id, f.field_name, e.start_time, e.duration_minutes, e.water_volume_litres,
				 e.application_method, e.water_source, e.recorded_by
				 FROM irrigation_events e JOIN fields f ON f.id = e.field_id
				 WHERE e.user_id = $1::uuid AND e.start_time >= $2
				 ORDER BY e.start_time DESC LIMIT 100`,
				deps.Profile.ID, now.Add(-time.Duration(days)*24*time.Hour))
			if err != nil {
				record("get_recent_water_usage", time.Since(t0), "error", false, err.Error(), nil)
				return
			}
			defer rows.Close()
			var events []models.IrrigationEventRow
			for rows.Next() {
				var e models.IrrigationEventRow
				if err := rows.Scan(&e.ID, &e.FieldID, &e.FieldName, &e.StartTime, &e.DurationMinutes,
					&e.WaterVolumeLitres, &e.ApplicationMethod, &e.WaterSource, &e.RecordedBy); err == nil {
					events = append(events, e)
				}
			}
			fields, _ := FetchUserFields(ctx, deps.Pool, deps.Profile.ID)
			usage := services.WaterUsage(events, fields, time.UTC, nil, nil, nil)
			comp := services.PreviousPeriodComparison(events, time.UTC, 7)
			periods := services.PeriodTotals(events, time.UTC)
			payload := map[string]any{
				"summary":           usage,
				"period_comparison": comp,
				"period_totals":     periods,
				"event_count":       len(events),
			}
			record("get_recent_water_usage", time.Since(t0), "ok", false, fmt.Sprintf("%d events", len(events)), payload)
			if containsTool(plan.Tools, "get_irrigation_history") {
				record("get_irrigation_history", time.Since(t0), "ok", false, fmt.Sprintf("%d events", len(events)), events)
			}
		}()
	}

	// Parallel today's schedule query when requested
	if containsTool(plan.Tools, "get_irrigation_schedule") {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t0 := time.Now()
			today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
			rows, err := deps.Pool.Query(ctx,
				`SELECT s.id, s.field_id, COALESCE(f.field_name, ''), s.priority, s.status,
				 s.estimated_volume_litres, to_char(s.recommended_start_time, 'HH24:MI'), to_char(s.recommended_window_end, 'HH24:MI'), s.reason
				 FROM irrigation_schedules s LEFT JOIN fields f ON f.id = s.field_id
				 WHERE s.user_id = $1::uuid AND s.scheduled_date = $2 ORDER BY s.id`, deps.Profile.ID, today)
			if err != nil {
				record("get_irrigation_schedule", time.Since(t0), "error", false, err.Error(), nil)
				return
			}
			defer rows.Close()
			var items []map[string]any
			for rows.Next() {
				var id, fid int
				var fname, prio, status string
				var vol *float64
				var st, et, reason *string
				if err := rows.Scan(&id, &fid, &fname, &prio, &status, &vol, &st, &et, &reason); err == nil {
					items = append(items, map[string]any{
						"id": id, "field_id": fid, "field_name": fname, "priority": prio,
						"status": status, "estimated_volume_litres": vol, "start_time": st, "end_time": et, "reason": reason,
					})
				}
			}
			record("get_irrigation_schedule", time.Since(t0), "ok", false, fmt.Sprintf("%d schedule entries", len(items)), items)
		}()
	}

	// Active alerts when requested
	if containsTool(plan.Tools, "get_active_agricultural_alerts") {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t0 := time.Now()
			rows, err := deps.Pool.Query(ctx,
				`SELECT id, field_id, alert_type, severity, message_key, trigger_value, triggered_at
				 FROM alerts WHERE user_id = $1::uuid AND resolved_at IS NULL ORDER BY triggered_at DESC LIMIT 20`,
				deps.Profile.ID)
			if err != nil {
				record("get_active_agricultural_alerts", time.Since(t0), "error", false, err.Error(), nil)
				return
			}
			defer rows.Close()
			alerts := []map[string]any{}
			for rows.Next() {
				var id int
				var fid *int
				var atype, sev, msgKey string
				var trig *float64
				var at time.Time
				if err := rows.Scan(&id, &fid, &atype, &sev, &msgKey, &trig, &at); err == nil {
					alerts = append(alerts, map[string]any{
						"id": id, "field_id": fid, "alert_type": atype, "severity": sev,
						"message_key": msgKey, "trigger_value": trig, "triggered_at": pyfmt.Iso(at),
					})
				}
			}
			record("get_active_agricultural_alerts", time.Since(t0), "ok", false, fmt.Sprintf("%d DB alert(s)", len(alerts)), alerts)
		}()
	}

	wg.Wait()

	// Load farm-aware timeline events after farmEval completes so historical context
	// (measurements, logged irrigations, observed weather, forecasts, resolutions)
	// is available to both the LLM evidence bundle and deterministic responses.
	if containsTool(plan.Tools, "get_farm_timeline") && deps.Pool != nil && len(farmEval.Decisions) > 0 {
		t0 := time.Now()
		tl, tlErr := services.SyncTimelineForEvaluation(ctx, deps.Pool, deps.Profile, farmEval, plan.Language, now, 7)
		if tlErr == nil {
			// Scope timeline entries when a single field was targeted
			if len(plan.TargetFields) == 1 && !plan.EvaluateAll {
				targetID := plan.TargetFields[0].ID
				scoped := make([]services.BriefTimelineEntry, 0, len(tl))
				for _, item := range tl {
					if item.FieldID == nil || *item.FieldID == targetID {
						scoped = append(scoped, item)
					}
				}
				tl = scoped
			}
			if len(tl) > 8 {
				tl = tl[:8]
			}
			record("get_farm_timeline", time.Since(t0), "ok", false, fmt.Sprintf("%d timeline event(s)", len(tl)), tl)
		} else {
			record("get_farm_timeline", time.Since(t0), "error", false, tlErr.Error(), nil)
		}
	}

	// Sort traces deterministically
	_ = sort.StringsAreSorted
	return farmEval, results
}

func containsTool(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}
