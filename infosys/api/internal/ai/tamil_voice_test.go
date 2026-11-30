package ai

import (
	"strings"
	"testing"

	"verdant/api/internal/services"
)

func TestTamilAndTanglishDetectionAndResponses(t *testing.T) {
	if got := DetectLanguage("நெல் வயலுக்கு இன்று தண்ணீர் விடலாமா?", "en"); got != "ta" {
		t.Fatalf("expected Tamil script detection 'ta', got %q", got)
	}
	if got := DetectLanguage("enne vayal la thanni eppo podanum", "en"); got != "ta" {
		t.Fatalf("expected Tanglish detection 'ta', got %q", got)
	}

	m := 31.0
	hrs := 2.0
	eval := services.FarmEvaluation{
		TotalFields: 1,
		Decisions: []services.FieldDecision{
			{
				FieldID:             1,
				FieldName:           "Cauvery Paddy",
				CropType:            "Rice",
				CurrentMoisture:     &m,
				ReadingAgeHours:     &hrs,
				ThresholdLow:        45,
				ThresholdHigh:       80,
				StatusCode:          services.StatusIrrigationRecommended,
				ReliableForDecision: true,
			},
		},
	}

	reply, summary := BuildDeterministicResponse("வயலுக்கு நீர் பாய்ச்சலாமா?", "ta", "field_lookup", eval, eval, nil, nil)
	if !strings.Contains(reply, "Cauvery Paddy") || !strings.Contains(reply, "31.0%") {
		t.Fatalf("expected Tamil reply with field and measurement, got: %s", reply)
	}
	if !strings.Contains(summary, "Cauvery Paddy") {
		t.Fatalf("expected Tamil summary with field name, got: %s", summary)
	}
}

func TestTamilVoiceClarificationAndAffirmative(t *testing.T) {
	conf := 0.42
	needs, suggested, reply := DetectSpeechClarification("thanni podalama", &conf, "ta", nil)
	if !needs || suggested != "thanni podalama" || !strings.Contains(reply, "ஆம்") {
		t.Fatalf("expected Tamil clarification prompt, got needs=%v suggested=%q reply=%q", needs, suggested, reply)
	}
	if !isAffirmativeReply("ஆம்") || !isAffirmativeReply("seri") {
		t.Fatalf("expected Tamil affirmative replies 'ஆம்' and 'seri' to match")
	}
}
