package services

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type AWCBreakdown struct {
	AvailableWaterPct      *float64 `json:"available_water_pct,omitempty"`
	CurrentMoisturePct     *float64 `json:"current_moisture_pct,omitempty"`
	WiltingPointPct        float64  `json:"wilting_point_pct"`
	FieldCapacityPct       float64  `json:"field_capacity_pct"`
	DeficitToFCPct         *float64 `json:"deficit_to_fc_pct,omitempty"`
	RootDepthM             float64  `json:"root_depth_m"`
	StatusLabel            string   `json:"status_label"`
	MeasurementSource      string   `json:"measurement_source"`       // sensor_measurement | manual_soil_check | missing
	MeasurementSourceLabel string   `json:"measurement_source_label"` // human-readable distinction
}

type ReasoningStep struct {
	Key              string `json:"key"`
	Title            string `json:"title"`
	QuestionAnswered string `json:"question_answered"`
	Summary          string `json:"summary"`
	Detail           string `json:"detail"`
}

type RecommendedActionSummary struct {
	DepthMM         float64  `json:"depth_mm"`
	VolumeLitres    float64  `json:"volume_litres"`
	BestWindow      string   `json:"best_window"`
	DurationMinutes *float64 `json:"duration_minutes,omitempty"`
	NextCheckHours  int      `json:"next_check_hours"`
	WaitConsequence string   `json:"wait_consequence"`
}

type ScientificReasoningBreakdown struct {
	SoilWaterBalance        ReasoningStep            `json:"soil_water_balance"`
	CropPhysiologicalDemand ReasoningStep            `json:"crop_physiological_demand"`
	WeatherForecastInfluence ReasoningStep           `json:"weather_forecast_influence"`
	HistoricalInputs        ReasoningStep            `json:"historical_inputs"`
	RecommendedAction       RecommendedActionSummary `json:"recommended_action"`
}

type DecisionProvenance struct {
	Engine string `json:"engine"` // fao56_rule_based | validated_ml | hybrid_ml_fao56 | fallback_insufficient_data
	Label  string `json:"label"`
	Note   string `json:"note"`
}

type DecisionHistoryItem struct {
	ID                 int64    `json:"id"`
	FieldID            int      `json:"field_id"`
	StatusCode         string   `json:"status_code"`
	DecisionLabel      string   `json:"decision_label"`
	AWCPct             *float64 `json:"awc_pct,omitempty"`
	CurrentMoisturePct *float64 `json:"current_moisture_pct,omitempty"`
	RecommendedMM      float64  `json:"recommended_mm"`
	RecommendedLitres  float64  `json:"recommended_litres"`
	ProvenanceEngine   string   `json:"provenance_engine"`
	TriggerReason      string   `json:"trigger_reason"`
	Summary            string   `json:"summary"`
	CreatedAt          string   `json:"created_at"`
}

func classifyMeasurementSource(src *string) (string, string) {
	if src == nil || strings.TrimSpace(*src) == "" {
		return "missing", "No reading recorded"
	}
	low := strings.ToLower(strings.TrimSpace(*src))
	switch {
	case strings.Contains(low, "manual"):
		return "manual_soil_check", "Manually verified soil check"
	case strings.Contains(low, "sensor") || strings.Contains(low, "mqtt") || strings.Contains(low, "iot") || strings.Contains(low, "replay"):
		return "sensor_measurement", "Automated sensor measurement"
	default:
		return "sensor_measurement", "Recorded field measurement"
	}
}

func defaultRootDepthM(crop string) float64 {
	c := strings.ToLower(strings.TrimSpace(crop))
	switch {
	case strings.Contains(c, "rice") || strings.Contains(c, "paddy"):
		return 0.35
	case strings.Contains(c, "tomato"):
		return 0.60
	case strings.Contains(c, "zucchini") || strings.Contains(c, "squash"):
		return 0.50
	case strings.Contains(c, "cotton"):
		return 1.00
	case strings.Contains(c, "olive") || strings.Contains(c, "orchard"):
		return 1.20
	default:
		return 0.60
	}
}

func (d *FieldDecision) populateIrrigationIntelligence(soilEC *float64, fertSummary string) {
	// 1. Resolve Field Capacity & Permanent Wilting Point
	pwp := d.ThresholdLow
	fc := d.ThresholdHigh
	if d.WiltingPoint != nil && *d.WiltingPoint > 0 {
		pwp = *d.WiltingPoint
	} else {
		pwp = math.Max(10.0, d.ThresholdLow*0.65)
	}
	if d.FieldCapacity != nil && *d.FieldCapacity > pwp {
		fc = *d.FieldCapacity
	} else {
		fc = math.Max(pwp+12.0, d.ThresholdHigh*0.92)
	}

	srcCode, srcLabel := classifyMeasurementSource(d.ReadingSource)
	rootDepth := defaultRootDepthM(d.CropType)

	awc := &AWCBreakdown{
		WiltingPointPct:        PyRound(pwp, 1),
		FieldCapacityPct:       PyRound(fc, 1),
		RootDepthM:             rootDepth,
		StatusLabel:            "No recent reading",
		MeasurementSource:      srcCode,
		MeasurementSourceLabel: srcLabel,
	}

	if d.CurrentMoisture != nil {
		theta := *d.CurrentMoisture
		awc.CurrentMoisturePct = &theta
		rawAWC := ((theta - pwp) / math.Max(1.0, fc-pwp)) * 100.0
		clampedAWC := PyRound(math.Max(0.0, math.Min(100.0, rawAWC)), 0)
		awc.AvailableWaterPct = &clampedAWC
		def := PyRound(math.Max(0.0, fc-theta), 1)
		awc.DeficitToFCPct = &def

		switch {
		case theta > fc+3.0:
			awc.StatusLabel = "Above Field Capacity"
		case clampedAWC >= 65.0:
			awc.StatusLabel = "Optimal Available Water"
		case clampedAWC >= 35.0:
			awc.StatusLabel = "Moderate Depletion"
		default:
			awc.StatusLabel = "Critical Depletion"
		}
	}
	d.AWC = awc

	// 2. Field recommendation eligibility
	if d.CurrentMoisture == nil {
		d.EligibleForRecommendation = false
		d.EligibilityReason = "Paused: no soil moisture reading recorded for this field."
	} else if d.DataFreshness == "stale" {
		d.EligibleForRecommendation = false
		d.EligibilityReason = "Paused: latest soil reading is older than 48 hours; verify soil before applying water."
	} else {
		d.EligibleForRecommendation = true
		d.EligibilityReason = "Eligible: active soil moisture, crop parameters, and weather signals available."
	}

	// 3. Provenance
	if !d.EligibleForRecommendation {
		d.Provenance = &DecisionProvenance{
			Engine: "fallback_insufficient_data",
			Label:  "Fallback — Insufficient Data",
			Note:   d.EligibilityReason,
		}
	} else if strings.Contains(strings.ToLower(d.ModelStatus), "active") && !d.ModelOutOfDistribution && d.PredictedMoisture24h != nil {
		d.Provenance = &DecisionProvenance{
			Engine: "hybrid_ml_fao56",
			Label:  "Hybrid ML + FAO-56 Engine",
			Note:   "Combines FAO-56 root-zone water balance with local moisture forecasting; safety constraints enforce sensor freshness and rain deferral.",
		}
	} else {
		d.Provenance = &DecisionProvenance{
			Engine: "fao56_rule_based",
			Label:  "FAO-56 Rule-Based Engine",
			Note:   "Computed from FAO-56 Penman-Monteith / Hargreaves ET₀, crop coefficient Kc, effective rainfall, and root-zone water balance.",
		}
	}

	// 4. Four-Part Scientific Reasoning Breakdown
	ageStr := "unknown age"
	if d.ReadingAgeHours != nil {
		ageStr = formatAgeWords(*d.ReadingAgeHours)
	}
	var step1Summary, step1Detail string
	if d.CurrentMoisture != nil && awc.AvailableWaterPct != nil && awc.DeficitToFCPct != nil {
		step1Summary = fmt.Sprintf("Current moisture is %.1f%% (%s, %s). AWC is %.0f%%; FC %.1f%% and PWP %.1f%%.",
			*d.CurrentMoisture, srcLabel, ageStr, *awc.AvailableWaterPct, awc.FieldCapacityPct, awc.WiltingPointPct)
		step1Detail = fmt.Sprintf("Deficit to Field Capacity is %.1f percentage points across a %.2f m root zone.", *awc.DeficitToFCPct, rootDepth)
	} else {
		step1Summary = "No recent soil moisture reading is available."
		step1Detail = fmt.Sprintf("Target moisture band for %s is %.0f–%.0f%% (root depth %.2f m).", d.CropType, d.ThresholdLow, d.ThresholdHigh, rootDepth)
	}

	kcVal := 0.90
	if d.KC != nil {
		kcVal = *d.KC
	}
	et0Val := 4.2
	if d.ET0MMPerDay != nil {
		et0Val = *d.ET0MMPerDay
	}
	etcVal := PyRound(et0Val*kcVal, 2)
	if d.ETcMMPerDay != nil {
		etcVal = *d.ETcMMPerDay
	}
	step2Summary := fmt.Sprintf("%s (%s stage) uses Kc %.2f with ET₀ %.2f mm/day → crop demand ETc is %.2f mm/day.",
		d.CropType, d.GrowthStage, kcVal, et0Val, etcVal)
	step2Detail := fmt.Sprintf("Suitable moisture band: %.0f–%.0f%% for %s.", d.ThresholdLow, d.ThresholdHigh, d.SoilType)

	rain24 := 0.0
	if d.Forecast24hRainMM != nil {
		rain24 = *d.Forecast24hRainMM
	}
	rain72 := rain24
	if d.Forecast72hRainMM != nil {
		rain72 = *d.Forecast72hRainMM
	}
	rainProb := 0.0
	if d.Forecast24hRainProb != nil {
		rainProb = *d.Forecast24hRainProb
	}
	effRain := 0.0
	if d.EffectiveRainfallMM != nil {
		effRain = *d.EffectiveRainfallMM
	}
	var step3Summary string
	if d.WeatherAvailable {
		step3Summary = fmt.Sprintf("%s forecast: %.1f mm rain in 24h (%.0f%% chance), %.1f mm over 72h; effective rainfall %.1f mm.",
			d.WeatherSourceLabel, rain24, rainProb, rain72, effRain)
	} else {
		step3Summary = "No field coordinates set; weather forecast influence is unavailable."
	}
	step3Detail := fmt.Sprintf("Expected 24h crop water loss is ~%.2f mm against %.1f mm effective rain.", etcVal, effRain)

	lastIrrStr := "No recent measured irrigation logged"
	if d.LastIrrigationAt != nil && d.HoursSinceIrrigation != nil {
		lastIrrStr = fmt.Sprintf("Last irrigation %s (7-day total: %.0f L across %d event(s))",
			formatAgeWords(*d.HoursSinceIrrigation), d.WaterUsed7dLitres, d.IrrigationEvents7d)
	} else if d.WaterUsed7dLitres > 0 {
		lastIrrStr = fmt.Sprintf("7-day measured usage: %.0f L across %d event(s)", d.WaterUsed7dLitres, d.IrrigationEvents7d)
	}
	ecNote := ""
	if soilEC != nil {
		ecNote = fmt.Sprintf(" Latest soil EC: %.2f mS/cm.", *soilEC)
	}
	if fertSummary != "" {
		ecNote += " " + fertSummary
	}
	step4Summary := lastIrrStr + "." + ecNote
	step4Detail := "Fertilizer/salinity records inform EC/fertigation safety constraints without arbitrarily altering water depth."

	depthMM := 0.0
	volL := 0.0
	if d.EligibleForRecommendation && d.FAO56NetMM != nil && *d.FAO56NetMM > 0 {
		depthMM = PyRound(*d.FAO56NetMM, 1)
	}
	if d.EligibleForRecommendation && d.FAO56GrossLitres != nil && *d.FAO56GrossLitres > 0 {
		volL = PyRound(*d.FAO56GrossLitres, 0)
	}

	bestWindow := "None needed today"
	nextCheck := 24
	waitConseq := "Moisture remains within safe root-zone limits for the next 24 hours."
	switch d.StatusCode {
	case StatusIrrigationRecommended:
		bestWindow = "Early morning (06:00–08:00) or evening (17:00–19:00)"
		nextCheck = 12
		waitConseq = fmt.Sprintf("Waiting 24h will deplete ~%.1f mm more moisture, pushing root-zone water below %.0f%%.", etcVal, d.ThresholdLow)
	case StatusCheckBeforeWatering:
		bestWindow = "Hold watering; recheck after forecast window"
		nextCheck = 12
		waitConseq = fmt.Sprintf("Moisture is nearing %.0f%%; waiting 24h without rain may trigger irrigation need.", d.ThresholdLow)
	case StatusPossibleExcessMoisture:
		bestWindow = "Pause irrigation until root zone drains"
		nextCheck = 24
		waitConseq = "Waiting is beneficial — allows excess soil water to drain and prevents root hypoxia."
	case StatusSensorAttention, StatusMeasurementNeeded:
		bestWindow = "Verify soil moisture first"
		nextCheck = 6
		waitConseq = "Automated volume advice is paused until a fresh soil check confirms actual root-zone moisture."
	}

	d.ReasoningBreakdown = &ScientificReasoningBreakdown{
		SoilWaterBalance: ReasoningStep{
			Key:              "soil_water_balance",
			Title:            "Soil water balance",
			QuestionAnswered: "How much usable water is available to the crop?",
			Summary:          step1Summary,
			Detail:           step1Detail,
		},
		CropPhysiologicalDemand: ReasoningStep{
			Key:              "crop_physiological_demand",
			Title:            "Crop physiological demand",
			QuestionAnswered: "How much water does this crop need at its current stage?",
			Summary:          step2Summary,
			Detail:           step2Detail,
		},
		WeatherForecastInfluence: ReasoningStep{
			Key:              "weather_forecast_influence",
			Title:            "Weather forecast influence",
			QuestionAnswered: "Will rain provide some of the required water?",
			Summary:          step3Summary,
			Detail:           step3Detail,
		},
		HistoricalInputs: ReasoningStep{
			Key:              "historical_inputs",
			Title:            "Historical irrigation and farm inputs",
			QuestionAnswered: "What has already been applied, and are there additional constraints?",
			Summary:          step4Summary,
			Detail:           step4Detail,
		},
		RecommendedAction: RecommendedActionSummary{
			DepthMM:         depthMM,
			VolumeLitres:    volL,
			BestWindow:      bestWindow,
			DurationMinutes: d.RecommendedDurationMin,
			NextCheckHours:  nextCheck,
			WaitConsequence: waitConseq,
		},
	}
}

func RecordDecisionSnapshotIfChanged(ctx context.Context, pool *pgxpool.Pool, userID string, d FieldDecision, triggerReason string) {
	if pool == nil || d.FieldID <= 0 || userID == "" {
		return
	}
	var lastStatus string
	var lastMM float64
	var lastAWC *float64
	err := pool.QueryRow(ctx,
		`SELECT status_code, recommended_mm, awc_pct
		 FROM decision_snapshots
		 WHERE field_id = $1 AND user_id = $2::uuid
		 ORDER BY created_at DESC LIMIT 1`,
		d.FieldID, userID,
	).Scan(&lastStatus, &lastMM, &lastAWC)

	var recMM, recL float64
	var awcPct *float64
	if d.ReasoningBreakdown != nil {
		recMM = d.ReasoningBreakdown.RecommendedAction.DepthMM
		recL = d.ReasoningBreakdown.RecommendedAction.VolumeLitres
	}
	if d.AWC != nil {
		awcPct = d.AWC.AvailableWaterPct
	}
	provEngine := "fao56_rule_based"
	if d.Provenance != nil {
		provEngine = d.Provenance.Engine
	}

	if err == nil && lastStatus == string(d.StatusCode) && math.Abs(lastMM-recMM) < 0.2 {
		if (lastAWC == nil && awcPct == nil) || (lastAWC != nil && awcPct != nil && math.Abs(*lastAWC-*awcPct) < 2.0) {
			return
		}
	}

	_, _ = pool.Exec(ctx,
		`INSERT INTO decision_snapshots (user_id, field_id, status_code, decision_label, awc_pct, current_moisture_pct, recommended_mm, recommended_litres, provenance_engine, trigger_reason, summary)
		 VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		userID, d.FieldID, string(d.StatusCode), d.DecisionLabel, awcPct, d.CurrentMoisture, recMM, recL, provEngine, triggerReason, d.PlainSummary,
	)
}

func ListDecisionHistory(ctx context.Context, pool *pgxpool.Pool, userID string, fieldID, limit int) ([]DecisionHistoryItem, error) {
	if limit <= 0 || limit > 30 {
		limit = 10
	}
	rows, err := pool.Query(ctx,
		`SELECT id, field_id, status_code, decision_label, awc_pct, current_moisture_pct,
		        recommended_mm, recommended_litres, provenance_engine, trigger_reason, summary, created_at
		 FROM decision_snapshots
		 WHERE field_id = $1 AND user_id = $2::uuid
		 ORDER BY created_at DESC
		 LIMIT $3`,
		fieldID, userID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]DecisionHistoryItem, 0)
	for rows.Next() {
		var item DecisionHistoryItem
		var createdAt time.Time
		if scanErr := rows.Scan(
			&item.ID, &item.FieldID, &item.StatusCode, &item.DecisionLabel,
			&item.AWCPct, &item.CurrentMoisturePct, &item.RecommendedMM, &item.RecommendedLitres,
			&item.ProvenanceEngine, &item.TriggerReason, &item.Summary, &createdAt,
		); scanErr == nil {
			item.CreatedAt = createdAt.UTC().Format(time.RFC3339)
			out = append(out, item)
		}
	}
	return out, nil
}
