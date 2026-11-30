package ai

import (
	"strings"
	"testing"

	"verdant/api/internal/models"
	"verdant/api/internal/services"
)

func TestMultilingualVocabularyAndCodeSwitching(t *testing.T) {
	lat, lon := 11.0168, 76.9558
	fields := []models.Field{
		{ID: 1, FieldName: "North Tomato Field (Sector 1)", CropType: "Tomato", Location: "Village A"},
		{ID: 2, FieldName: "South Zucchini Field (Sector 2)", CropType: "Zucchini", Location: "Village B"},
		{ID: 3, FieldName: "East Orchard (Sector 3)", CropType: "Olive", Location: "Village C"},
		{ID: 4, FieldName: "North east field", CropType: "Rice", Location: "Coimbatore", Latitude: &lat, Longitude: &lon},
	}

	cases := []struct {
		name         string
		prompt       string
		requested    string
		wantLang     string
		wantFieldID  int
		wantEvaluate bool
	}{
		{
			name:         "Hindi agricultural irrigation question",
			prompt:       "आज टमाटर वाले खेत में पानी देना चाहिए?",
			requested:    "en",
			wantLang:     "hi",
			wantFieldID:  1,
			wantEvaluate: false,
		},
		{
			name:         "Code-switched English field + Hindi question",
			prompt:       "Tomato field में मिट्टी की नमी कितनी है?",
			requested:    "en",
			wantLang:     "hi",
			wantFieldID:  1,
			wantEvaluate: false,
		},
		{
			name:         "Kannada directional + crop question",
			prompt:       "North east field ಗೆ ಇಂದು ನೀರು ಬೇಕಾ?",
			requested:    "en",
			wantLang:     "kn",
			wantFieldID:  4,
			wantEvaluate: false,
		},
		{
			name:         "Kannada driest field comparison",
			prompt:       "ಯಾವ ಹೊಲ ಹೆಚ್ಚು ಒಣಗಿದೆ?",
			requested:    "kn",
			wantLang:     "kn",
			wantFieldID:  0,
			wantEvaluate: true,
		},
		{
			name:         "Hindi farm overview preserves requested language across turns",
			prompt:       "मेरे खेतों की आज की स्थिति कैसी है?",
			requested:    "hi",
			wantLang:     "hi",
			wantFieldID:  0,
			wantEvaluate: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lang := DetectLanguage(tc.prompt, tc.requested)
			if lang != tc.wantLang {
				t.Fatalf("DetectLanguage(%q, %q) = %s, want %s", tc.prompt, tc.requested, lang, tc.wantLang)
			}

			matched, evalAll, _ := ResolveFieldReferences(tc.prompt, fields, nil, nil)
			if tc.wantFieldID > 0 {
				if evalAll || len(matched) != 1 || matched[0].ID != tc.wantFieldID {
					t.Fatalf("expected single field %d, got matched=%+v (evalAll=%v)", tc.wantFieldID, matched, evalAll)
				}
			}

			_, plan := planToolsForQuestion(tc.prompt, fields, matched, evalAll, lang, false)
			if plan.EvaluateAll != tc.wantEvaluate {
				t.Fatalf("expected EvaluateAll=%v, got %v", tc.wantEvaluate, plan.EvaluateAll)
			}
		})
	}
}

func TestMultilingualASRPhoneticsAndConfirmation(t *testing.T) {
	lowConf := 0.50

	for _, tc := range []struct {
		msg      string
		lang     string
		wantHint string
	}{
		{"over educated", "hi", "ज़्यादा पानी"},
		{"over educated", "kn", "ಅತಿಯಾಗಿ ನೀರು"},
		{"or chard", "hi", "ऑर्चर्ड"},
		{"or chard", "kn", "ಆರ್ಚರ್ಡ್"},
		{"नमी बताओ", "hi", "पुष्टि"},
		{"ತೇವಾಂಶ ಹೇಳಿ", "kn", "ದೃಢೀಕರಿಸಲು"},
	} {
		needsClarify, suggested, reply := DetectSpeechClarification(tc.msg, &lowConf, tc.lang, nil)
		if !needsClarify || suggested == "" || !strings.Contains(reply, tc.wantHint) {
			t.Fatalf("ASR %s/%q -> needsClarify=%v suggested=%q reply=%q (want hint %q)",
				tc.lang, tc.msg, needsClarify, suggested, reply, tc.wantHint)
		}
	}

	for _, aff := range []string{"yes", "haan", "हाँ", "ಹೌದು"} {
		if !isAffirmativeReply(aff) {
			t.Fatalf("expected affirmative recognition for %q", aff)
		}
	}
}

func TestMultilingualDeterministicNumbersUnitsAndSafety(t *testing.T) {
	eval := services.FarmEvaluation{
		TotalFields: 1,
		Decisions: []services.FieldDecision{
			{
				FieldID:             1,
				FieldName:           "North Tomato Field (Sector 1)",
				CropType:            "Tomato",
				StatusCode:          services.StatusCheckBeforeWatering,
				StatusLabel:         "Check before watering",
				CurrentMoisture:     fPtr(46.5),
				ThresholdLow:        40,
				ThresholdHigh:       70,
				DataQualityLabel:    "3 days ago",
				ReliableForDecision: false,
				ActionPrompt:        "Check soil first",
			},
		},
	}

	// Hindi must use Devanagari, preserve 46.5% / 40–70%, and avoid raw English badge text or RF jargon
	hiReply, _ := BuildDeterministicResponse("टमाटर वाले खेत में नमी कितनी है?", "hi", "field_lookup", eval, eval, nil, nil)
	if !strings.Contains(hiReply, "46.5%") || !strings.Contains(hiReply, "40–70%") {
		t.Fatalf("expected Hindi reply to preserve measured percent & range, got: %s", hiReply)
	}
	if strings.Contains(hiReply, "Random Forest") || strings.Contains(hiReply, "Check before watering") {
		t.Fatalf("unexpected technical/English leakage in Hindi reply: %s", hiReply)
	}

	// Kannada must use Kannada script and preserve exact figures
	knReply, _ := BuildDeterministicResponse("ಟೊಮೆಟೊ ಹೊಲದ ತೇವಾಂಶ ಎಷ್ಟು?", "kn", "field_lookup", eval, eval, nil, nil)
	if !strings.Contains(knReply, "46.5%") || !strings.Contains(knReply, "40–70%") {
		t.Fatalf("expected Kannada reply to preserve measured percent & range, got: %s", knReply)
	}
	if strings.Contains(knReply, "Random Forest") || strings.Contains(knReply, "Check before watering") {
		t.Fatalf("unexpected technical/English leakage in Kannada reply: %s", knReply)
	}

	// Grounding check must block hallucinated moisture values on missing-data field
	missingEval := services.FarmEvaluation{
		Decisions: []services.FieldDecision{
			{FieldID: 6, FieldName: "NEW FIELD", CropType: "Cotton", CurrentMoisture: nil, ThresholdLow: 30, ThresholdHigh: 70},
		},
	}
	if ok, _ := validateGrounding("Soil moisture on NEW FIELD is currently 52.0% today.", missingEval, "field_lookup"); ok {
		t.Fatalf("expected validateGrounding to reject fabricated 52.0%% when CurrentMoisture is nil")
	}
}

func TestQuestionSpecificIntentAndFallbackAnswers(t *testing.T) {
	fields := []models.Field{
		{ID: 1, FieldName: "North Tomato Field (Sector 1)", CropType: "Tomato"},
		{ID: 3, FieldName: "East Orchard (Sector 3)", CropType: "Olive"},
	}

	// 1. Conceptual drip irrigation explanation routes to general_agronomy and explains drip (not mulching)
	mDrip, aDrip, _ := ResolveFieldReferences("Explain drip irrigation benefits", fields, nil, nil)
	inDrip, pDrip := planToolsForQuestion("Explain drip irrigation benefits", fields, mDrip, aDrip, "en", false)
	if inDrip != "general_agronomy" || !pDrip.SkipFarmEval {
		t.Fatalf("expected general_agronomy for drip explanation, got %s", inDrip)
	}
	dripReply, _ := BuildDeterministicResponse("Explain drip irrigation benefits", "en", inDrip, services.FarmEvaluation{}, services.FarmEvaluation{}, nil, nil)
	if !strings.Contains(strings.ToLower(dripReply), "drip irrigation") {
		t.Fatalf("expected drip irrigation explanation, got: %s", dripReply)
	}

	// 2. Field facts ("How many acres is East Orchard?") routes to field_facts and states area_acres
	mArea, aArea, _ := ResolveFieldReferences("How many acres is East Orchard?", fields, nil, nil)
	inArea, _ := planToolsForQuestion("How many acres is East Orchard?", fields, mArea, aArea, "en", false)
	if inArea != "field_facts" {
		t.Fatalf("expected field_facts, got %s", inArea)
	}
	areaEval := services.FarmEvaluation{
		Decisions: []services.FieldDecision{
			{FieldID: 3, FieldName: "East Orchard (Sector 3)", CropType: "Olive", SoilType: "Loamy", AreaAcres: 4.0, ThresholdLow: 25, ThresholdHigh: 65},
		},
	}
	areaReply, _ := BuildDeterministicResponse("How many acres is East Orchard?", "en", inArea, areaEval, areaEval, nil, nil)
	if !strings.Contains(areaReply, "4.00 acres") {
		t.Fatalf("expected exact area answer 4.00 acres, got: %s", areaReply)
	}

	// 3. Field comparison ("Compare North Tomato and East Orchard") matches both & compares both
	mCmp, aCmp, _ := ResolveFieldReferences("Compare North Tomato and East Orchard", fields, nil, nil)
	inCmp, _ := planToolsForQuestion("Compare North Tomato and East Orchard", fields, mCmp, aCmp, "en", false)
	if len(mCmp) != 2 || inCmp != "compare_fields" {
		t.Fatalf("expected 2 matched fields + compare_fields, got len=%d intent=%s", len(mCmp), inCmp)
	}
	cmpEval := services.FarmEvaluation{
		Decisions: []services.FieldDecision{
			{FieldID: 1, FieldName: "North Tomato Field (Sector 1)", CropType: "Tomato", CurrentMoisture: fPtr(46.5), ThresholdLow: 40, ThresholdHigh: 70, DataQualityLabel: "3d ago", DecisionLabel: "Check before watering"},
			{FieldID: 3, FieldName: "East Orchard (Sector 3)", CropType: "Olive", CurrentMoisture: fPtr(69.7), ThresholdLow: 25, ThresholdHigh: 65, DataQualityLabel: "10d ago", DecisionLabel: "Check before watering"},
		},
	}
	cmpReply, _ := BuildDeterministicResponse("Compare North Tomato and East Orchard", "en", inCmp, cmpEval, cmpEval, nil, nil)
	if !strings.Contains(cmpReply, "46.5%") || !strings.Contains(cmpReply, "69.7%") {
		t.Fatalf("expected comparison reply to show both fields' values, got: %s", cmpReply)
	}
}
