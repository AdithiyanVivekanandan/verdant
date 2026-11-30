package services

import (
	"fmt"
	"strings"
)

type briefGlossaryEntry struct {
	Term        string `json:"term"`
	Explanation string `json:"explanation"`
}

func normalizeBriefLang(lang string) string {
	switch strings.ToLower(strings.TrimSpace(lang)) {
	case "hi":
		return "hi"
	case "kn":
		return "kn"
	case "ta":
		return "ta"
	default:
		return "en"
	}
}

func briefGreetingAndIntro(lang, window string) (string, string, string) {
	switch normalizeBriefLang(lang) {
	case "hi":
		switch window {
		case "evening":
			return "शुभ संध्या", "आज का खेती सारांश और कल के लिए ज़रूरी बातें यहाँ हैं।", "शाम का सारांश"
		case "day":
			return "नमस्ते", "खेतों की ताज़ा स्थिति और अभी ध्यान देने वाले काम यहाँ हैं।", "दिन का अपडेट"
		default:
			return "सुप्रभात", "आज आपके खेतों में क्या ज़रूरी है, यहाँ देखें।", "सुबह का ब्रीफ"
		}
	case "kn":
		switch window {
		case "evening":
			return "ಶುಭ ಸಂಜೆ", "ಇಂದಿನ ಹೊಲದ ಚಟುವಟಿಕೆ ಮತ್ತು ಮುಂದಿನ ಅಗತ್ಯಗಳು ಇಲ್ಲಿವೆ.", "ಸಂಜೆಯ ವರದಿ"
		case "day":
			return "ನಮಸ್ಕಾರ", "ನಿಮ್ಮ ಹೊಲಗಳ ಇಂದಿನ ಸ್ಥಿತಿ ಮತ್ತು ಗಮನಿಸಬೇಕಾದ ಅಂಶಗಳು ಇಲ್ಲಿವೆ.", "ದಿನದ ಮಾಹಿತಿ"
		default:
			return "ಶುಭೋದಯ", "ಇಂದು ನಿಮ್ಮ ಹೊಲಗಳಲ್ಲಿ ಏನು ಗಮನಿಸಬೇಕು ಎಂಬುದು ಇಲ್ಲಿದೆ.", "ಬೆಳಗಿನ ವರದಿ"
		}
	case "ta":
		switch window {
		case "evening":
			return "மாலை வணக்கம்", "இன்றைய பண்ணை சுருக்கமும் நாளைய முக்கிய பணிகளும் இங்கே உள்ளன.", "மாலை சுருக்கம்"
		case "day":
			return "வணக்கம்", "உங்கள் வயல்களின் தற்போதைய நிலையும் கவனிக்க வேண்டியவையும் இங்கே.", "இன்றைய சுருக்கம்"
		default:
			return "காலை வணக்கம்", "இன்று உங்கள் வயல்களில் கவனிக்க வேண்டிய முக்கிய தகவல்கள் இங்கே.", "காலை சுருக்கம்"
		}
	default:
		switch window {
		case "evening":
			return "Good evening", "Here is your evening farm wrap-up and what stays pending.", "Evening brief"
		case "day":
			return "Good afternoon", "Here is what needs your attention on the farm today.", "Today's brief"
		default:
			return "Good morning", "Here's what needs your attention today.", "Morning brief"
		}
	}
}

func briefLocalizedTitle(lang string) string {
	switch normalizeBriefLang(lang) {
	case "hi":
		return "फार्म ब्रीफ"
	case "kn":
		return "ಹೊಲದ ಸಂಕ್ಷಿಪ್ತ ವರದಿ"
	case "ta":
		return "பண்ணை சுருக்கம்"
	default:
		return "Farm Brief"
	}
}

func briefTodayWord(lang string) string {
	switch normalizeBriefLang(lang) {
	case "hi":
		return "आज"
	case "kn":
		return "ಇಂದು"
	case "ta":
		return "இன்று"
	default:
		return "Today"
	}
}

func briefHumanAge(lang string, hours *float64) string {
	l := normalizeBriefLang(lang)
	if hours == nil {
		switch l {
		case "hi":
			return "अभी तक कोई जाँच नहीं"
		case "kn":
			return "ಇನ್ನೂ ತಪಾಸಣೆ ದಾಖಲಾಗಿಲ್ಲ"
		case "ta":
			return "இதுவரை மண் சோதனை இல்லை"
		default:
			return "No reading saved yet"
		}
	}
	h := *hours
	if h < 0.25 {
		switch l {
		case "hi":
			return "अभी मापा गया"
		case "kn":
			return "ಈಗಷ್ಟೇ ಅಳೆಯಲಾಗಿದೆ"
		case "ta":
			return "இப்போது அளவிடப்பட்டது"
		default:
			return "Measured just now"
		}
	}
	if h < 1 {
		mins := int(h*60 + 0.5)
		if mins < 1 {
			mins = 1
		}
		switch l {
		case "hi":
			return fmt.Sprintf("%d मिनट पहले", mins)
		case "kn":
			return fmt.Sprintf("%d ನಿಮಿಷ ಹಿಂದೆ", mins)
		case "ta":
			return fmt.Sprintf("%d நிமிடம் முன்", mins)
		default:
			return fmt.Sprintf("%d min ago", mins)
		}
	}
	if h < 24 {
		hrs := int(h + 0.5)
		switch l {
		case "hi":
			return fmt.Sprintf("%d घंटे पहले", hrs)
		case "kn":
			return fmt.Sprintf("%d ಗಂಟೆ ಹಿಂದೆ", hrs)
		case "ta":
			return fmt.Sprintf("%d மணி முன்", hrs)
		default:
			return fmt.Sprintf("%d hr ago", hrs)
		}
	}
	days := int(h/24.0 + 0.5)
	if days < 1 {
		days = 1
	}
	switch l {
	case "hi":
		return fmt.Sprintf("%d दिन पहले", days)
	case "kn":
		return fmt.Sprintf("%d ದಿನಗಳ ಹಿಂದೆ", days)
	case "ta":
		return fmt.Sprintf("%d நாள் முன்", days)
	default:
		if days == 1 {
			return "1 day ago"
		}
		return fmt.Sprintf("%d days ago", days)
	}
}

func briefStatusLabel(lang string, status FarmerStatus) string {
	l := normalizeBriefLang(lang)
	switch status {
	case StatusIrrigationRecommended:
		switch l {
		case "hi":
			return "आज पानी देने की सलाह"
		case "kn":
			return "ಇಂದು ನೀರು ಕೊಡಲು ಸಲಹೆ"
		case "ta":
			return "இன்று நீர் பாய்ச்ச பரிந்துரை"
		default:
			return "Water recommended today"
		}
	case StatusCheckBeforeWatering:
		switch l {
		case "hi":
			return "पानी देने से पहले जाँच करें"
		case "kn":
			return "ನೀರು ಕೊಡುವ ಮೊದಲು ಪರಿಶೀಲಿಸಿ"
		case "ta":
			return "நீர் பாய்ச்சும் முன் மண் சரிபார்க்கவும்"
		default:
			return "Check soil before watering"
		}
	case StatusNoWateringNeeded:
		switch l {
		case "hi":
			return "मिट्टी की नमी ठीक है"
		case "kn":
			return "ಮಣ್ಣಿನ ತೇವಾಂಶ ಸರಿಯಾಗಿದೆ"
		case "ta":
			return "மண் ஈரப்பதம் சரியாக உள்ளது"
		default:
			return "Soil moisture is fine"
		}
	case StatusPossibleExcessMoisture:
		switch l {
		case "hi":
			return "पानी ज्यादा होने की संभावना"
		case "kn":
			return "ಹೆಚ್ಚುವರಿ ನೀರು ಇರಬಹುದು"
		case "ta":
			return "அதிக ஈரப்பதம் இருக்கலாம்"
		default:
			return "Possible excess moisture"
		}
	case StatusMeasurementNeeded:
		switch l {
		case "hi":
			return "पहली नमी जाँच ज़रूरी है"
		case "kn":
			return "ಮೊದಲ ಮಣ್ಣಿನ ಅಳತೆ ಬೇಕು"
		case "ta":
			return "முதல் மண் அளவீடு தேவை"
		default:
			return "Needs first soil check"
		}
	case StatusSensorAttention:
		switch l {
		case "hi":
			return "सेंसर या मिट्टी की ताज़ा जाँच करें"
		case "kn":
			return "ಸೆನ್ಸರ್ ಅಥವಾ ಮಣ್ಣು ಪರಿಶೀಲಿಸಿ"
		case "ta":
			return "சென்சார் அல்லது மண்ணை சரிபார்க்கவும்"
		default:
			return "Check sensor or soil"
		}
	default:
		return string(status)
	}
}

func briefActionLabel(lang string, actionKind string) string {
	l := normalizeBriefLang(lang)
	switch actionKind {
	case "record_reading":
		switch l {
		case "hi":
			return "मिट्टी की जाँच लिखें"
		case "kn":
			return "ತೇವಾಂಶ ದಾಖಲಿಸಿ"
		case "ta":
			return "மண் ஈரப்பதம் பதிவு செய்"
		default:
			return "Record soil moisture"
		}
	case "check_sensor":
		switch l {
		case "hi":
			return "सेंसर जाँचें"
		case "kn":
			return "ಸೆನ್ಸರ್ ಪರಿಶೀಲಿಸಿ"
		case "ta":
			return "சென்சாரை சரிபார்க்கவும்"
		default:
			return "Check sensor"
		}
	case "add_location":
		switch l {
		case "hi":
			return "खेत का स्थान जोड़ें"
		case "kn":
			return "ಹೊಲದ ಸ್ಥಳ ಸೇರಿಸಿ"
		case "ta":
			return "வயல் இருப்பிடத்தைச் சேர்க்கவும்"
		default:
			return "Add field location"
		}
	case "irrigate":
		switch l {
		case "hi":
			return "सिंचाई योजना देखें"
		case "kn":
			return "ನೀರಾವರಿ ಯೋಜನೆ ನೋಡಿ"
		case "ta":
			return "நீர்ப்பாசன திட்டத்தை பார்க்கவும்"
		default:
			return "Review irrigation plan"
		}
	case "inspect_drainage":
		switch l {
		case "hi":
			return "सिंचाई रोकें और जाँचें"
		case "kn":
			return "ನೀರು ನಿಲ್ಲಿಸಿ ಪರಿಶೀಲಿಸಿ"
		case "ta":
			return "நீர் பாய்ச்சுவதை நிறுத்தி சரிபார்க்கவும்"
		default:
			return "Pause watering & inspect"
		}
	default:
		switch l {
		case "hi":
			return "खेत खोलें"
		case "kn":
			return "ಹೊಲದ ವಿವರ ನೋಡಿ"
		case "ta":
			return "வயல் விவரத்தை பார்க்கவும்"
		default:
			return "View field"
		}
	}
}

func briefExplainPrompt(lang string, d FieldDecision) string {
	l := normalizeBriefLang(lang)
	switch l {
	case "hi":
		return fmt.Sprintf("वास्तविक खेत डेटा का उपयोग करके समझाएं कि %s में अभी क्या स्थिति है (%s) और किसान को आगे क्या करना चाहिए। यदि माप पुराना है तो सिंचाई ज़रूरी न मानें।",
			d.FieldName, briefStatusLabel("hi", d.StatusCode))
	case "kn":
		return fmt.Sprintf("ವಾಸ್ತವಿಕ ಹೊಲದ ಮಾಹಿತಿಯನ್ನು ಬಳಸಿಕೊಂಡು %s ಹೊಲದಲ್ಲಿ ಈಗ ಏನು ಪರಿಸ್ಥಿತಿ ಇದೆ (%s) ಮತ್ತು ರೈತರು ಮುಂದೆ ಏನು ಮಾಡಬೇಕು ಎಂಬುದನ್ನು ಕನ್ನಡದಲ್ಲಿ ಸರಳವಾಗಿ ವಿವರಿಸಿ. ಹಳೆಯ ಅಳತೆಯ ಆಧಾರದ ಮೇಲೆ ನೀರು ಅಗತ್ಯವಿದೆ ಎಂದು ಊಹಿಸಬೇಡಿ.",
			d.FieldName, briefStatusLabel("kn", d.StatusCode))
	case "ta":
		return fmt.Sprintf("உண்மையான வயல் தரவுகளைப் பயன்படுத்தி %s வயலின் தற்போதைய நிலை (%s) ஏன் இப்படி உள்ளது, விவசாயி அடுத்து என்ன செய்ய வேண்டும் என்பதை எளிய தமிழில் விளக்குங்கள். பழைய அளவீட்டைக் கொண்டு நீர் பாய்ச்ச அவசியம் என ஊகிக்க வேண்டாம்.",
			d.FieldName, briefStatusLabel("ta", d.StatusCode))
	default:
		return fmt.Sprintf("Explain why %s has status '%s' using its actual soil readings, crop target range, and weather data, and explain clearly what the farmer should do next. Do not assume irrigation is required if the reading is stale.",
			d.FieldName, briefStatusLabel("en", d.StatusCode))
	}
}

func briefFieldExplainLabel(lang string) string {
	switch normalizeBriefLang(lang) {
	case "hi":
		return "क्यों?"
	case "kn":
		return "ಏಕೆ?"
	case "ta":
		return "ஏன்?"
	default:
		return "Why?"
	}
}

func briefTimelineNature(lang, eventType, status string) (nature string, label string) {
	l := normalizeBriefLang(lang)
	if status == "resolved" || eventType == "warning_resolved" {
		switch l {
		case "hi":
			return "resolution", "सुलझाया गया"
		case "kn":
			return "resolution", "ಪರಿಹರಿಸಲಾಗಿದೆ"
		case "ta":
			return "resolution", "தீர்வு காணப்பட்டது"
		default:
			return "resolution", "Resolved"
		}
	}
	switch eventType {
	case "soil_reading_received":
		switch l {
		case "hi":
			return "measurement", "माप दर्ज"
		case "kn":
			return "measurement", "ಅಳತೆ ದಾಖಲು"
		case "ta":
			return "measurement", "மண் அளவீடு"
		default:
			return "measurement", "Measurement"
		}
	case "irrigation_recorded", "task_completed", "task_postponed":
		switch l {
		case "hi":
			return "farmer_action", "सिंचाई कार्य"
		case "kn":
			return "farmer_action", "ರೈತ ಕ್ರಿಯೆ"
		case "ta":
			return "farmer_action", "விவசாயி செயல்"
		default:
			return "farmer_action", "Farmer action"
		}
	case "weather_observed":
		switch l {
		case "hi":
			return "weather_observation", "दर्ज मौसम"
		case "kn":
			return "weather_observation", "ದಾಖಲಾದ ಹವಾಮಾನ"
		case "ta":
			return "weather_observation", "பதிவான வானிலை"
		default:
			return "weather_observation", "Weather observed"
		}
	case "weather_rain_change":
		switch l {
		case "hi":
			return "forecast", "आगामी अनुमान"
		case "kn":
			return "forecast", "ಮುಂದಿನ ಮುನ್ಸೂಚನೆ"
		case "ta":
			return "forecast", "எதிர்வரும் முன்னறிவிப்பு"
		default:
			return "forecast", "Forecast (upcoming)"
		}
	default:
		switch l {
		case "hi":
			return "recommendation", "सुझाव"
		case "kn":
			return "recommendation", "ಸಲಹೆ"
		case "ta":
			return "recommendation", "பரிந்துரை"
		default:
			return "recommendation", "Recommendation"
		}
	}
}

func briefGlossary(lang string) []briefGlossaryEntry {
	switch normalizeBriefLang(lang) {
	case "hi":
		return []briefGlossaryEntry{
			{Term: "मिट्टी की नमी (%)", Explanation: "मिट्टी में मौजूद पानी का प्रतिशत। सही मात्रा फसल को स्वस्थ रखती है।"},
			{Term: "सही सीमा (Target range)", Explanation: "हर फसल के लिए सुरक्षित कम और ज़्यादा नमी की सीमा।"},
			{Term: "पुराना माप (Stale)", Explanation: "जब आखिरी रीडिंग बहुत पुरानी हो, तो पानी देने से पहले ताज़ा जाँच ज़रूरी होती है।"},
			{Term: "FAO-56 जल संतुलन", Explanation: "फसल के पानी के खर्च, बारिश और मिट्टी के अंतर के आधार पर पानी की वैज्ञानिक गणना।"},
		}
	case "kn":
		return []briefGlossaryEntry{
			{Term: "ಮಣ್ಣಿನ ತೇವಾಂಶ (%)", Explanation: "ಮಣ್ಣಿನಲ್ಲಿ ಇರುವ ನೀರಿನ ಪ್ರಮಾಣ. ಸರಿಯಾದ ಮಟ್ಟವು ಬೆಳೆಗೆ ಉತ್ತಮ."},
			{Term: "ಸರಿಯಾದ ಮಿತಿ (Target range)", Explanation: "ನಿಮ್ಮ ಬೆಳೆಗೆ ಸುರಕ್ಷಿತವಾದ ಕನಿಷ್ಠ ಮತ್ತು ಗರಿಷ್ಠ ತೇವಾಂಶ ವ್ಯಾಪ್ತಿ."},
			{Term: "ಹಳೆಯ ಅಳತೆ (Stale)", Explanation: "ಕೊನೆಯ ತಪಾಸಣೆ ತುಂಬಾ ಹಳೆಯದಾಗಿದ್ದರೆ ನೀರು ಕೊಡುವ ಮೊದಲು ಹೊಸದಾಗಿ ಪರಿಶೀಲಿಸಬೇಕು."},
			{Term: "FAO-56 ನೀರಿನ ಸಮತೋಲನ", Explanation: "ಬೆಳೆಯ ನೀರಿನ ಬಳಕೆ, ಮಳೆ ಮತ್ತು ಮಣ್ಣಿನ ಆಧಾರದ ಮೇಲೆ ಮಾಡುವ ನೀರಾವರಿ ಲೆಕ್ಕಾಚಾರ."},
		}
	case "ta":
		return []briefGlossaryEntry{
			{Term: "மண் ஈரப்பதம் (%)", Explanation: "வேர் பகுதியில் உள்ள நீரின் அளவு. சரியான அளவு பயிர் வளர்ச்சிக்கு நல்லது."},
			{Term: "பயிர் இலக்கு வரம்பு", Explanation: "அந்தப் பயிருக்கும் மண்ணுக்கும் பாதுகாப்பான குறைந்த-அதிக ஈரப்பத வரம்பு."},
			{Term: "பழைய அளவீடு (Stale)", Explanation: "கடைசி அளவீடு பழையதாக இருந்தால் புதிய சோதனைக்குப் பிறகே நீர் பாய்ச்சவும்."},
			{Term: "FAO-56 நீர் சமநிலை", Explanation: "பயிர் நீர் தேவை, மழை மற்றும் மண் ஈரப்பதத்தை அடிப்படையாகக் கொண்ட கணக்கீடு."},
		}
	default:
		return []briefGlossaryEntry{
			{Term: "Soil moisture (%)", Explanation: "How much water is currently held in the root zone soil."},
			{Term: "Crop target range", Explanation: "The comfortable low-to-high moisture band for that crop and soil."},
			{Term: "Old / stale reading", Explanation: "When the last reading is too old to trust for a watering decision until re-checked."},
			{Term: "FAO-56 water balance", Explanation: "Standard daily water loss (ETc) minus effective rain compared with root-zone water."},
		}
	}
}
