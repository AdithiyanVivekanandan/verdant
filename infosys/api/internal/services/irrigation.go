package services

import (
	"fmt"
	"math"
	"strings"
	"time"
)

type cropBand struct {
	low  float64
	high float64
	note string
}

var cropBands = map[string]cropBand{
	"Rice":      {35.0, 75.0, "Rice is commonly kept in a wetter band."},
	"Wheat":     {30.0, 65.0, "Wheat commonly uses a moderate band."},
	"Maize":     {30.0, 70.0, "Maize commonly uses a moderate band."},
	"Cotton":    {25.0, 65.0, "Cotton commonly tolerates a wider band."},
	"Sugarcane": {40.0, 80.0, "Sugarcane commonly uses a wetter band."},
	"Tomato":    {40.0, 70.0, "Tomato commonly uses a moderate band."},
	"Ragi":      {25.0, 60.0, "Ragi commonly tolerates a drier band."},
}

var soilAdjustments = map[string]float64{
	"Sandy soil": 5.0,
	"Red soil":   0.0,
	"Loamy soil": 0.0,
	"Black soil": -5.0,
	"Clay soil":  -5.0,
}

var defaultBand = cropBand{30.0, 70.0, "No crop-specific band is available; a general band is used."}

// Thresholds mirrors thresholds_for() in app/services/irrigation.py.
type Thresholds struct {
	Low          float64 `json:"low"`
	High         float64 `json:"high"`
	CropBand     bool    `json:"crop_band"`
	SoilAdjusted bool    `json:"soil_adjusted"`
	Note         string  `json:"note"`
}

func ThresholdsFor(cropType, soilType string) Thresholds {
	band, ok := cropBands[cropType]
	if !ok {
		band = defaultBand
	}
	adjustment := soilAdjustments[soilType]
	low := math.Max(5.0, math.Min(90.0, band.low+adjustment))
	high := math.Max(low+5.0, math.Min(95.0, band.high+adjustment))
	return Thresholds{
		Low:          PyRound(low, 1),
		High:         PyRound(high, 1),
		CropBand:     ok,
		SoilAdjusted: adjustment != 0.0,
		Note:         band.note,
	}
}

// ReadingFreshness returns (fresh|delayed|stale|missing, age_hours).
// Sensor-monitored fields become stale after 24h; manual-only fields become
// delayed between 24h-48h and stale past 48h so old readings never drive confident watering.
func ReadingFreshness(recordedAt *time.Time, usesSensor bool, now time.Time) (string, *float64) {
	if recordedAt == nil {
		return "missing", nil
	}
	ageHours := math.Max(0.0, now.Sub(recordedAt.UTC()).Hours())
	rounded := PyRound(ageHours, 2)
	if usesSensor {
		switch {
		case ageHours <= 6:
			return "fresh", &rounded
		case ageHours <= 24:
			return "delayed", &rounded
		default:
			return "stale", &rounded
		}
	}
	switch {
	case ageHours <= 24:
		return "fresh", &rounded
	case ageHours <= 48:
		return "delayed", &rounded
	default:
		return "stale", &rounded
	}
}

func moistureState(moisture float64, thresholds Thresholds) (string, string) {
	low := thresholds.Low
	high := thresholds.High
	if moisture < low {
		if moisture <= low-5 {
			return "critical", "below_band"
		}
		return "needs_review", "below_band"
	}
	if moisture > high {
		if moisture >= high+10 {
			return "critical", "above_band"
		}
		return "needs_review", "above_band"
	}
	return "healthy", "within_band"
}

// FieldState mirrors field_state() in app/services/irrigation.py.
type FieldState struct {
	Status            string   `json:"status"`
	Reason            string   `json:"reason"`
	Freshness         string   `json:"freshness"`
	AgeHours          *float64 `json:"age_hours"`
	RequiresAttention bool     `json:"requires_attention"`
	Low               float64  `json:"low"`
	High              float64  `json:"high"`
	CropBand          bool     `json:"crop_band"`
	SoilAdjusted      bool     `json:"soil_adjusted"`
	Note              string   `json:"note"`
}

func FieldStateOf(moisture *float64, recordedAt *time.Time, hasSensor, usesSensor bool,
	cropType, soilType string, now time.Time) FieldState {
	thresholds := ThresholdsFor(cropType, soilType)
	freshness, ageHours := ReadingFreshness(recordedAt, usesSensor, now)

	if moisture == nil {
		status := "no_data"
		reason := "no_readings"
		if hasSensor {
			status = "sensor_unavailable"
			reason = "sensor_no_readings"
		}
		return FieldState{
			Status: status, Reason: reason, Freshness: "missing", AgeHours: nil,
			RequiresAttention: true, Low: thresholds.Low, High: thresholds.High,
			CropBand: thresholds.CropBand, SoilAdjusted: thresholds.SoilAdjusted, Note: thresholds.Note,
		}
	}

	var status, reason string
	if freshness == "stale" {
		status, reason = "stale", "stale_reading"
	} else {
		status, reason = moistureState(*moisture, thresholds)
	}

	return FieldState{
		Status: status, Reason: reason, Freshness: freshness, AgeHours: ageHours,
		RequiresAttention: status == "critical" || status == "needs_review" || status == "stale",
		Low:               thresholds.Low, High: thresholds.High,
		CropBand: thresholds.CropBand, SoilAdjusted: thresholds.SoilAdjusted, Note: thresholds.Note,
	}
}

// WeatherInput is the live-weather block of a guidance response.
type WeatherInput struct {
	Temperature         *float64 `json:"temperature"`
	RainfallProbability float64  `json:"rainfall_probability"`
	RainfallMM          float64  `json:"rainfall_mm"`
	RecordedAt          string   `json:"recorded_at"`
	Provider            string   `json:"provider"`
	RainExpected        bool     `json:"rain_expected"`
}

// GuidanceThresholds is the thresholds block of a guidance response.
type GuidanceThresholds struct {
	Low          float64 `json:"low"`
	High         float64 `json:"high"`
	CropSpecific bool    `json:"crop_specific"`
	SoilAdjusted bool    `json:"soil_adjusted"`
}

// GuidanceInputs is the inputs block of a guidance response.
type GuidanceInputs struct {
	MoisturePercentage *float64      `json:"moisture_percentage"`
	RecordedAt         *string       `json:"recorded_at"`
	Freshness          string        `json:"freshness"`
	AgeHours           *float64      `json:"age_hours"`
	Source             *string       `json:"source"`
	SensorIdentifier   *string       `json:"sensor_identifier"`
	HasSensor          bool          `json:"has_sensor"`
	SensorIdentifiers  []string      `json:"sensor_identifiers"`
	CropType           string        `json:"crop_type"`
	SoilType           string        `json:"soil_type"`
	GrowthStage        string        `json:"growth_stage"`
	Weather            *WeatherInput `json:"weather"`
}

// Guidance mirrors build_guidance() in app/services/irrigation.py.
type Guidance struct {
	FieldID        int                `json:"field_id"`
	FieldName      string             `json:"field_name"`
	GeneratedAt    string             `json:"generated_at"`
	Recommendation string             `json:"recommendation"`
	Urgency        string             `json:"urgency"`
	Headline       string             `json:"headline"`
	Explanation    string             `json:"explanation"`
	Actions        []string           `json:"actions"`
	Confidence     string             `json:"confidence"`
	Status         string             `json:"status"`
	Reason         string             `json:"reason"`
	Thresholds     GuidanceThresholds `json:"thresholds"`
	Inputs         GuidanceInputs     `json:"inputs"`
	Limitations    []string           `json:"limitations"`
	ReviewRequired bool               `json:"review_required"`
	ReviewNote     string             `json:"review_note"`
}

// GuidanceField is the minimal field projection build_guidance needs.
type GuidanceField struct {
	ID          int
	FieldName   string
	CropType    string
	SoilType    string
	GrowthStage string
}

// GuidanceReading is the minimal reading projection build_guidance needs.
type GuidanceReading struct {
	MoisturePercentage float64
	RecordedAt         time.Time
	SensorID           *int
	Source             string
	SensorIdentifier   *string
}

// GuidanceWeather is the minimal weather projection build_guidance needs.
type GuidanceWeather struct {
	Temperature         *float64
	RainfallProbability *float64
	Rainfall            *float64
	RecordedAt          time.Time
	Provider            string
}

const guidanceReviewNote = "Agronomic guidance is written and reviewed in English. Other " +
	"languages show this English text with a review notice until a " +
	"knowledgeable reviewer approves the translation."

func BuildGuidance(field GuidanceField, latest *GuidanceReading, sensors []string,
	liveWeather *GuidanceWeather, now time.Time) Guidance {
	hasSensor := len(sensors) > 0
	thresholds := ThresholdsFor(field.CropType, field.SoilType)

	var moisture *float64
	var recordedAt *time.Time
	usesSensor := false
	if latest != nil {
		value := latest.MoisturePercentage
		moisture = &value
		at := latest.RecordedAt.UTC()
		recordedAt = &at
		usesSensor = latest.SensorID != nil || latest.Source == "iot_sensor"
	}
	state := FieldStateOf(moisture, recordedAt, hasSensor, usesSensor, field.CropType, field.SoilType, now)
	ageHours := state.AgeHours

	var weatherInput *WeatherInput
	rainExpected := false
	if liveWeather != nil {
		weatherAge := now.Sub(liveWeather.RecordedAt.UTC()).Hours()
		if weatherAge <= 6 {
			probability := 0.0
			if liveWeather.RainfallProbability != nil {
				probability = *liveWeather.RainfallProbability
			}
			rainExpected = probability >= 60
			rainfall := 0.0
			if liveWeather.Rainfall != nil {
				rainfall = *liveWeather.Rainfall
			}
			weatherInput = &WeatherInput{
				Temperature:         liveWeather.Temperature,
				RainfallProbability: probability,
				RainfallMM:          rainfall,
				RecordedAt:          PyIso(liveWeather.RecordedAt),
				Provider:            liveWeather.Provider,
				RainExpected:        rainExpected,
			}
		}
	}

	recommendation := "no_irrigation"
	urgency := "routine"
	headline := "No irrigation needed now"
	explanation := "The latest soil moisture is inside the crop and soil band for this field."
	actions := []string{"Check the field again tomorrow or after a change in weather."}
	confidence := "high"

	switch {
	case latest == nil:
		recommendation = "record_reading"
		urgency = "action"
		headline = "Not enough current information"
		explanation = "No reading has been recorded for this field yet, so Verdant cannot " +
			"judge the soil moisture."
		actions = []string{
			"Record a manual reading or connect a sensor.",
			"Walk the field and check soil at a few places before irrigating.",
		}
		confidence = "low"
	case state.Status == "stale":
		recommendation = "check_sensor"
		urgency = "action"
		headline = "Reading is out of date"
		age := 0.0
		if ageHours != nil {
			age = *ageHours
		}
		explanation = fmt.Sprintf("The latest reading is %.0f hours old. Verdant will not "+
			"base an irrigation decision on stale data.", age)
		actions = []string{
			"Check that the sensor is powered and reporting.",
			"Record a current manual reading if the sensor is unavailable.",
		}
		confidence = "low"
	case state.Reason == "below_band":
		if rainExpected {
			recommendation = "rain_expected"
			urgency = "watch"
			headline = "Rain is likely; check before irrigating"
			explanation = fmt.Sprintf("Soil moisture (%.1f%%) is below the lower band "+
				"(%.1f%%), but live weather reports a %.0f%% chance of rain.",
				*moisture, thresholds.Low, weatherInput.RainfallProbability)
			actions = []string{
				"Check the field and the sky before starting irrigation.",
				"If the rain does not arrive, irrigate and record the action.",
			}
			confidence = "medium"
		} else if state.Status == "critical" {
			recommendation = "irrigate_now"
			urgency = "today"
			headline = "Irrigate this field today"
			explanation = fmt.Sprintf("Soil moisture (%.1f%%) is more than 5 points below "+
				"the lower band (%.1f%%) for %s in %s.",
				*moisture, thresholds.Low, field.CropType, field.SoilType)
			actions = []string{
				"Irrigate today, following your normal local practice.",
				"Record a new reading after irrigation to confirm the change.",
			}
			confidence = "high"
		} else {
			recommendation = "irrigate_soon"
			urgency = "soon"
			headline = "Plan irrigation soon"
			explanation = fmt.Sprintf("Soil moisture (%.1f%%) is below the lower band "+
				"(%.1f%%) for %s in %s.", *moisture, thresholds.Low, field.CropType, field.SoilType)
			actions = []string{
				"Plan irrigation before the next dry spell.",
				"Check the field in person before applying water.",
			}
			if usesSensor {
				confidence = "high"
			} else {
				confidence = "medium"
			}
		}
	case state.Reason == "above_band":
		recommendation = "hold_irrigation"
		urgency = "watch"
		headline = "Hold irrigation; the soil is wetter than the band"
		explanation = fmt.Sprintf("Soil moisture (%.1f%%) is above the upper band "+
			"(%.1f%%). Extra water may be lost or waterlog the crop.", *moisture, thresholds.High)
		actions = []string{
			"Do not irrigate now.",
			"Check drainage if the reading stays high for more than a day.",
		}
		if usesSensor {
			confidence = "high"
		} else {
			confidence = "medium"
		}
	case rainExpected:
		recommendation = "no_irrigation"
		urgency = "routine"
		headline = "No irrigation needed; rain is likely"
		explanation = fmt.Sprintf("Moisture is inside the band (%.1f–%.1f%%) and live weather "+
			"reports a %.0f%% chance of rain.",
			thresholds.Low, thresholds.High, weatherInput.RainfallProbability)
		actions = []string{"Recheck after the forecast rain has passed."}
		confidence = "medium"
	}

	if !thresholds.CropBand && confidence == "high" {
		confidence = "low"
	}

	limitations := []string{
		"This is a rule-based guide using one soil-moisture reading, not a validated prediction.",
		"Moisture bands are general crop/soil guidance; local variety, slope, and irrigation method can change the right band.",
		"A sensor measures at one point. Check the field in person before a major irrigation decision.",
	}
	if !thresholds.CropBand {
		limitations = append(limitations,
			"No reviewed crop-specific band is stored for this crop; a general band was used.")
	}
	if weatherInput == nil {
		limitations = append(limitations,
			"No recent live weather record was available, so rainfall was not considered.")
	}
	if len(sensors) > 0 {
		limitations = append(limitations, "Sensor(s) on this field: "+strings.Join(sensors, ", ")+".")
	}

	inputs := GuidanceInputs{
		MoisturePercentage: moisture,
		Freshness:          state.Freshness,
		AgeHours:           ageHours,
		HasSensor:          hasSensor,
		SensorIdentifiers:  sensors,
		CropType:           field.CropType,
		SoilType:           field.SoilType,
		GrowthStage:        field.GrowthStage,
		Weather:            weatherInput,
	}
	if recordedAt != nil {
		value := PyIso(*recordedAt)
		inputs.RecordedAt = &value
	}
	if latest != nil {
		source := latest.Source
		inputs.Source = &source
		inputs.SensorIdentifier = latest.SensorIdentifier
	}

	return Guidance{
		FieldID:        field.ID,
		FieldName:      field.FieldName,
		GeneratedAt:    PyIso(now),
		Recommendation: recommendation,
		Urgency:        urgency,
		Headline:       headline,
		Explanation:    explanation,
		Actions:        actions,
		Confidence:     confidence,
		Status:         state.Status,
		Reason:         state.Reason,
		Thresholds: GuidanceThresholds{
			Low: thresholds.Low, High: thresholds.High,
			CropSpecific: thresholds.CropBand, SoilAdjusted: thresholds.SoilAdjusted,
		},
		Inputs:         inputs,
		Limitations:    limitations,
		ReviewRequired: true,
		ReviewNote:     guidanceReviewNote,
	}
}
