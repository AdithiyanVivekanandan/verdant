package voice

import (
	"strings"
	"testing"

	"verdant/api/internal/config"
	"verdant/api/internal/models"
)

func TestVoiceCapabilitiesIncludeTamilAndSessionLanguages(t *testing.T) {
	hub := NewHub(&config.Config{}, nil, nil)
	caps := hub.Capabilities()
	foundTA := false
	for _, lang := range caps.SupportedLanguages {
		if lang == "ta" {
			foundTA = true
		}
	}
	if !foundTA {
		t.Fatalf("expected 'ta' in SupportedLanguages, got %v", caps.SupportedLanguages)
	}

	sess := hub.CreateSession(&models.Profile{ID: "p-1", FullName: "Farmer"}, "ta")
	if sess.Language != "ta" {
		t.Fatalf("expected voice session to keep language 'ta', got %q", sess.Language)
	}
	if !strings.Contains(acknowledgementPhrase("ta"), "சரிபார்க்கிறேன்") {
		t.Fatalf("expected Tamil acknowledgement phrase, got %q", acknowledgementPhrase("ta"))
	}
}

func TestVoiceActionConfirmationSafeguard(t *testing.T) {
	outEN := ensureVoiceActionConfirmationPrompt("en", "Ready to record 50 L watering.")
	if !strings.Contains(strings.ToLower(outEN), "confirm") {
		t.Fatalf("expected English confirmation guard, got %q", outEN)
	}
	outTA := ensureVoiceActionConfirmationPrompt("ta", "50 லிட்டர் நீர் பதிவு செய்யத் தயார்.")
	if !strings.Contains(outTA, "உறுதிப்படுத்த") {
		t.Fatalf("expected Tamil confirmation guard, got %q", outTA)
	}
}
