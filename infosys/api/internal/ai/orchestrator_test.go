package ai

import (
	"strings"
	"testing"

	"verdant/api/internal/models"
	"verdant/api/internal/services"
)

func fPtr(v float64) *float64 { return &v }

func TestResolveFieldReferences(t *testing.T) {
	fields := []models.Field{
		{ID: 1, FieldName: "North Tomato Field (Sector 1)", CropType: "Tomato", Location: "Village A"},
		{ID: 2, FieldName: "South Zucchini Field (Sector 2)", CropType: "Zucchini", Location: "Village B"},
		{ID: 3, FieldName: "East Orchard (Sector 3)", CropType: "Olive", Location: "Village C"},
		{ID: 4, FieldName: "North east field", CropType: "Rice", Location: "Coimbatore"},
	}

	// 1. Exact/partial name match
	matched, all, _ := ResolveFieldReferences("How is North east field doing?", fields, nil, nil)
	if all || len(matched) != 1 || matched[0].ID != 4 {
		t.Fatalf("expected field 4, got %+v (all=%v)", matched, all)
	}

	// 2. Orchard lookup
	matched, all, _ = ResolveFieldReferences("What about the orchard?", fields, nil, nil)
	if all || len(matched) != 1 || matched[0].ID != 3 {
		t.Fatalf("expected orchard (ID 3) with all=false, got %+v (all=%v)", matched, all)
	}

	// 3. Hindi directional field resolution
	matched, all, _ = ResolveFieldReferences("क्या आज उत्तर-पूर्व खेत की सिंचाई करनी चाहिए?", fields, nil, nil)
	if all || len(matched) != 1 || matched[0].ID != 4 {
		t.Fatalf("expected Hindi उत्तर-पूर्व to resolve field 4 cleanly, got %+v (all=%v)", matched, all)
	}

	// 4. Ordinal match ("second plot")
	matched, all, _ = ResolveFieldReferences("Check moisture on the second plot", fields, nil, nil)
	if all || len(matched) != 1 || matched[0].ID != 2 {
		t.Fatalf("expected second plot (ID 2), got %+v", matched)
	}

	// 5. Follow-up resolution using session context
	lastID := 4
	sess := &SessionState{LastFieldID: &lastID, LastFieldName: "North east field"}
	matched, _, fromSess := ResolveFieldReferences("What about tomorrow?", fields, sess, nil)
	if !fromSess || len(matched) != 1 || matched[0].ID != 4 {
		t.Fatalf("expected session follow-up to resolve ID 4, got matched=%+v fromSess=%v", matched, fromSess)
	}
}

func TestIntentRecognitionAndOverIrrigationFiltering(t *testing.T) {
	fields := []models.Field{
		{ID: 1, FieldName: "North Tomato Field", CropType: "Tomato"},
		{ID: 3, FieldName: "East Orchard", CropType: "Olive"},
	}
	matched, all, _ := ResolveFieldReferences("Which field is over irrigated?", fields, nil, nil)
	intent, _ := planToolsForQuestion("Which field is over irrigated?", fields, matched, all, "en", false)
	if intent != "over_irrigation" {
		t.Fatalf("expected over_irrigation intent, got %s", intent)
	}

	m2, a2, _ := ResolveFieldReferences("Which field is driest?", fields, nil, nil)
	intentDriest, _ := planToolsForQuestion("Which field is driest?", fields, m2, a2, "en", false)
	if intentDriest != "driest_field" {
		t.Fatalf("expected driest_field intent, got %s", intentDriest)
	}

	m3, a3, _ := ResolveFieldReferences("Which field has the oldest reading?", fields, nil, nil)
	intentOldest, _ := planToolsForQuestion("Which field has the oldest reading?", fields, m3, a3, "en", false)
	if intentOldest != "oldest_or_stale" {
		t.Fatalf("expected oldest_or_stale intent, got %s", intentOldest)
	}

	// Filtering over_irrigation on multi-field eval must not return non-wet fields
	eval := []services.FieldDecision{
		{FieldID: 1, FieldName: "North Tomato", CurrentMoisture: fPtr(46.5), ThresholdLow: 40, ThresholdHigh: 70, DataFreshness: "stale", ReliableForDecision: false},
		{FieldID: 3, FieldName: "East Orchard", CurrentMoisture: fPtr(69.7), ThresholdLow: 25, ThresholdHigh: 65, DataFreshness: "stale", ReliableForDecision: false, OverIrrigationAssessment: "Last reading was high 9 days ago, current status unknown."},
		{FieldID: 4, FieldName: "North east", CurrentMoisture: fPtr(28.4), ThresholdLow: 35, ThresholdHigh: 75, DataFreshness: "stale", ReliableForDecision: false},
	}
	filtered := filterRelevantDecisions("over_irrigation", eval, 0)
	if len(filtered) != 1 || filtered[0].FieldID != 3 {
		t.Fatalf("expected only wet field 3 for over_irrigation, got %+v", filtered)
	}
}

func TestStep1IntentScopingNoFarmDump(t *testing.T) {
	lat, lon := 11.0, 76.9
	fields := []models.Field{
		{ID: 1, FieldName: "North Tomato Field (Sector 1)", CropType: "Tomato"},
		{ID: 2, FieldName: "South Zucchini Field (Sector 2)", CropType: "Zucchini"},
		{ID: 3, FieldName: "East Orchard (Sector 3)", CropType: "Olive"},
		{ID: 4, FieldName: "North east field", CropType: "Rice", Latitude: &lat, Longitude: &lon},
	}

	// 1. General agronomy query must NOT trigger farm evaluation
	mGen, aGen, _ := ResolveFieldReferences("How does mulching help tomato plants?", fields, nil, nil)
	inGen, planGen := planToolsForQuestion("How does mulching help tomato plants?", fields, mGen, aGen, "en", false)
	if inGen != "general_agronomy" || !planGen.SkipFarmEval {
		t.Fatalf("expected general_agronomy with SkipFarmEval=true, got intent=%s skip=%v", inGen, planGen.SkipFarmEval)
	}
	if dec := filterRelevantDecisions(inGen, []services.FieldDecision{{FieldID: 1}}, len(mGen)); len(dec) != 0 {
		t.Fatalf("general_agronomy must return 0 field cards, got %d", len(dec))
	}

	// 2. Ambiguous singular "my field" on multi-field farm triggers polite clarification
	mAmb, aAmb, _ := ResolveFieldReferences("Should I water my field today?", fields, nil, nil)
	inAmb, planAmb := planToolsForQuestion("Should I water my field today?", fields, mAmb, aAmb, "en", false)
	if inAmb != "ambiguous_field" || !planAmb.SkipFarmEval {
		t.Fatalf("expected ambiguous_field clarification, got intent=%s skip=%v", inAmb, planAmb.SkipFarmEval)
	}

	// 3. Specific farmer crop query ("Should I water my tomato plants today?") targets ONLY Tomato field
	mTom, aTom, _ := ResolveFieldReferences("Should I water my tomato plants today?", fields, nil, nil)
	inTom, planTom := planToolsForQuestion("Should I water my tomato plants today?", fields, mTom, aTom, "en", false)
	if inTom == "general_agronomy" || planTom.EvaluateAll || len(planTom.TargetFields) != 1 || planTom.TargetFields[0].ID != 1 {
		t.Fatalf("expected targeted Tomato field only, got intent=%s all=%v targets=%+v", inTom, planTom.EvaluateAll, planTom.TargetFields)
	}

	// 4. Weather query targets ONLY coordinate-verified fields & emits zero unrelated stale sensor warnings
	mW, aW, _ := ResolveFieldReferences("Is rain expected tomorrow?", fields, nil, nil)
	inW, planW := planToolsForQuestion("Is rain expected tomorrow?", fields, mW, aW, "en", false)
	if inW != "weather_irrigation" || len(planW.TargetFields) != 1 || planW.TargetFields[0].ID != 4 {
		t.Fatalf("expected weather query scoped to coordinate field 4, got intent=%s targets=%+v", inW, planW.TargetFields)
	}
	weatherEval := services.FarmEvaluation{
		TotalFields: 4,
		Decisions: []services.FieldDecision{
			{FieldID: 1, FieldName: "North Tomato", HasCoordinates: false, MissingOrStaleWarnings: []string{"Last soil reading is old"}},
			{FieldID: 4, FieldName: "North east field", HasCoordinates: true, WeatherAvailable: true, MissingOrStaleWarnings: []string{"Last soil reading is old"}},
		},
	}
	wFiltered := filterRelevantDecisions("weather_irrigation", weatherEval.Decisions, 0)
	if len(wFiltered) != 1 || wFiltered[0].FieldID != 4 {
		t.Fatalf("expected weather filter to return only located field 4, got %+v", wFiltered)
	}
	warnings, _, _, _, _, _, _ := summarizeDiagnostics("en", "weather_irrigation", services.FarmEvaluation{Decisions: wFiltered}, weatherEval)
	if len(warnings) != 0 {
		t.Fatalf("expected zero stale sensor warnings on valid rain forecast query, got %+v", warnings)
	}

	// 5. Recent irrigation + healthy reading acknowledgment
	hrs := 20.0
	recentEval := services.FarmEvaluation{
		TotalFields: 1,
		Decisions: []services.FieldDecision{
			{
				FieldID:              1,
				FieldName:            "North Tomato Field",
				CropType:             "Tomato",
				StatusCode:           services.StatusNoWateringNeeded,
				DecisionLabel:        "No watering needed",
				ActionPrompt:         "Check again tomorrow",
				CurrentMoisture:      fPtr(54.0),
				ThresholdLow:         40,
				ThresholdHigh:        70,
				DataQualityLabel:     "2 hours ago",
				ReliableForDecision:  true,
				HoursSinceIrrigation: &hrs,
			},
		},
	}
	reply, _ := BuildDeterministicResponse("When was North Tomato Field watered?", "en", "field_lookup", recentEval, recentEval, nil, nil)
	if !strings.Contains(strings.ToLower(reply), "watered 20 hours ago") {
		t.Fatalf("expected response to acknowledge recent watering history, got: %s", reply)
	}
}

func TestSpeechClarificationAndLinkSanitization(t *testing.T) {
	conf := 0.48
	needsClarify, suggested, reply := DetectSpeechClarification("over educated", &conf, "en", nil)
	if !needsClarify || suggested == "" || reply == "" {
		t.Fatalf("expected speech clarification prompt for noisy ASR 'over educated'")
	}

	sanitized := sanitizeMarkdownAndLinks("Open [field](/fields/3) or http://localhost:5173/fields/3 for details")
	if strings.Contains(sanitized, "localhost") || !strings.Contains(sanitized, "/fields/3") {
		t.Fatalf("expected localhost URL stripped into relative path, got: %s", sanitized)
	}
}

func TestDetectLanguage(t *testing.T) {
	if got := DetectLanguage("आज किस खेत को पानी चाहिए?", "en"); got != "hi" {
		t.Fatalf("expected hi, got %s", got)
	}
	if got := DetectLanguage("ಇಂದು ಯಾವ ಹೊಲಕ್ಕೆ ನೀರು ಬೇಕು?", "en"); got != "kn" {
		t.Fatalf("expected kn, got %s", got)
	}
	if got := DetectLanguage("Which field needs water today?", "hi"); got != "hi" {
		t.Fatalf("expected selected hi, got %s", got)
	}
}
