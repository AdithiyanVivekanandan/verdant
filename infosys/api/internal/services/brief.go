package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"verdant/api/internal/models"
)

const (
	BriefDefaultTimezone = "Asia/Kolkata"
	BriefDefaultMorning  = "06:30"
	BriefDefaultEvening  = "18:30"
)

// BriefPreferences stores farmer personalisation for Farm Brief without ever altering
// agronomic thresholds or sensor measurements.
type BriefPreferences struct {
	UserID              string `json:"user_id,omitempty"`
	Timezone            string `json:"timezone"`
	MorningBriefTime    string `json:"morning_brief_time"`
	EveningBriefEnabled bool   `json:"evening_brief_enabled"`
	EveningBriefTime    string `json:"evening_brief_time"`
	PreferredFieldIDs   []int  `json:"preferred_field_ids"`
	EventUpdatesEnabled bool   `json:"event_updates_enabled"`
	VoiceReadoutEnabled bool   `json:"voice_readout_enabled"`
	DetailLevel         string `json:"detail_level"` // "concise" | "detailed"
	PreferredLanguage   string `json:"preferred_language,omitempty"`
	UpdatedAt           string `json:"updated_at,omitempty"`
}

type BriefStats struct {
	RegisteredFields       int `json:"registered_fields"`
	ScopedFields           int `json:"scoped_fields"`
	ImportantTasks         int `json:"important_tasks"`
	CompletedTasksToday    int `json:"completed_tasks_today"`
	UrgentWateringFields   int `json:"urgent_watering_fields"`
	StaleOrSensorFields    int `json:"stale_or_sensor_fields"`
	MissingReadingFields   int `json:"missing_reading_fields"`
	PossibleExcessFields   int `json:"possible_excess_fields"`
	SteadyFields           int `json:"steady_fields"`
	MissingLocationFields  int `json:"missing_location_fields"`
}

type BriefExplainContext struct {
	FieldID            int      `json:"field_id"`
	FieldName          string   `json:"field_name"`
	CropType           string   `json:"crop_type"`
	SoilType           string   `json:"soil_type"`
	GrowthStage        string   `json:"growth_stage,omitempty"`
	CurrentMoisture    *float64 `json:"current_moisture,omitempty"`
	LastReadingAt      *string  `json:"last_reading_at,omitempty"`
	ReadingAgeHours    *float64 `json:"reading_age_hours,omitempty"`
	ThresholdLow       float64  `json:"threshold_low"`
	ThresholdHigh      float64  `json:"threshold_high"`
	Predicted24h       *float64 `json:"predicted_moisture_24h,omitempty"`
	PredictionBaseAt   *string  `json:"prediction_baseline_at,omitempty"`
	FAO56NetMM         *float64 `json:"fao56_net_mm,omitempty"`
	FAO56GrossLitres   *float64 `json:"fao56_gross_litres,omitempty"`
	WeatherAvailable   bool     `json:"weather_available"`
	WeatherFreshness   string   `json:"weather_freshness,omitempty"`
	Forecast24hRainMM  *float64 `json:"forecast_24h_rain_mm,omitempty"`
	StatusCode         string   `json:"status_code"`
	DataFreshness      string   `json:"data_freshness"`
	ReasonInBrief      string   `json:"reason_in_brief"`
	ReliableForDecision bool    `json:"reliable_for_decision"`
}

type BriefInsight struct {
	ID            string              `json:"id"`
	Rank          int                 `json:"rank"`
	Kind          string              `json:"kind"` // irrigation_recommended | check_before_watering | sensor_needs_attention | measurement_needed | possible_excess_moisture | missing_location | weather
	FieldID       int                 `json:"field_id,omitempty"`
	FieldName     string              `json:"field_name,omitempty"`
	Severity      string              `json:"severity"` // urgent | attention | info | ok
	Title         string              `json:"title"`
	Body          string              `json:"body"`
	ActionLabel   string              `json:"action_label"`
	ActionHref    string              `json:"action_href"`
	ActionKind    string              `json:"action_kind"`
	ExplainLabel  string              `json:"explain_label"`
	ExplainPrompt string              `json:"explain_prompt"`
	ExplainCtx    *BriefExplainContext `json:"explain_context,omitempty"`
}

type BriefFieldItem struct {
	FieldID            int                 `json:"field_id"`
	FieldName          string              `json:"field_name"`
	CropType           string              `json:"crop_type"`
	SoilType           string              `json:"soil_type"`
	AreaAcres          float64             `json:"area_acres"`
	HasCoordinates     bool                `json:"has_coordinates"`
	CurrentMoisture    *float64            `json:"current_moisture"`
	ThresholdLow       float64             `json:"threshold_low"`
	ThresholdHigh      float64             `json:"threshold_high"`
	Predicted24h       *float64            `json:"predicted_moisture_24h,omitempty"`
	ReadingAgeHours    *float64            `json:"reading_age_hours,omitempty"`
	HumanAge           string              `json:"human_age"`
	DataFreshness      string              `json:"data_freshness"`
	Reliable           bool                `json:"reliable_for_decision"`
	StatusCode         FarmerStatus        `json:"status_code"`
	StatusLabel        string              `json:"status_label"`
	Summary            string              `json:"summary"`
	ExpandedNote       string              `json:"expanded_note,omitempty"`
	FAO56NetMM         *float64            `json:"fao56_net_mm,omitempty"`
	FAO56GrossLitres   *float64            `json:"fao56_gross_litres,omitempty"`
	ActionLabel        string              `json:"action_label"`
	ActionHref         string              `json:"action_href"`
	ExplainLabel       string              `json:"explain_label"`
	ExplainPrompt      string              `json:"explain_prompt"`
	ExplainCtx         BriefExplainContext `json:"explain_context"`
}

type BriefFieldGroup struct {
	ID            string           `json:"id"`
	Kind          string           `json:"kind"`
	Title         string           `json:"title"`
	Description   string           `json:"description"`
	Severity      string           `json:"severity"`
	Count         int              `json:"count"`
	DefaultOpen   bool             `json:"default_open"`
	Fields        []BriefFieldItem `json:"fields"`
}

type BriefRainBar struct {
	Label    string  `json:"label"`
	RainMM   float64 `json:"rain_mm"`
	RainProb float64 `json:"rain_prob"`
	TempC    float64 `json:"temp_c"`
}

type BriefWeatherInsight struct {
	Available          bool           `json:"available"`
	IsVerifiedLocation bool           `json:"is_verified_location"`
	IsCached           bool           `json:"is_cached"`
	FieldID            int            `json:"field_id,omitempty"`
	FieldName          string         `json:"field_name,omitempty"`
	Location           string         `json:"location,omitempty"`
	TemperatureC       *float64       `json:"temperature_c,omitempty"`
	HumidityPct        *float64       `json:"humidity_pct,omitempty"`
	Conditions         string         `json:"conditions,omitempty"`
	Next24hRainMM      float64        `json:"next_24h_rain_mm"`
	Next24hRainProb    float64        `json:"next_24h_rain_prob"`
	Next72hRainMM      float64        `json:"next_72h_rain_mm"`
	FreshnessLabel     string         `json:"freshness_label"`
	SourceLabel        string         `json:"source_label"`
	RecordedAt         *string        `json:"recorded_at,omitempty"`
	SummaryText        string         `json:"summary_text"`
	UnverifiedFields   []string       `json:"unverified_fields,omitempty"`
	RainBars           []BriefRainBar `json:"rain_bars,omitempty"`
}

type BriefChangeItem struct {
	Kind       string `json:"kind"` // "resolved" | "new_reading" | "watered" | "rain_shift" | "new_alert"
	FieldID    int    `json:"field_id,omitempty"`
	FieldName  string `json:"field_name,omitempty"`
	Title      string `json:"title"`
	Detail     string `json:"detail"`
	ActionHref string `json:"action_href,omitempty"`
}

type BriefTimelineEntry struct {
	ID             int64          `json:"id,omitempty"`
	EventKey       string         `json:"event_key"`
	EventType      string         `json:"event_type"`
	EventNature    string         `json:"event_nature"` // "measurement" | "farmer_action" | "weather_observation" | "forecast" | "recommendation" | "resolution"
	NatureLabel    string         `json:"nature_label"`
	FieldID        *int           `json:"field_id,omitempty"`
	FieldName      string         `json:"field_name,omitempty"`
	Title          string         `json:"title"`
	Description    string         `json:"description"`
	Source         string         `json:"source"`
	OccurredAt     string         `json:"occurred_at"`
	RecordedAt     string         `json:"recorded_at"`
	TimeLabel      string         `json:"time_label"`
	RelevanceScore int            `json:"relevance_score"`
	Status         string         `json:"status"`
	ExpiresAt      *string        `json:"expires_at,omitempty"`
	ActionHref     string         `json:"action_href,omitempty"`
	SupportingData map[string]any `json:"supporting_data,omitempty"`
}

type BriefVisualSeries struct {
	Name   string     `json:"name"`
	Type   string     `json:"type"`
	Unit   string     `json:"unit"`
	Values []*float64 `json:"values"`
	Dashed bool       `json:"dashed,omitempty"`
}

type BriefPrimaryVisual struct {
	ID            string              `json:"id"`
	Title         string              `json:"title"`
	Subtitle      string              `json:"subtitle"`
	Kind          string              `json:"kind"`
	XAxisLabels   []string            `json:"x_axis_labels"`
	YAxisUnit     string              `json:"y_axis_unit"`
	ThresholdLow  *float64            `json:"threshold_low,omitempty"`
	ThresholdHigh *float64            `json:"threshold_high,omitempty"`
	DataFreshness string              `json:"data_freshness,omitempty"`
	Series        []BriefVisualSeries `json:"series"`
}

type BriefFreshnessMeta struct {
	IsStale       bool     `json:"is_stale"`
	HasMissing    bool     `json:"has_missing"`
	WeatherCached bool     `json:"weather_cached"`
	Notes         []string `json:"notes"`
}

type FarmBriefResponse struct {
	RequestID        string               `json:"request_id,omitempty"`
	BriefDate        string               `json:"brief_date"`
	GeneratedAt      string               `json:"generated_at"`
	ExpiresAt        string               `json:"expires_at"`
	Timezone         string               `json:"timezone"`
	Language         string               `json:"language"`
	PeriodWindow     string               `json:"period_window"` // "morning" | "day" | "evening"
	Fingerprint      string               `json:"fingerprint"`
	FromCache        bool                 `json:"from_cache"`
	DetailLevel      string               `json:"detail_level"`
	VoiceReadout     bool                 `json:"voice_readout_enabled"`
	BriefTitle       string               `json:"brief_title"`
	TodayLabel       string               `json:"today_label"`
	UpdatedLabel     string               `json:"updated_label"`
	CollapsedLine1   string               `json:"collapsed_line_1"`
	CollapsedLine2   string               `json:"collapsed_line_2"`
	CollapsedBadge   string               `json:"collapsed_badge"`
	SummaryGreeting  string               `json:"summary_greeting"`
	SummaryIntro     string               `json:"summary_intro"`
	SummaryHeadline  string               `json:"summary_headline"`
	SummaryDetail    string               `json:"summary_detail"`
	Stats                 BriefStats           `json:"stats"`
	ChangesSinceLastVisit []BriefChangeItem    `json:"changes_since_last_visit,omitempty"`
	PriorityInsights      []BriefInsight       `json:"priority_insights"`
	WeatherInsight   BriefWeatherInsight  `json:"weather_insight"`
	FieldGroups      []BriefFieldGroup    `json:"field_groups"`
	Timeline         []BriefTimelineEntry `json:"timeline"`
	PrimaryVisual    *BriefPrimaryVisual  `json:"primary_visual,omitempty"`
	Glossary         []briefGlossaryEntry `json:"glossary"`
	FreshnessMeta    BriefFreshnessMeta   `json:"freshness_meta"`
	Sources          []string             `json:"sources"`
}

type BriefActivityInput struct {
	CompletedTodayCount int
	RecentReadings      []models.Reading
	RecentIrrigations   []models.IrrigationEventRow
	CompletedSchedules  []models.ScheduleRow
	SkippedSchedules    []models.ScheduleRow
	UpdatedFields       []models.Field
	WeatherLastAt       *time.Time
}

type BriefComposeInput struct {
	Now           time.Time
	Language      string
	Preferences   BriefPreferences
	Evaluation    FarmEvaluation
	WeatherField  *FieldDecision
	WeatherSlots  []ForecastSlot
	Activity      BriefActivityInput
	Timeline      []BriefTimelineEntry
	PreviousBrief *FarmBriefResponse
}

type TimelineCandidate struct {
	EventKey       string
	FieldID        *int
	EventType      string
	TitleEN        string
	TitleHI        string
	TitleKN        string
	DescEN         string
	DescHI         string
	DescKN         string
	Source         string
	SupportingData map[string]any
	RelevanceScore int
	ActionHref     string
	OccurredAt     time.Time
	ExpiresAt      *time.Time
	Status         string
}

func DefaultBriefPreferences(userID, language string) BriefPreferences {
	return BriefPreferences{
		UserID:              userID,
		Timezone:            BriefDefaultTimezone,
		MorningBriefTime:    BriefDefaultMorning,
		EveningBriefEnabled: true,
		EveningBriefTime:    BriefDefaultEvening,
		PreferredFieldIDs:   []int{},
		EventUpdatesEnabled: true,
		VoiceReadoutEnabled: false,
		DetailLevel:         "concise",
		PreferredLanguage:   normalizeBriefLang(language),
	}
}

func resolveTimezone(tzName string) (*time.Location, string) {
	clean := strings.TrimSpace(tzName)
	if clean == "" {
		clean = BriefDefaultTimezone
	}
	loc, err := time.LoadLocation(clean)
	if err != nil {
		loc, _ = time.LoadLocation(BriefDefaultTimezone)
		if loc == nil {
			loc = time.FixedZone("IST", 5*3600+30*60)
		}
		return loc, BriefDefaultTimezone
	}
	return loc, clean
}

func parseClockMinutes(hhmm string, fallback int) int {
	parts := strings.Split(strings.TrimSpace(hhmm), ":")
	if len(parts) != 2 {
		return fallback
	}
	var h, m int
	if _, err := fmt.Sscanf(hhmm, "%d:%d", &h, &m); err != nil {
		return fallback
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return fallback
	}
	return h*60 + m
}

func determinePeriodWindow(localNow time.Time, prefs BriefPreferences) string {
	nowMin := localNow.Hour()*60 + localNow.Minute()
	eveningMin := parseClockMinutes(prefs.EveningBriefTime, 18*60+30)
	if prefs.EveningBriefEnabled && nowMin >= eveningMin {
		return "evening"
	}
	if nowMin >= 12*60 {
		return "day"
	}
	return "morning"
}

func BuildBriefFingerprint(eval FarmEvaluation, prefs BriefPreferences, act BriefActivityInput, lang string, localDate string, periodWindow string) string {
	var b strings.Builder
	b.WriteString(localDate)
	b.WriteString("|")
	b.WriteString(periodWindow)
	b.WriteString("|")
	b.WriteString(normalizeBriefLang(lang))
	b.WriteString("|")
	b.WriteString(prefs.DetailLevel)
	b.WriteString("|")
	b.WriteString(prefs.Timezone)
	b.WriteString("|")
	b.WriteString(prefs.MorningBriefTime)
	b.WriteString("|")
	b.WriteString(prefs.EveningBriefTime)
	b.WriteString("|")
	b.WriteString(fmt.Sprintf("ev:%t|", prefs.EveningBriefEnabled))
	b.WriteString(fmt.Sprintf("upd:%t|", prefs.EventUpdatesEnabled))
	for _, id := range prefs.PreferredFieldIDs {
		b.WriteString(fmt.Sprintf("%d,", id))
	}
	b.WriteString(fmt.Sprintf("|comp:%d|irr:%d|w7:%.1f|", act.CompletedTodayCount, len(act.RecentIrrigations), eval.WaterUsedThisWeekL))
	if act.WeatherLastAt != nil {
		b.WriteString("wl:" + act.WeatherLastAt.UTC().Format("200601021504") + "|")
	}
	for _, d := range eval.Decisions {
		moistStr := "nil"
		if d.CurrentMoisture != nil {
			moistStr = fmt.Sprintf("%.1f", *d.CurrentMoisture)
		}
		lastAt := ""
		if d.LastReadingAt != nil {
			lastAt = *d.LastReadingAt
		}
		rainStr := "nil"
		if d.Forecast24hRainMM != nil {
			rainStr = fmt.Sprintf("%.1f", *d.Forecast24hRainMM)
		}
		b.WriteString(fmt.Sprintf("f:%d:%s:%s:%s:%t:%s:%s:%.1f;",
			d.FieldID, d.StatusCode, d.DataFreshness, moistStr, d.HasCoordinates, lastAt, rainStr, d.ThresholdLow))
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:16])
}

func ComposeFarmBrief(input BriefComposeInput) FarmBriefResponse {
	lang := normalizeBriefLang(input.Language)
	if lang == "en" && input.Preferences.PreferredLanguage != "" && input.Language == "" {
		lang = normalizeBriefLang(input.Preferences.PreferredLanguage)
	}
	loc, tzName := resolveTimezone(input.Preferences.Timezone)
	localNow := input.Now.In(loc)
	briefDate := localNow.Format("2006-01-02")
	window := determinePeriodWindow(localNow, input.Preferences)

	allDecisions := input.Evaluation.Decisions
	scoped := filterDecisionsByPreferences(allDecisions, input.Preferences.PreferredFieldIDs)

	var stats BriefStats
	stats.RegisteredFields = len(allDecisions)
	stats.ScopedFields = len(scoped)
	stats.CompletedTasksToday = input.Activity.CompletedTodayCount

	var urgentFields, staleFields, missingFields, excessFields, steadyFields, noLocFields []FieldDecision
	for _, d := range scoped {
		switch d.StatusCode {
		case StatusIrrigationRecommended:
			urgentFields = append(urgentFields, d)
		case StatusCheckBeforeWatering, StatusSensorAttention:
			staleFields = append(staleFields, d)
		case StatusMeasurementNeeded:
			missingFields = append(missingFields, d)
		case StatusPossibleExcessMoisture:
			excessFields = append(excessFields, d)
		default:
			steadyFields = append(steadyFields, d)
		}
		if !d.HasCoordinates {
			noLocFields = append(noLocFields, d)
		}
	}

	stats.UrgentWateringFields = len(urgentFields)
	stats.StaleOrSensorFields = len(staleFields)
	stats.MissingReadingFields = len(missingFields)
	stats.PossibleExcessFields = len(excessFields)
	stats.SteadyFields = len(steadyFields)
	stats.MissingLocationFields = len(noLocFields)
	stats.ImportantTasks = stats.UrgentWateringFields + stats.StaleOrSensorFields + stats.MissingReadingFields + stats.PossibleExcessFields

	scoped = prioritizeBriefFields(scoped, input.Activity)
	weatherInsight := buildWeatherInsight(lang, scoped, input.WeatherField, input.WeatherSlots, localNow)
	priorities := buildPriorityInsights(lang, scoped, weatherInsight)
	fieldGroups := buildFieldGroups(lang, urgentFields, staleFields, missingFields, excessFields, steadyFields, noLocFields)
	primaryVisual := buildPrimaryVisual(lang, scoped)
	changesSince := computeChangesSinceLastVisit(lang, scoped, input.PreviousBrief, input.Activity)

	line1, line2, headline, detail, badge := buildConsistentSummaries(lang, stats, weatherInsight, window)
	greeting, intro, _ := briefGreetingAndIntro(lang, window)

	freshNotes := []string{}
	if stats.StaleOrSensorFields > 0 {
		freshNotes = append(freshNotes, localizedStaleNote(lang, stats.StaleOrSensorFields))
	}
	if stats.MissingReadingFields > 0 {
		freshNotes = append(freshNotes, localizedMissingNote(lang, stats.MissingReadingFields))
	}
	if stats.MissingLocationFields > 0 {
		freshNotes = append(freshNotes, localizedMissingLocationNote(lang, stats.MissingLocationFields))
	}

	sources := []string{"PostgreSQL sensor_readings", "FAO-56 water balance", "Random Forest 24h model"}
	if weatherInsight.Available {
		sources = append(sources, weatherInsight.SourceLabel)
	}

	expires := input.Now.UTC().Add(30 * time.Minute)
	detailLevel := input.Preferences.DetailLevel
	if detailLevel != "detailed" {
		detailLevel = "concise"
	}

	return FarmBriefResponse{
		BriefDate:        briefDate,
		GeneratedAt:      input.Now.UTC().Format(time.RFC3339),
		ExpiresAt:        expires.Format(time.RFC3339),
		Timezone:         tzName,
		Language:         lang,
		PeriodWindow:     window,
		Fingerprint:      BuildBriefFingerprint(input.Evaluation, input.Preferences, input.Activity, lang, briefDate, window),
		FromCache:        false,
		DetailLevel:      detailLevel,
		VoiceReadout:     input.Preferences.VoiceReadoutEnabled,
		BriefTitle:       briefLocalizedTitle(lang),
		TodayLabel:       briefTodayWord(lang),
		UpdatedLabel:     localNow.Format("15:04"),
		CollapsedLine1:   line1,
		CollapsedLine2:   line2,
		CollapsedBadge:   badge,
		SummaryGreeting:  greeting,
		SummaryIntro:     intro,
		SummaryHeadline:  headline,
		SummaryDetail:    detail,
		Stats:                 stats,
		ChangesSinceLastVisit: changesSince,
		PriorityInsights:      priorities,
		WeatherInsight:   weatherInsight,
		FieldGroups:      fieldGroups,
		Timeline:         input.Timeline,
		PrimaryVisual:    primaryVisual,
		Glossary:         briefGlossary(lang),
		FreshnessMeta: BriefFreshnessMeta{
			IsStale:       stats.StaleOrSensorFields > 0,
			HasMissing:    stats.MissingReadingFields > 0,
			WeatherCached: weatherInsight.IsCached,
			Notes:         freshNotes,
		},
		Sources: sources,
	}
}

func filterDecisionsByPreferences(decisions []FieldDecision, preferred []int) []FieldDecision {
	if len(preferred) == 0 {
		return decisions
	}
	allow := make(map[int]bool, len(preferred))
	for _, id := range preferred {
		allow[id] = true
	}
	out := make([]FieldDecision, 0, len(decisions))
	for _, d := range decisions {
		if allow[d.FieldID] {
			out = append(out, d)
		}
	}
	if len(out) == 0 {
		return decisions
	}
	return out
}

func fieldActionHref(d FieldDecision) string {
	switch d.ActionKind {
	case "record_reading":
		return fmt.Sprintf("/readings?field=%d", d.FieldID)
	case "add_location":
		return fmt.Sprintf("/fields/%d/edit", d.FieldID)
	default:
		return fmt.Sprintf("/fields/%d", d.FieldID)
	}
}

func toExplainContext(d FieldDecision, reason string) BriefExplainContext {
	return BriefExplainContext{
		FieldID:             d.FieldID,
		FieldName:           d.FieldName,
		CropType:            d.CropType,
		SoilType:            d.SoilType,
		GrowthStage:         d.GrowthStage,
		CurrentMoisture:     d.CurrentMoisture,
		LastReadingAt:       d.LastReadingAt,
		ReadingAgeHours:     d.ReadingAgeHours,
		ThresholdLow:        d.ThresholdLow,
		ThresholdHigh:       d.ThresholdHigh,
		Predicted24h:        d.PredictedMoisture24h,
		PredictionBaseAt:    d.PredictionBaselineAt,
		FAO56NetMM:          d.FAO56NetMM,
		FAO56GrossLitres:    d.FAO56GrossLitres,
		WeatherAvailable:    d.WeatherAvailable,
		WeatherFreshness:    d.WeatherSourceLabel,
		Forecast24hRainMM:   d.Forecast24hRainMM,
		StatusCode:          string(d.StatusCode),
		DataFreshness:       d.DataFreshness,
		ReasonInBrief:       reason,
		ReliableForDecision: d.ReliableForDecision,
	}
}

// prioritizeBriefFields ranks scoped fields using urgency, reading freshness,
// crop growth-stage sensitivity, upcoming rain, and recent watering activity.
func prioritizeBriefFields(scoped []FieldDecision, act BriefActivityInput) []FieldDecision {
	out := make([]FieldDecision, len(scoped))
	copy(out, scoped)
	scoreOf := func(d FieldDecision) float64 {
		var s float64
		switch d.StatusCode {
		case StatusIrrigationRecommended:
			s += 100
		case StatusPossibleExcessMoisture:
			s += 80
		case StatusSensorAttention:
			s += 65
		case StatusCheckBeforeWatering:
			s += 60
		case StatusMeasurementNeeded:
			s += 50
		default:
			s += 10
		}
		// Reliable measurements rank above unconfirmed ones within same urgency band
		if d.ReliableForDecision {
			s += 12
		}
		// Crop growth-stage sensitivity (mid / flowering / fruiting needs closer water watch)
		gs := StageGroup(&d.GrowthStage)
		if gs == "mid" {
			s += 10
		} else if gs == "development" {
			s += 6
		}
		// Meaningful upcoming rain reduces immediate irrigation urgency
		if d.WeatherAvailable && d.Forecast24hRainMM != nil && *d.Forecast24hRainMM >= 8.0 && d.StatusCode == StatusIrrigationRecommended {
			s -= 15
		}
		// Recently watered & healthy should drop lower in action queue
		if d.HoursSinceIrrigation != nil && *d.HoursSinceIrrigation <= 48 && d.StatusCode == StatusNoWateringNeeded {
			s -= 8
		}
		return s + d.UrgencyScore*0.05
	}
	sort.SliceStable(out, func(i, j int) bool {
		si, sj := scoreOf(out[i]), scoreOf(out[j])
		if si != sj {
			return si > sj
		}
		return out[i].FieldID < out[j].FieldID
	})
	return out
}

// computeChangesSinceLastVisit compares current state against the farmer's previous snapshot
// and recent actions to answer: "What changed since the last time I opened Verdant?"
func computeChangesSinceLastVisit(lang string, scoped []FieldDecision, prev *FarmBriefResponse, act BriefActivityInput) []BriefChangeItem {
	changes := []BriefChangeItem{}
	l := normalizeBriefLang(lang)

	prevByID := map[int]BriefFieldItem{}
	if prev != nil {
		for _, g := range prev.FieldGroups {
			for _, f := range g.Fields {
				prevByID[f.FieldID] = f
			}
		}
	}

	for _, d := range scoped {
		old, hadPrev := prevByID[d.FieldID]
		// 1. Warning resolved since previous brief
		if hadPrev && !old.Reliable && d.ReliableForDecision && d.StatusCode == StatusNoWateringNeeded {
			title := fmt.Sprintf("Resolved: %s", d.FieldName)
			detail := "A fresh soil reading cleared the earlier check warning; moisture is inside the suitable band."
			if l == "hi" {
				title = fmt.Sprintf("सुलझाया गया: %s", d.FieldName)
				detail = "ताज़ा मिट्टी जाँच के बाद पुरानी चेतावनी हट गई है; नमी सही सीमा में है।"
			} else if l == "kn" {
				title = fmt.Sprintf("ಪರಿಹರಿಸಲಾಗಿದೆ: %s", d.FieldName)
				detail = "ತಾಜಾ ಮಣ್ಣಿನ ಅಳತೆಯ ನಂತರ ಹಳೆಯ ಎಚ್ಚರಿಕೆ ನಿವಾರಣೆಯಾಗಿದೆ; ತೇವಾಂಶ ಸೂಕ್ತವಾಗಿದೆ."
			}
			changes = append(changes, BriefChangeItem{
				Kind:       "resolved",
				FieldID:    d.FieldID,
				FieldName:  d.FieldName,
				Title:      title,
				Detail:     detail,
				ActionHref: fmt.Sprintf("/fields/%d", d.FieldID),
			})
		} else if hadPrev && d.CurrentMoisture != nil && old.CurrentMoisture != nil && math.Abs(*d.CurrentMoisture-*old.CurrentMoisture) >= 2.0 {
			// 2. Noticeable moisture change since previous visit
			title := fmt.Sprintf("Soil water updated in %s", d.FieldName)
			detail := fmt.Sprintf("Measured soil water shifted from %.1f%% to %.1f%%.", *old.CurrentMoisture, *d.CurrentMoisture)
			if l == "hi" {
				title = fmt.Sprintf("%s में नमी बदली", d.FieldName)
				detail = fmt.Sprintf("मिट्टी की नमी %.1f%% से बदलकर %.1f%% हुई।", *old.CurrentMoisture, *d.CurrentMoisture)
			} else if l == "kn" {
				title = fmt.Sprintf("%s ತೇವಾಂಶ ಬದಲಾಗಿದೆ", d.FieldName)
				detail = fmt.Sprintf("ಮಣ್ಣಿನ ತೇವಾಂಶ %.1f%% ರಿಂದ %.1f%% ಕ್ಕೆ ಬದಲಾಗಿದೆ.", *old.CurrentMoisture, *d.CurrentMoisture)
			}
			changes = append(changes, BriefChangeItem{
				Kind:       "new_reading",
				FieldID:    d.FieldID,
				FieldName:  d.FieldName,
				Title:      title,
				Detail:     detail,
				ActionHref: fmt.Sprintf("/fields/%d", d.FieldID),
			})
		}

		// 3. Watered recently + fresh in-band reading reassurance
		if d.HoursSinceIrrigation != nil && *d.HoursSinceIrrigation <= 48 && d.ReliableForDecision && d.StatusCode == StatusNoWateringNeeded {
			title := fmt.Sprintf("%s watered recently", d.FieldName)
			detail := fmt.Sprintf("Watered %.0f hours ago. Today's fresh reading (%.1f%%) stays in range — no watering needed.", *d.HoursSinceIrrigation, *d.CurrentMoisture)
			if l == "hi" {
				title = fmt.Sprintf("%s में हाल में सिंचाई हुई", d.FieldName)
				detail = fmt.Sprintf("%.0f घंटे पहले पानी दिया गया था। आज की ताज़ा नमी (%.1f%%) सही सीमा में है।", *d.HoursSinceIrrigation, *d.CurrentMoisture)
			} else if l == "kn" {
				title = fmt.Sprintf("%s ಇತ್ತೀಚೆಗೆ ನೀರು ಹಾಕಲಾಗಿದೆ", d.FieldName)
				detail = fmt.Sprintf("%.0f ಗಂಟೆಗಳ ಹಿಂದೆ ನೀರು ಕೊಡಲಾಗಿದೆ. ಇಂದಿನ ತೇವಾಂಶ (%.1f%%) ಸರಿಯಾಗಿದೆ.", *d.HoursSinceIrrigation, *d.CurrentMoisture)
			}
			changes = append(changes, BriefChangeItem{
				Kind:       "watered",
				FieldID:    d.FieldID,
				FieldName:  d.FieldName,
				Title:      title,
				Detail:     detail,
				ActionHref: fmt.Sprintf("/fields/%d", d.FieldID),
			})
		}
		if len(changes) >= 4 {
			break
		}
	}

	if len(changes) == 0 && act.CompletedTodayCount > 0 {
		title := fmt.Sprintf("%d watering task(s) completed today", act.CompletedTodayCount)
		detail := "Logged today's activity in your farm timeline."
		if l == "hi" {
			title = fmt.Sprintf("आज %d सिंचाई कार्य पूरे हुए", act.CompletedTodayCount)
			detail = "खेत की समयरेखा अपडेट हो गई है।"
		} else if l == "kn" {
			title = fmt.Sprintf("ಇಂದು %d ನೀರಾವರಿ ಕೆಲಸ ಪೂರ್ಣಗೊಂಡಿದೆ", act.CompletedTodayCount)
			detail = "ಹೊಲದ ಚಟುವಟಿಕೆ ದಾಖಲಾಗಿದೆ."
		}
		changes = append(changes, BriefChangeItem{
			Kind:       "watered",
			Title:      title,
			Detail:     detail,
			ActionHref: "/guidance",
		})
	}
	return changes
}

func buildPriorityInsights(lang string, scoped []FieldDecision, weather BriefWeatherInsight) []BriefInsight {
	insights := []BriefInsight{}
	rank := 1

	for _, d := range scoped {
		if d.StatusCode == StatusNoWateringNeeded {
			continue
		}
		sev := "attention"
		if d.StatusCode == StatusIrrigationRecommended {
			sev = "urgent"
		} else if d.StatusCode == StatusMeasurementNeeded {
			sev = "info"
		}

		title := fmt.Sprintf("%s — %s", d.FieldName, briefStatusLabel(lang, d.StatusCode))
		body := d.PlainSummary
		if lang == "hi" {
			body = localizedInsightBodyHI(d)
		} else if lang == "kn" {
			body = localizedInsightBodyKN(d)
		}
		ctx := toExplainContext(d, body)

		insights = append(insights, BriefInsight{
			ID:            fmt.Sprintf("priority-%d-%s", d.FieldID, d.StatusCode),
			Rank:          rank,
			Kind:          string(d.StatusCode),
			FieldID:       d.FieldID,
			FieldName:     d.FieldName,
			Severity:      sev,
			Title:         title,
			Body:          body,
			ActionLabel:   briefActionLabel(lang, d.ActionKind),
			ActionHref:    fieldActionHref(d),
			ActionKind:    d.ActionKind,
			ExplainLabel:  briefFieldExplainLabel(lang),
			ExplainPrompt: briefExplainPrompt(lang, d),
			ExplainCtx:    &ctx,
		})
		rank++
		if len(insights) >= 3 {
			break
		}
	}

	if len(insights) == 0 && weather.Available && weather.Next24hRainMM >= 5 {
		insights = append(insights, BriefInsight{
			ID:           "priority-weather-rain",
			Rank:         1,
			Kind:         "weather",
			FieldID:      weather.FieldID,
			FieldName:    weather.FieldName,
			Severity:     "info",
			Title:        weather.FieldName,
			Body:         weather.SummaryText,
			ActionLabel:  briefActionLabel(lang, "view_field"),
			ActionHref:   "/weather",
			ActionKind:   "view_weather",
			ExplainLabel: briefFieldExplainLabel(lang),
			ExplainPrompt: func() string {
				if lang == "hi" {
					return fmt.Sprintf("%s में आने वाली बारिश (%.1f मिमी) से सिंचाई पर क्या असर पड़ेगा?", weather.FieldName, weather.Next24hRainMM)
				}
				if lang == "kn" {
					return fmt.Sprintf("%s ಹೊಲದಲ್ಲಿ ನಿರೀಕ್ಷಿತ ಮಳೆ (%.1f ಮಿಮೀ) ನೀರಾವರಿ ಮೇಲೆ ಹೇಗೆ ಪರಿಣಾಮ ಬೀರುತ್ತದೆ?", weather.FieldName, weather.Next24hRainMM)
				}
				return fmt.Sprintf("How does upcoming rain near %s (%.1f mm) affect watering today?", weather.FieldName, weather.Next24hRainMM)
			}(),
		})
	}

	return insights
}

func localizedInsightBodyHI(d FieldDecision) string {
	age := briefHumanAge("hi", d.ReadingAgeHours)
	switch d.StatusCode {
	case StatusMeasurementNeeded:
		return "इस खेत के लिए अभी तक मिट्टी की नमी दर्ज नहीं हुई है। पहली जाँच जोड़ें।"
	case StatusIrrigationRecommended:
		if d.CurrentMoisture != nil {
			return fmt.Sprintf("मिट्टी की नमी %.1f%% (%s) है, जो अच्छी सीमा (%.0f–%.0f%%) से कम है।", *d.CurrentMoisture, age, d.ThresholdLow, d.ThresholdHigh)
		}
		return "मिट्टी को आज सिंचाई की आवश्यकता है।"
	case StatusPossibleExcessMoisture:
		if d.CurrentMoisture != nil {
			return fmt.Sprintf("मिट्टी की नमी %.1f%% (%s) सीमा से ऊपर है। अभी पानी न दें।", *d.CurrentMoisture, age)
		}
		return "अधिक नमी की संभावना है, आज सिंचाई रोकें।"
	default:
		if d.CurrentMoisture != nil {
			return fmt.Sprintf("पिछला माप %.1f%% (%s) पुराना है। सिंचाई से पहले मिट्टी या सेंसर जाँचें।", *d.CurrentMoisture, age)
		}
		return "सिंचाई का फैसला करने से पहले मिट्टी या सेंसर की जाँच करें।"
	}
}

func localizedInsightBodyKN(d FieldDecision) string {
	age := briefHumanAge("kn", d.ReadingAgeHours)
	switch d.StatusCode {
	case StatusMeasurementNeeded:
		return "ಈ ಹೊಲಕ್ಕೆ ಇನ್ನೂ ಮಣ್ಣಿನ ತೇವಾಂಶ ದಾಖಲಾಗಿಲ್ಲ. ಮೊದಲ ತಪಾಸಣೆ ಸೇರಿಸಿ."
	case StatusIrrigationRecommended:
		if d.CurrentMoisture != nil {
			return fmt.Sprintf("ಮಣ್ಣಿನ ತೇವಾಂಶ %.1f%% (%s) ಇದ್ದು ಗುರಿ ಮಿತಿಗಿಂತ (%.0f–%.0f%%) ಕಡಿಮೆ ಇದೆ.", *d.CurrentMoisture, age, d.ThresholdLow, d.ThresholdHigh)
		}
		return "ಇಂದು ಈ ಹೊಲಕ್ಕೆ ನೀರು ಕೊಡಲು ಶಿಫಾರಸು ಮಾಡಲಾಗಿದೆ."
	case StatusPossibleExcessMoisture:
		if d.CurrentMoisture != nil {
			return fmt.Sprintf("ಮಣ್ಣಿನ ತೇವಾಂಶ %.1f%% (%s) ಮಿತಿಗಿಂತ ಹೆಚ್ಚಾಗಿದೆ. ಈಗ ನೀರು ಹಾಕಬೇಡಿ.", *d.CurrentMoisture, age)
		}
		return "ಹೆಚ್ಚುವರಿ ತೇವಾಂಶವಿರಬಹುದು, ಇಂದು ನೀರು ನಿಲ್ಲಿಸಿ."
	default:
		if d.CurrentMoisture != nil {
			return fmt.Sprintf("ಕೊನೆಯ ಅಳತೆ %.1f%% (%s) ಹಳೆಯದಾಗಿದೆ. ನೀರು ಕೊಡುವ ಮೊದಲು ಮಣ್ಣು ಅಥವಾ ಸೆನ್ಸರ್ ಪರಿಶೀಲಿಸಿ.", *d.CurrentMoisture, age)
		}
		return "ನೀರು ಕೊಡುವ ಮೊದಲು ಮಣ್ಣು ಅಥವಾ ಸೆನ್ಸರ್ ಪರಿಶೀಲಿಸಿ."
	}
}

func buildWeatherInsight(lang string, scoped []FieldDecision, explicitField *FieldDecision, slots []ForecastSlot, localNow time.Time) BriefWeatherInsight {
	var unverified []string
	var target *FieldDecision
	if explicitField != nil && explicitField.HasCoordinates {
		target = explicitField
	}
	for i := range scoped {
		if !scoped[i].HasCoordinates {
			unverified = append(unverified, scoped[i].FieldName)
		} else if target == nil && scoped[i].WeatherAvailable {
			target = &scoped[i]
		}
	}

	if target == nil || !target.WeatherAvailable {
		msg := "Add location coordinates to a field to see verified local rain forecasts."
		fresh := "No verified coordinates"
		src := "Location required"
		switch lang {
		case "hi":
			msg = "स्थानीय बारिश और तापमान देखने के लिए किसी खेत में स्थान या निर्देशांक जोड़ें।"
			fresh = "स्थान उपलब्ध नहीं"
			src = "स्थान आवश्यक"
		case "kn":
			msg = "ಸ್ಥಳೀಯ ಮಳೆ ಮುನ್ಸೂಚನೆ ನೋಡಲು ಹೊಲದ ಸ್ಥಳವನ್ನು ಸೇರಿಸಿ."
			fresh = "ಸ್ಥಳ ಲಭ್ಯವಿಲ್ಲ"
			src = "ಸ್ಥಳ ಅಗತ್ಯ"
		}
		return BriefWeatherInsight{
			Available:          false,
			IsVerifiedLocation: false,
			FreshnessLabel:     fresh,
			SourceLabel:        src,
			SummaryText:        msg,
			UnverifiedFields:   unverified,
		}
	}

	r24 := 0.0
	if target.Forecast24hRainMM != nil {
		r24 = *target.Forecast24hRainMM
	}
	r72 := 0.0
	if target.Forecast72hRainMM != nil {
		r72 = *target.Forecast72hRainMM
	}
	rProb := 0.0
	if target.Forecast24hRainProb != nil {
		rProb = *target.Forecast24hRainProb
	}

	sourceLabel := "OpenWeatherMap · Field coordinates"
	freshLabel := "Live forecast"
	if target.WeatherCached {
		freshLabel = "Recent cached forecast"
	}
	if lang == "hi" {
		sourceLabel = "OpenWeatherMap · खेत के स्थान पर आधारित"
		if target.WeatherCached {
			freshLabel = "हालिया सहेजा गया मौसम"
		} else {
			freshLabel = "ताज़ा मौसम"
		}
	} else if lang == "kn" {
		sourceLabel = "OpenWeatherMap · ಹೊಲದ ಸ್ಥಳದ ಆಧಾರದ ಮೇಲೆ"
		if target.WeatherCached {
			freshLabel = "ಇತ್ತೀಚೆಗೆ ಉಳಿಸಿದ ಹವಾಮಾನ"
		} else {
			freshLabel = "ತಾಜಾ ಹವಾಮಾನ"
		}
	}

	var summaryText string
	switch lang {
	case "hi":
		if r24 >= 5 {
			summaryText = fmt.Sprintf("%s के पास अगले 24 घंटे में %.1f मिमी बारिश की संभावना है।", target.FieldName, r24)
		} else {
			summaryText = fmt.Sprintf("%s के पास आगे 24 घंटे मौसम सूखा रहने की संभावना है (%.1f मिमी)।", target.FieldName, r24)
		}
	case "kn":
		if r24 >= 5 {
			summaryText = fmt.Sprintf("%s ಹತ್ತಿರ ಮುಂದಿನ 24 ಗಂಟೆಯಲ್ಲಿ %.1f ಮಿಮೀ ಮಳೆ ನಿರೀಕ್ಷಿಸಲಾಗಿದೆ.", target.FieldName, r24)
		} else {
			summaryText = fmt.Sprintf("%s ಹತ್ತಿರ ಮುಂದಿನ 24 ಗಂಟೆ ಒಣ ಹವೆ ನಿರೀಕ್ಷಿಸಲಾಗಿದೆ (%.1f ಮಿಮೀ).", target.FieldName, r24)
		}
	default:
		if r24 >= 5 {
			summaryText = fmt.Sprintf("Rain expected near %s: %.1f mm over the next 24 hours.", target.FieldName, r24)
		} else {
			summaryText = fmt.Sprintf("Dry conditions expected near %s (%.1f mm over 24h).", target.FieldName, r24)
		}
	}

	rainBars := []BriefRainBar{}
	useSlots := slots
	if len(useSlots) == 0 {
		useSlots = target.ForecastSlots
	}
	limit := 6
	if len(useSlots) < limit {
		limit = len(useSlots)
	}
	for i := 0; i < limit; i++ {
		s := useSlots[i]
		lbl := s.HourLabel
		if parsed, err := time.Parse(time.RFC3339, s.Timestamp); err == nil {
			lbl = parsed.In(localNow.Location()).Format("15:04")
		} else if lbl == "" {
			lbl = fmt.Sprintf("+%dh", (i+1)*3)
		}
		rainBars = append(rainBars, BriefRainBar{
			Label:    lbl,
			RainMM:   math.Round(s.ExpectedRainfallMM*10) / 10,
			RainProb: math.Round(s.RainfallProbability),
			TempC:    math.Round(s.Temperature*10) / 10,
		})
	}

	cond := ""
	if target.Conditions != nil {
		cond = *target.Conditions
	}

	return BriefWeatherInsight{
		Available:          true,
		IsVerifiedLocation: true,
		IsCached:           target.WeatherCached,
		FieldID:            target.FieldID,
		FieldName:          target.FieldName,
		Location:           target.Location,
		TemperatureC:       target.TemperatureC,
		HumidityPct:        target.HumidityPct,
		Conditions:         cond,
		Next24hRainMM:      math.Round(r24*10) / 10,
		Next24hRainProb:    math.Round(rProb),
		Next72hRainMM:      math.Round(r72*10) / 10,
		FreshnessLabel:     freshLabel,
		SourceLabel:        sourceLabel,
		RecordedAt:         target.WeatherRecordedAt,
		SummaryText:        summaryText,
		UnverifiedFields:   unverified,
		RainBars:           rainBars,
	}
}

func buildFieldGroups(lang string, urgent, stale, missing, excess, steady, noLoc []FieldDecision) []BriefFieldGroup {
	groups := []BriefFieldGroup{}

	toItems := func(list []FieldDecision, overrideActionKind string) []BriefFieldItem {
		out := make([]BriefFieldItem, 0, len(list))
		for _, d := range list {
			ak := d.ActionKind
			href := fieldActionHref(d)
			if overrideActionKind != "" {
				ak = overrideActionKind
				if overrideActionKind == "add_location" {
					href = fmt.Sprintf("/fields/%d/edit", d.FieldID)
				}
			}
			body := d.PlainSummary
			if lang == "hi" {
				body = localizedInsightBodyHI(d)
			} else if lang == "kn" {
				body = localizedInsightBodyKN(d)
			}
			out = append(out, BriefFieldItem{
				FieldID:          d.FieldID,
				FieldName:        d.FieldName,
				CropType:         d.CropType,
				SoilType:         d.SoilType,
				AreaAcres:        d.AreaAcres,
				HasCoordinates:   d.HasCoordinates,
				CurrentMoisture:  d.CurrentMoisture,
				ThresholdLow:     d.ThresholdLow,
				ThresholdHigh:    d.ThresholdHigh,
				Predicted24h:     d.PredictedMoisture24h,
				ReadingAgeHours:  d.ReadingAgeHours,
				HumanAge:         briefHumanAge(lang, d.ReadingAgeHours),
				DataFreshness:    d.DataFreshness,
				Reliable:         d.ReliableForDecision,
				StatusCode:       d.StatusCode,
				StatusLabel:      briefStatusLabel(lang, d.StatusCode),
				Summary:          body,
				ExpandedNote:     d.ExpandedExplanation,
				FAO56NetMM:       d.FAO56NetMM,
				FAO56GrossLitres: d.FAO56GrossLitres,
				ActionLabel:      briefActionLabel(lang, ak),
				ActionHref:       href,
				ExplainLabel:     briefFieldExplainLabel(lang),
				ExplainPrompt:    briefExplainPrompt(lang, d),
				ExplainCtx:       toExplainContext(d, body),
			})
		}
		return out
	}

	if len(urgent) > 0 {
		title := fmt.Sprintf("%d field(s) need watering today", len(urgent))
		desc := "Soil water is below the safe target band based on recent measurements."
		if lang == "hi" {
			title = fmt.Sprintf("%d खेतों को आज पानी की सलाह है", len(urgent))
			desc = "ताज़ा जाँच के अनुसार नमी फसल की सुरक्षित सीमा से नीचे है।"
		} else if lang == "kn" {
			title = fmt.Sprintf("%d ಹೊಲಗಳಿಗೆ ಇಂದು ನೀರು ಅಗತ್ಯವಿದೆ", len(urgent))
			desc = "ಇತ್ತೀಚಿನ ಅಳತೆಯ ಪ್ರಕಾರ ತೇವಾಂಶ ಗುರಿ ಮಿತಿಗಿಂತ ಕಡಿಮೆ ಇದೆ."
		}
		groups = append(groups, BriefFieldGroup{
			ID: "group-urgent", Kind: "irrigation_recommended", Title: title, Description: desc,
			Severity: "urgent", Count: len(urgent), DefaultOpen: true, Fields: toItems(urgent, ""),
		})
	}

	if len(stale) > 0 {
		sort.SliceStable(stale, func(i, j int) bool {
			hi, hj := 0.0, 0.0
			if stale[i].ReadingAgeHours != nil {
				hi = *stale[i].ReadingAgeHours
			}
			if stale[j].ReadingAgeHours != nil {
				hj = *stale[j].ReadingAgeHours
			}
			return hi > hj
		})
		title := fmt.Sprintf("%d field has an old soil reading", len(stale))
		if len(stale) > 1 {
			title = fmt.Sprintf("%d fields have old soil readings", len(stale))
		}
		desc := "Do not water automatically from old numbers. Check the soil or probe first."
		if lang == "hi" {
			title = fmt.Sprintf("%d खेतों की मिट्टी की जाँच पुरानी है", len(stale))
			desc = "पुरानी रीडिंग के आधार पर सिंचाई न करें, पहले ताज़ा जाँच लें।"
		} else if lang == "kn" {
			title = fmt.Sprintf("%d ಹೊಲಗಳ ಮಣ್ಣಿನ ಅಳತೆ ಹಳೆಯದಾಗಿದೆ", len(stale))
			desc = "ಹಳೆಯ ಅಳತೆಯ ಆಧಾರದ ಮೇಲೆ ನೀರು ಹಾಕಬೇಡಿ, ಮೊದಲು ತಾಜಾ ಪರಿಶೀಲನೆ ಮಾಡಿ."
		}
		groups = append(groups, BriefFieldGroup{
			ID: "group-stale", Kind: "stale_or_sensor", Title: title, Description: desc,
			Severity: "attention", Count: len(stale), DefaultOpen: true, Fields: toItems(stale, ""),
		})
	}

	if len(missing) > 0 {
		title := fmt.Sprintf("%d field needs its first soil reading", len(missing))
		if len(missing) > 1 {
			title = fmt.Sprintf("%d fields need their first soil reading", len(missing))
		}
		desc := "Add an initial moisture reading so Verdant can track crop water needs."
		if lang == "hi" {
			title = fmt.Sprintf("%d खेत में पहली नमी जाँच बाकी है", len(missing))
			desc = "सिंचाई सलाह शुरू करने के लिए पहली मिट्टी नमी दर्ज करें।"
		} else if lang == "kn" {
			title = fmt.Sprintf("%d ಹೊಲಕ್ಕೆ ಮೊದಲ ಮಣ್ಣಿನ ಅಳತೆ ಬೇಕು", len(missing))
			desc = "ಸಲಹೆ ಪ್ರಾರಂಭಿಸಲು ಮೊದಲ ತೇವಾಂಶ ಅಳತೆಯನ್ನು ಸೇರಿಸಿ."
		}
		groups = append(groups, BriefFieldGroup{
			ID: "group-missing", Kind: "measurement_needed", Title: title, Description: desc,
			Severity: "info", Count: len(missing), DefaultOpen: true, Fields: toItems(missing, ""),
		})
	}

	if len(excess) > 0 {
		title := fmt.Sprintf("%d field(s) may have extra soil water", len(excess))
		desc := "Hold irrigation and verify soil drainage."
		if lang == "hi" {
			title = fmt.Sprintf("%d खेतों में पानी ज़्यादा हो सकता है", len(excess))
			desc = "सिंचाई रोककर जल निकासी देखें।"
		} else if lang == "kn" {
			title = fmt.Sprintf("%d ಹೊಲಗಳಲ್ಲಿ ನೀರು ಹೆಚ್ಚಾಗಿರಬಹುದು", len(excess))
			desc = "ನೀರು ನಿಲ್ಲಿಸಿ ನೀರು ಹರಿದುಹೋಗುವ ವ್ಯವಸ್ಥೆ ಪರಿಶೀಲಿಸಿ."
		}
		groups = append(groups, BriefFieldGroup{
			ID: "group-excess", Kind: "possible_excess", Title: title, Description: desc,
			Severity: "attention", Count: len(excess), DefaultOpen: false, Fields: toItems(excess, ""),
		})
	}

	if len(steady) > 0 {
		title := fmt.Sprintf("%d field(s) have up-to-date, healthy moisture", len(steady))
		desc := "No watering action needed right now."
		if lang == "hi" {
			title = fmt.Sprintf("%d खेतों की नमी ताज़ा और सही है", len(steady))
			desc = "अभी पानी देने की ज़रूरत नहीं है।"
		} else if lang == "kn" {
			title = fmt.Sprintf("%d ಹೊಲಗಳಲ್ಲಿ ತೇವಾಂಶ ಸರಿಯಾಗಿದೆ", len(steady))
			desc = "ಈಗ ನೀರು ಕೊಡುವ ಅಗತ್ಯವಿಲ್ಲ."
		}
		groups = append(groups, BriefFieldGroup{
			ID: "group-steady", Kind: "healthy", Title: title, Description: desc,
			Severity: "ok", Count: len(steady), DefaultOpen: false, Fields: toItems(steady, ""),
		})
	}

	if len(noLoc) > 0 {
		title := fmt.Sprintf("%d field(s) missing location coordinates", len(noLoc))
		desc := "Local weather forecasts cannot verify rain until coordinates are added."
		if lang == "hi" {
			title = fmt.Sprintf("%d खेतों का स्थान दर्ज नहीं है", len(noLoc))
			desc = "सही स्थानीय बारिश की जानकारी के लिए खेत का स्थान जोड़ें।"
		} else if lang == "kn" {
			title = fmt.Sprintf("%d ಹೊಲಗಳಿಗೆ ಸ್ಥಳ ಸೇರಿಸಿಲ್ಲ", len(noLoc))
			desc = "ಸ್ಥಳೀಯ ಮಳೆ ಮುನ್ಸೂಚನೆಗೆ ಹೊಲದ ಸ್ಥಳವನ್ನು ಸೇರಿಸಿ."
		}
		groups = append(groups, BriefFieldGroup{
			ID: "group-noloc", Kind: "missing_location", Title: title, Description: desc,
			Severity: "info", Count: len(noLoc), DefaultOpen: false, Fields: toItems(noLoc, "add_location"),
		})
	}

	return groups
}

func buildConsistentSummaries(lang string, stats BriefStats, weather BriefWeatherInsight, window string) (line1, line2, headline, detail, badge string) {
	if stats.ScopedFields == 0 {
		switch lang {
		case "hi":
			return "अभी कोई खेत जुड़ा नहीं है।", "शुरू करने के लिए अपना पहला खेत जोड़ें।", "कोई खेत दर्ज नहीं", "सिंचाई और मौसम सलाह के लिए अपना पहला खेत जोड़ें।", "ब्रीफ"
		case "kn":
			return "ಇನ್ನೂ ಯಾವುದೇ ಹೊಲವನ್ನು ಸೇರಿಸಲಾಗಿಲ್ಲ.", "ಪ್ರಾರಂಭಿಸಲು ನಿಮ್ಮ ಮೊದಲ ಹೊಲವನ್ನು ಸೇರಿಸಿ.", "ಹೊಲಗಳು ಕಂಡುಬಂದಿಲ್ಲ", "ಮಣ್ಣಿನ ತೇವಾಂಶ ಮತ್ತು ಮಳೆ ಮಾಹಿತಿ ಪಡೆಯಲು ಹೊಲವನ್ನು ಸೇರಿಸಿ.", "ಸಾರಾಂಶ"
		default:
			return "No fields are registered yet.", "Add your first field to begin daily soil briefings.", "No fields tracked yet", "Register a field with crop and location to start Farm Brief.", "Setup"
		}
	}

	rainSentence := ""
	if weather.Available && weather.Next24hRainMM >= 5 {
		switch lang {
		case "hi":
			rainSentence = fmt.Sprintf("%s के पास बारिश की संभावना है।", weather.FieldName)
		case "kn":
			rainSentence = fmt.Sprintf("%s ಹತ್ತಿರ ಮಳೆ ನಿರೀಕ್ಷಿತವಾಗಿದೆ.", weather.FieldName)
		default:
			rainSentence = fmt.Sprintf("Rain is expected near %s.", weather.FieldName)
		}
	} else if !weather.Available && stats.MissingLocationFields == stats.ScopedFields {
		switch lang {
		case "hi":
			rainSentence = "स्थानीय मौसम के लिए स्थान जोड़ें।"
		case "kn":
			rainSentence = "ಮಳೆ ಮಾಹಿತಿಗೆ ಸ್ಥಳ ಸೇರಿಸಿ."
		default:
			rainSentence = "Add field location for rain updates."
		}
	}

	checkNeed := stats.StaleOrSensorFields + stats.MissingReadingFields

	switch lang {
	case "hi":
		if stats.UrgentWateringFields > 0 {
			line1 = fmt.Sprintf("%d खेत को आज पानी की सलाह है।", stats.UrgentWateringFields)
		} else if checkNeed > 0 {
			line1 = fmt.Sprintf("%d खेतों की जाँच ज़रूरी है।", checkNeed)
		} else {
			line1 = "आपकी सभी मिट्टी जाँच ताज़ा और ठीक हैं।"
		}
		if rainSentence != "" {
			line1 = strings.TrimSpace(line1 + " " + rainSentence)
		}
		if stats.ImportantTasks > 0 {
			headline = "आज आपके खेतों पर थोड़ा ध्यान देने की ज़रूरत है।"
			line2 = fmt.Sprintf("%d ज़रूरी काम · आज का ब्रीफ देखें", stats.ImportantTasks)
		} else {
			headline = "आज आपके सभी खेत ठीक स्थिति में हैं।"
			line2 = "आज कोई ज़रूरी काम बाकी नहीं · विवरण देखें"
		}
		detail = fmt.Sprintf("%d खेतों में से %d काम ध्यान देने योग्य हैं।", stats.ScopedFields, stats.ImportantTasks)
		if stats.CompletedTasksToday > 0 {
			detail += fmt.Sprintf(" आज %d काम पूरे हुए।", stats.CompletedTasksToday)
		}
		badge = fmt.Sprintf("%d काम", stats.ImportantTasks)
		return line1, line2, headline, detail, badge

	case "kn":
		if stats.UrgentWateringFields > 0 {
			line1 = fmt.Sprintf("%d ಹೊಲಕ್ಕೆ ಇಂದು ನೀರು ಅಗತ್ಯವಿದೆ.", stats.UrgentWateringFields)
		} else if checkNeed > 0 {
			line1 = fmt.Sprintf("%d ಹೊಲಗಳ ಪರಿಶೀಲನೆ ಅಗತ್ಯವಿದೆ.", checkNeed)
		} else {
			line1 = "ನಿಮ್ಮ ಎಲ್ಲಾ ಮಣ್ಣಿನ ಅಳತೆಗಳು ತಾಜಾ ಮತ್ತು ಸರಿಯಾಗಿವೆ."
		}
		if rainSentence != "" {
			line1 = strings.TrimSpace(line1 + " " + rainSentence)
		}
		if stats.ImportantTasks > 0 {
			headline = "ಇಂದು ನಿಮ್ಮ ಹೊಲಗಳಲ್ಲಿ ಸ್ವಲ್ಪ ಗಮನ ಅಗತ್ಯವಿದೆ."
			line2 = fmt.Sprintf("%d ಮುಖ್ಯ ಅಂಶಗಳು · ಇಂದಿನ ವರದಿ ನೋಡಿ", stats.ImportantTasks)
		} else {
			headline = "ಇಂದು ನಿಮ್ಮ ಎಲ್ಲಾ ಹೊಲಗಳು ಸ್ಥಿರವಾಗಿವೆ."
			line2 = "ಇಂದು ತುರ್ತು ಕೆಲಸಗಳಿಲ್ಲ · ವಿವರ ನೋಡಿ"
		}
		detail = fmt.Sprintf("ಒಟ್ಟು %d ಹೊಲಗಳಲ್ಲಿ %d ಮುಖ್ಯ ಅಂಶಗಳಿವೆ.", stats.ScopedFields, stats.ImportantTasks)
		if stats.CompletedTasksToday > 0 {
			detail += fmt.Sprintf(" ಇಂದು %d ಕೆಲಸ ಪೂರ್ಣಗೊಂಡಿದೆ.", stats.CompletedTasksToday)
		}
		badge = fmt.Sprintf("%d ಕೆಲಸ", stats.ImportantTasks)
		return line1, line2, headline, detail, badge

	default:
		if stats.UrgentWateringFields > 0 {
			if stats.UrgentWateringFields == 1 {
				line1 = "1 field needs watering today."
			} else {
				line1 = fmt.Sprintf("%d fields need watering today.", stats.UrgentWateringFields)
			}
		} else if checkNeed > 0 {
			if stats.StaleOrSensorFields > 0 && stats.MissingReadingFields == 0 {
				if stats.StaleOrSensorFields == 1 {
					line1 = "1 field needs checking."
				} else {
					line1 = fmt.Sprintf("%d fields need checking.", stats.StaleOrSensorFields)
				}
			} else if stats.MissingReadingFields > 0 && stats.StaleOrSensorFields == 0 {
				if stats.MissingReadingFields == 1 {
					line1 = "1 field needs its first soil reading."
				} else {
					line1 = fmt.Sprintf("%d fields need their first soil reading.", stats.MissingReadingFields)
				}
			} else {
				line1 = fmt.Sprintf("%d fields need soil checks.", checkNeed)
			}
		} else if stats.PossibleExcessFields > 0 {
			line1 = fmt.Sprintf("%d field(s) may have excess soil water.", stats.PossibleExcessFields)
		} else {
			line1 = "All your soil readings are up to date."
		}

		if rainSentence != "" {
			line1 = line1 + " " + rainSentence
		}

		if stats.ImportantTasks > 0 {
			if stats.ImportantTasks == 1 {
				line2 = "1 important thing to look at · View today's brief"
			} else {
				line2 = fmt.Sprintf("%d important things to look at · View today's brief", stats.ImportantTasks)
			}
			badge = fmt.Sprintf("%d to review", stats.ImportantTasks)
		} else {
			line2 = "No urgent tasks today · View today's brief"
			badge = "All clear"
		}
		if window == "evening" && stats.CompletedTasksToday > 0 {
			line2 = fmt.Sprintf("%d completed today · %s", stats.CompletedTasksToday, line2)
		}

		headline = line1
		detail = fmt.Sprintf("Tracking %d registered fields with %d pending check(s).", stats.ScopedFields, stats.ImportantTasks)
		if stats.CompletedTasksToday > 0 {
			detail += fmt.Sprintf(" %d task(s) completed today.", stats.CompletedTasksToday)
		}
		if stats.UrgentWateringFields > 0 {
			headline = "Watering is needed on your farm today."
		} else if stats.ImportantTasks > 0 {
			headline = "Your fields need a little attention today."
		} else {
			headline = "Your farm looks steady today."
		}
		return line1, line2, headline, detail, badge
	}
}

func buildPrimaryVisual(lang string, scoped []FieldDecision) *BriefPrimaryVisual {
	if len(scoped) == 0 {
		return nil
	}

	top := scoped[0]
	if len(top.RecentReadings) >= 2 {
		n := len(top.RecentReadings)
		start := 0
		if n > 12 {
			start = n - 12
		}
		slice := top.RecentReadings[start:]
		labels := make([]string, 0, len(slice)+1)
		obs := make([]*float64, 0, len(slice)+1)
		pred := make([]*float64, 0, len(slice)+1)
		for _, pt := range slice {
			lbl := pt.RecordedAt
			if parsed, err := time.Parse(time.RFC3339Nano, pt.RecordedAt); err == nil {
				lbl = parsed.Local().Format("02 Jan 15:04")
			}
			labels = append(labels, lbl)
			v := pt.Moisture
			obs = append(obs, &v)
			pred = append(pred, nil)
		}
		if top.PredictedMoisture24h != nil {
			labels = append(labels, "+24h")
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
		title := fmt.Sprintf("%s · Soil moisture vs crop target range", top.FieldName)
		if lang == "hi" {
			title = fmt.Sprintf("%s · मिट्टी की नमी और सही सीमा", top.FieldName)
		} else if lang == "kn" {
			title = fmt.Sprintf("%s · ಮಣ್ಣಿನ ತೇವಾಂಶ ಮತ್ತು ಗುರಿ ಮಿತಿ", top.FieldName)
		}
		series := []BriefVisualSeries{
			{Name: "Measured", Type: "line", Unit: "%", Values: obs},
		}
		if top.PredictedMoisture24h != nil {
			series = append(series, BriefVisualSeries{Name: "24h outlook", Type: "line", Unit: "%", Values: pred, Dashed: true})
		}
		return &BriefPrimaryVisual{
			ID:            fmt.Sprintf("brief-field-%d-moisture", top.FieldID),
			Title:         title,
			Subtitle:      fmt.Sprintf("%s · %s", briefHumanAge(lang, top.ReadingAgeHours), top.DataQualityLabel),
			Kind:          "moisture_prediction",
			XAxisLabels:   labels,
			YAxisUnit:     "%",
			ThresholdLow:  &low,
			ThresholdHigh: &high,
			DataFreshness: briefHumanAge(lang, top.ReadingAgeHours),
			Series:        series,
		}
	}

	// Fallback: single comparison chart across measured fields vs crop minimum threshold
	var labels []string
	var curVals []*float64
	var minVals []*float64
	for _, d := range scoped {
		if d.CurrentMoisture == nil {
			continue
		}
		labels = append(labels, d.FieldName)
		v := *d.CurrentMoisture
		curVals = append(curVals, &v)
		tLow := d.ThresholdLow
		minVals = append(minVals, &tLow)
	}
	if len(labels) == 0 {
		return nil
	}
	title := "Last recorded moisture vs suitable crop minimum"
	sub := "Always check measurement age before watering"
	s1, s2 := "Recorded soil water", "Suitable minimum"
	if lang == "hi" {
		title = "पिछली दर्ज नमी और फसल की न्यूनतम सीमा"
		sub = "पानी देने से पहले माप की उम्र ज़रूर देखें"
		s1, s2 = "दर्ज की गई नमी", "न्यूनतम सही सीमा"
	} else if lang == "kn" {
		title = "ಕೊನೆಯ ತೇವಾಂಶ ಮತ್ತು ಬೆಳೆಯ ಕನಿಷ್ಠ ಮಿತಿ"
		sub = "ನೀರು ಕೊಡುವ ಮೊದಲು ಅಳತೆಯ ಸಮಯ ನೋಡಿ"
		s1, s2 = "ದಾಖಲಾದ ತೇವಾಂಶ", "ಕನಿಷ್ಠ ಸೂಕ್ತ ಮಿತಿ"
	}
	return &BriefPrimaryVisual{
		ID:          "brief-farm-moisture",
		Title:       title,
		Subtitle:    sub,
		Kind:        "irrigation_priority",
		XAxisLabels: labels,
		YAxisUnit:   "%",
		Series: []BriefVisualSeries{
			{Name: s1, Type: "bar", Unit: "%", Values: curVals},
			{Name: s2, Type: "line", Unit: "%", Values: minVals, Dashed: true},
		},
	}
}

// BuildTimelineCandidates converts real observed DB records and status evaluations into
// deterministic, deduplicated timeline events across English, Hindi, and Kannada.
func BuildTimelineCandidates(eval FarmEvaluation, act BriefActivityInput, prefs BriefPreferences, now time.Time) []TimelineCandidate {
	loc, _ := resolveTimezone(prefs.Timezone)
	localNow := now.In(loc)
	todayKey := localNow.Format("2006-01-02")
	candidates := []TimelineCandidate{}

	fieldMap := make(map[int]FieldDecision, len(eval.Decisions))
	for _, d := range eval.Decisions {
		fieldMap[d.FieldID] = d
	}

	// 1. Scheduled morning/evening brief milestones
	window := determinePeriodWindow(localNow, prefs)
	morningMin := parseClockMinutes(prefs.MorningBriefTime, 6*60+30)
	if localNow.Hour()*60+localNow.Minute() >= morningMin || window == "day" || window == "evening" {
		morningAt := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), morningMin/60, morningMin%60, 0, 0, loc)
		exp := morningAt.Add(18 * time.Hour)
		candidates = append(candidates, TimelineCandidate{
			EventKey:       fmt.Sprintf("brief_morning:%s:%s", eval.UserID, todayKey),
			EventType:      "morning_brief",
			TitleEN:        "Morning brief prepared",
			TitleHI:        "सुबह का फार्म ब्रीफ तैयार",
			TitleKN:        "ಬೆಳಗಿನ ಹೊಲದ ವರದಿ ಸಿದ್ಧವಾಗಿದೆ",
			DescEN:         fmt.Sprintf("Reviewed %d field(s) at your %s schedule.", eval.TotalFields, prefs.MorningBriefTime),
			DescHI:         fmt.Sprintf("आपके %s समय के अनुसार %d खेतों की स्थिति जाँची गई।", prefs.MorningBriefTime, eval.TotalFields),
			DescKN:         fmt.Sprintf("ನಿಮ್ಮ %s ಸಮಯದ ಪ್ರಕಾರ %d ಹೊಲಗಳ ಸ್ಥಿತಿ ಪರಿಶೀಲಿಸಲಾಗಿದೆ.", prefs.MorningBriefTime, eval.TotalFields),
			Source:         "farm_brief",
			RelevanceScore: 45,
			ActionHref:     "/",
			OccurredAt:     morningAt.UTC(),
			ExpiresAt:      &exp,
			Status:         "active",
		})
	}

	if prefs.EveningBriefEnabled && window == "evening" {
		eveningMin := parseClockMinutes(prefs.EveningBriefTime, 18*60+30)
		eveningAt := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), eveningMin/60, eveningMin%60, 0, 0, loc)
		exp := eveningAt.Add(14 * time.Hour)
		candidates = append(candidates, TimelineCandidate{
			EventKey:       fmt.Sprintf("brief_evening:%s:%s", eval.UserID, todayKey),
			EventType:      "evening_brief",
			TitleEN:        "Evening farm wrap-up",
			TitleHI:        "शाम का खेती सारांश",
			TitleKN:        "ಸಂಜೆಯ ಹೊಲದ ಸಾರಾಂಶ",
			DescEN:         fmt.Sprintf("%d task(s) completed today; %d field(s) remain for follow-up.", act.CompletedTodayCount, eval.SensorNeedsAttentionCount+eval.CheckBeforeWateringCount+eval.IrrigationRecommendedCount),
			DescHI:         fmt.Sprintf("आज %d काम पूरे हुए; %d खेतों पर आगे ध्यान देना बाकी है।", act.CompletedTodayCount, eval.SensorNeedsAttentionCount+eval.CheckBeforeWateringCount+eval.IrrigationRecommendedCount),
			DescKN:         fmt.Sprintf("ಇಂದು %d ಕೆಲಸ ಪೂರ್ಣಗೊಂಡಿದೆ; %d ಹೊಲಗಳನ್ನು ಮುಂದೆ ಗಮನಿಸಬೇಕು.", act.CompletedTodayCount, eval.SensorNeedsAttentionCount+eval.CheckBeforeWateringCount+eval.IrrigationRecommendedCount),
			Source:         "farm_brief",
			RelevanceScore: 55,
			ActionHref:     "/",
			OccurredAt:     eveningAt.UTC(),
			ExpiresAt:      &exp,
			Status:         "active",
		})
	}

	if !prefs.EventUpdatesEnabled {
		return candidates
	}

	// 2. Real soil readings received (from last 14 days so history is honest and grounded)
	for _, r := range act.RecentReadings {
		fid := r.FieldID
		fName := fmt.Sprintf("Field %d", r.FieldID)
		if r.FieldName != nil && *r.FieldName != "" {
			fName = *r.FieldName
		} else if d, ok := fieldMap[r.FieldID]; ok {
			fName = d.FieldName
		}
		srcLabel := "Manual check"
		if r.Source == "iot_sensor" || r.Source == "iot_probe" {
			srcLabel = "Field sensor"
		}
		candidates = append(candidates, TimelineCandidate{
			EventKey:       fmt.Sprintf("reading:%d", r.ID),
			FieldID:        &fid,
			EventType:      "soil_reading_received",
			TitleEN:        fmt.Sprintf("Soil moisture logged in %s (%.1f%%)", fName, r.MoisturePercentage),
			TitleHI:        fmt.Sprintf("%s में मिट्टी की नमी दर्ज (%.1f%%)", fName, r.MoisturePercentage),
			TitleKN:        fmt.Sprintf("%s ನಲ್ಲಿ ಮಣ್ಣಿನ ತೇವಾಂಶ ದಾಖಲಾಗಿದೆ (%.1f%%)", fName, r.MoisturePercentage),
			DescEN:         fmt.Sprintf("Source: %s", srcLabel),
			DescHI:         fmt.Sprintf("स्रोत: %s", srcLabel),
			DescKN:         fmt.Sprintf("ಮೂಲ: %s", srcLabel),
			Source:         "sensor_readings",
			SupportingData: map[string]any{"moisture_percentage": r.MoisturePercentage, "reading_id": r.ID},
			RelevanceScore: 72,
			ActionHref:     fmt.Sprintf("/fields/%d", r.FieldID),
			OccurredAt:     r.RecordedAt.UTC(),
			Status:         "active",
		})
	}

	// 3. Stale reading / sensor unavailable alerts (deduplicated per field + date bucket)
	for _, d := range eval.Decisions {
		fid := d.FieldID
		if d.DataFreshness == "stale" {
			evType := "reading_stale"
			if len(d.SensorIdentifiers) > 0 {
				evType = "sensor_unavailable"
			}
			occurred := now.UTC()
			if d.LastReadingAt != nil {
				if parsed, err := time.Parse(time.RFC3339, *d.LastReadingAt); err == nil {
					occurred = parsed.Add(48 * time.Hour)
					if len(d.SensorIdentifiers) > 0 {
						occurred = parsed.Add(24 * time.Hour)
					}
					if occurred.After(now.UTC()) {
						occurred = now.UTC()
					}
				}
			}
			ageEN := briefHumanAge("en", d.ReadingAgeHours)
			ageHI := briefHumanAge("hi", d.ReadingAgeHours)
			ageKN := briefHumanAge("kn", d.ReadingAgeHours)

			candidates = append(candidates, TimelineCandidate{
				EventKey:       fmt.Sprintf("stale_state:%s:%d:%s", eval.UserID, d.FieldID, todayKey),
				FieldID:        &fid,
				EventType:      evType,
				TitleEN:        fmt.Sprintf("Fresh check needed for %s", d.FieldName),
				TitleHI:        fmt.Sprintf("%s के लिए ताज़ा जाँच ज़रूरी", d.FieldName),
				TitleKN:        fmt.Sprintf("%s ಗೆ ತಾಜಾ ಪರಿಶೀಲನೆ ಅಗತ್ಯ", d.FieldName),
				DescEN:         fmt.Sprintf("Last measurement was %s.", ageEN),
				DescHI:         fmt.Sprintf("पिछला माप %s था।", ageHI),
				DescKN:         fmt.Sprintf("ಕೊನೆಯ ಅಳತೆ %s ಇತ್ತು.", ageKN),
				Source:         "farm_brief",
				SupportingData: map[string]any{"reading_age_hours": d.ReadingAgeHours},
				RelevanceScore: 85,
				ActionHref:     fmt.Sprintf("/readings?field=%d", d.FieldID),
				OccurredAt:     occurred,
				Status:         "active",
			})
		}

		// 4. Meaningful rain forecast alert (> 8 mm in 24h)
		if d.WeatherAvailable && d.Forecast24hRainMM != nil && *d.Forecast24hRainMM >= 8.0 {
			r24 := *d.Forecast24hRainMM
			candidates = append(candidates, TimelineCandidate{
				EventKey:       fmt.Sprintf("rain_forecast:%d:%s:%.0f", d.FieldID, todayKey, math.Floor(r24/5)*5),
				FieldID:        &fid,
				EventType:      "weather_rain_change",
				TitleEN:        fmt.Sprintf("Rain expected near %s (%.1f mm)", d.FieldName, r24),
				TitleHI:        fmt.Sprintf("%s के पास बारिश की संभावना (%.1f मिमी)", d.FieldName, r24),
				TitleKN:        fmt.Sprintf("%s ಹತ್ತಿರ ಮಳೆ ನಿರೀಕ್ಷಿತ (%.1f ಮಿಮೀ)", d.FieldName, r24),
				DescEN:         "Hold watering if soil is not dry.",
				DescHI:         "यदि मिट्टी सूखी नहीं है तो अभी पानी रोकें।",
				DescKN:         "ಮಣ್ಣು ಒಣಗಿಲ್ಲದಿದ್ದರೆ ನೀರು ಹಾಕುವುದನ್ನು ನಿಲ್ಲಿಸಿ.",
				Source:         "weather_records",
				SupportingData: map[string]any{"rain_24h_mm": r24},
				RelevanceScore: 80,
				ActionHref:     "/weather",
				OccurredAt:     now.UTC(),
				Status:         "active",
			})
		}
	}

	// 5. Recorded irrigation events & completed / skipped schedule tasks
	for _, ev := range act.RecentIrrigations {
		fid := ev.FieldID
		fName := fmt.Sprintf("Field %d", ev.FieldID)
		if ev.FieldName != nil && *ev.FieldName != "" {
			fName = *ev.FieldName
		}
		volTxtEN := "unmeasured volume"
		volTxtHI := "बिना मापा पानी"
		volTxtKN := "ಅಳೆಯದ ಪ್ರಮಾಣ"
		if ev.WaterVolumeLitres != nil {
			volTxtEN = fmt.Sprintf("%.0f L delivered", *ev.WaterVolumeLitres)
			volTxtHI = fmt.Sprintf("%.0f लीटर पानी दिया गया", *ev.WaterVolumeLitres)
			volTxtKN = fmt.Sprintf("%.0f ಲೀಟರ್ ನೀರು ನೀಡಲಾಗಿದೆ", *ev.WaterVolumeLitres)
		}
		candidates = append(candidates, TimelineCandidate{
			EventKey:       fmt.Sprintf("irrigation:%d", ev.ID),
			FieldID:        &fid,
			EventType:      "irrigation_recorded",
			TitleEN:        fmt.Sprintf("Watering logged in %s", fName),
			TitleHI:        fmt.Sprintf("%s में सिंचाई दर्ज की गई", fName),
			TitleKN:        fmt.Sprintf("%s ನಲ್ಲಿ ನೀರಾವರಿ ದಾಖಲಾಗಿದೆ", fName),
			DescEN:         volTxtEN,
			DescHI:         volTxtHI,
			DescKN:         volTxtKN,
			Source:         "irrigation_events",
			SupportingData: map[string]any{"water_volume_litres": ev.WaterVolumeLitres},
			RelevanceScore: 76,
			ActionHref:     fmt.Sprintf("/fields/%d", ev.FieldID),
			OccurredAt:     ev.StartTime.UTC(),
			Status:         "completed",
		})
	}

	for _, sc := range act.CompletedSchedules {
		fid := sc.FieldID
		fName := fmt.Sprintf("Field %d", sc.FieldID)
		if sc.FieldName != nil && *sc.FieldName != "" {
			fName = *sc.FieldName
		}
		when := sc.ScheduledDate.UTC()
		if sc.CompletedAt != nil {
			when = sc.CompletedAt.UTC()
		}
		candidates = append(candidates, TimelineCandidate{
			EventKey:       fmt.Sprintf("task_completed:%d", sc.ID),
			FieldID:        &fid,
			EventType:      "task_completed",
			TitleEN:        fmt.Sprintf("Watering task completed in %s", fName),
			TitleHI:        fmt.Sprintf("%s का सिंचाई कार्य पूरा हुआ", fName),
			TitleKN:        fmt.Sprintf("%s ನೀರಾವರಿ ಕೆಲಸ ಪೂರ್ಣಗೊಂಡಿದೆ", fName),
			DescEN:         "Schedule marked completed.",
			DescHI:         "निर्धारित कार्य पूर्ण दर्ज किया गया।",
			DescKN:         "ನಿಗದಿತ ಕೆಲಸ ಪೂರ್ಣವಾಗಿದೆ ಎಂದು ಗುರುತಿಸಲಾಗಿದೆ.",
			Source:         "irrigation_schedules",
			RelevanceScore: 78,
			ActionHref:     fmt.Sprintf("/fields/%d", sc.FieldID),
			OccurredAt:     when,
			Status:         "completed",
		})
	}

	for _, sc := range act.SkippedSchedules {
		fid := sc.FieldID
		fName := fmt.Sprintf("Field %d", sc.FieldID)
		if sc.FieldName != nil && *sc.FieldName != "" {
			fName = *sc.FieldName
		}
		candidates = append(candidates, TimelineCandidate{
			EventKey:       fmt.Sprintf("task_skipped:%d", sc.ID),
			FieldID:        &fid,
			EventType:      "task_postponed",
			TitleEN:        fmt.Sprintf("Watering postponed in %s", fName),
			TitleHI:        fmt.Sprintf("%s में सिंचाई स्थगित की गई", fName),
			TitleKN:        fmt.Sprintf("%s ನಲ್ಲಿ ನೀರಾವರಿ ಮುಂದೂಡಲಾಗಿದೆ", fName),
			DescEN:         "Task postponed by farmer.",
			DescHI:         "किसान द्वारा कार्य टाला गया।",
			DescKN:         "ರೈತರಿಂದ ಕೆಲಸ ಮುಂದೂಡಲಾಗಿದೆ.",
			Source:         "irrigation_schedules",
			RelevanceScore: 60,
			ActionHref:     fmt.Sprintf("/fields/%d", sc.FieldID),
			OccurredAt:     sc.ScheduledDate.UTC(),
			Status:         "completed",
		})
	}

	// 6. Field coordinate / crop updates within 48h
	for _, f := range act.UpdatedFields {
		if now.Sub(f.UpdatedAt) > 48*time.Hour {
			continue
		}
		fid := f.ID
		if f.Latitude != nil && f.Longitude != nil {
			candidates = append(candidates, TimelineCandidate{
				EventKey:       fmt.Sprintf("field_updated:%d:%s", f.ID, f.UpdatedAt.UTC().Format("2006010215")),
				FieldID:        &fid,
				EventType:      "field_location_updated",
				TitleEN:        fmt.Sprintf("Field details updated for %s", f.FieldName),
				TitleHI:        fmt.Sprintf("%s का स्थान या फसल विवरण अपडेट हुआ", f.FieldName),
				TitleKN:        fmt.Sprintf("%s ಹೊಲದ ವಿವರ ನವೀಕರಿಸಲಾಗಿದೆ", f.FieldName),
				DescEN:         fmt.Sprintf("%s (%s)", f.CropType, f.GrowthStage),
				DescHI:         fmt.Sprintf("%s (%s)", f.CropType, f.GrowthStage),
				DescKN:         fmt.Sprintf("%s (%s)", f.CropType, f.GrowthStage),
				Source:         "fields",
				RelevanceScore: 68,
				ActionHref:     fmt.Sprintf("/fields/%d", f.ID),
				OccurredAt:     f.UpdatedAt.UTC(),
				Status:         "active",
			})
		}
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].OccurredAt.After(candidates[j].OccurredAt)
	})
	return candidates
}

func localizedStaleNote(lang string, n int) string {
	switch lang {
	case "hi":
		return fmt.Sprintf("%d खेतों की मिट्टी रीडिंग पुरानी होने के कारण पानी की मात्रा अभी नहीं गिनी गई है।", n)
	case "kn":
		return fmt.Sprintf("%d ಹೊಲಗಳ ಮಣ್ಣಿನ ಅಳತೆ ಹಳೆಯದಾಗಿರುವುದರಿಂದ ನೀರಿನ ಪ್ರಮಾಣವನ್ನು ತಾತ್ಕಾಲಿಕವಾಗಿ ತಡೆಹಿಡಿಯಲಾಗಿದೆ.", n)
	default:
		return fmt.Sprintf("Watering volume advice is paused for %d field(s) until a fresh soil check is saved.", n)
	}
}

func localizedMissingNote(lang string, n int) string {
	switch lang {
	case "hi":
		return fmt.Sprintf("%d खेत में अभी तक कोई मिट्टी जाँच नहीं है।", n)
	case "kn":
		return fmt.Sprintf("%d ಹೊಲಕ್ಕೆ ಇನ್ನೂ ಯಾವುದೇ ಮಣ್ಣಿನ ತಪಾಸಣೆ ದಾಖಲಾಗಿಲ್ಲ.", n)
	default:
		return fmt.Sprintf("%d field(s) have no soil reading saved yet (never assumed as zero).", n)
	}
}

func localizedMissingLocationNote(lang string, n int) string {
	switch lang {
	case "hi":
		return fmt.Sprintf("%d खेतों के स्थान निर्देशांक न होने से स्थानीय बारिश नहीं जाँची जा सकी।", n)
	case "kn":
		return fmt.Sprintf("%d ಹೊಲಗಳಿಗೆ ಸ್ಥಳ ಸೇರಿಸದ ಕಾರಣ ಸ್ಥಳೀಯ ಮಳೆ ಪರಿಶೀಲಿಸಲು ಸಾಧ್ಯವಾಗಿಲ್ಲ.", n)
	default:
		return fmt.Sprintf("Weather cannot verify rain for %d field(s) missing coordinates.", n)
	}
}

// GetBriefPreferences loads or initializes farmer_brief_preferences.
func GetBriefPreferences(ctx context.Context, pool *pgxpool.Pool, userID, fallbackLang string) (BriefPreferences, error) {
	prefs := DefaultBriefPreferences(userID, fallbackLang)
	if pool == nil {
		return prefs, nil
	}
	var fieldIDs []int32
	var updated time.Time
	err := pool.QueryRow(ctx,
		`SELECT timezone, morning_brief_time, evening_brief_enabled, evening_brief_time,
		        COALESCE(preferred_field_ids, '{}'), event_updates_enabled, voice_readout_enabled,
		        detail_level, updated_at
		 FROM farmer_brief_preferences WHERE user_id = $1::uuid`, userID).
		Scan(&prefs.Timezone, &prefs.MorningBriefTime, &prefs.EveningBriefEnabled, &prefs.EveningBriefTime,
			&fieldIDs, &prefs.EventUpdatesEnabled, &prefs.VoiceReadoutEnabled, &prefs.DetailLevel, &updated)
	if err == nil {
		prefs.PreferredFieldIDs = make([]int, len(fieldIDs))
		for i, id := range fieldIDs {
			prefs.PreferredFieldIDs[i] = int(id)
		}
		prefs.UpdatedAt = updated.UTC().Format(time.RFC3339)
		return prefs, nil
	}
	return prefs, nil
}

// UpsertBriefPreferences saves farmer Farm Brief preferences and invalidates cached snapshots.
func UpsertBriefPreferences(ctx context.Context, pool *pgxpool.Pool, prefs BriefPreferences) (BriefPreferences, error) {
	_, tzClean := resolveTimezone(prefs.Timezone)
	prefs.Timezone = tzClean
	if prefs.DetailLevel != "detailed" {
		prefs.DetailLevel = "concise"
	}
	if parseClockMinutes(prefs.MorningBriefTime, -1) < 0 {
		prefs.MorningBriefTime = BriefDefaultMorning
	}
	if parseClockMinutes(prefs.EveningBriefTime, -1) < 0 {
		prefs.EveningBriefTime = BriefDefaultEvening
	}
	pgIDs := make([]int32, len(prefs.PreferredFieldIDs))
	for i, id := range prefs.PreferredFieldIDs {
		pgIDs[i] = int32(id)
	}
	var updated time.Time
	err := pool.QueryRow(ctx,
		`INSERT INTO farmer_brief_preferences (
		   user_id, timezone, morning_brief_time, evening_brief_enabled, evening_brief_time,
		   preferred_field_ids, event_updates_enabled, voice_readout_enabled, detail_level, updated_at
		 ) VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, NOW())
		 ON CONFLICT (user_id) DO UPDATE SET
		   timezone = EXCLUDED.timezone,
		   morning_brief_time = EXCLUDED.morning_brief_time,
		   evening_brief_enabled = EXCLUDED.evening_brief_enabled,
		   evening_brief_time = EXCLUDED.evening_brief_time,
		   preferred_field_ids = EXCLUDED.preferred_field_ids,
		   event_updates_enabled = EXCLUDED.event_updates_enabled,
		   voice_readout_enabled = EXCLUDED.voice_readout_enabled,
		   detail_level = EXCLUDED.detail_level,
		   updated_at = NOW()
		 RETURNING updated_at`,
		prefs.UserID, prefs.Timezone, prefs.MorningBriefTime, prefs.EveningBriefEnabled, prefs.EveningBriefTime,
		pgIDs, prefs.EventUpdatesEnabled, prefs.VoiceReadoutEnabled, prefs.DetailLevel).Scan(&updated)
	if err != nil {
		return prefs, err
	}
	prefs.UpdatedAt = updated.UTC().Format(time.RFC3339)
	InvalidateUserBrief(ctx, pool, prefs.UserID)
	return prefs, nil
}

// InvalidateUserBrief marks cached briefing snapshots expired for userID while keeping prior
// payloads intact so "What changed since last visit?" can compare against the previous snapshot.
func InvalidateUserBrief(ctx context.Context, pool *pgxpool.Pool, userID string) {
	if pool == nil || strings.TrimSpace(userID) == "" {
		return
	}
	_, _ = pool.Exec(ctx,
		`UPDATE farm_brief_snapshots SET expires_at = NOW() - INTERVAL '1 second' WHERE user_id = $1::uuid`, userID)
}

func loadBriefActivity(ctx context.Context, pool *pgxpool.Pool, userID string, loc *time.Location, now time.Time) BriefActivityInput {
	var act BriefActivityInput
	if pool == nil {
		return act
	}
	localNow := now.In(loc)
	todayStartUTC := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc).UTC()
	since14d := now.UTC().AddDate(0, 0, -14)

	_ = pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM irrigation_schedules
		 WHERE user_id = $1::uuid AND status = 'completed' AND completed_at >= $2`, userID, todayStartUTC).
		Scan(&act.CompletedTodayCount)

	if rows, err := pool.Query(ctx,
		`SELECT r.id, r.field_id, f.field_name, r.moisture_percentage, r.source, r.recorded_at
		 FROM sensor_readings r
		 JOIN fields f ON f.id = r.field_id
		 WHERE f.user_id = $1::uuid AND r.recorded_at >= $2
		 ORDER BY r.recorded_at DESC LIMIT 20`, userID, since14d); err == nil {
		defer rows.Close()
		for rows.Next() {
			var r models.Reading
			if err := rows.Scan(&r.ID, &r.FieldID, &r.FieldName, &r.MoisturePercentage, &r.Source, &r.RecordedAt); err == nil {
				act.RecentReadings = append(act.RecentReadings, r)
			}
		}
	}

	if rows, err := pool.Query(ctx,
		`SELECT e.id, e.field_id, f.field_name, e.start_time, e.water_volume_litres
		 FROM irrigation_events e
		 JOIN fields f ON f.id = e.field_id
		 WHERE e.user_id = $1::uuid AND e.start_time >= $2
		 ORDER BY e.start_time DESC LIMIT 15`, userID, since14d); err == nil {
		defer rows.Close()
		for rows.Next() {
			var ev models.IrrigationEventRow
			if err := rows.Scan(&ev.ID, &ev.FieldID, &ev.FieldName, &ev.StartTime, &ev.WaterVolumeLitres); err == nil {
				act.RecentIrrigations = append(act.RecentIrrigations, ev)
			}
		}
	}

	if rows, err := pool.Query(ctx,
		`SELECT s.id, s.field_id, f.field_name, s.scheduled_date, s.status, s.completed_at
		 FROM irrigation_schedules s
		 JOIN fields f ON f.id = s.field_id
		 WHERE s.user_id = $1::uuid AND s.scheduled_date >= $2::date AND s.status IN ('completed', 'skipped')
		 ORDER BY s.updated_at DESC LIMIT 15`, userID, since14d.Format("2006-01-02")); err == nil {
		defer rows.Close()
		for rows.Next() {
			var sc models.ScheduleRow
			if err := rows.Scan(&sc.ID, &sc.FieldID, &sc.FieldName, &sc.ScheduledDate, &sc.Status, &sc.CompletedAt); err == nil {
				if sc.Status == "completed" {
					act.CompletedSchedules = append(act.CompletedSchedules, sc)
				} else {
					act.SkippedSchedules = append(act.SkippedSchedules, sc)
				}
			}
		}
	}

	if rows, err := pool.Query(ctx,
		`SELECT id, field_name, latitude, longitude, crop_type, growth_stage, updated_at
		 FROM fields WHERE user_id = $1::uuid ORDER BY updated_at DESC LIMIT 15`, userID); err == nil {
		defer rows.Close()
		for rows.Next() {
			var f models.Field
			if err := rows.Scan(&f.ID, &f.FieldName, &f.Latitude, &f.Longitude, &f.CropType, &f.GrowthStage, &f.UpdatedAt); err == nil {
				act.UpdatedFields = append(act.UpdatedFields, f)
			}
		}
	}

	return act
}

// SyncAndLoadTimeline persists candidate timeline events idempotently, resolves stale warnings
// when fresh readings arrive, and returns localized chronological entries.
func SyncAndLoadTimeline(ctx context.Context, pool *pgxpool.Pool, userID string, eval FarmEvaluation, act BriefActivityInput, prefs BriefPreferences, lang string, now time.Time, days int) ([]BriefTimelineEntry, error) {
	if days <= 0 {
		days = 7
	}
	loc, _ := resolveTimezone(prefs.Timezone)
	candidates := BuildTimelineCandidates(eval, act, prefs, now)

	// Automatically resolve old stale/sensor_unavailable timeline entries for any field that is now fresh
	// and emit a clear Resolution entry when an active check alert was cleared.
	if pool != nil {
		for _, d := range eval.Decisions {
			if d.DataFreshness == "fresh" {
				res, _ := pool.Exec(ctx,
					`UPDATE farm_timeline_events SET status = 'resolved'
					 WHERE user_id = $1::uuid AND field_id = $2
					 AND event_type IN ('reading_stale', 'sensor_unavailable') AND status = 'active'`,
					userID, d.FieldID)
				if res.RowsAffected() > 0 {
					fid := d.FieldID
					candidates = append(candidates, TimelineCandidate{
						EventKey:       fmt.Sprintf("warning_resolved:%s:%d:%s", userID, d.FieldID, now.In(loc).Format("2006-01-02")),
						FieldID:        &fid,
						EventType:      "warning_resolved",
						TitleEN:        fmt.Sprintf("Check warning cleared for %s", d.FieldName),
						TitleHI:        fmt.Sprintf("%s की पुरानी चेतावनी हटी", d.FieldName),
						TitleKN:        fmt.Sprintf("%s ಹಳೆಯ ಎಚ್ಚರಿಕೆ ನಿವಾರಣೆಯಾಗಿದೆ", d.FieldName),
						DescEN:         "Fresh soil measurement recorded; earlier check reminder resolved.",
						DescHI:         "ताज़ा मिट्टी नमी माप दर्ज होने से पिछली जाँच चेतावनी समाप्त हुई।",
						DescKN:         "ತಾಜಾ ಮಣ್ಣಿನ ಅಳತೆ ದಾಖಲಾಗಿದ್ದರಿಂದ ಹಳೆಯ ಪರಿಶೀಲನಾ ಸೂಚನೆ ನಿವಾರಣೆಯಾಗಿದೆ.",
						Source:         "sensor_readings",
						RelevanceScore: 86,
						ActionHref:     fmt.Sprintf("/fields/%d", d.FieldID),
						OccurredAt:     now.UTC(),
						Status:         "resolved",
					})
				}
			}
		}

		for _, c := range candidates {
			supJSON, _ := json.Marshal(c.SupportingData)
			_, _ = pool.Exec(ctx,
				`INSERT INTO farm_timeline_events (
				   event_key, user_id, field_id, event_type,
				   title_en, title_hi, title_kn, desc_en, desc_hi, desc_kn,
				   source, supporting_data, relevance_score, action_href, occurred_at, expires_at, status
				 ) VALUES ($1, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12::jsonb, $13, $14, $15, $16, $17)
				 ON CONFLICT (event_key) DO UPDATE SET
				   title_en = EXCLUDED.title_en,
				   title_hi = EXCLUDED.title_hi,
				   title_kn = EXCLUDED.title_kn,
				   desc_en = EXCLUDED.desc_en,
				   desc_hi = EXCLUDED.desc_hi,
				   desc_kn = EXCLUDED.desc_kn,
				   supporting_data = EXCLUDED.supporting_data,
				   relevance_score = EXCLUDED.relevance_score,
				   status = EXCLUDED.status`,
				c.EventKey, userID, c.FieldID, c.EventType,
				c.TitleEN, c.TitleHI, c.TitleKN, c.DescEN, c.DescHI, c.DescKN,
				c.Source, string(supJSON), c.RelevanceScore, c.ActionHref, c.OccurredAt, c.ExpiresAt, c.Status)
		}

		since := now.UTC().AddDate(0, 0, -days)
		rows, err := pool.Query(ctx,
			`SELECT t.id, t.event_key, t.event_type, t.field_id, COALESCE(f.field_name, ''),
			        t.title_en, t.title_hi, t.title_kn, t.desc_en, t.desc_hi, t.desc_kn,
			        t.source, t.supporting_data, t.relevance_score, COALESCE(t.action_href, ''),
			        t.occurred_at, t.recorded_at, t.expires_at, t.status
			 FROM farm_timeline_events t
			 LEFT JOIN fields f ON f.id = t.field_id
			 WHERE t.user_id = $1::uuid AND t.occurred_at >= $2
			   AND t.status <> 'expired'
			 ORDER BY t.occurred_at DESC, t.relevance_score DESC
			 LIMIT 30`, userID, since)
		if err == nil {
			defer rows.Close()
			entries := []BriefTimelineEntry{}
			for rows.Next() {
				var e BriefTimelineEntry
				var tEN, tHI, tKN, dEN, dHI, dKN string
				var supRaw []byte
				var occ, rec time.Time
				var exp *time.Time
				if scanErr := rows.Scan(&e.ID, &e.EventKey, &e.EventType, &e.FieldID, &e.FieldName,
					&tEN, &tHI, &tKN, &dEN, &dHI, &dKN, &e.Source, &supRaw, &e.RelevanceScore,
					&e.ActionHref, &occ, &rec, &exp, &e.Status); scanErr == nil {
					switch normalizeBriefLang(lang) {
					case "hi":
						e.Title, e.Description = tHI, dHI
					case "kn":
						e.Title, e.Description = tKN, dKN
					default:
						e.Title, e.Description = tEN, dEN
					}
					_ = json.Unmarshal(supRaw, &e.SupportingData)
					e.OccurredAt = occ.UTC().Format(time.RFC3339)
					e.RecordedAt = rec.UTC().Format(time.RFC3339)
					e.TimeLabel = occ.In(loc).Format("02 Jan, 15:04")
					if exp != nil {
						s := exp.UTC().Format(time.RFC3339)
						e.ExpiresAt = &s
					}
					e.EventNature, e.NatureLabel = briefTimelineNature(lang, e.EventType, e.Status)
					entries = append(entries, e)
				}
			}
			return entries, nil
		}
	}

	// Fallback pure in-memory conversion if pool is nil (tests)
	entries := make([]BriefTimelineEntry, 0, len(candidates))
	for _, c := range candidates {
		title, desc := c.TitleEN, c.DescEN
		switch normalizeBriefLang(lang) {
		case "hi":
			title, desc = c.TitleHI, c.DescHI
		case "kn":
			title, desc = c.TitleKN, c.DescKN
		}
		nature, natureLabel := briefTimelineNature(lang, c.EventType, c.Status)
		entries = append(entries, BriefTimelineEntry{
			EventKey:       c.EventKey,
			EventType:      c.EventType,
			EventNature:    nature,
			NatureLabel:    natureLabel,
			FieldID:        c.FieldID,
			Title:          title,
			Description:    desc,
			Source:         c.Source,
			OccurredAt:     c.OccurredAt.UTC().Format(time.RFC3339),
			RecordedAt:     now.UTC().Format(time.RFC3339),
			TimeLabel:      c.OccurredAt.In(loc).Format("02 Jan, 15:04"),
			RelevanceScore: c.RelevanceScore,
			Status:         c.Status,
			ActionHref:     c.ActionHref,
			SupportingData: c.SupportingData,
		})
	}
	return entries, nil
}

// GetOrBuildFarmBrief computes or returns a valid cached structured FarmBriefResponse.
func GetOrBuildFarmBrief(ctx context.Context, pool *pgxpool.Pool, weatherSvc *WeatherService, profile *models.Profile, reqLang string, forceRefresh bool, now time.Time) (FarmBriefResponse, error) {
	prefs, _ := GetBriefPreferences(ctx, pool, profile.ID, profile.PreferredLanguage)
	lang := normalizeBriefLang(reqLang)
	if reqLang == "" {
		lang = normalizeBriefLang(profile.PreferredLanguage)
	}
	loc, _ := resolveTimezone(prefs.Timezone)
	localNow := now.In(loc)
	briefDate := localNow.Format("2006-01-02")
	window := determinePeriodWindow(localNow, prefs)

	// Fast cache hit before expensive multi-field weather/DB re-evaluation;
	// every mutation handler marks snapshots expired via InvalidateUserBrief.
	if !forceRefresh && pool != nil {
		var rawPayload []byte
		var exp time.Time
		qErr := pool.QueryRow(ctx,
			`SELECT payload, expires_at FROM farm_brief_snapshots
			 WHERE user_id = $1::uuid AND brief_date = $2::date AND language = $3`,
			profile.ID, briefDate, lang).Scan(&rawPayload, &exp)
		if qErr == nil && now.UTC().Before(exp) {
			var cached FarmBriefResponse
			if uErr := json.Unmarshal(rawPayload, &cached); uErr == nil {
				cached.FromCache = true
				return cached, nil
			}
		}
	}

	eval, err := EvaluateFarmDecisions(ctx, pool, weatherSvc, profile.ID, 0, now)
	if err != nil {
		return FarmBriefResponse{}, err
	}
	act := loadBriefActivity(ctx, pool, profile.ID, loc, now)

	var weatherTarget *FieldDecision
	var weatherSlots []ForecastSlot
	scoped := filterDecisionsByPreferences(eval.Decisions, prefs.PreferredFieldIDs)
	for i := range scoped {
		if scoped[i].HasCoordinates && scoped[i].WeatherAvailable {
			weatherTarget = &scoped[i]
			break
		}
	}
	if weatherTarget != nil && weatherSvc != nil {
		fField := models.Field{
			ID:        weatherTarget.FieldID,
			FieldName: weatherTarget.FieldName,
			Location:  weatherTarget.Location,
		}
		if row := findFieldModel(ctx, pool, weatherTarget.FieldID); row != nil {
			fField = *row
		}
		fc := weatherSvc.GetForecast(ctx, fField, false)
		if fc.Available {
			weatherSlots = fc.Hourly
		}
	}

	fp := BuildBriefFingerprint(eval, prefs, act, lang, briefDate, window)

	// Return cached snapshot immediately if fingerprint matches and snapshot hasn't expired
	if !forceRefresh && pool != nil {
		var rawPayload []byte
		var storedFP string
		var exp time.Time
		qErr := pool.QueryRow(ctx,
			`SELECT fingerprint, payload, expires_at FROM farm_brief_snapshots
			 WHERE user_id = $1::uuid AND brief_date = $2::date AND language = $3`,
			profile.ID, briefDate, lang).Scan(&storedFP, &rawPayload, &exp)
		if qErr == nil && storedFP == fp && now.UTC().Before(exp) {
			var cached FarmBriefResponse
			if uErr := json.Unmarshal(rawPayload, &cached); uErr == nil {
				cached.FromCache = true
				return cached, nil
			}
		}
	}

	// Fetch most recent distinct prior snapshot to compute "What changed since last visit?"
	var prevBrief *FarmBriefResponse
	if pool != nil {
		var prevRaw []byte
		if pErr := pool.QueryRow(ctx,
			`SELECT payload FROM farm_brief_snapshots
			 WHERE user_id = $1::uuid AND language = $2 AND fingerprint <> $3
			 ORDER BY generated_at DESC LIMIT 1`,
			profile.ID, lang, fp).Scan(&prevRaw); pErr == nil {
			var parsed FarmBriefResponse
			if uErr := json.Unmarshal(prevRaw, &parsed); uErr == nil {
				prevBrief = &parsed
			}
		}
	}

	timeline, _ := SyncAndLoadTimeline(ctx, pool, profile.ID, eval, act, prefs, lang, now, 7)

	brief := ComposeFarmBrief(BriefComposeInput{
		Now:           now,
		Language:      lang,
		Preferences:   prefs,
		Evaluation:    eval,
		WeatherField:  weatherTarget,
		WeatherSlots:  weatherSlots,
		Activity:      act,
		Timeline:      timeline,
		PreviousBrief: prevBrief,
	})

	if pool != nil {
		if bytes, mErr := json.Marshal(brief); mErr == nil {
			exp, _ := time.Parse(time.RFC3339, brief.ExpiresAt)
			_, _ = pool.Exec(ctx,
				`INSERT INTO farm_brief_snapshots (user_id, brief_date, language, fingerprint, payload, generated_at, expires_at)
				 VALUES ($1::uuid, $2::date, $3, $4, $5::jsonb, NOW(), $6)
				 ON CONFLICT (user_id, brief_date, language) DO UPDATE SET
				   fingerprint = EXCLUDED.fingerprint,
				   payload = EXCLUDED.payload,
				   generated_at = NOW(),
				   expires_at = EXCLUDED.expires_at`,
				profile.ID, briefDate, lang, brief.Fingerprint, string(bytes), exp)
		}
	}

	return brief, nil
}

// GetBriefTimeline evaluates current farm state alongside recent DB activity
// and returns localized chronological timeline entries.
func GetBriefTimeline(ctx context.Context, pool *pgxpool.Pool, weatherSvc *WeatherService, profile *models.Profile, reqLang string, days int, now time.Time) ([]BriefTimelineEntry, BriefPreferences, error) {
	lang := normalizeBriefLang(reqLang)
	if reqLang == "" {
		lang = normalizeBriefLang(profile.PreferredLanguage)
	}
	prefs, _ := GetBriefPreferences(ctx, pool, profile.ID, lang)
	loc, _ := resolveTimezone(prefs.Timezone)
	eval, err := EvaluateFarmDecisions(ctx, pool, weatherSvc, profile.ID, 0, now)
	if err != nil {
		return nil, prefs, err
	}
	act := loadBriefActivity(ctx, pool, profile.ID, loc, now)
	entries, err := SyncAndLoadTimeline(ctx, pool, profile.ID, eval, act, prefs, lang, now, days)
	return entries, prefs, err
}

// SyncTimelineForEvaluation reuses an existing FarmEvaluation to sync and load timeline
// entries without re-evaluating every field.
func SyncTimelineForEvaluation(ctx context.Context, pool *pgxpool.Pool, profile *models.Profile, eval FarmEvaluation, reqLang string, now time.Time, days int) ([]BriefTimelineEntry, error) {
	lang := normalizeBriefLang(reqLang)
	if reqLang == "" && profile != nil {
		lang = normalizeBriefLang(profile.PreferredLanguage)
	}
	prefs, _ := GetBriefPreferences(ctx, pool, profile.ID, lang)
	loc, _ := resolveTimezone(prefs.Timezone)
	act := loadBriefActivity(ctx, pool, profile.ID, loc, now)
	return SyncAndLoadTimeline(ctx, pool, profile.ID, eval, act, prefs, lang, now, days)
}

func findFieldModel(ctx context.Context, pool *pgxpool.Pool, fieldID int) *models.Field {
	if pool == nil {
		return nil
	}
	var f models.Field
	err := pool.QueryRow(ctx,
		`SELECT id, user_id::text, field_name, farmer_name, location, village, district, state,
		        latitude, longitude, area_acres, crop_type, soil_type, growth_stage
		 FROM fields WHERE id = $1`, fieldID).
		Scan(&f.ID, &f.UserID, &f.FieldName, &f.FarmerName, &f.Location, &f.Village, &f.District, &f.State,
			&f.Latitude, &f.Longitude, &f.AreaAcres, &f.CropType, &f.SoilType, &f.GrowthStage)
	if err != nil {
		return nil
	}
	return &f
}
