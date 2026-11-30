package services

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type SoilAnalysis struct {
	ID               string    `json:"id"`
	FieldID          int       `json:"field_id"`
	UserID           string    `json:"user_id"`
	SampledAt        time.Time `json:"sampled_at"`
	PH               *float64  `json:"ph,omitempty"`
	ECdSm            *float64  `json:"ec_ds_m,omitempty"`
	OrganicCarbonPct *float64  `json:"organic_carbon_pct,omitempty"`
	NKgHa            *float64  `json:"n_kg_ha,omitempty"`
	PKgHa            *float64  `json:"p_kg_ha,omitempty"`
	KKgHa            *float64  `json:"k_kg_ha,omitempty"`
	LabSource        string    `json:"lab_source"`
	Notes            string    `json:"notes"`
	CreatedAt        time.Time `json:"created_at"`
}

type CropStageMilestone struct {
	StageName   string `json:"stage_name"`
	StartDay    int    `json:"start_day"`
	EndDay      int    `json:"end_day"`
	StartDate   string `json:"start_date"`
	EndDate     string `json:"end_date"`
	KeyFocus    string `json:"key_focus"`
	IsCurrent   bool   `json:"is_current"`
	IsCompleted bool   `json:"is_completed"`
}

type CropCycle struct {
	ID                  string               `json:"id"`
	FieldID             int                  `json:"field_id"`
	UserID              string               `json:"user_id"`
	CropName            string               `json:"crop_name"`
	Variety             string               `json:"variety"`
	Season              string               `json:"season"`
	RotationFamily      string               `json:"rotation_family"`
	SowingDate          string               `json:"sowing_date"`
	ExpectedHarvestDate *string              `json:"expected_harvest_date,omitempty"`
	CurrentStage        string               `json:"current_stage"`
	TargetYieldTHa      *float64             `json:"target_yield_t_ha,omitempty"`
	Status              string               `json:"status"`
	Notes               string               `json:"notes"`
	DaysSinceSowing     int                  `json:"days_since_sowing"`
	LifecycleCalendar   []CropStageMilestone `json:"lifecycle_calendar"`
	CreatedAt           time.Time            `json:"created_at"`
	UpdatedAt           time.Time            `json:"updated_at"`
}

type FertilizerInput struct {
	FieldID         *int     `json:"field_id,omitempty"`
	CropType        string   `json:"crop_type"`
	AreaAcres       float64  `json:"area_acres"`
	SoilNKgHa       *float64 `json:"soil_n_kg_ha,omitempty"`
	SoilPKgHa       *float64 `json:"soil_p_kg_ha,omitempty"`
	SoilKKgHa       *float64 `json:"soil_k_kg_ha,omitempty"`
	SoilPH          *float64 `json:"soil_ph,omitempty"`
	OrganicCompostT float64  `json:"organic_compost_t_ha,omitempty"`
}

type FertilizerSplitDose struct {
	StageLabel string  `json:"stage_label"`
	TimingDAS  string  `json:"timing_das"`
	UreaKg     float64 `json:"urea_kg"`
	DAPKg      float64 `json:"dap_kg"`
	MOPKg      float64 `json:"mop_kg"`
	Notes      string  `json:"notes"`
}

type FertilizerPlan struct {
	CropType                 string                `json:"crop_type"`
	AreaAcres                float64               `json:"area_acres"`
	AreaHectares             float64               `json:"area_hectares"`
	TargetElementalKgPerHa   map[string]float64    `json:"target_elemental_kg_per_ha"`
	AdjustedNeedKgPerHa      map[string]float64    `json:"adjusted_need_kg_per_ha"`
	TotalCommercialKg        map[string]float64    `json:"total_commercial_kg"`
	TotalBags50Kg            map[string]float64    `json:"total_bags_50kg"`
	SplitSchedule            []FertilizerSplitDose `json:"split_schedule"`
	SoilAdjustmentNotes      []string              `json:"soil_adjustment_notes"`
	Assumptions              []string              `json:"assumptions"`
	RequiresExpertValidation bool                  `json:"requires_expert_validation"`
	ReferenceSource          string                `json:"reference_source"`
}

type CropRecommendInput struct {
	Season            string   `json:"season"`
	SoilType          string   `json:"soil_type"`
	PH                *float64 `json:"ph,omitempty"`
	ECdSm             *float64 `json:"ec_ds_m,omitempty"`
	WaterAvailability string   `json:"water_availability"` // low | medium | high
	PreviousCrop      string   `json:"previous_crop"`
	Region            string   `json:"region"`
}

type CropCandidate struct {
	CropName           string   `json:"crop_name"`
	RotationFamily     string   `json:"rotation_family"`
	Score              float64  `json:"score"`
	SuitabilityLabel   string   `json:"suitability_label"`
	WaterDemand        string   `json:"water_demand"`
	SowingWindow       string   `json:"sowing_window"`
	ExpectedYieldTHa   string   `json:"expected_yield_t_ha"`
	Pros               []string `json:"pros"`
	Risks              []string `json:"risks"`
	ReferenceSource    string   `json:"reference_source"`
}

type AgronomyPlannerService struct {
	pool *pgxpool.Pool
}

func NewAgronomyPlannerService(pool *pgxpool.Pool) *AgronomyPlannerService {
	return &AgronomyPlannerService{pool: pool}
}

func verifyFieldOwnership(ctx context.Context, pool *pgxpool.Pool, userID string, fieldID int) error {
	if pool == nil {
		return errors.New("database unavailable")
	}
	var id int
	return pool.QueryRow(ctx, `SELECT id FROM fields WHERE id = $1 AND user_id = $2::uuid`, fieldID, userID).Scan(&id)
}

func (s *AgronomyPlannerService) ListSoilAnalyses(ctx context.Context, userID string, fieldID int) ([]SoilAnalysis, error) {
	if err := verifyFieldOwnership(ctx, s.pool, userID, fieldID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, field_id, user_id::text, sampled_at, ph, ec_ds_m,
		       organic_carbon_pct, n_kg_ha, p_kg_ha, k_kg_ha, lab_source, notes, created_at
		FROM soil_analyses
		WHERE field_id = $1 AND user_id = $2::uuid
		ORDER BY sampled_at DESC
		LIMIT 30`, fieldID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SoilAnalysis{}
	for rows.Next() {
		var sa SoilAnalysis
		if err := rows.Scan(&sa.ID, &sa.FieldID, &sa.UserID, &sa.SampledAt, &sa.PH, &sa.ECdSm,
			&sa.OrganicCarbonPct, &sa.NKgHa, &sa.PKgHa, &sa.KKgHa, &sa.LabSource, &sa.Notes, &sa.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, sa)
	}
	return out, rows.Err()
}

func (s *AgronomyPlannerService) CreateSoilAnalysis(ctx context.Context, userID string, fieldID int, sa SoilAnalysis) (*SoilAnalysis, error) {
	if err := verifyFieldOwnership(ctx, s.pool, userID, fieldID); err != nil {
		return nil, err
	}
	if sa.PH != nil && (*sa.PH < 2.5 || *sa.PH > 10.5) {
		return nil, &ToolValidationError{Message: "soil pH must be between 2.5 and 10.5"}
	}
	if sa.ECdSm != nil && (*sa.ECdSm < 0 || *sa.ECdSm > 25) {
		return nil, &ToolValidationError{Message: "EC (dS/m) must be between 0 and 25"}
	}
	if sa.SampledAt.IsZero() {
		sa.SampledAt = time.Now().UTC()
	}
	var out SoilAnalysis
	err := s.pool.QueryRow(ctx, `
		INSERT INTO soil_analyses (
			field_id, user_id, sampled_at, ph, ec_ds_m, organic_carbon_pct,
			n_kg_ha, p_kg_ha, k_kg_ha, lab_source, notes
		) VALUES (
			$1, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11
		) RETURNING id::text, field_id, user_id::text, sampled_at, ph, ec_ds_m,
		            organic_carbon_pct, n_kg_ha, p_kg_ha, k_kg_ha, lab_source, notes, created_at`,
		fieldID, userID, sa.SampledAt, sa.PH, sa.ECdSm, sa.OrganicCarbonPct,
		sa.NKgHa, sa.PKgHa, sa.KKgHa, strings.TrimSpace(sa.LabSource), strings.TrimSpace(sa.Notes),
	).Scan(&out.ID, &out.FieldID, &out.UserID, &out.SampledAt, &out.PH, &out.ECdSm,
		&out.OrganicCarbonPct, &out.NKgHa, &out.PKgHa, &out.KKgHa, &out.LabSource, &out.Notes, &out.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func rotationFamilyFor(crop string) string {
	switch normaliseKey(crop) {
	case "rice", "wheat", "maize", "ragi":
		return "Poaceae"
	case "tomato", "potato", "brinjal", "chilli":
		return "Solanaceae"
	case "zucchini", "cucumber", "pumpkin":
		return "Cucurbitaceae"
	case "groundnut", "chickpea", "green gram", "soybean", "pulses":
		return "Fabaceae"
	case "cotton":
		return "Malvaceae"
	case "sugarcane":
		return "Poaceae_Sugarcane"
	default:
		return "Other"
	}
}

func buildCropLifecycleCalendar(cropName string, sowingDate time.Time, now time.Time) ([]CropStageMilestone, string, int, string) {
	totalDays := 120
	stageShares := []struct {
		name  string
		days  int
		focus string
	}{
		{"Initial / Establishment", 20, "Maintain uniform topsoil moisture and protect emerging seedlings."},
		{"Vegetative Growth", 35, "Apply vegetative Nitrogen split and watch root-zone depletion."},
		{"Flowering & Fruit/Grain Fill", 40, "Critical water-sensitive window; avoid deficit stress and inspect pests."},
		{"Maturity & Harvest", 25, "Taper irrigation gradually before harvest to aid grain/fruit quality."},
	}
	switch normaliseKey(cropName) {
	case "tomato", "zucchini":
		totalDays = 105
		stageShares[0].days = 15
		stageShares[1].days = 25
		stageShares[2].days = 40
		stageShares[3].days = 25
	case "ragi":
		totalDays = 105
		stageShares[0].days = 15
		stageShares[1].days = 30
		stageShares[2].days = 35
		stageShares[3].days = 25
	case "sugarcane":
		totalDays = 300
		stageShares[0].days = 40
		stageShares[1].days = 100
		stageShares[2].days = 100
		stageShares[3].days = 60
	case "cotton":
		totalDays = 160
		stageShares[0].days = 25
		stageShares[1].days = 45
		stageShares[2].days = 55
		stageShares[3].days = 35
	}

	daysSince := int(now.Sub(sowingDate).Hours() / 24.0)
	if daysSince < 0 {
		daysSince = 0
	}
	milestones := make([]CropStageMilestone, 0, len(stageShares))
	cursor := 0
	activeStage := stageShares[0].name
	for _, st := range stageShares {
		end := cursor + st.days - 1
		isCurr := daysSince >= cursor && daysSince <= end
		isComp := daysSince > end
		if isCurr {
			activeStage = st.name
		}
		milestones = append(milestones, CropStageMilestone{
			StageName:   st.name,
			StartDay:    cursor,
			EndDay:      end,
			StartDate:   sowingDate.AddDate(0, 0, cursor).Format("2006-01-02"),
			EndDate:     sowingDate.AddDate(0, 0, end).Format("2006-01-02"),
			KeyFocus:    st.focus,
			IsCurrent:   isCurr,
			IsCompleted: isComp,
		})
		cursor += st.days
	}
	if daysSince >= totalDays {
		activeStage = "Harvest Ready"
	}
	expectedHarvest := sowingDate.AddDate(0, 0, totalDays-1).Format("2006-01-02")
	return milestones, activeStage, daysSince, expectedHarvest
}

func (s *AgronomyPlannerService) ListCropCycles(ctx context.Context, userID string, fieldID int) ([]CropCycle, error) {
	if err := verifyFieldOwnership(ctx, s.pool, userID, fieldID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, field_id, user_id::text, crop_name, variety, season, rotation_family,
		       sowing_date, expected_harvest_date, current_stage, target_yield_t_ha, status, notes, created_at, updated_at
		FROM crop_cycles
		WHERE field_id = $1 AND user_id = $2::uuid
		ORDER BY CASE status WHEN 'active' THEN 0 ELSE 1 END, sowing_date DESC`, fieldID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := time.Now().UTC()
	out := []CropCycle{}
	for rows.Next() {
		var cc CropCycle
		var sowDt time.Time
		var harvDt *time.Time
		if err := rows.Scan(&cc.ID, &cc.FieldID, &cc.UserID, &cc.CropName, &cc.Variety, &cc.Season,
			&cc.RotationFamily, &sowDt, &harvDt, &cc.CurrentStage, &cc.TargetYieldTHa, &cc.Status, &cc.Notes,
			&cc.CreatedAt, &cc.UpdatedAt); err != nil {
			return nil, err
		}
		cc.SowingDate = sowDt.Format("2006-01-02")
		cal, _, daysSince, defHarv := buildCropLifecycleCalendar(cc.CropName, sowDt, now)
		cc.DaysSinceSowing = daysSince
		cc.LifecycleCalendar = cal
		if harvDt != nil {
			s := harvDt.Format("2006-01-02")
			cc.ExpectedHarvestDate = &s
		} else {
			cc.ExpectedHarvestDate = &defHarv
		}
		out = append(out, cc)
	}
	return out, rows.Err()
}

func (s *AgronomyPlannerService) CreateCropCycle(ctx context.Context, userID string, fieldID int, cropName, variety, season, sowingDateStr, notes string, targetYield *float64) (*CropCycle, error) {
	if err := verifyFieldOwnership(ctx, s.pool, userID, fieldID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(cropName) == "" {
		return nil, &ToolValidationError{Message: "crop_name is required"}
	}
	sowDt, err := time.Parse("2006-01-02", strings.TrimSpace(sowingDateStr))
	if err != nil {
		return nil, &ToolValidationError{Message: "sowing_date must be YYYY-MM-DD"}
	}
	cal, activeStage, daysSince, defHarv := buildCropLifecycleCalendar(cropName, sowDt, time.Now().UTC())
	fam := rotationFamilyFor(cropName)
	var out CropCycle
	var sowOut time.Time
	var harvOut *time.Time
	err = s.pool.QueryRow(ctx, `
		INSERT INTO crop_cycles (
			field_id, user_id, crop_name, variety, season, rotation_family,
			sowing_date, expected_harvest_date, current_stage, target_yield_t_ha, status, notes
		) VALUES (
			$1, $2::uuid, $3, $4, $5, $6, $7::date, $8::date, $9, $10, 'active', $11
		) RETURNING id::text, field_id, user_id::text, crop_name, variety, season, rotation_family,
		            sowing_date, expected_harvest_date, current_stage, target_yield_t_ha, status, notes, created_at, updated_at`,
		fieldID, userID, strings.TrimSpace(cropName), strings.TrimSpace(variety), strings.TrimSpace(season),
		fam, sowDt.Format("2006-01-02"), defHarv, activeStage, targetYield, strings.TrimSpace(notes),
	).Scan(&out.ID, &out.FieldID, &out.UserID, &out.CropName, &out.Variety, &out.Season,
		&out.RotationFamily, &sowOut, &harvOut, &out.CurrentStage, &out.TargetYieldTHa, &out.Status, &out.Notes,
		&out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		return nil, err
	}
	out.SowingDate = sowOut.Format("2006-01-02")
	out.ExpectedHarvestDate = &defHarv
	out.DaysSinceSowing = daysSince
	out.LifecycleCalendar = cal
	return &out, nil
}

func (s *AgronomyPlannerService) UpdateCropCycleStatus(ctx context.Context, userID, cycleID, stage, status string) error {
	if s.pool == nil {
		return errors.New("database unavailable")
	}
	if status != "" {
		switch status {
		case "planned", "active", "harvested", "cancelled":
		default:
			return &ToolValidationError{Message: "invalid crop cycle status"}
		}
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE crop_cycles
		SET current_stage = COALESCE(NULLIF($3::text,''), current_stage),
		    status = COALESCE(NULLIF($4::text,''), status),
		    updated_at = NOW()
		WHERE id = $1::uuid AND user_id = $2::uuid`, cycleID, userID, strings.TrimSpace(stage), strings.TrimSpace(status))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// CalculateFertilizerPlan performs deterministic ICAR/TNAU-style NPK-to-commercial product stoichiometry:
// 1. Supply P2O5 completely from DAP (18% N, 46% P2O5)
// 2. Supply K2O from MOP (60% K2O)
// 3. Deduct the Nitrogen contributed by DAP + Compost from total N target, then convert remaining N to Urea (46% N).
func CalculateFertilizerPlan(in FertilizerInput) FertilizerPlan {
	areaAcres := in.AreaAcres
	if areaAcres <= 0 {
		areaAcres = 1.0
	}
	areaHa := PyRound(areaAcres*AcreToHectare, 4)

	// Reference N-P2O5-K2O (kg/ha) per crop
	npkTargets := map[string][3]float64{
		"rice":      {120, 60, 40},
		"tomato":    {120, 80, 60},
		"wheat":     {120, 60, 40},
		"maize":     {120, 60, 40},
		"cotton":    {100, 50, 50},
		"sugarcane": {250, 100, 120},
		"ragi":      {60, 30, 20},
		"zucchini":  {100, 60, 60},
		"groundnut": {25, 50, 75},
		"chickpea":  {20, 40, 20},
	}
	cropKey := normaliseKey(in.CropType)
	target, knownCrop := npkTargets[cropKey]
	if !knownCrop {
		target = [3]float64{90, 45, 45}
	}

	notes := []string{}
	assumptions := []string{
		"Commercial conversions: DAP = 18-46-0 (18% N, 46% P2O5), MOP = 0-0-60 (60% K2O), Urea = 46-0-0 (46% N).",
		"Agronomic reference estimate — validate against a recent lab soil test and local KVK / state SAU advisory.",
	}
	if !knownCrop {
		assumptions = append(assumptions, fmt.Sprintf("No crop-specific NPK table for %q; generic 90-45-45 kg/ha baseline applied.", in.CropType))
	}

	adjN, adjP, adjK := target[0], target[1], target[2]
	// Soil test low/medium/high adjustment factors (standard Indian Soil Health Card bounds: N <280 low, >560 high; P <10 low, >25 high; K <108 low, >280 high)
	if in.SoilNKgHa != nil {
		if *in.SoilNKgHa < 280 {
			adjN *= 1.15
			notes = append(notes, fmt.Sprintf("Available soil N (%.0f kg/ha) is low (<280): increased N rate by 15%%.", *in.SoilNKgHa))
		} else if *in.SoilNKgHa > 560 {
			adjN *= 0.80
			notes = append(notes, fmt.Sprintf("Available soil N (%.0f kg/ha) is high (>560): reduced N rate by 20%%.", *in.SoilNKgHa))
		} else {
			notes = append(notes, fmt.Sprintf("Available soil N (%.0f kg/ha) is medium (280–560): keeping standard crop N rate.", *in.SoilNKgHa))
		}
	} else {
		assumptions = append(assumptions, "No lab soil Nitrogen value provided; medium soil fertility assumed.")
	}
	if in.SoilPKgHa != nil {
		if *in.SoilPKgHa < 10 {
			adjP *= 1.15
			notes = append(notes, fmt.Sprintf("Available soil P (%.1f kg/ha) is low (<10): increased P2O5 by 15%%.", *in.SoilPKgHa))
		} else if *in.SoilPKgHa > 25 {
			adjP *= 0.75
			notes = append(notes, fmt.Sprintf("Available soil P (%.1f kg/ha) is high (>25): reduced P2O5 by 25%%.", *in.SoilPKgHa))
		}
	}
	if in.SoilKKgHa != nil {
		if *in.SoilKKgHa < 108 {
			adjK *= 1.15
			notes = append(notes, fmt.Sprintf("Available soil K (%.0f kg/ha) is low (<108): increased K2O by 15%%.", *in.SoilKKgHa))
		} else if *in.SoilKKgHa > 280 {
			adjK *= 0.75
			notes = append(notes, fmt.Sprintf("Available soil K (%.0f kg/ha) is high (>280): reduced K2O by 25%%.", *in.SoilKKgHa))
		}
	}
	if in.SoilPH != nil {
		if *in.SoilPH < 5.5 {
			notes = append(notes, fmt.Sprintf("Acidic soil pH (%.1f < 5.5): consider agricultural lime amendment to improve Phosphorus uptake.", *in.SoilPH))
		} else if *in.SoilPH > 8.2 {
			notes = append(notes, fmt.Sprintf("Alkaline soil pH (%.1f > 8.2): consider Gypsum + organic matter and Zinc sulphate micronutrient.", *in.SoilPH))
		}
	}
	if in.OrganicCompostT > 0 {
		// Well-decomposed FYM/compost supplies ~5 kg available N / tonne first season (0.5%)
		orgNCredit := math.Min(adjN*0.35, in.OrganicCompostT*5.0)
		adjN = math.Max(0, adjN-orgNCredit)
		notes = append(notes, fmt.Sprintf("Credited %.1f kg/ha N from %.1f t/ha organic compost/FYM.", orgNCredit, in.OrganicCompostT))
	}

	// Step 1: DAP for P2O5 (46% P2O5, 18% N)
	dapKgHa := adjP / 0.46
	nFromDAP := dapKgHa * 0.18
	remNKgHa := math.Max(0.0, adjN-nFromDAP)

	// Step 2: Urea for remaining N (46% N)
	ureaKgHa := remNKgHa / 0.46

	// Step 3: MOP for K2O (60% K2O)
	mopKgHa := adjK / 0.60

	totalDAP := PyRound(dapKgHa*areaHa, 1)
	totalUrea := PyRound(ureaKgHa*areaHa, 1)
	totalMOP := PyRound(mopKgHa*areaHa, 1)

	splits := []FertilizerSplitDose{
		{
			StageLabel: "Basal (at sowing / transplanting)",
			TimingDAS:  "Day 0",
			DAPKg:      totalDAP,
			MOPKg:      PyRound(totalMOP*0.50, 1),
			UreaKg:     PyRound(totalUrea*0.25, 1),
			Notes:      "Incorporate into root zone before sowing/planting alongside well-decomposed compost.",
		},
		{
			StageLabel: "Active Vegetative / Tillering Top-Dress",
			TimingDAS:  "Day 25–30",
			DAPKg:      0,
			MOPKg:      0,
			UreaKg:     PyRound(totalUrea*0.40, 1),
			Notes:      "Apply when soil is moist (never on parched soil or ahead of heavy runoff rain).",
		},
		{
			StageLabel: "Panicle / Flowering Top-Dress",
			TimingDAS:  "Day 50–55",
			DAPKg:      0,
			MOPKg:      PyRound(totalMOP*0.50, 1),
			UreaKg:     PyRound(totalUrea*0.35, 1),
			Notes:      "Final split supports grain/fruit filling and Potassium stress resilience.",
		},
	}

	return FertilizerPlan{
		CropType:     in.CropType,
		AreaAcres:    PyRound(areaAcres, 2),
		AreaHectares: areaHa,
		TargetElementalKgPerHa: map[string]float64{
			"N":    PyRound(target[0], 1),
			"P2O5": PyRound(target[1], 1),
			"K2O":  PyRound(target[2], 1),
		},
		AdjustedNeedKgPerHa: map[string]float64{
			"N":    PyRound(adjN, 1),
			"P2O5": PyRound(adjP, 1),
			"K2O":  PyRound(adjK, 1),
		},
		TotalCommercialKg: map[string]float64{
			"urea": totalUrea,
			"dap":  totalDAP,
			"mop":  totalMOP,
		},
		TotalBags50Kg: map[string]float64{
			"urea_bags": PyRound(totalUrea/50.0, 2),
			"dap_bags":  PyRound(totalDAP/50.0, 2),
			"mop_bags":  PyRound(totalMOP/50.0, 2),
		},
		SplitSchedule:            splits,
		SoilAdjustmentNotes:      notes,
		Assumptions:              assumptions,
		RequiresExpertValidation: true,
		ReferenceSource:          "ICAR / TNAU General Crop Fertilizer Guidelines (Stoichiometric 18-46-0 / 46-0-0 / 0-0-60)",
	}
}

// RecommendCrops performs deterministic constraint filtering + crop-rotation scoring
// across soil type, pH/EC tolerance, season, water availability, and family rotation hygiene.
func RecommendCrops(in CropRecommendInput) []CropCandidate {
	type cropProfile struct {
		name         string
		family       string
		seasons      []string
		soils        []string
		phMin, phMax float64
		ecMax        float64
		water        string // low | medium | high
		window       string
		yield        string
		ref          string
	}
	catalog := []cropProfile{
		{
			name: "Ragi (Finger Millet)", family: "Poaceae",
			seasons: []string{"kharif", "rabi"}, soils: []string{"red soil", "loamy soil", "sandy soil"},
			phMin: 5.0, phMax: 8.2, ecMax: 4.0, water: "low",
			window: "Jun–Jul (Kharif) or Sep–Oct (Rabi)", yield: "2.2–3.0 t/ha",
			ref: "ICAR-IIMR Millet Cultivation Package",
		},
		{
			name: "Green Gram / Pulses", family: "Fabaceae",
			seasons: []string{"kharif", "rabi", "zaid"}, soils: []string{"loamy soil", "red soil", "black soil", "sandy soil"},
			phMin: 6.0, phMax: 8.0, ecMax: 2.5, water: "low",
			window: "Jun–Jul or Feb–Mar (Summer)", yield: "0.9–1.4 t/ha",
			ref: "ICAR-IIPR Pulse Rotation Guidelines",
		},
		{
			name: "Groundnut", family: "Fabaceae",
			seasons: []string{"kharif", "rabi", "zaid"}, soils: []string{"sandy soil", "red soil", "loamy soil"},
			phMin: 5.8, phMax: 7.8, ecMax: 3.2, water: "medium",
			window: "Jun–Jul or Dec–Jan", yield: "1.8–2.6 t/ha",
			ref: "TNAU Agritech Portal — Oilseeds",
		},
		{
			name: "Tomato", family: "Solanaceae",
			seasons: []string{"kharif", "rabi", "zaid"}, soils: []string{"loamy soil", "red soil", "clay soil"},
			phMin: 5.8, phMax: 7.5, ecMax: 2.5, water: "medium",
			window: "Jun–Jul, Oct–Nov, or Jan–Feb", yield: "25–40 t/ha",
			ref: "ICAR-IIHR Horticultural Compendium",
		},
		{
			name: "Maize", family: "Poaceae",
			seasons: []string{"kharif", "rabi"}, soils: []string{"loamy soil", "red soil", "black soil"},
			phMin: 5.5, phMax: 7.8, ecMax: 2.5, water: "medium",
			window: "Jun–Jul or Oct–Nov", yield: "4.5–6.5 t/ha",
			ref: "ICAR-IIMR Maize Agronomy",
		},
		{
			name: "Rice (Paddy)", family: "Poaceae",
			seasons: []string{"kharif", "rabi"}, soils: []string{"clay soil", "black soil", "loamy soil"},
			phMin: 5.5, phMax: 8.0, ecMax: 3.0, water: "high",
			window: "Jun–Jul (Kharif) or Nov–Dec (Rabi)", yield: "4.5–6.0 t/ha",
			ref: "TNAU / ICAR-NRRI Rice Guide",
		},
		{
			name: "Cotton", family: "Malvaceae",
			seasons: []string{"kharif"}, soils: []string{"black soil", "loamy soil", "red soil"},
			phMin: 6.0, phMax: 8.5, ecMax: 6.0, water: "medium",
			window: "May–Jul", yield: "2.0–2.8 t/ha seed cotton",
			ref: "ICAR-CICR Cotton Package",
		},
	}

	seasonNorm := strings.ToLower(strings.TrimSpace(in.Season))
	soilNorm := normaliseKey(in.SoilType)
	waterNorm := strings.ToLower(strings.TrimSpace(in.WaterAvailability))
	prevFam := ""
	if strings.TrimSpace(in.PreviousCrop) != "" {
		prevFam = rotationFamilyFor(in.PreviousCrop)
	}

	out := make([]CropCandidate, 0, len(catalog))
	for _, c := range catalog {
		score := 60.0
		var pros, risks []string

		// Season alignment
		if seasonNorm != "" {
			matched := false
			for _, s := range c.seasons {
				if s == seasonNorm {
					matched = true
					break
				}
			}
			if matched {
				score += 12
				pros = append(pros, fmt.Sprintf("Suited to %s sowing window (%s).", in.Season, c.window))
			} else {
				score -= 22
				risks = append(risks, fmt.Sprintf("Outside primary %s season.", in.Season))
			}
		}

		// Soil compatibility
		if soilNorm != "" {
			soilHit := false
			for _, s := range c.soils {
				if s == soilNorm {
					soilHit = true
					break
				}
			}
			if soilHit {
				score += 10
				pros = append(pros, fmt.Sprintf("Well adapted to %s.", in.SoilType))
			} else {
				score -= 12
				risks = append(risks, fmt.Sprintf("%s is not the ideal texture; monitor drainage or tilth.", in.SoilType))
			}
		}

		// Water match (critical safety filter!)
		if waterNorm == "low" {
			if c.water == "low" {
				score += 18
				pros = append(pros, "Drought-tolerant low water footprint matches constrained water supply.")
			} else if c.water == "high" {
				score -= 40
				risks = append(risks, "High water requirement (not recommended under low water availability).")
			} else {
				score -= 8
				risks = append(risks, "Needs supplemental drip irrigation during dry spells.")
			}
		} else if waterNorm == "high" && c.water == "high" {
			score += 12
			pros = append(pros, "Abundant water availability supports full crop yield potential.")
		}

		// Soil pH & EC salinity bounds
		if in.PH != nil {
			if *in.PH >= c.phMin && *in.PH <= c.phMax {
				score += 8
				pros = append(pros, fmt.Sprintf("Soil pH %.1f sits within optimal %.1f–%.1f range.", *in.PH, c.phMin, c.phMax))
			} else {
				score -= 18
				risks = append(risks, fmt.Sprintf("Soil pH %.1f outside ideal %.1f–%.1f band.", *in.PH, c.phMin, c.phMax))
			}
		}
		if in.ECdSm != nil && *in.ECdSm > c.ecMax {
			score -= 20
			risks = append(risks, fmt.Sprintf("Soil salinity EC %.1f dS/m exceeds crop tolerance (%.1f dS/m).", *in.ECdSm, c.ecMax))
		}

		// Crop rotation hygiene (Solanaceae-after-Solanaceae bacterial wilt, Legume N-fixation after Cereal)
		if prevFam != "" {
			if prevFam == c.family {
				score -= 25
				risks = append(risks, fmt.Sprintf("Rotation warning: same %s family as previous crop (%s) increases soil-borne disease & pest carryover.", c.family, in.PreviousCrop))
			} else if c.family == "Fabaceae" && (prevFam == "Poaceae" || prevFam == "Solanaceae") {
				score += 16
				pros = append(pros, fmt.Sprintf("Ideal legume rotation after %s — biologically fixes Nitrogen and breaks pest cycles.", in.PreviousCrop))
			} else {
				score += 6
				pros = append(pros, fmt.Sprintf("Clean family rotation following %s (%s -> %s).", in.PreviousCrop, prevFam, c.family))
			}
		}

		score = math.Max(0, math.Min(100, score))
		label := "Suitable"
		if score >= 80 {
			label = "Strongly Recommended"
		} else if score < 55 {
			label = "Caution / High Risk"
		}

		out = append(out, CropCandidate{
			CropName:         c.name,
			RotationFamily:   c.family,
			Score:            PyRound(score, 1),
			SuitabilityLabel: label,
			WaterDemand:      c.water,
			SowingWindow:     c.window,
			ExpectedYieldTHa: c.yield,
			Pros:             pros,
			Risks:            risks,
			ReferenceSource:  c.ref,
		})
	}

	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Score > out[j].Score
	})
	return out
}
