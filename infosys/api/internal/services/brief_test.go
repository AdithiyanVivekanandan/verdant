package services

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"verdant/api/internal/models"
)

func ptrF(v float64) *float64 { return &v }
func ptrS(v string) *string   { return &v }

func makeDecision(id int, name, crop string, status FarmerStatus, freshness string, moisture *float64, ageHours *float64, hasCoords bool, rain24 *float64) FieldDecision {
	reliable := freshness == "fresh" || freshness == "delayed" || freshness == "aging"
	actionKind := "view_field"
	switch status {
	case StatusMeasurementNeeded:
		actionKind = "record_reading"
	case StatusSensorAttention, StatusCheckBeforeWatering:
		actionKind = "check_sensor"
	case StatusIrrigationRecommended:
		actionKind = "irrigate"
	case StatusPossibleExcessMoisture:
		actionKind = "inspect_drainage"
	}
	return FieldDecision{
		FieldID:             id,
		FieldName:           name,
		CropType:            crop,
		SoilType:            "Loamy soil",
		AreaAcres:           2.0,
		HasCoordinates:      hasCoords,
		StatusCode:          status,
		StatusLabel:         StatusLabelFor(status),
		ActionKind:          actionKind,
		PlainSummary:        "Summary for " + name,
		CurrentMoisture:     moisture,
		ThresholdLow:        40,
		ThresholdHigh:       70,
		DataFreshness:       freshness,
		DataQualityLabel:    briefHumanAge("en", ageHours),
		ReliableForDecision: reliable,
		ReadingAgeHours:     ageHours,
		WeatherAvailable:    hasCoords && rain24 != nil,
		Forecast24hRainMM:   rain24,
	}
}

func TestComposeFarmBriefSixMixedFieldsAndNoWeatherOrMissing(t *testing.T) {
	now := time.Date(2026, 11, 26, 2, 0, 0, 0, time.UTC) // 07:30 IST (morning)
	eval := FarmEvaluation{
		UserID:      "u-1",
		TotalFields: 6,
		Decisions: []FieldDecision{
			makeDecision(1, "North Tomato Field", "Tomato", StatusSensorAttention, "stale", ptrF(46.5), ptrF(56), false, nil),
			makeDecision(2, "South Zucchini Field", "Zucchini", StatusSensorAttention, "stale", ptrF(55.0), ptrF(74), false, nil),
			makeDecision(3, "East Orchard", "Olive", StatusSensorAttention, "stale", ptrF(69.7), ptrF(216), false, nil),
			makeDecision(4, "North east field", "Rice", StatusSensorAttention, "stale", ptrF(28.4), ptrF(288), true, ptrF(18.5)),
			makeDecision(5, "Demo Zone 3", "Tomato", StatusSensorAttention, "stale", ptrF(85.0), ptrF(144), true, ptrF(2.0)),
			makeDecision(6, "NEW FIELD", "Cotton", StatusMeasurementNeeded, "missing", nil, nil, false, nil),
		},
	}

	prefs := DefaultBriefPreferences("u-1", "en")
	brief := ComposeFarmBrief(BriefComposeInput{
		Now:          now,
		Language:     "en",
		Preferences:  prefs,
		Evaluation:   eval,
		WeatherField: &eval.Decisions[3],
		Activity:     BriefActivityInput{CompletedTodayCount: 1},
	})

	if brief.PeriodWindow != "morning" {
		t.Fatalf("expected morning window at 07:30 IST, got %s", brief.PeriodWindow)
	}
	if brief.Stats.UrgentWateringFields != 0 {
		t.Fatalf("stale readings must never produce urgent watering recommendations, got %d", brief.Stats.UrgentWateringFields)
	}
	if brief.Stats.StaleOrSensorFields != 5 || brief.Stats.MissingReadingFields != 1 || brief.Stats.ImportantTasks != 6 {
		t.Fatalf("unexpected stats: %+v", brief.Stats)
	}
	if !strings.Contains(brief.CollapsedLine1, "6") || !strings.Contains(brief.CollapsedLine1, "North east field") {
		t.Fatalf("collapsed line 1 mismatch: %q", brief.CollapsedLine1)
	}
	if !brief.WeatherInsight.IsVerifiedLocation || len(brief.WeatherInsight.UnverifiedFields) != 4 {
		t.Fatalf("weather verification/unverified list unexpected: %+v", brief.WeatherInsight)
	}
	// Missing field must keep CurrentMoisture nil (never fabricated as 0)
	for _, g := range brief.FieldGroups {
		if g.Kind == "measurement_needed" && g.Fields[0].CurrentMoisture != nil {
			t.Fatalf("missing reading field must keep CurrentMoisture nil")
		}
	}
}

func TestComposeFarmBriefSingleFieldManyFieldsAndNoWeather(t *testing.T) {
	now := time.Date(2026, 11, 26, 14, 0, 0, 0, time.UTC) // 19:30 IST (evening)

	// 1) Single field healthy + no weather coords
	single := FarmEvaluation{
		UserID:      "u-2",
		TotalFields: 1,
		Decisions: []FieldDecision{
			makeDecision(1, "Solo Plot", "Wheat", StatusNoWateringNeeded, "fresh", ptrF(52.0), ptrF(2), false, nil),
		},
	}
	prefs := DefaultBriefPreferences("u-2", "en")
	bSingle := ComposeFarmBrief(BriefComposeInput{
		Now:         now,
		Language:    "en",
		Preferences: prefs,
		Evaluation:  single,
		Activity:    BriefActivityInput{CompletedTodayCount: 1},
	})
	if bSingle.PeriodWindow != "evening" {
		t.Fatalf("expected evening window at 19:30 IST, got %s", bSingle.PeriodWindow)
	}
	if bSingle.WeatherInsight.Available || bSingle.WeatherInsight.IsVerifiedLocation {
		t.Fatalf("expected no verified weather when field has no coordinates")
	}
	if !strings.Contains(bSingle.CollapsedLine1, "up to date") {
		t.Fatalf("expected all readings up to date message, got %q", bSingle.CollapsedLine1)
	}

	// 2) Many fields (10 fields) + scoped preferences (2 preferred fields)
	many := make([]FieldDecision, 0, 10)
	for i := 1; i <= 10; i++ {
		st := StatusNoWateringNeeded
		fr := "fresh"
		if i <= 3 {
			st = StatusIrrigationRecommended
		}
		many = append(many, makeDecision(i, fmt.Sprintf("Plot %d", i), "Rice", st, fr, ptrF(36.0+float64(i)), ptrF(1), true, ptrF(0)))
	}
	prefsScoped := DefaultBriefPreferences("u-3", "en")
	prefsScoped.PreferredFieldIDs = []int{1, 5}
	bScoped := ComposeFarmBrief(BriefComposeInput{
		Now:         now,
		Language:    "en",
		Preferences: prefsScoped,
		Evaluation:  FarmEvaluation{UserID: "u-3", TotalFields: 10, Decisions: many},
	})
	if bScoped.Stats.RegisteredFields != 10 || bScoped.Stats.ScopedFields != 2 {
		t.Fatalf("expected 10 registered / 2 scoped, got %+v", bScoped.Stats)
	}
}

func TestComposeFarmBriefMultilingualHindiAndKannada(t *testing.T) {
	now := time.Date(2026, 11, 26, 3, 0, 0, 0, time.UTC)
	eval := FarmEvaluation{
		UserID:      "u-ml",
		TotalFields: 2,
		Decisions: []FieldDecision{
			makeDecision(1, "North Plot", "Tomato", StatusIrrigationRecommended, "fresh", ptrF(34.0), ptrF(1), true, ptrF(1.0)),
			makeDecision(2, "New Plot", "Cotton", StatusMeasurementNeeded, "missing", nil, nil, false, nil),
		},
	}

	for _, lang := range []string{"hi", "kn"} {
		b := ComposeFarmBrief(BriefComposeInput{
			Now:         now,
			Language:    lang,
			Preferences: DefaultBriefPreferences("u-ml", lang),
			Evaluation:  eval,
		})
		if b.Language != lang || b.CollapsedLine1 == "" || b.SummaryGreeting == "" || len(b.Glossary) < 3 {
			t.Fatalf("incomplete localized brief for %s: %+v", lang, b)
		}
		if len(b.PriorityInsights) == 0 || b.PriorityInsights[0].ExplainPrompt == "" {
			t.Fatalf("expected priority insight with explain_prompt for %s", lang)
		}
	}
}

func TestTimelineDeduplicationAndFingerprintInvalidation(t *testing.T) {
	now := time.Date(2026, 11, 26, 4, 0, 0, 0, time.UTC)
	prefs := DefaultBriefPreferences("u-t", "en")
	prefs.EventUpdatesEnabled = true

	staleEval := FarmEvaluation{
		UserID:      "u-t",
		TotalFields: 1,
		Decisions: []FieldDecision{
			makeDecision(1, "North Field", "Tomato", StatusSensorAttention, "stale", ptrF(45.0), ptrF(60), true, ptrF(12.0)),
		},
	}
	act1 := BriefActivityInput{
		RecentReadings: []models.Reading{
			{ID: 10, FieldID: 1, MoisturePercentage: 45.0, Source: "manual", RecordedAt: now.Add(-60 * time.Hour)},
		},
	}

	cands := BuildTimelineCandidates(staleEval, act1, prefs, now)
	seen := map[string]bool{}
	hasStale := false
	hasRain := false
	for _, c := range cands {
		if seen[c.EventKey] {
			t.Fatalf("duplicate event_key generated: %s", c.EventKey)
		}
		seen[c.EventKey] = true
		if c.EventType == "reading_stale" || c.EventType == "sensor_unavailable" {
			hasStale = true
		}
		if c.EventType == "weather_rain_change" {
			hasRain = true
		}
	}
	if !hasStale || !hasRain {
		t.Fatalf("expected stale and rain events in timeline, got hasStale=%v hasRain=%v", hasStale, hasRain)
	}

	fp1 := BuildBriefFingerprint(staleEval, prefs, act1, "en", "2026-11-26", "morning")

	// Fresh reading arrives -> warning withdrawn & fingerprint invalidated immediately
	freshEval := FarmEvaluation{
		UserID:      "u-t",
		TotalFields: 1,
		Decisions: []FieldDecision{
			makeDecision(1, "North Field", "Tomato", StatusNoWateringNeeded, "fresh", ptrF(52.0), ptrF(0.1), true, ptrF(12.0)),
		},
	}
	act2 := BriefActivityInput{
		CompletedTodayCount: 1,
		RecentReadings: []models.Reading{
			{ID: 11, FieldID: 1, MoisturePercentage: 52.0, Source: "manual", RecordedAt: now.Add(-5 * time.Minute)},
		},
	}
	fp2 := BuildBriefFingerprint(freshEval, prefs, act2, "en", "2026-11-26", "morning")
	if fp1 == fp2 {
		t.Fatalf("fingerprint did not invalidate after fresh reading and completed task")
	}

	candsAfter := BuildTimelineCandidates(freshEval, act2, prefs, now)
	for _, c := range candsAfter {
		if c.EventType == "reading_stale" || c.EventType == "sensor_unavailable" {
			t.Fatalf("fresh reading must withdraw stale timeline warning, still got %s", c.EventType)
		}
	}
}

func TestPrioritisationAndSinceLastVisitChanges(t *testing.T) {
	now := time.Date(2026, 11, 26, 4, 0, 0, 0, time.UTC)
	hrs := 22.0
	evalPrev := FarmEvaluation{
		UserID:      "u-p",
		TotalFields: 2,
		Decisions: []FieldDecision{
			makeDecision(1, "North Tomato", "Tomato", StatusSensorAttention, "stale", ptrF(42.0), ptrF(60), false, nil),
			makeDecision(2, "South Plot", "Wheat", StatusMeasurementNeeded, "missing", nil, nil, false, nil),
		},
	}
	prevBrief := ComposeFarmBrief(BriefComposeInput{
		Now:         now.Add(-4 * time.Hour),
		Language:    "en",
		Preferences: DefaultBriefPreferences("u-p", "en"),
		Evaluation:  evalPrev,
	})

	resolved := makeDecision(1, "North Tomato", "Tomato", StatusNoWateringNeeded, "fresh", ptrF(53.0), ptrF(1.0), false, nil)
	resolved.HoursSinceIrrigation = &hrs
	urgent := makeDecision(2, "South Plot", "Wheat", StatusIrrigationRecommended, "fresh", ptrF(22.0), ptrF(1.0), false, nil)
	urgent.GrowthStage = "flowering"

	evalNow := FarmEvaluation{
		UserID:      "u-p",
		TotalFields: 2,
		Decisions:   []FieldDecision{resolved, urgent},
	}
	briefNow := ComposeFarmBrief(BriefComposeInput{
		Now:           now,
		Language:      "en",
		Preferences:   DefaultBriefPreferences("u-p", "en"),
		Evaluation:    evalNow,
		PreviousBrief: &prevBrief,
	})
	if len(briefNow.PriorityInsights) == 0 || briefNow.PriorityInsights[0].FieldID != 2 {
		t.Fatalf("expected urgent flowering field 2 prioritised first, got %+v", briefNow.PriorityInsights)
	}
	if len(briefNow.ChangesSinceLastVisit) < 2 {
		t.Fatalf("expected resolved + recently watered items in ChangesSinceLastVisit, got %+v", briefNow.ChangesSinceLastVisit)
	}
	nature, label := briefTimelineNature("en", "weather_rain_change", "active")
	if nature != "forecast" || !strings.Contains(strings.ToLower(label), "forecast") {
		t.Fatalf("expected forecast nature/label, got %s/%s", nature, label)
	}
}
