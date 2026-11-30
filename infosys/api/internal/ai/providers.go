package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"verdant/api/internal/config"
	"verdant/api/internal/models"
	"verdant/api/internal/services"
)

type LLMResult struct {
	Content      string
	ProviderUsed string
	ModelName    string
	LatencyMs    int64
}

var thinkTagRe = regexp.MustCompile(`(?s)<think>.*?</think>`)

func cleanLLMOutput(s string) string {
	s = thinkTagRe.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "<|eot_id|>", "")
	s = strings.ReplaceAll(s, "[/INST]", "")
	s = strings.ReplaceAll(s, "[INST]", "")
	return strings.TrimSpace(s)
}

type providerHealthState struct {
	mu              sync.Mutex
	sarvamDownUntil time.Time
	sarvamReason    string
	ollamaDownUntil time.Time
	ollamaReason    string
}

var providerHealth = &providerHealthState{}

// ResetProviderHealth clears cached cooldown state (primarily for tests).
func ResetProviderHealth() {
	providerHealth.mu.Lock()
	defer providerHealth.mu.Unlock()
	providerHealth.sarvamDownUntil = time.Time{}
	providerHealth.sarvamReason = ""
	providerHealth.ollamaDownUntil = time.Time{}
	providerHealth.ollamaReason = ""
}

// GenerateWithFallback executes: 1. Sarvam Cloud API (if configured and healthy),
// 2. Ollama Primary/Secondary (only if fast local probe succeeds).
// Failed providers enter a 60s circuit-breaker cooldown to eliminate multi-second hangs.
func GenerateWithFallback(ctx context.Context, cfg *config.Config, messages []map[string]string) (LLMResult, []string, error) {
	var failures []string
	now := time.Now()

	// 1. Sarvam AI Cloud API (when configured and not in cooldown)
	if strings.TrimSpace(cfg.SarvamAPIKey) != "" {
		providerHealth.mu.Lock()
		sarvamCooldown := now.Before(providerHealth.sarvamDownUntil)
		sarvamCachedReason := providerHealth.sarvamReason
		providerHealth.mu.Unlock()

		if sarvamCooldown {
			failures = append(failures, "sarvam_cloud(cooldown): "+sarvamCachedReason)
		} else {
			t0 := time.Now()
			text, err := callSarvamChat(ctx, cfg.SarvamBaseURL, cfg.SarvamAPIKey, cfg.SarvamModel, messages)
			if err == nil && len(text) >= 15 {
				return LLMResult{
					Content:      cleanLLMOutput(text),
					ProviderUsed: "sarvam_cloud",
					ModelName:    cfg.SarvamModel,
					LatencyMs:    time.Since(t0).Milliseconds(),
				}, failures, nil
			}
			errMsg := fmt.Sprintf("%v", err)
			if err == nil {
				errMsg = "short empty reply"
			}
			providerHealth.mu.Lock()
			providerHealth.sarvamDownUntil = time.Now().Add(60 * time.Second)
			providerHealth.sarvamReason = errMsg
			providerHealth.mu.Unlock()
			failures = append(failures, "sarvam_cloud: "+errMsg)
		}
	}

	// 2. Local Ollama Primary & Secondary with fast 350ms reachability probe
	ollamaModels := []string{}
	if cfg.OllamaPrimaryModel != "" {
		ollamaModels = append(ollamaModels, cfg.OllamaPrimaryModel)
	}
	if cfg.OllamaSecondaryModel != "" && cfg.OllamaSecondaryModel != cfg.OllamaPrimaryModel {
		ollamaModels = append(ollamaModels, cfg.OllamaSecondaryModel)
	}

	if len(ollamaModels) > 0 {
		providerHealth.mu.Lock()
		ollamaCooldown := now.Before(providerHealth.ollamaDownUntil)
		ollamaCachedReason := providerHealth.ollamaReason
		providerHealth.mu.Unlock()

		if ollamaCooldown {
			failures = append(failures, "ollama(cooldown): "+ollamaCachedReason)
		} else if err := probeOllamaHealth(ctx, cfg.OllamaBaseURL); err != nil {
			providerHealth.mu.Lock()
			providerHealth.ollamaDownUntil = time.Now().Add(60 * time.Second)
			providerHealth.ollamaReason = err.Error()
			providerHealth.mu.Unlock()
			failures = append(failures, fmt.Sprintf("ollama(probe): %v", err))
		} else {
			for _, model := range ollamaModels {
				t0 := time.Now()
				text, err := callOllamaChat(ctx, cfg.OllamaBaseURL, model, messages)
				if err == nil && len(text) >= 15 {
					return LLMResult{
						Content:      cleanLLMOutput(text),
						ProviderUsed: "ollama_local",
						ModelName:    model,
						LatencyMs:    time.Since(t0).Milliseconds(),
					}, failures, nil
				}
				failures = append(failures, fmt.Sprintf("ollama(%s): %v", model, err))
			}
		}
	}

	return LLMResult{}, failures, fmt.Errorf("all LLM providers unavailable: %s", strings.Join(failures, "; "))
}

func probeOllamaHealth(ctx context.Context, baseURL string) error {
	if baseURL == "" {
		baseURL = "http://127.0.0.1:11434"
	}
	probeCtx, cancel := context.WithTimeout(ctx, 350*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/api/tags", nil)
	if err != nil {
		return err
	}
	resp, err := (&http.Client{Timeout: 400 * time.Millisecond}).Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

func callSarvamChat(ctx context.Context, baseURL, apiKey, model string, messages []map[string]string) (string, error) {
	if baseURL == "" {
		baseURL = "https://api.sarvam.ai/v1"
	}
	if model == "" {
		model = "sarvam-m"
	}
	payload := map[string]any{
		"model":       model,
		"messages":    messages,
		"temperature": 0.15,
		"max_tokens":  360,
	}
	body, _ := json.Marshal(payload)
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("api-subscription-key", apiKey)

	resp, err := (&http.Client{Timeout: 5500 * time.Millisecond}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("empty choices")
	}
	return out.Choices[0].Message.Content, nil
}

func callOllamaChat(ctx context.Context, baseURL, model string, messages []map[string]string) (string, error) {
	if baseURL == "" {
		baseURL = "http://127.0.0.1:11434"
	}
	payload := map[string]any{
		"model":    model,
		"messages": messages,
		"stream":   false,
		"options": map[string]any{
			"num_predict": 320,
			"temperature": 0.1,
		},
	}
	body, _ := json.Marshal(payload)
	reqCtx, cancel := context.WithTimeout(ctx, 14*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var out struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	return out.Message.Content, nil
}

// BuildDeterministicResponse generates an evidence-grounded, question-aware answer
// in English, Hindi, or Kannada following What happened -> Why it matters -> What to do.
func BuildDeterministicResponse(question string, lang string, intent string, eval services.FarmEvaluation, fullEval services.FarmEvaluation, timeline []services.BriefTimelineEntry, toolResults map[string]ToolResult) (reply string, summary string) {
	qLower := strings.ToLower(strings.TrimSpace(question))

	// 0. General conceptual agronomy / greeting — topic-specific, never returning one static boilerplate
	if intent == "general_agronomy" {
		return buildGeneralAgronomyReply(qLower, lang)
	}

	if len(eval.Decisions) == 0 && len(fullEval.Decisions) == 0 {
		switch lang {
		case "hi":
			return "आपके खाते में अभी कोई खेत नहीं जुड़ा है। सलाह शुरू करने के लिए पहले एक खेत जोड़ें।", "कोई खेत नहीं"
		case "kn":
			return "ನಿಮ್ಮ ಖಾತೆಯಲ್ಲಿ ಇನ್ನೂ ಯಾವುದೇ ಹೊಲವನ್ನು ಸೇರಿಸಲಾಗಿಲ್ಲ. ಸಲಹೆ ಪಡೆಯಲು ಮೊದಲು ಹೊಲವನ್ನು ಸೇರಿಸಿ.", "ಹೊಲಗಳು ಕಂಡುಬಂದಿಲ್ಲ"
		case "ta":
			return "உங்கள் கணக்கில் இன்னும் எந்த வயலும் சேர்க்கப்படவில்லை. ஆலோசனை பெற முதலில் ஒரு வயலைச் சேர்க்கவும்.", "வயல்கள் இல்லை"
		default:
			return "No fields are registered under your account yet. Add a field first to start monitoring soil water.", "No fields registered"
		}
	}

	// 1. Whole-farm overview ("How is my farm doing?")
	if intent == "farm_overview" {
		src := fullEval
		if src.TotalFields == 0 {
			src = eval
		}
		needCheck := src.SensorNeedsAttentionCount + src.CheckBeforeWateringCount + src.MeasurementNeededCount
		needWater := src.IrrigationRecommendedCount
		steady := src.NoWateringNeededCount
		top := eval.Decisions[0]
		switch lang {
		case "hi":
			return fmt.Sprintf("आपके **%d खेतों** में से **%d** में सिंचाई की सलाह है, **%d** में मिट्टी या सेंसर की जाँच बाकी है, और **%d** ठीक स्थिति में हैं।\n\n**अगला कदम:** सबसे पहले **%s** पर ध्यान दें — %s",
				src.TotalFields, needWater, needCheck, steady, top.FieldName, actionLabelHI(top.StatusCode)),
				fmt.Sprintf("%d खेत · %d जाँच · %d सिंचाई", src.TotalFields, needCheck, needWater)
		case "kn":
			return fmt.Sprintf("ನಿಮ್ಮ **%d ಹೊಲಗಳಲ್ಲಿ** **%d** ಹೊಲಗಳಿಗೆ ನೀರಾವರಿ ಅಗತ್ಯವಿದೆ, **%d** ಹೊಲಗಳಲ್ಲಿ ಮಣ್ಣು ಅಥವಾ ಸೆನ್ಸರ್ ಪರಿಶೀಲನೆ ಬಾಕಿ ಇದೆ, ಮತ್ತು **%d** ಹೊಲಗಳು ಸ್ಥಿರವಾಗಿವೆ.\n\n**ಮುಂದಿನ ಹೆಜ್ಜೆ:** ಮೊದಲು **%s** ಹೊಲವನ್ನು ನೋಡಿ — %s",
				src.TotalFields, needWater, needCheck, steady, top.FieldName, actionLabelKN(top.StatusCode)),
				fmt.Sprintf("%d ಹೊಲಗಳು · %d ಪರಿಶೀಲನೆ · %d ನೀರಾವರಿ", src.TotalFields, needCheck, needWater)
		case "ta":
			return fmt.Sprintf("உங்கள் **%d வயல்களில்** **%d** வயல்களுக்கு நீர் பாய்ச்ச பரிந்துரைக்கப்படுகிறது, **%d** வயல்களில் மண்/சென்சார் சோதனை தேவை, **%d** வயல்கள் சீராக உள்ளன.\n\n**அடுத்த நடவடிக்கை:** முதலில் **%s** வயலைக் கவனிக்கவும் — %s",
				src.TotalFields, needWater, needCheck, steady, top.FieldName, actionLabelTA(top.StatusCode)),
				fmt.Sprintf("%d வயல்கள் · %d சோதனை · %d நீர்ப்பாசனம்", src.TotalFields, needCheck, needWater)
		default:
			var b strings.Builder
			if needWater > 0 {
				b.WriteString(fmt.Sprintf("**%d of %d fields** need watering soon, and **%d** need a soil check before deciding.", needWater, src.TotalFields, needCheck))
			} else if needCheck > 0 {
				b.WriteString(fmt.Sprintf("**%d of %d fields** need a fresh soil check before watering decisions can be confirmed.", needCheck, src.TotalFields))
			} else {
				b.WriteString(fmt.Sprintf("All **%d fields** look steady with no urgent watering needed right now.", src.TotalFields))
			}
			b.WriteString(fmt.Sprintf("\n\n**What to do next:** Start with **%s** — %s", top.FieldName, strings.ToLower(top.ActionPrompt[:1])+top.ActionPrompt[1:]))
			return b.String(), fmt.Sprintf("%d fields · %d need check", src.TotalFields, needCheck)
		}
	}

	// 2. Water usage / consumption intent (respects time window or field scope)
	if intent == "water_usage" {
		if len(eval.Decisions) == 1 && (strings.Contains(qLower, strings.ToLower(eval.Decisions[0].CropType)) || strings.Contains(qLower, strings.ToLower(eval.Decisions[0].FieldName))) {
			d := eval.Decisions[0]
			if lang == "hi" {
				return fmt.Sprintf("पिछले 7 दिनों में **%s** में **%.0f लीटर** पानी दर्ज हुआ (%d सिंचाई)।\n\n**अगला कदम:** पूरा इतिहास देखने के लिए [जल रिपोर्ट](/reports) खोलें।",
					d.FieldName, d.WaterUsed7dLitres, d.IrrigationEvents7d), fmt.Sprintf("%s: %.0f लीटर", d.FieldName, d.WaterUsed7dLitres)
			}
			if lang == "kn" {
				return fmt.Sprintf("ಕಳೆದ 7 ದಿನಗಳಲ್ಲಿ **%s** ಹೊಲಕ್ಕೆ **%.0f ಲೀಟರ್** ನೀರು ದಾಖಲಾಗಿದೆ (%d ಬಾರಿ).\n\n**ಮುಂದಿನ ಹೆಜ್ಜೆ:** ಪೂರ್ಣ ವಿವರಗಳಿಗಾಗಿ [ನೀರಿನ ವರದಿ](/reports) ನೋಡಿ.",
					d.FieldName, d.WaterUsed7dLitres, d.IrrigationEvents7d), fmt.Sprintf("%s: %.0f ಲೀಟರ್", d.FieldName, d.WaterUsed7dLitres)
			}
			if lang == "ta" {
				return fmt.Sprintf("கடந்த 7 நாட்களில் **%s** வயலுக்கு **%.0f லிட்டர்** நீர் பாய்ச்சப்பட்டது (%d முறை).\n\n**அடுத்த நடவடிக்கை:** முழு விவரங்களுக்கு [நீர் அறிக்கை](/reports) பார்க்கவும்.",
					d.FieldName, d.WaterUsed7dLitres, d.IrrigationEvents7d), fmt.Sprintf("%s: %.0f லிட்டர்", d.FieldName, d.WaterUsed7dLitres)
			}
			return fmt.Sprintf("**%s** has **%.0f L** of measured watering logged in the last 7 days (%d event(s)).\n\n**Next step:** Open [Water reports](/reports) and filter by **%s** to inspect older deliveries.",
				d.FieldName, d.WaterUsed7dLitres, d.IrrigationEvents7d, d.FieldName), fmt.Sprintf("%s: %.0f L in 7d", d.FieldName, d.WaterUsed7dLitres)
		}

		if tr, ok := toolResults["get_recent_water_usage"]; ok {
			if payload, ok2 := tr.Data.(map[string]any); ok2 {
				if sum, ok3 := payload["summary"].(services.WaterUsageSummary); ok3 && (strings.Contains(qLower, "month") || strings.Contains(qLower, "history") || strings.Contains(qLower, "all") || strings.Contains(qLower, "90") || strings.Contains(qLower, "total") || strings.Contains(qLower, "ever")) {
					if lang == "hi" {
						return fmt.Sprintf("चुनी गई पिछली अवधि में कुल **%.0f लीटर** मापा गया पानी दर्ज है (%d मापे गए कार्य); पिछले 7 दिनों में **%.0f लीटर**।\n\n**अगला कदम:** पूरा विवरण [जल रिपोर्ट](/reports) में देखें।",
							sum.TotalLitres, sum.MeasuredEventCount, fullEval.WaterUsedThisWeekL), fmt.Sprintf("कुल %.0f लीटर", sum.TotalLitres)
					}
					if lang == "kn" {
						return fmt.Sprintf("ಆಯ್ದ ಅವಧಿಯಲ್ಲಿ ಒಟ್ಟು **%.0f ಲೀಟರ್** ಅಳೆದ ನೀರು ದಾಖಲಾಗಿದೆ (%d ದಾಖಲೆಗಳು); ಕಳೆದ 7 ದಿನಗಳಲ್ಲಿ **%.0f ಲೀಟರ್**.\n\n**ಮುಂದಿನ ಹೆಜ್ಜೆ:** ವಿವರಗಳಿಗಾಗಿ [ನೀರಿನ ವರದಿ](/reports) ತೆರೆಯಿರಿ.",
							sum.TotalLitres, sum.MeasuredEventCount, fullEval.WaterUsedThisWeekL), fmt.Sprintf("ಒಟ್ಟು %.0f ಲೀಟರ್", sum.TotalLitres)
					}
					if lang == "ta" {
						return fmt.Sprintf("தேர்ந்தெடுத்த காலத்தில் மொத்தம் **%.0f லிட்டர்** நீர் பதிவு செய்யப்பட்டுள்ளது (%d பதிவுகள்); கடந்த 7 நாட்களில் **%.0f லிட்டர்**.\n\n**அடுத்த நடவடிக்கை:** முழு விவரங்களுக்கு [நீர் அறிக்கை](/reports) திறக்கவும்.",
							sum.TotalLitres, sum.MeasuredEventCount, fullEval.WaterUsedThisWeekL), fmt.Sprintf("மொத்தம் %.0f லிட்டர்", sum.TotalLitres)
					}
					return fmt.Sprintf("Across your logged watering history fetched here, **%.0f L** of measured water was delivered across **%d event(s)** (last 7 days: **%.0f L**).\n\n**Next step:** Open [Water reports](/reports) to filter by month or crop.",
						sum.TotalLitres, sum.MeasuredEventCount, fullEval.WaterUsedThisWeekL), fmt.Sprintf("%.0f L across %d events", sum.TotalLitres, sum.MeasuredEventCount)
				}
			}
		}

		if lang == "hi" {
			return fmt.Sprintf("पिछले 7 दिनों में खेतों में **%.0f लीटर** पानी दिया गया (पिछले सप्ताह: %.0f लीटर)।\n\n**अगला कदम:** पूरा विवरण देखने के लिए [जल रिपोर्ट](/reports) खोलें।",
				fullEval.WaterUsedThisWeekL, fullEval.WaterUsedPrevWeekL), fmt.Sprintf("7 दिनों में %.0f लीटर", fullEval.WaterUsedThisWeekL)
		}
		if lang == "kn" {
			return fmt.Sprintf("ಕಳೆದ 7 ದಿನಗಳಲ್ಲಿ ಹೊಲಗಳಿಗೆ **%.0f ಲೀಟರ್** ನೀರು ಬಳಸಲಾಗಿದೆ (ಹಿಂದಿನ ವಾರ: %.0f ಲೀಟರ್).\n\n**ಮುಂದಿನ ಹೆಜ್ಜೆ:** ವಿವರಗಳಿಗಾಗಿ [ನೀರಿನ ವರದಿ](/reports) ನೋಡಿ.",
				fullEval.WaterUsedThisWeekL, fullEval.WaterUsedPrevWeekL), fmt.Sprintf("7 ದಿನಗಳಲ್ಲಿ %.0f ಲೀಟರ್", fullEval.WaterUsedThisWeekL)
		}
		if lang == "ta" {
			return fmt.Sprintf("கடந்த 7 நாட்களில் வயல்களுக்கு **%.0f லிட்டர்** நீர் பாய்ச்சப்பட்டது (முந்தைய வாரம்: %.0f லிட்டர்).\n\n**அடுத்த நடவடிக்கை:** விவரங்களுக்கு [நீர் அறிக்கை](/reports) பார்க்கவும்.",
				fullEval.WaterUsedThisWeekL, fullEval.WaterUsedPrevWeekL), fmt.Sprintf("7 நாட்களில் %.0f லிட்டர்", fullEval.WaterUsedThisWeekL)
		}
		return fmt.Sprintf("Across your fields, **%.0f L** of measured watering was logged in the last 7 days (previous 7 days: **%.0f L**).\n\n**Next step:** Open [Water reports](/reports) to review older weeks or filter by crop.",
			fullEval.WaterUsedThisWeekL, fullEval.WaterUsedPrevWeekL), fmt.Sprintf("%.0f L used in last 7 days", fullEval.WaterUsedThisWeekL)
	}

	// 2b. Today's scheduled watering runs
	if intent == "schedule_query" {
		if tr, ok := toolResults["get_irrigation_schedule"]; ok {
			if items, ok2 := tr.Data.([]map[string]any); ok2 && len(items) > 0 {
				var lines []string
				for i, item := range items {
					if i >= 5 {
						break
					}
					fname, _ := item["field_name"].(string)
					status, _ := item["status"].(string)
					prio, _ := item["priority"].(string)
					st, _ := item["start_time"].(*string)
					vol, _ := item["estimated_volume_litres"].(*float64)
					tStr := "flexible time"
					if st != nil && *st != "" {
						tStr = *st
					}
					vStr := ""
					if vol != nil && *vol > 0 {
						vStr = fmt.Sprintf(", ~%.0f L", *vol)
					}
					lines = append(lines, fmt.Sprintf("- **%s**: %s (%s%s, %s priority)", fname, status, tStr, vStr, prio))
				}
				switch lang {
				case "hi":
					return fmt.Sprintf("आज की सिंचाई सूची में **%d कार्य** हैं:\n%s\n\n**अगला कदम:** बदलाव के लिए [सिंचाई पृष्ठ](/guidance) खोलें।", len(items), strings.Join(lines, "\n")), fmt.Sprintf("आज %d सिंचाई कार्य", len(items))
				case "kn":
					return fmt.Sprintf("ಇಂದಿನ ನೀರಾವರಿ ವೇಳಾಪಟ್ಟಿಯಲ್ಲಿ **%d ಕೆಲಸಗಳಿವೆ**:\n%s\n\n**ಮುಂದಿನ ಹೆಜ್ಜೆ:** ಬದಲಾವಣೆಗೆ [ನೀರಾವರಿ ಪುಟ](/guidance) ತೆರೆಯಿರಿ.", len(items), strings.Join(lines, "\n")), fmt.Sprintf("ಇಂದು %d ವೇಳಾಪಟ್ಟಿ", len(items))
				case "ta":
					return fmt.Sprintf("இன்றைய நீர்ப்பாசன பட்டியலில் **%d பணிகள்** உள்ளன:\n%s\n\n**அடுத்த நடவடிக்கை:** மாற்றங்களுக்கு [நீர்ப்பாசன பக்கம்](/guidance) திறக்கவும்.", len(items), strings.Join(lines, "\n")), fmt.Sprintf("இன்று %d அட்டவணை", len(items))
				default:
					return fmt.Sprintf("There are **%d watering schedule entry/entries** for today:\n%s\n\n**Next step:** Review or mark them done on the [Watering page](/guidance).", len(items), strings.Join(lines, "\n")), fmt.Sprintf("%d schedule entries today", len(items))
				}
			}
		}
		switch lang {
		case "hi":
			return "आज कोई तय सिंचाई कार्य सूची में नहीं है। पुरानी मिट्टी रीडिंग वाले खेतों की जाँच होने पर नई सलाह बनती है।\n\n**अगला कदम:** [सिंचाई पृष्ठ](/guidance) पर जाकर सूची अपडेट करें।", "आज कोई तय सिंचाई नहीं"
		case "kn":
			return "ಇಂದು ಯಾವುದೇ ನಿಗದಿತ ನೀರಾವರಿ ಪಟ್ಟಿ ಇಲ್ಲ. ತಾಜಾ ಮಣ್ಣಿನ ಅಳತೆ ಬಂದ ನಂತರ ಹೊಸ ವೇಳಾಪಟ್ಟಿ ರಚನೆಯಾಗುತ್ತದೆ.\n\n**ಮುಂದಿನ ಹೆಜ್ಜೆ:** [ನೀರಾವರಿ ಪುಟ](/guidance) ತೆರೆದು ಪರಿಶೀಲಿಸಿ.", "ಇಂದು ನಿಗದಿತ ನೀರಾವರಿ ಇಲ್ಲ"
		case "ta":
			return "இன்று திட்டமிடப்பட்ட நீர்ப்பாசனப் பணி எதுவும் இல்லை. புதிய மண் ஈரப்பத அளவீடு பதிவு செய்ததும் புதிய பரிந்துரை உருவாகும்.\n\n**அடுத்த நடவடிக்கை:** [நீர்ப்பாசனம்](/guidance) பக்கத்தில் சரிபார்க்கவும்.", "இன்று திட்டமிட்ட பாசனம் இல்லை"
		default:
			return "No watering runs are currently scheduled for today, because fields either do not need water yet or are awaiting a fresh soil reading.\n\n**Next step:** Open [Watering](/guidance) or record a soil check first.", "No runs scheduled today"
		}
	}

	// 2c. Irrigation history ("When did I last water...")
	if intent == "irrigation_history" {
		top := eval.Decisions[0]
		if tr, ok := toolResults["get_irrigation_history"]; ok {
			if evs, ok2 := tr.Data.([]models.IrrigationEventRow); ok2 && len(evs) > 0 {
				var matched []models.IrrigationEventRow
				for _, ev := range evs {
					if len(eval.Decisions) == 1 && ev.FieldID != top.FieldID {
						continue
					}
					matched = append(matched, ev)
				}
				if len(matched) > 0 {
					last := matched[0]
					fname := top.FieldName
					if last.FieldName != nil && *last.FieldName != "" {
						fname = *last.FieldName
					}
					volStr := "volume not measured"
					if last.WaterVolumeLitres != nil {
						volStr = fmt.Sprintf("%.0f L", *last.WaterVolumeLitres)
					}
					dateStr := last.StartTime.Format("2006-01-02 15:04")
					switch lang {
					case "hi":
						return fmt.Sprintf("**%s** में पिछली सिंचाई **%s** को हुई थी (%s)।\n\n**अगला कदम:** पूरा रिकॉर्ड [जल रिपोर्ट](/reports) में देखें।", fname, dateStr, volStr), fmt.Sprintf("%s: पिछली सिंचाई %s", fname, dateStr)
					case "kn":
						return fmt.Sprintf("**%s** ಹೊಲಕ್ಕೆ ಕೊನೆಯದಾಗಿ **%s** ರಂದು ನೀರು ಕೊಡಲಾಗಿದೆ (%s).\n\n**ಮುಂದಿನ ಹೆಜ್ಜೆ:** ಪೂರ್ಣ ವಿವರಗಳಿಗಾಗಿ [ನೀರಿನ ವರದಿ](/reports) ನೋಡಿ.", fname, dateStr, volStr), fmt.Sprintf("%s: ಕೊನೆಯ ನೀರು %s", fname, dateStr)
					case "ta":
						return fmt.Sprintf("**%s** வயலுக்கு கடைசியாக **%s** அன்று நீர் பாய்ச்சப்பட்டது (%s).\n\n**அடுத்த நடவடிக்கை:** முழு விவரங்களுக்கு [நீர் அறிக்கை](/reports) பார்க்கவும்.", fname, dateStr, volStr), fmt.Sprintf("%s: கடைசி பாசனம் %s", fname, dateStr)
					default:
						return fmt.Sprintf("**%s** was last watered on **%s** (%s).\n\n**Next step:** Check [Water reports](/reports) for older logs or record a new soil check if needed.", fname, dateStr, volStr), fmt.Sprintf("Last watered %s (%s)", dateStr, volStr)
					}
				}
			}
		}
		if top.LastIrrigationAt != nil && top.HoursSinceIrrigation != nil {
			return fmt.Sprintf("**%s** was last watered **%.0f hours ago** (%s).\n\n**Next step:** Review soil moisture on [%s](/fields/%d).",
				top.FieldName, *top.HoursSinceIrrigation, *top.LastIrrigationAt, top.FieldName, top.FieldID), fmt.Sprintf("%s watered %.0fh ago", top.FieldName, *top.HoursSinceIrrigation)
		}
		switch lang {
		case "hi":
			return fmt.Sprintf("**%s** के लिए हाल की सिंचाई का कोई रिकॉर्ड दर्ज नहीं मिला।\n\n**अगला कदम:** अगली बार पानी देने पर उसे दर्ज करें।", top.FieldName), "कोई हालिया सिंचाई नहीं"
		case "kn":
			return fmt.Sprintf("**%s** ಹೊಲಕ್ಕೆ ಇತ್ತೀಚಿನ ನೀರಾವರಿ ದಾಖಲೆ ಕಂಡುಬಂದಿಲ್ಲ.\n\n**ಮುಂದಿನ ಹೆಜ್ಜೆ:** ಮುಂದಿನ ಬಾರಿ ನೀರು ಹಾಕಿದಾಗ ದಾಖಲಿಸಿ.", top.FieldName), "ಇತ್ತೀಚಿನ ನೀರು ದಾಖಲೆ ಇಲ್ಲ"
		case "ta":
			return fmt.Sprintf("**%s** வயலுக்கு சமீபத்திய நீர்ப்பாசனப் பதிவு எதுவும் இல்லை.\n\n**அடுத்த நடவடிக்கை:** அடுத்த முறை நீர் பாய்ச்சியதும் பதிவு செய்யவும்.", top.FieldName), "சமீபத்திய பாசனப் பதிவு இல்லை"
		default:
			return fmt.Sprintf("No recent watering log was found for **%s** in the last 90 days.\n\n**Next step:** You can log a watering event from [%s](/fields/%d) or ask Verdant to log one for you.", top.FieldName, top.FieldName, top.FieldID), "No recent watering logged"
		}
	}

	// 2d. Specific Field Facts ("What crop / soil / size / location / sensor / range?")
	if intent == "field_facts" && len(eval.Decisions) > 0 {
		d := eval.Decisions[0]
		locTxt := "location not added"
		if d.Location != "" {
			locTxt = d.Location
			if !d.HasCoordinates {
				locTxt += " (GPS coordinates not saved)"
			}
		}
		sensorsTxt := "manual checks only (no connected IoT probe)"
		if len(d.SensorIdentifiers) > 0 {
			sensorsTxt = strings.Join(d.SensorIdentifiers, ", ")
		}
		stageTxt := d.GrowthStage
		if stageTxt == "" {
			stageTxt = "not specified"
		}
		soilLabel := d.SoilType
		if !strings.Contains(strings.ToLower(soilLabel), "soil") && soilLabel != "" {
			soilLabel += " soil"
		}
		switch lang {
		case "hi":
			return fmt.Sprintf("**%s** की मुख्य जानकारी:\n- फसल: **%s** (अवस्था: %s)\n- मिट्टी और क्षेत्रफल: **%s**, **%.2f एकड़**\n- अच्छी नमी सीमा: **%.0f–%.0f%%**\n- स्थान: %s\n- सेंसर: %s",
				d.FieldName, d.CropType, stageTxt, d.SoilType, d.AreaAcres, d.ThresholdLow, d.ThresholdHigh, locTxt, sensorsTxt),
				fmt.Sprintf("%s: %s · %.2f एकड़", d.FieldName, d.CropType, d.AreaAcres)
		case "kn":
			return fmt.Sprintf("**%s** ಹೊಲದ ವಿವರಗಳು:\n- ಬೆಳೆ: **%s** (ಹಂತ: %s)\n- ಮಣ್ಣು ಮತ್ತು ವಿಸ್ತೀರ್ಣ: **%s**, **%.2f ಎಕರೆ**\n- ಸೂಕ್ತ ತೇವಾಂಶ ಮಿತಿ: **%.0f–%.0f%%**\n- ಸ್ಥಳ: %s\n- ಸೆನ್ಸರ್: %s",
				d.FieldName, d.CropType, stageTxt, d.SoilType, d.AreaAcres, d.ThresholdLow, d.ThresholdHigh, locTxt, sensorsTxt),
				fmt.Sprintf("%s: %s · %.2f ಎಕರೆ", d.FieldName, d.CropType, d.AreaAcres)
		case "ta":
			return fmt.Sprintf("**%s** வயல் விவரங்கள்:\n- பயிர்: **%s** (நிலை: %s)\n- மண் மற்றும் பரப்பு: **%s**, **%.2f ஏக்கர்**\n- உகந்த ஈரப்பதம் வரம்பு: **%.0f–%.0f%%**\n- இடம்: %s\n- சென்சார்: %s",
				d.FieldName, d.CropType, stageTxt, d.SoilType, d.AreaAcres, d.ThresholdLow, d.ThresholdHigh, locTxt, sensorsTxt),
				fmt.Sprintf("%s: %s · %.2f ஏக்கர்", d.FieldName, d.CropType, d.AreaAcres)
		default:
			var focusLine string
			switch {
			case strings.Contains(qLower, "crop"):
				focusLine = fmt.Sprintf("**%s** grows **%s** (%s stage).", d.FieldName, d.CropType, stageTxt)
			case strings.Contains(qLower, "soil temp"):
				if d.SoilTemperatureC != nil {
					focusLine = fmt.Sprintf("Soil temperature on **%s** was last recorded at **%.1f°C**.", d.FieldName, *d.SoilTemperatureC)
				} else {
					focusLine = fmt.Sprintf("No soil temperature sensor reading is saved for **%s**.", d.FieldName)
				}
			case strings.Contains(qLower, "soil"):
				focusLine = fmt.Sprintf("**%s** has **%s**, with a suitable moisture band of **%.0f–%.0f%%** for %s.", d.FieldName, soilLabel, d.ThresholdLow, d.ThresholdHigh, d.CropType)
			case strings.Contains(qLower, "acre") || strings.Contains(qLower, "big") || strings.Contains(qLower, "area"):
				focusLine = fmt.Sprintf("**%s** covers **%.2f acres** (%s, %s).", d.FieldName, d.AreaAcres, d.CropType, soilLabel)
			case strings.Contains(qLower, "sensor"):
				focusLine = fmt.Sprintf("Sensors linked to **%s**: **%s**.", d.FieldName, sensorsTxt)
			case strings.Contains(qLower, "where") || strings.Contains(qLower, "location") || strings.Contains(qLower, "coordinat"):
				focusLine = fmt.Sprintf("**%s** is listed at **%s**.", d.FieldName, locTxt)
			default:
				focusLine = fmt.Sprintf("**%s** grows **%s** (%s) on **%.2f acres** of **%s** (suitable moisture: **%.0f–%.0f%%**).", d.FieldName, d.CropType, stageTxt, d.AreaAcres, soilLabel, d.ThresholdLow, d.ThresholdHigh)
			}
			return fmt.Sprintf("%s\n\n**Next step:** Open [%s](/fields/%d) to edit field details or view full history.\n- Location: %s\n- Sensors: %s",
				focusLine, d.FieldName, d.FieldID, locTxt, sensorsTxt), fmt.Sprintf("%s: %s (%.2f ac)", d.FieldName, d.CropType, d.AreaAcres)
		}
	}

	// 2e. 24-hour moisture forecast estimate
	if intent == "forecast_24h" && len(eval.Decisions) > 0 {
		d := eval.Decisions[0]
		if d.PredictedMoisture24h == nil {
			switch lang {
			case "hi":
				return fmt.Sprintf("**%s** के लिए अगले 24 घंटे का नमी अनुमान अभी रोका गया है क्योंकि पिछली मिट्टी रीडिंग पुरानी या अनुपलब्ध है।\n\n**अगला कदम:** ताज़ा मिट्टी जाँच दर्ज करें।", d.FieldName), fmt.Sprintf("%s: ताज़ा जाँच आवश्यक", d.FieldName)
			case "kn":
				return fmt.Sprintf("**%s** ಹೊಲದ 24 ಗಂಟೆಗಳ ತೇವಾಂಶ ಅಂದಾಜನ್ನು ಸದ್ಯಕ್ಕೆ ತಡೆಹಿಡಿಯಲಾಗಿದೆ ಏಕೆಂದರೆ ಕೊನೆಯ ಅಳತೆ ಹಳೆಯದು ಅಥವಾ ಇಲ್ಲ.\n\n**ಮುಂದಿನ ಹೆಜ್ಜೆ:** ತಾಜಾ ಮಣ್ಣಿನ ಅಳತೆ ದಾಖಲಿಸಿ.", d.FieldName), fmt.Sprintf("%s: ತಾಜಾ ಅಳತೆ ಅಗತ್ಯ", d.FieldName)
			case "ta":
				return fmt.Sprintf("**%s** வயலின் 24 மணி நேர ஈரப்பத கணிப்பு நிறுத்தி வைக்கப்பட்டுள்ளது; ஏனெனில் கடைசி மண் அளவீடு பழையது அல்லது இல்லை.\n\n**அடுத்த நடவடிக்கை:** [%s](/fields/%d) பக்கத்தில் புதிய மண் அளவீடு பதிவு செய்யவும்.", d.FieldName, d.FieldName, d.FieldID), fmt.Sprintf("%s: புதிய அளவீடு தேவை", d.FieldName)
			default:
				return fmt.Sprintf("The 24-hour moisture estimate for **%s** is currently paused because the last soil reading is missing or too old to project safely.\n\n**Next step:** Record a fresh soil check on [%s](/fields/%d).", d.FieldName, d.FieldName, d.FieldID), fmt.Sprintf("%s: 24h estimate paused", d.FieldName)
			}
		}
		note := ""
		if d.ModelOutOfDistribution {
			note = " (cautious trend estimate because moisture is outside normal dry-soil training range)"
		}
		switch lang {
		case "hi":
			return fmt.Sprintf("**%s** के लिए अगले 24 घंटे का अनुमानित नमी स्तर **%.1f%%** है (अच्छी सीमा: %.0f–%.0f%%)। यह केवल अनुमान है, मापा गया मान नहीं।\n\n**अगला कदम:** %s",
				d.FieldName, *d.PredictedMoisture24h, d.ThresholdLow, d.ThresholdHigh, actionLabelHI(d.StatusCode)), fmt.Sprintf("%s: 24h अनुमान %.1f%%", d.FieldName, *d.PredictedMoisture24h)
		case "kn":
			return fmt.Sprintf("**%s** ಹೊಲಕ್ಕೆ ಮುಂದಿನ 24 ಗಂಟೆಗಳ ತೇವಾಂಶ ಅಂದಾಜು **%.1f%%** ಆಗಿದೆ (ಸೂಕ್ತ ಮಿತಿ: %.0f–%.0f%%). ಇದು ಅಂದಾಜು ಮಾತ್ರ.\n\n**ಮುಂದಿನ ಹೆಜ್ಜೆ:** %s",
				d.FieldName, *d.PredictedMoisture24h, d.ThresholdLow, d.ThresholdHigh, actionLabelKN(d.StatusCode)), fmt.Sprintf("%s: 24h ಅಂದಾಜು %.1f%%", d.FieldName, *d.PredictedMoisture24h)
		case "ta":
			return fmt.Sprintf("**%s** வயலுக்கு அடுத்த 24 மணி நேர மண் ஈரப்பத கணிப்பு **%.1f%%** (உகந்த வரம்பு: %.0f–%.0f%%). இது கணிப்பு மட்டுமே, நேரடி அளவீடு அல்ல.\n\n**அடுத்த நடவடிக்கை:** %s",
				d.FieldName, *d.PredictedMoisture24h, d.ThresholdLow, d.ThresholdHigh, actionLabelTA(d.StatusCode)), fmt.Sprintf("%s: 24மணி கணிப்பு %.1f%%", d.FieldName, *d.PredictedMoisture24h)
		default:
			curStr := "unknown"
			if d.CurrentMoisture != nil {
				curStr = fmt.Sprintf("%.1f%% (%s)", *d.CurrentMoisture, d.DataQualityLabel)
			}
			return fmt.Sprintf("Next-24h soil moisture for **%s** is estimated at **%.1f%%**%s compared to its latest reading of **%s** (suitable range: **%.0f–%.0f%%**). Treat this as an estimate rather than a measured fact.\n\n**Next step:** %s",
				d.FieldName, *d.PredictedMoisture24h, note, curStr, d.ThresholdLow, d.ThresholdHigh, d.ActionPrompt), fmt.Sprintf("%s: 24h estimate %.1f%%", d.FieldName, *d.PredictedMoisture24h)
		}
	}

	// 3. Weather & rain outlook ("Is rain expected tomorrow?")
	if intent == "weather_irrigation" {
		if len(eval.Decisions) == 0 || !eval.Decisions[0].WeatherAvailable {
			fieldRef := ""
			if len(eval.Decisions) > 0 {
				fieldRef = eval.Decisions[0].FieldName
			}
			switch lang {
			case "hi":
				return fmt.Sprintf("मैं अभी सटीक बारिश का अनुमान नहीं बता सकता क्योंकि खेत की जगह (लोकेशन) दर्ज नहीं है।\n\n**अगला कदम:** स्थानीय मौसम और बारिश की जानकारी पाने के लिए %s की सेटिंग में स्थान जोड़ें।", fieldRef), "स्थान दर्ज नहीं है"
			case "kn":
				return fmt.Sprintf("ಹೊಲದ ಸ್ಥಳದ ವಿವರ ಇಲ್ಲದ ಕಾರಣ ಈಗ ನಿಖರ ಮಳೆ ಮುನ್ಸೂಚನೆ ನೀಡಲು ಸಾಧ್ಯವಿಲ್ಲ.\n\n**ಮುಂದಿನ ಹೆಜ್ಜೆ:** ಸ್ಥಳೀಯ ಮಳೆ ಮಾಹಿತಿ ಪಡೆಯಲು %s ಹೊಲದ ಸ್ಥಳವನ್ನು ಸೇರಿಸಿ.", fieldRef), "ಸ್ಥಳದ ವಿವರ ಇಲ್ಲ"
			case "ta":
				return fmt.Sprintf("வயலின் இருப்பிடம் சேர்க்கப்படாததால் உள்ளூர் மழை முன்னறிவிப்பு இன்னும் கிடைக்கவில்லை (%s).\n\n**அடுத்த நடவடிக்கை:** துல்லியமான மழை முன்னறிவிப்பைப் பெற வயல் அமைப்புகளில் இருப்பிடத்தைச் சேர்க்கவும்.", fieldRef), "இருப்பிடம் தேவை"
			default:
				return fmt.Sprintf("Local rain forecast is not available yet because saved field coordinates are missing (%s).\n\n**Next step:** Add your field's location in field settings so Verdant can match local rain forecasts accurately.", fieldRef), "Field location needed for forecast"
			}
		}
		top := eval.Decisions[0]
		rain24 := 0.0
		if top.Forecast24hRainMM != nil {
			rain24 = *top.Forecast24hRainMM
		}
		prob := 0.0
		if top.Forecast24hRainProb != nil {
			prob = *top.Forecast24hRainProb
		}
		switch lang {
		case "hi":
			msg := fmt.Sprintf("**%s** के पास अगले 24 घंटे में लगभग **%.1f मिमी** बारिश का अनुमान है (संभावना %.0f%%)।\n\n**अगला कदम:** ", top.FieldName, rain24, prob)
			if rain24 >= 5 {
				msg += "बारिश आने वाली है, इसलिए अभी सिंचाई टालें और बारिश के बाद मिट्टी जाँचें।"
			} else {
				msg += "हल्की या कम बारिश के कारण मिट्टी की नमी देखकर ही पानी देने का निर्णय लें।"
			}
			return msg, fmt.Sprintf("%s: %.1f मिमी बारिश अनुमान", top.FieldName, rain24)
		case "kn":
			msg := fmt.Sprintf("**%s** ಹತ್ತಿರ ಮುಂದಿನ 24 ಗಂಟೆಗಳಲ್ಲಿ ಸುಮಾರು **%.1f ಮಿಮೀ** ಮಳೆ ನಿರೀಕ್ಷೆಯಿದೆ (ಸಾಧ್ಯತೆ %.0f%%).\n\n**ಮುಂದಿನ ಹೆಜ್ಜೆ:** ", top.FieldName, rain24, prob)
			if rain24 >= 5 {
				msg += "ಮಳೆ ನಿರೀಕ್ಷೆ ಇರುವುದರಿಂದ ಈಗ ನೀರು ಹಾಕುವುದನ್ನು ಮುಂದೂಡಿ, ಮಳೆಯ ನಂತರ ಮಣ್ಣು ಪರಿಶೀಲಿಸಿ."
			} else {
				msg += "ಕಡಿಮೆ ಮಳೆ ನಿರೀಕ್ಷೆ ಇರುವುದರಿಂದ ಮಣ್ಣಿನ ತೇವಾಂಶ ಪರಿಶೀಲಿಸಿ ನಿರ್ಧರಿಸಿ."
			}
			return msg, fmt.Sprintf("%s: %.1f ಮಿಮೀ ಮಳೆ ನಿರೀಕ್ಷೆ", top.FieldName, rain24)
		case "ta":
			msg := fmt.Sprintf("**%s** அருகே அடுத்த 24 மணி நேரத்தில் சுமார் **%.1f மி.மீ** மழை பெய்ய வாய்ப்பு உள்ளது (வாய்ப்பு %.0f%%).\n\n**அடுத்த நடவடிக்கை:** ", top.FieldName, rain24, prob)
			if rain24 >= 5 {
				msg += "நல்ல மழை எதிர்பார்க்கப்படுவதால் இப்போதைக்கு நீர் பாய்ச்சுவதைத் தவிர்த்து, மழைக்குப் பின் மண்ணைச் சரிபார்க்கவும்."
			} else {
				msg += "குறைந்த மழை மட்டுமே எதிர்பார்க்கப்படுவதால் மண் ஈரப்பதத்தை சரிபார்த்து நீர் பாய்ச்சவும்."
			}
			return msg, fmt.Sprintf("%s: %.1f மி.மீ மழை கணிப்பு", top.FieldName, rain24)
		default:
			var b strings.Builder
			if rain24 >= 5 {
				b.WriteString(fmt.Sprintf("Forecast shows **%.1f mm** of rain near **%s** over the next 24 hours (%.0f%% chance). Because meaningful rain is expected, watering can wait.\n\n**Next step:** Check the soil after rain passes before turning water on.", rain24, top.FieldName, prob))
			} else if rain24 > 0.2 {
				b.WriteString(fmt.Sprintf("Only light rain (**%.1f mm**, %.0f%% chance) is forecast near **%s** over the next 24 hours, which is not enough to replace irrigation on its own.\n\n**Next step:** Decide watering based on a fresh soil check.", rain24, prob, top.FieldName))
			} else {
				b.WriteString(fmt.Sprintf("No rain is forecast near **%s** over the next 24 hours (0.0 mm expected).\n\n**Next step:** Check your field's soil moisture to decide whether watering is needed.", top.FieldName))
			}
			return b.String(), fmt.Sprintf("%s forecast: %.1f mm in 24h", top.FieldName, rain24)
		}
	}

	if len(eval.Decisions) == 0 {
		switch lang {
		case "hi":
			return "इस सवाल से जुड़ा कोई रिकॉर्ड अभी नहीं मिला।", "कोई रिकॉर्ड नहीं"
		case "kn":
			return "ಈ ಪ್ರಶ್ನೆಗೆ ಸಂಬಂಧಿಸಿದ ಮಾಹಿತಿ ಕಂಡುಬಂದಿಲ್ಲ.", "ಮಾಹಿತಿ ಇಲ್ಲ"
		case "ta":
			return "இந்தக் கேள்விக்குப் பொருந்தும் பதிவுகள் இன்னும் கிடைக்கவில்லை.", "பதிவுகள் இல்லை"
		default:
			return "No matching records were found for this question yet.", "No matching records"
		}
	}

	// 4. Multi-field side-by-side comparison ("Compare North Tomato and East Orchard")
	if intent == "compare_fields" && len(eval.Decisions) > 1 {
		var rows []string
		for _, d := range eval.Decisions {
			mTxt := "no reading"
			if d.CurrentMoisture != nil {
				mTxt = fmt.Sprintf("%.1f%% (%s)", *d.CurrentMoisture, d.DataQualityLabel)
			}
			rows = append(rows, fmt.Sprintf("- **%s** (%s): %s · suitable %.0f–%.0f%% · %s", d.FieldName, d.CropType, mTxt, d.ThresholdLow, d.ThresholdHigh, d.DecisionLabel))
		}
		if lang == "hi" {
			return fmt.Sprintf("चुने हुए खेतों की तुलना:\n%s", strings.Join(rows, "\n")), fmt.Sprintf("%d खेतों की तुलना", len(eval.Decisions))
		}
		if lang == "kn" {
			return fmt.Sprintf("ಆಯ್ದ ಹೊಲಗಳ ಹೋಲಿಕೆ:\n%s", strings.Join(rows, "\n")), fmt.Sprintf("%d ಹೊಲಗಳ ಹೋಲಿಕೆ", len(eval.Decisions))
		}
		if lang == "ta" {
			return fmt.Sprintf("தேர்ந்தெடுத்த **%d வயல்களின்** ஒப்பீடு:\n%s", len(eval.Decisions), strings.Join(rows, "\n")), fmt.Sprintf("%d வயல்கள் ஒப்பீடு", len(eval.Decisions))
		}
		return fmt.Sprintf("Here is how your **%d fields** compare right now:\n%s\n\n**Next step:** Focus first on any field needing a fresh reading or urgent watering.",
			len(eval.Decisions), strings.Join(rows, "\n")), fmt.Sprintf("Compared %d fields", len(eval.Decisions))
	}

	top := eval.Decisions[0]

	// 4b. Over-irrigation / too wet intent
	if intent == "over_irrigation" {
		if lang == "hi" {
			if top.CurrentMoisture != nil && *top.CurrentMoisture > top.ThresholdHigh {
				if !top.ReliableForDecision {
					return fmt.Sprintf("मैं अभी यह पुष्टि नहीं कर सकता कि कोई खेत ज़्यादा सींचा गया है, क्योंकि **%s** का पिछला माप (%s) पुराना है।\n\n**अगला कदम:** पानी न दें और पहले खेत में जाकर मिट्टी की ताज़ा जाँच करें।\n- पिछला माप: %.1f%% (सामान्य सीमा: %.0f–%.0f%%)",
						top.FieldName, top.DataQualityLabel, *top.CurrentMoisture, top.ThresholdLow, top.ThresholdHigh), fmt.Sprintf("%s: ताज़ा जाँच आवश्यक", top.FieldName)
				}
				return fmt.Sprintf("**%s** में मिट्टी का पानी लक्ष्य सीमा (%.0f–%.0f%%) से ऊपर (%.1f%%) है, इसलिए पानी रोक दें।\n\n**अगला कदम:** आज सिंचाई न करें और खेत की जल निकासी जाँचें।",
					top.FieldName, top.ThresholdLow, top.ThresholdHigh, *top.CurrentMoisture), fmt.Sprintf("%s: अधिक नमी का संकेत", top.FieldName)
			}
			return "अभी किसी भी खेत में ज़रूरत से ज़्यादा पानी होने के सबूत नहीं मिले हैं।", "कोई अधिक नमी नहीं"
		}
		if lang == "kn" {
			if top.CurrentMoisture != nil && *top.CurrentMoisture > top.ThresholdHigh {
				if !top.ReliableForDecision {
					return fmt.Sprintf("ಈಗ ಯಾವುದೇ ಹೊಲಕ್ಕೆ ಅತಿಯಾಗಿ ನೀರು ಹರಿಸಲಾಗಿದೆ ಎಂದು ಖಚಿತಪಡಿಸಲು ಸಾಧ್ಯವಿಲ್ಲ, ಏಕೆಂದರೆ **%s** ಹೊಲದ ಕೊನೆಯ ಅಳತೆ ಹಳೆಯದಾಗಿದೆ.\n\n**ಮುಂದಿನ ಹೆಜ್ಜೆ:** ಈಗ ನೀರು ಹಾಕಬೇಡಿ, ಮೊದಲು ತಾಜಾ ಮಣ್ಣಿನ ತೇವಾಂಶ ಪರೀಕ್ಷೆ ಮಾಡಿ.\n- ಕೊನೆಯ ಅಳತೆ: %.1f%% (ಸಾಮಾನ್ಯ ಮಿತಿ: %.0f–%.0f%%)",
						top.FieldName, *top.CurrentMoisture, top.ThresholdLow, top.ThresholdHigh), fmt.Sprintf("%s: ತಾಜಾ ಪರೀಕ್ಷೆ ಅಗತ್ಯ", top.FieldName)
				}
				return fmt.Sprintf("**%s** ಹೊಲದಲ್ಲಿ ಮಣ್ಣಿನ ನೀರು ಗುರಿ ಮಿತಿಗಿಂತ (%.0f–%.0f%%) ಹೆಚ್ಚಾಗಿದೆ (%.1f%%).\n\n**ಮುಂದಿನ ಹೆಜ್ಜೆ:** ಇಂದು ನೀರಾವರಿ ನಿಲ್ಲಿಸಿ ಮತ್ತು ನೀರು ಹರಿದುಹೋಗುವ ವ್ಯವಸ್ಥೆ ಪರಿಶೀಲಿಸಿ.",
					top.FieldName, top.ThresholdLow, top.ThresholdHigh, *top.CurrentMoisture), fmt.Sprintf("%s: ಹೆಚ್ಚು ತೇವಾಂಶ", top.FieldName)
			}
			return "ಪ್ರಸ್ತುತ ಯಾವುದೇ ಹೊಲದಲ್ಲಿ ಅತಿಯಾದ ನೀರಿನ ಲಕ್ಷಣ ಕಂಡುಬಂದಿಲ್ಲ.", "ಅತಿಯಾದ ನೀರು ಇಲ್ಲ"
		}
		if lang == "ta" {
			if top.CurrentMoisture != nil && *top.CurrentMoisture > top.ThresholdHigh {
				if !top.ReliableForDecision {
					return fmt.Sprintf("**%s** வயலின் கடைசி அளவீடு பழையதாக உள்ளதால் அதிக நீர் பாய்ச்சப்பட்டுள்ளதா என உறுதிப்படுத்த முடியவில்லை.\n\n**அடுத்த நடவடிக்கை:** இப்போது நீர் பாய்ச்சுவதை நிறுத்தி புதிய மண் ஈரப்பத சோதனை செய்யவும்.\n- முந்தைய அளவீடு: %.1f%% (உகந்த வரம்பு: %.0f–%.0f%%)",
						top.FieldName, *top.CurrentMoisture, top.ThresholdLow, top.ThresholdHigh), fmt.Sprintf("%s: புதிய சோதனை தேவை", top.FieldName)
				}
				return fmt.Sprintf("**%s** வயலில் மண் ஈரப்பதம் உகந்த வரம்பை (%.0f–%.0f%%) விட அதிகமாக உள்ளது (%.1f%%).\n\n**அடுத்த நடவடிக்கை:** இன்று நீர் பாய்ச்சுவதை நிறுத்தி வடிகால் வசதியை சரிபார்க்கவும்.",
					top.FieldName, top.ThresholdLow, top.ThresholdHigh, *top.CurrentMoisture), fmt.Sprintf("%s: அதிக ஈரப்பதம்", top.FieldName)
			}
			return "தற்போது எந்த வயலிலும் அதிகப்படியான நீர் தேக்கம் காணப்படவில்லை.", "அதிக ஈரப்பதம் இல்லை"
		}
		if len(eval.Decisions) == 1 && (top.CurrentMoisture == nil || *top.CurrentMoisture <= top.ThresholdHigh) {
			return "No field shows excess soil water above its suitable range right now.\n\n**Next step:** Check your wettest field directly if you notice standing water.", "No fields showing excess soil water"
		}
		var names []string
		for _, d := range eval.Decisions {
			if d.CurrentMoisture != nil && *d.CurrentMoisture > d.ThresholdHigh {
				names = append(names, fmt.Sprintf("**%s** (%.1f%% vs %.0f–%.0f%% suitable range; %s)", d.FieldName, *d.CurrentMoisture, d.ThresholdLow, d.ThresholdHigh, d.DataQualityLabel))
			}
		}
		if !top.ReliableForDecision {
			return fmt.Sprintf("I cannot confirm active over-watering right now because the latest readings are old.\n\n**Next step:** Hold watering and take a fresh soil check first.\n- Highest earlier readings: %s",
				strings.Join(names, "; ")), fmt.Sprintf("%s: high earlier reading, fresh check needed", top.FieldName)
		}
		return fmt.Sprintf("**%s** is above its suitable soil water range (%.1f%% vs %.0f–%.0f%%), which points to possible excess wetness.\n\n**Next step:** Skip watering today and check drainage.",
			top.FieldName, *top.CurrentMoisture, top.ThresholdLow, top.ThresholdHigh), fmt.Sprintf("%s: possible excess moisture", top.FieldName)
	}

	// 5. Focused field or comparison decision (What happened -> Why it matters -> What to do next)
	recentWaterNoteEN := ""
	recentWaterNoteHI := ""
	recentWaterNoteKN := ""
	recentWaterNoteTA := ""
	if top.HoursSinceIrrigation != nil && *top.HoursSinceIrrigation <= 48 && top.ReliableForDecision && top.StatusCode == services.StatusNoWateringNeeded {
		recentWaterNoteEN = fmt.Sprintf("**%s** was watered %.0f hours ago, and today's fresh reading (%.1f%%) is inside its suitable range (%.0f–%.0f%%). ", top.FieldName, *top.HoursSinceIrrigation, *top.CurrentMoisture, top.ThresholdLow, top.ThresholdHigh)
		recentWaterNoteHI = fmt.Sprintf("**%s** में %.0f घंटे पहले सिंचाई हुई थी और आज की ताज़ा नमी (%.1f%%) अच्छी सीमा (%.0f–%.0f%%) के अंदर है। ", top.FieldName, *top.HoursSinceIrrigation, *top.CurrentMoisture, top.ThresholdLow, top.ThresholdHigh)
		recentWaterNoteKN = fmt.Sprintf("**%s** ಹೊಲಕ್ಕೆ %.0f ಗಂಟೆಗಳ ಹಿಂದೆ ನೀರು ಹಾಕಲಾಗಿದೆ ಮತ್ತು ಇಂದಿನ ತಾಜಾ ತೇವಾಂಶ (%.1f%%) ಸೂಕ್ತ ಮಿತಿಯೊಳಗೆ (%.0f–%.0f%%) ಇದೆ। ", top.FieldName, *top.HoursSinceIrrigation, *top.CurrentMoisture, top.ThresholdLow, top.ThresholdHigh)
		recentWaterNoteTA = fmt.Sprintf("**%s** வயலுக்கு %.0f மணி நேரம் முன் நீர் பாய்ச்சப்பட்டது; இன்றைய புதிய அளவீடு (%.1f%%) உகந்த வரம்புக்குள் (%.0f–%.0f%%) உள்ளது. ", top.FieldName, *top.HoursSinceIrrigation, *top.CurrentMoisture, top.ThresholdLow, top.ThresholdHigh)
	}

	rain24Val := 0.0
	if top.Forecast24hRainMM != nil {
		rain24Val = *top.Forecast24hRainMM
	}
	if lang == "hi" {
		moistTxt := "कोई माप उपलब्ध नहीं"
		if top.CurrentMoisture != nil {
			moistTxt = fmt.Sprintf("%.1f%% (%s)", *top.CurrentMoisture, ageTextHI(top.ReadingAgeHours))
		}
		weatherTxt := "स्थान दर्ज नहीं होने से स्थानीय बारिश उपलब्ध नहीं है"
		if top.WeatherAvailable {
			weatherTxt = fmt.Sprintf("अगले 24 घंटे में अनुमानित बारिश %.1f मिमी", rain24Val)
		}
		lead := recentWaterNoteHI
		if lead == "" {
			lead = fmt.Sprintf("**%s** — %s", top.FieldName, statusLabelHI(top.StatusCode))
		}
		return fmt.Sprintf("%s\n\n**अगला कदम:** %s\n- मिट्टी में पानी: %s (अच्छी सीमा: %.0f–%.0f%%)\n- मौसम: %s",
			lead, actionLabelHI(top.StatusCode), moistTxt, top.ThresholdLow, top.ThresholdHigh, weatherTxt),
			fmt.Sprintf("%s: %s", top.FieldName, statusLabelHI(top.StatusCode))
	}

	if lang == "kn" {
		moistTxt := "ಯಾವುದೇ ಅಳತೆ ಇಲ್ಲ"
		if top.CurrentMoisture != nil {
			moistTxt = fmt.Sprintf("%.1f%% (%s)", *top.CurrentMoisture, ageTextKN(top.ReadingAgeHours))
		}
		weatherTxt := "ಸ್ಥಳದ ವಿವರ ಇಲ್ಲದ ಕಾರಣ ಸ್ಥಳೀಯ ಮಳೆ ಮಾಹಿತಿ ಲಭ್ಯವಿಲ್ಲ"
		if top.WeatherAvailable {
			weatherTxt = fmt.Sprintf("ಮುಂದಿನ 24 ಗಂಟೆಯಲ್ಲಿ ನಿರೀಕ್ಷಿತ ಮಳೆ %.1f ಮಿಮೀ", rain24Val)
		}
		lead := recentWaterNoteKN
		if lead == "" {
			lead = fmt.Sprintf("**%s** — %s", top.FieldName, statusLabelKN(top.StatusCode))
		}
		return fmt.Sprintf("%s\n\n**ಮುಂದಿನ ಹೆಜ್ಜೆ:** %s\n- ಮಣ್ಣಿನ ನೀರು: %s (ಸರಿಯಾದ ಮಿತಿ: %.0f–%.0f%%)\n- ಹವಾಮಾನ: %s",
			lead, actionLabelKN(top.StatusCode), moistTxt, top.ThresholdLow, top.ThresholdHigh, weatherTxt),
			fmt.Sprintf("%s: %s", top.FieldName, statusLabelKN(top.StatusCode))
	}

	if lang == "ta" {
		moistTxt := "அளவீடு எதுவும் இல்லை"
		if top.CurrentMoisture != nil {
			moistTxt = fmt.Sprintf("%.1f%% (%s)", *top.CurrentMoisture, ageTextTA(top.ReadingAgeHours))
		}
		weatherTxt := "வயல் இருப்பிடம் சேர்க்கப்படாததால் உள்ளூர் மழை முன்னறிவிப்பு இல்லை"
		if top.WeatherAvailable {
			weatherTxt = fmt.Sprintf("அடுத்த 24 மணி நேர மழை கணிப்பு %.1f மி.மீ", rain24Val)
		}
		lead := recentWaterNoteTA
		if lead == "" {
			lead = fmt.Sprintf("**%s** — %s", top.FieldName, statusLabelTA(top.StatusCode))
		}
		return fmt.Sprintf("%s\n\n**அடுத்த நடவடிக்கை:** %s\n- மண் ஈரப்பதம்: %s (உகந்த வரம்பு: %.0f–%.0f%%)\n- வானிலை: %s",
			lead, actionLabelTA(top.StatusCode), moistTxt, top.ThresholdLow, top.ThresholdHigh, weatherTxt),
			fmt.Sprintf("%s: %s", top.FieldName, statusLabelTA(top.StatusCode))
	}

	var b strings.Builder
	if recentWaterNoteEN != "" {
		b.WriteString(recentWaterNoteEN + "\n\n")
	} else {
		b.WriteString(fmt.Sprintf("**%s — %s.** %s\n\n", top.FieldName, top.DecisionLabel, top.PlainSummary))
	}
	b.WriteString(fmt.Sprintf("**Next step:** %s in [%s](/fields/%d).\n", top.ActionPrompt, top.FieldName, top.FieldID))
	if top.CurrentMoisture != nil {
		b.WriteString(fmt.Sprintf("- Water in soil: **%.1f%%** (suitable for %s: %.0f–%.0f%%, %s)\n",
			*top.CurrentMoisture, top.CropType, top.ThresholdLow, top.ThresholdHigh, top.DataQualityLabel))
	}
	b.WriteString(fmt.Sprintf("- Weather: %s", top.WeatherInfluence))
	if len(eval.Decisions) > 1 {
		var others []string
		for _, d := range eval.Decisions[1:] {
			others = append(others, fmt.Sprintf("%s (%s)", d.FieldName, d.DecisionLabel))
		}
		b.WriteString(fmt.Sprintf("\n- Other matching fields: %s", strings.Join(others, ", ")))
	}
	return b.String(), fmt.Sprintf("%s: %s", top.FieldName, top.DecisionLabel)
}

func buildGeneralAgronomyReply(qLower, lang string) (string, string) {
	switch {
	case strings.Contains(qLower, "drip") || strings.Contains(qLower, "sprinkler") || strings.Contains(qLower, "flood"):
		if lang == "hi" {
			return "ड्रिप सिंचाई सीधे जड़ों के पास धीरे-धीरे पानी पहुँचाती है, जिससे वाष्पीकरण और खरपतवार दोनों कम होते हैं और खुले बहाव की तुलना में काफी पानी बचता है।\n\nअपने किसी खेत के लिए सलाह चाहें तो खेत का नाम लिखें।", "सिंचाई तरीके की जानकारी"
		}
		if lang == "kn" {
			return "ಹನಿ ನೀರಾವರಿ (Drip) ನೇರವಾಗಿ ಬೇರುಗಳ ಬಳಿ ನಿಧಾನವಾಗಿ ನೀರು ನೀಡುವುದರಿಂದ ಆವಿಯಾಗುವಿಕೆ ಮತ್ತು ಕಳೆ ಕಡಿಮೆಯಾಗುತ್ತದೆ ಹಾಗೂ ಸಾಂಪ್ರದಾಯಿಕ ನೀರಾವರಿಗಿಂತ ನೀರು ಉಳಿತಾಯವಾಗುತ್ತದೆ.\n\nನಿಮ್ಮ ಹೊಲಕ್ಕೆ ಸಂಬಂಧಿಸಿದ ಸಲಹೆಗಾಗಿ ಹೊಲದ ಹೆಸರನ್ನು ಕೇಳಿ.", "ನೀರಾವರಿ ವಿಧಾನದ ಮಾಹಿತಿ"
		}
		if lang == "ta" {
			return "சொட்டு நீர்ப்பாசனம் நேரடியாக வேர்ப்பகுதிக்கு மெதுவாக நீர் தருவதால் ஆவியாதல் மற்றும் களைகள் குறைந்து அதிக நீர் சேமிக்கப்படும்.\n\nஉங்கள் குறிப்பிட்ட வயலுக்கு ஆலோசனை வேண்டுமெனில் வயலின் பெயரைக் குறிப்பிடவும்.", "நீர்ப்பாசன முறை தகவல்"
		}
		return "Drip irrigation delivers water slowly right to the root zone, cutting evaporation and runoff while keeping leaves drier and healthier than flood irrigation.\n\nAsk about a specific field on your farm whenever you want soil moisture or schedule advice.", "Drip vs other irrigation"

	case strings.Contains(qLower, "mulch") || strings.Contains(qLower, "मल्च") || strings.Contains(qLower, "ಮಲ್ಚ") || strings.Contains(qLower, "மூடாக்கு"):
		if lang == "hi" {
			return "मल्चिंग (सूखे पत्ते या पुआल से मिट्टी ढँकना) धूप से पानी उड़ना कम करती है, जड़ों को ठंडा रखती है और खरपतवार रोकती है।\n\nअपने किसी खेत के बारे में पूछने के लिए खेत का नाम लिखें।", "मल्चिंग की सलाह"
		}
		if lang == "kn" {
			return "ಮಲ್ಚಿಂಗ್ (ಒಣ ಎಲೆ ಅಥವಾ ಹುಲ್ಲಿನಿಂದ ಮಣ್ಣನ್ನು ಮುಚ್ಚುವುದು) ಬಿಸಿಲಿನಿಂದ ತೇವಾಂಶ ಆವಿಯಾಗುವುದನ್ನು ತಡೆಯುತ್ತದೆ, ಬೇರುಗಳನ್ನು ತಂಪಾಗಿರಿಸುತ್ತದೆ ಮತ್ತು ಕಳೆಗಳನ್ನು ನಿಯಂತ್ರಿಸುತ್ತದೆ.\n\nನಿಮ್ಮ ಹೊಲದ ಮಾಹಿತಿಗಾಗಿ ಹೊಲದ ಹೆಸರನ್ನು ಕೇಳಿ.", "ಮಲ್ಚಿಂಗ್ ಮಾಹಿತಿ"
		}
		if lang == "ta" {
			return "மூடாக்கு இடுதல் (உலர் இலைகள் அல்லது வைக்கோலால் மண்ணை மூடுதல்) வெயிலால் ஈரப்பதம் ஆவியாவதைத் தடுத்து வேர்களைக் குளிர்ச்சியாக வைத்திருக்கும்.\n\nகுறிப்பிட்ட வயலின் ஈரப்பதத்தை அறிய வயல் பெயரைக் கேளுங்கள்.", "மூடாக்கு ஆலோசனை"
		}
		return "Mulching covers bare soil around crops with straw or dry leaves, reducing daytime evaporation, cooling roots, and suppressing weeds so soil stays moist longer.\n\nName any field on your farm if you want to check its current soil moisture.", "How mulching helps crops"

	case strings.Contains(qLower, "compost") || strings.Contains(qLower, "fertiliz") || strings.Contains(qLower, "manure") || strings.Contains(qLower, "खाद") || strings.Contains(qLower, "ಗೊಬ್ಬರ") || strings.Contains(qLower, "உரம்"):
		if lang == "hi" {
			return "सड़ी हुई गोबर खाद या कम्पोस्ट मिट्टी की पानी रोकने की क्षमता बढ़ाती है। इसे पौधों की जड़ के पास मिलाकर हल्की सिंचाई करने से पोषक तत्व अच्छी तरह घुलते हैं।", "खाद और मिट्टी की सेहत"
		}
		if lang == "kn" {
			return "ಚೆನ್ನಾಗಿ ಕೊಳೆತ ಕಾಂಪೋಸ್ಟ್ ಅಥವಾ ಕೊಟ್ಟಿಗೆ ಗೊಬ್ಬರವು ಮಣ್ಣಿನ ನೀರು ಹಿಡಿದಿಟ್ಟುಕೊಳ್ಳುವ ಶಕ್ತಿಯನ್ನು ಹೆಚ್ಚಿಸುತ್ತದೆ. ಗೊಬ್ಬರ ಹಾಕಿದ ನಂತರ ಹಗುರವಾಗಿ ನೀರು ಹಾಯಿಸುವುದು ಉತ್ತಮ.", "ಗೊಬ್ಬರ ಮತ್ತು ಮಣ್ಣಿನ ಆರೋಗ್ಯ"
		}
		if lang == "ta" {
			return "நன்கு மட்கிய தொழு உரம் அல்லது கம்போஸ்ட் மண்ணின் நீர் பிடிப்புத் திறனை அதிகரிக்கும். ஈரப்பதமான மண்ணில் உரம் இட்டு இலேசாக நீர் பாய்ச்சுவது சிறந்தது.", "உரம் மற்றும் மண் ஆரோக்கியம்"
		}
		return "Well-rotted compost improves soil structure so both sandy and clay soils hold water evenly without waterlogging roots. Apply fertilizer around moist soil rather than dry soil to protect roots.", "Compost & fertilizer tips"

	case strings.Contains(qLower, "yellow") || strings.Contains(qLower, "wilt") || strings.Contains(qLower, "curl") || strings.Contains(qLower, "rot") || strings.Contains(qLower, "pest") || strings.Contains(qLower, "disease") || strings.Contains(qLower, "நோய்") || strings.Contains(qLower, "மஞ்சள்"):
		if lang == "hi" {
			return "पीले पत्ते या मुरझाना बहुत कम पानी और बहुत ज़्यादा पानी दोनों कारणों से हो सकता है। पत्तियों पर दोष डालने से पहले जड़ क्षेत्र की मिट्टी छूकर देखें कि वह सूखी है या गीली।", "पौधे के लक्षणों की जांच"
		}
		if lang == "kn" {
			return "ಎಲೆಗಳು ಹಳದಿಯಾಗುವುದು ಅಥವಾ ಬಾಡುವುದು ನೀರು ಕಡಿಮೆಯಾದಾಗಲೂ ಮತ್ತು ನೀರು ಹೆಚ್ಚಾದಾಗಲೂ ಕಾಣಿಸಬಹುದು. ಗಿಡಗಳಿಗೆ ನೀರು ಕೊಡುವ ಮೊದಲು ಬೇರಿನ ಹತ್ತಿರ ಮಣ್ಣನ್ನು ಮುಟ್ಟಿ ಪರೀಕ್ಷಿಸಿ.", "ಬೆಳೆ ಲಕ್ಷಣಗಳ ಮಾರ್ಗದರ್ಶಿ"
		}
		if lang == "ta" {
			return "இலைகள் மஞ்சளாதல் அல்லது வாடுதல் குறைந்த ஈரப்பதம் மற்றும் அதிக நீர் தேக்கம் இரண்டாலும் ஏற்படலாம். மருந்து தெளிக்கும் முன் வேர்ப்பகுதி மண்ணைச் சரிபார்த்து பாதிக்கப்பட்ட இலையைப் படம் எடுத்துப் பதிவேற்றவும்.", "பயிர் அறிகுறி சோதனை"
		}
		return "Yellow leaves or wilting can happen from either dry soil or over-watered roots. Always feel the soil 2–3 inches below the surface before adding more water, especially if water drains slowly.", "Plant stress & soil check"

	case strings.Contains(qLower, "hello") || strings.Contains(qLower, "hi") || strings.Contains(qLower, "hey") || strings.Contains(qLower, "namaste") || strings.Contains(qLower, "help") || strings.Contains(qLower, "what can you do") || strings.Contains(qLower, "who are you") || strings.Contains(qLower, "नमस्ते") || strings.Contains(qLower, "ನಮಸ್ಕಾರ") || strings.Contains(qLower, "வணக்கம்"):
		if lang == "hi" {
			return "नमस्ते! मैं वर्डेंट हूँ। आप मुझसे पूछ सकते हैं:\n- आज किस खेत को पानी चाहिए या मेरा खेत कैसा है?\n- क्या कल बारिश होने की संभावना है?\n- टमाटर वाले खेत में पिछली सिंचाई कब हुई?", "सहायक परिचय"
		}
		if lang == "kn" {
			return "ನಮಸ್ಕಾರ! ನಾನು ವರ್ಡಾಂಟ್. ನೀವು ನನ್ನನ್ನು ಕೇಳಬಹುದು:\n- ಇಂದು ಯಾವ ಹೊಲಕ್ಕೆ ನೀರು ಬೇಕು ಅಥವಾ ನನ್ನ ತೋಟ ಹೇಗಿದೆ?\n- ನಾಳೆ ಮಳೆ ಬರುವ ಸಾಧ್ಯತೆ ಇದೆಯೇ?\n- ಕಳೆದ 7 ದಿನಗಳಲ್ಲಿ ಎಷ್ಟು ನೀರು ಬಳಸಲಾಗಿದೆ?", "ಸಹಾಯಕ ಪರಿಚಯ"
		}
		if lang == "ta" {
			return "வணக்கம்! நான் வெர்டன்ட் (Verdant). நீங்கள் என்னிடம் கேட்கலாம்:\n- இன்று எந்த வயலுக்கு நீர் பாய்ச்ச வேண்டும்?\n- நாளை மழை பெய்ய வாய்ப்பு உள்ளதா?\n- கடந்த 7 நாட்களில் எவ்வளவு நீர் பயன்படுத்தப்பட்டது?", "உதவி அறிமுகம்"
		}
		return "Hello! I am Verdant. Ask me things like:\n- \"Should I water my tomato field today?\"\n- \"How is my farm doing?\"\n- \"Is rain expected tomorrow?\"\n- \"How much water did I use this month?\"", "How Verdant can help"

	default:
		if lang == "hi" {
			return "अच्छी फसल के लिए सुबह जल्दी या शाम को जड़ों के पास सिंचाई करना और मिट्टी में जैविक खाद व मल्चिंग रखना सबसे कारगर होता है।\n\nअगर आप अपने किसी खास खेत, मिट्टी की नमी, बारिश या सिंचाई रिकॉर्ड के बारे में पूछना चाहते हैं, तो खेत का नाम लिखें।", "सामान्य कृषि सलाह"
		}
		if lang == "kn" {
			return "ಉತ್ತಮ ಬೆಳೆಗೆ ಬೆಳಿಗ್ಗೆ ಬೇಗ ಅಥವಾ ಸಂಜೆ ಬೇರುಗಳ ಹತ್ತಿರ ನೀರು ಕೊಡುವುದು ಮತ್ತು ಸಾವಯವ ಗೊಬ್ಬರ ಹಾಗೂ ಮಲ್ಚಿಂಗ್ ಬಳಸುವುದು ಬಹಳ ಸಹಕಾರಿ.\n\nನಿಮ್ಮ ನಿರ್ದಿಷ್ಟ ಹೊಲದ ತೇವಾಂಶ, ಮಳೆ ಅಥವಾ ನೀರಾವರಿ ಮಾಹಿತಿ ಬೇಕಿದ್ದರೆ ಹೊಲದ ಹೆಸರನ್ನು ಕೇಳಿ.", "ಸಾಮಾನ್ಯ ಕೃಷಿ ಸಲಹೆ"
		}
		if lang == "ta" {
			return "நல்ல பயிர் வளர்ச்சிக்கு அதிகாலை அல்லது மாலையில் வேர்ப்பகுதிக்கு நீர் பாய்ச்சுவதும் மண்ணில் கரிம உரம் மற்றும் மூடாக்கு பயன்படுத்துவதும் சிறந்தது.\n\nகுறிப்பிட்ட வயலின் மண் ஈரப்பதம், மழை அல்லது நீர்ப்பாசனப் பதிவைப் பார்க்க வயலின் பெயரைக் கேளுங்கள்.", "பொது வேளாண் ஆலோசனை"
		}
		return "For healthy crop water management, check root-zone moisture rather than surface soil, water early in the morning to reduce evaporation, and adjust schedules after rain.\n\nAsk about any specific field, rain forecast, watering schedule, or past water usage whenever you are ready.", "General farming guidance"
	}
}

func statusLabelHI(st services.FarmerStatus) string {
	switch st {
	case services.StatusIrrigationRecommended:
		return "सिंचाई की सलाह है"
	case services.StatusCheckBeforeWatering:
		return "पानी देने से पहले जाँच करें"
	case services.StatusNoWateringNeeded:
		return "अभी पानी की ज़रूरत नहीं"
	case services.StatusPossibleExcessMoisture:
		return "अधिक नमी की संभावना"
	case services.StatusMeasurementNeeded:
		return "मिट्टी की पहली जाँच ज़रूरी है"
	case services.StatusSensorAttention:
		return "सेंसर या मिट्टी की ताज़ा जाँच करें"
	default:
		return "जाँच आवश्यक"
	}
}

func statusLabelKN(st services.FarmerStatus) string {
	switch st {
	case services.StatusIrrigationRecommended:
		return "ನೀರಾವರಿ ಅಗತ್ಯವಿದೆ"
	case services.StatusCheckBeforeWatering:
		return "ನೀರು ಹಾಕುವ ಮೊದಲು ಪರಿಶೀಲಿಸಿ"
	case services.StatusNoWateringNeeded:
		return "ಈಗ ನೀರು ಅಗತ್ಯವಿಲ್ಲ"
	case services.StatusPossibleExcessMoisture:
		return "ಹೆಚ್ಚುವರಿ ತೇವಾಂಶ ಸಾಧ್ಯತೆ"
	case services.StatusMeasurementNeeded:
		return "ಮಣ್ಣಿನ ಅಳತೆ ಅಗತ್ಯವಿದೆ"
	case services.StatusSensorAttention:
		return "ಸೆನ್ಸರ್ ಅಥವಾ ಮಣ್ಣಿನ ಪರಿಶೀಲನೆ ಅಗತ್ಯ"
	default:
		return "ಪರಿಶೀಲಿಸಿ"
	}
}

func actionLabelHI(st services.FarmerStatus) string {
	switch st {
	case services.StatusIrrigationRecommended:
		return "खेत में सिंचाई की तैयारी करें और पानी देने के बाद लॉग दर्ज करें।"
	case services.StatusPossibleExcessMoisture:
		return "आज पानी न दें और खेत में पानी निकासी की जाँच करें।"
	case services.StatusMeasurementNeeded:
		return "इस खेत की पहली मिट्टी नमी जाँच ऐप में दर्ज करें।"
	default:
		return "खेत का सेंसर या मिट्टी की ताज़ा नमी जाँचकर नया मान दर्ज करें।"
	}
}

func actionLabelKN(st services.FarmerStatus) string {
	switch st {
	case services.StatusIrrigationRecommended:
		return "ಇಂದು ನೀರಾವರಿ ಯೋಜನೆ ಪರಿಶೀಲಿಸಿ ನೀರು ಹರಿಸಿ."
	case services.StatusPossibleExcessMoisture:
		return "ಇಂದು ನೀರು ಹಾಕಬೇಡಿ ಮತ್ತು ಹೊಲದಲ್ಲಿ ನೀರು ನಿಲ್ಲುತ್ತಿದೆಯೇ ಎಂದು ನೋಡಿ."
	case services.StatusMeasurementNeeded:
		return "ಈ ಹೊಲದ ಮೊದಲ ಮಣ್ಣಿನ ತೇವಾಂಶ ಅಳತೆಯನ್ನು ಸೇರಿಸಿ."
	default:
		return "ಹೊಲದ ಸೆನ್ಸರ್ ಅಥವಾ ಮಣ್ಣನ್ನು ಪರಿಶೀಲಿಸಿ ಹೊಸ ಅಳತೆ ದಾಖಲಿಸಿ."
	}
}

func ageTextHI(hours *float64) string {
	if hours == nil {
		return "समय अज्ञात"
	}
	if *hours < 24 {
		return fmt.Sprintf("%.0f घंटे पहले", *hours)
	}
	return fmt.Sprintf("%.0f दिन पहले", *hours/24.0)
}

func ageTextKN(hours *float64) string {
	if hours == nil {
		return "ಸಮಯ ತಿಳಿದಿಲ್ಲ"
	}
	if *hours < 24 {
		return fmt.Sprintf("%.0f ಗಂಟೆಗಳ ಹಿಂದೆ", *hours)
	}
	return fmt.Sprintf("%.0f ದಿನಗಳ ಹಿಂದೆ", *hours/24.0)
}

func statusLabelTA(st services.FarmerStatus) string {
	switch st {
	case services.StatusIrrigationRecommended:
		return "நீர் பாய்ச்ச பரிந்துரைக்கப்படுகிறது"
	case services.StatusCheckBeforeWatering:
		return "நீர் பாய்ச்சும் முன் மண் சரிபார்க்கவும்"
	case services.StatusNoWateringNeeded:
		return "இப்போது நீர் தேவையில்லை"
	case services.StatusPossibleExcessMoisture:
		return "அதிக ஈரப்பதம் இருக்கலாம்"
	case services.StatusMeasurementNeeded:
		return "முதல் மண் அளவீடு தேவை"
	case services.StatusSensorAttention:
		return "சென்சார் அல்லது மண்ணை சரிபார்க்கவும்"
	default:
		return "சரிபார்க்கவும்"
	}
}

func actionLabelTA(st services.FarmerStatus) string {
	switch st {
	case services.StatusIrrigationRecommended:
		return "இன்று நீர்ப்பாசனத் திட்டத்தைச் சரிபார்த்து நீர் பாய்ச்சவும்."
	case services.StatusPossibleExcessMoisture:
		return "இன்று நீர் பாய்ச்சாமல் வயலின் வடிகால் வசதியை சரிபார்க்கவும்."
	case services.StatusMeasurementNeeded:
		return "இந்த வயலின் முதல் மண் ஈரப்பத அளவீட்டைப் பதிவு செய்யவும்."
	default:
		return "வயல் சென்சார் அல்லது மண்ணைச் சரிபார்த்து புதிய அளவீடு பதிவு செய்யவும்."
	}
}

func ageTextTA(hours *float64) string {
	if hours == nil {
		return "நேரம் தெரியவில்லை"
	}
	if *hours < 24 {
		return fmt.Sprintf("%.0f மணி நேரம் முன்", *hours)
	}
	return fmt.Sprintf("%.0f நாட்கள் முன்", *hours/24.0)
}
