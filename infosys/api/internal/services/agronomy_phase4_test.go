package services

import (
	"context"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/joho/godotenv"

	"verdant/api/internal/database"
	"verdant/api/internal/models"
)

func TestPenmanMonteithET0AndHargreavesFallback(t *testing.T) {
	lat := 11.0168
	tMin := 22.0
	tMax := 33.0
	rh := 58.0
	wind := 2.4
	day := time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC)

	et0PM, srcPM := PenmanMonteithET0(&tMin, &tMax, &rh, &wind, &lat, 400.0, day)
	if et0PM == nil || srcPM != "fao56_penman_monteith" {
		t.Fatalf("expected fao56_penman_monteith, got src=%q val=%v", srcPM, et0PM)
	}
	if *et0PM < 3.0 || *et0PM > 8.5 {
		t.Fatalf("expected physically plausible tropical dry ET0 (3.0–8.5 mm/day), got %.2f", *et0PM)
	}

	et0HG, srcHG := PenmanMonteithET0(&tMin, &tMax, nil, nil, &lat, 400.0, day)
	if et0HG == nil || srcHG != "hargreaves_fallback_missing_wind_humidity" {
		t.Fatalf("expected transparent Hargreaves fallback source, got src=%q val=%v", srcHG, et0HG)
	}
}

func TestRicePaddyVsUplandWaterBalance(t *testing.T) {
	rice := "Rice"
	tomato := "Tomato"
	loamy := "Loamy soil"
	stage := "Vegetative"
	area := 1.0
	cur := 35.0
	et0 := 5.0
	src := "fao56_penman_monteith"

	resRice := ComputeWaterBalance(WaterBalanceInput{
		CurrentMoisture:  &cur,
		CropType:         &rice,
		SoilType:         &loamy,
		GrowthStage:      &stage,
		AreaAcres:        &area,
		ET0MM:            &et0,
		ET0Source:        &src,
		RainfallProvided: true,
		RainfallEvents:   []*float64{fptr(0)},
		HorizonDays:      1.0,
	})
	resUpland := ComputeWaterBalance(WaterBalanceInput{
		CurrentMoisture:  &cur,
		CropType:         &tomato,
		SoilType:         &loamy,
		GrowthStage:      &stage,
		AreaAcres:        &area,
		ET0MM:            &et0,
		ET0Source:        &src,
		RainfallProvided: true,
		RainfallEvents:   []*float64{fptr(0)},
		HorizonDays:      1.0,
	})

	if resRice.CalculationVersion != "fao56-pm+paddy/2.0" {
		t.Fatalf("expected paddy water balance version, got %s", resRice.CalculationVersion)
	}
	if resRice.NetRequirementMM == nil || resUpland.NetRequirementMM == nil || *resRice.NetRequirementMM <= *resUpland.NetRequirementMM {
		t.Fatalf("expected paddy saturated + percolation balance > upland balance (rice=%v, tomato=%v)", resRice.NetRequirementMM, resUpland.NetRequirementMM)
	}
}

func TestSensorQuarantineOutOfRangeSpikeFlatlineAndDuplicate(t *testing.T) {
	now := time.Now().UTC()
	sid := 1

	// Scenario 12: Negative / >100% out-of-range + unexplained >30pp jump + duplicate burst
	raw := []models.Reading{
		{ID: 1, MoisturePercentage: 112.5, RecordedAt: now.Add(-5 * time.Minute), Source: "iot_sensor", SensorID: &sid},
		{ID: 2, MoisturePercentage: 78.0, RecordedAt: now.Add(-20 * time.Minute), Source: "iot_sensor", SensorID: &sid}, // +42pp jump in 15m with 0 rain/irr!
		{ID: 3, MoisturePercentage: 36.0, RecordedAt: now.Add(-35 * time.Minute), Source: "iot_sensor", SensorID: &sid},
		{ID: 4, MoisturePercentage: 36.05, RecordedAt: now.Add(-35*time.Minute - 10*time.Second), Source: "iot_sensor", SensorID: &sid}, // duplicate burst <=30s
	}
	q := QuarantineSensorReadings(raw, nil, nil)
	if q.QuarantinedCount < 2 || len(q.CleanReadings) != 1 || math.Abs(q.CleanReadings[0].MoisturePercentage-36.0) > 0.1 {
		t.Fatalf("expected out-of-range, sudden spike, and duplicate to be filtered leaving 36%%, got %+v", q)
	}

	// Flatline detection across 4 identical IoT readings
	flat := []models.Reading{
		{ID: 10, MoisturePercentage: 41.2, RecordedAt: now.Add(-1 * time.Hour), Source: "iot_sensor", SensorID: &sid},
		{ID: 11, MoisturePercentage: 41.2, RecordedAt: now.Add(-3 * time.Hour), Source: "iot_sensor", SensorID: &sid},
		{ID: 12, MoisturePercentage: 41.2, RecordedAt: now.Add(-6 * time.Hour), Source: "iot_sensor", SensorID: &sid},
		{ID: 13, MoisturePercentage: 41.2, RecordedAt: now.Add(-9 * time.Hour), Source: "iot_sensor", SensorID: &sid},
	}
	qf := QuarantineSensorReadings(flat, nil, nil)
	if !qf.Flatline {
		t.Fatal("expected flatline detection for 4 consecutive identical IoT readings")
	}
}

func TestFertilizerStoichiometryAndSplitSchedule(t *testing.T) {
	// 1 hectare (~2.471 acres) Rice target: 120-60-40 kg/ha -> DAP = 60/0.46 = 130.4 kg/ha (supplies 23.48 kg N), Urea = (120-23.48)/0.46 = 209.8 kg/ha, MOP = 40/0.60 = 66.7 kg/ha
	plan := CalculateFertilizerPlan(FertilizerInput{
		CropType:  "Rice",
		AreaAcres: 1.0 / AcreToHectare, // exact 1.0 hectare
	})
	if !plan.RequiresExpertValidation {
		t.Fatal("expected RequiresExpertValidation=true")
	}
	dap := plan.TotalCommercialKg["dap"]
	urea := plan.TotalCommercialKg["urea"]
	mop := plan.TotalCommercialKg["mop"]
	if math.Abs(dap-130.4) > 1.0 || math.Abs(urea-209.8) > 1.5 || math.Abs(mop-66.7) > 1.0 {
		t.Fatalf("stoichiometry mismatch for 1ha Rice: dap=%.1f urea=%.1f mop=%.1f", dap, urea, mop)
	}
	if len(plan.SplitSchedule) != 3 {
		t.Fatalf("expected 3 split schedule doses, got %d", len(plan.SplitSchedule))
	}
}

func TestCropRecommenderRotationAndSalinity(t *testing.T) {
	ph := 6.6
	ec := 1.2
	cands := RecommendCrops(CropRecommendInput{
		Season:            "Kharif",
		SoilType:          "Red soil",
		PH:                &ph,
		ECdSm:             &ec,
		WaterAvailability: "low",
		PreviousCrop:      "Tomato",
	})
	if len(cands) == 0 {
		t.Fatal("expected ranked crop candidates")
	}
	// Verify Tomato (same Solanaceae family as previous crop) and Rice (high water demand) rank below low-water rotation crops
	var tomatoScore, riceScore, topScore float64
	topScore = cands[0].Score
	for _, c := range cands {
		if strings.HasPrefix(c.CropName, "Tomato") {
			tomatoScore = c.Score
		}
		if strings.HasPrefix(c.CropName, "Rice") {
			riceScore = c.Score
		}
	}
	if tomatoScore >= topScore || riceScore >= topScore {
		t.Fatalf("expected non-Solanaceae drought-tolerant crop to beat repeat Tomato (%.1f) and water-heavy Rice (%.1f), top=%s (%.1f)",
			tomatoScore, riceScore, cands[0].CropName, topScore)
	}
}

func TestPhase4SoilAnalysisCropCycleAndBatchedEval(t *testing.T) {
	_ = godotenv.Load("../../.env")
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set; skipping live Postgres Phase 4 test")
	}
	ctx := context.Background()
	pool, err := database.NewPool(ctx, dsn)
	if err != nil {
		t.Skipf("pool error: %v", err)
	}
	defer pool.Close()

	var ownerID string
	var fieldID int
	if err := pool.QueryRow(ctx, `SELECT p.id::text, f.id FROM profiles p JOIN fields f ON f.user_id = p.id LIMIT 1`).Scan(&ownerID, &fieldID); err != nil {
		t.Skipf("no seeded profile+field: %v", err)
	}

	planner := NewAgronomyPlannerService(pool)

	// Soil analysis CRUD
	sa, err := planner.CreateSoilAnalysis(ctx, ownerID, fieldID, SoilAnalysis{
		PH:        fptr(6.4),
		ECdSm:     fptr(0.9),
		NKgHa:     fptr(240),
		PKgHa:     fptr(14),
		KKgHa:     fptr(180),
		LabSource: "Phase 4 KVK Soil Lab Test",
	})
	if err != nil || sa.ID == "" {
		t.Fatalf("CreateSoilAnalysis failed: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM soil_analyses WHERE id = $1::uuid`, sa.ID)
	}()

	// Crop cycle + lifecycle calendar
	cc, err := planner.CreateCropCycle(ctx, ownerID, fieldID, "Tomato", "Arka Rakshak", "Rabi", time.Now().AddDate(0, 0, -25).Format("2006-01-02"), "Phase 4 test", nil)
	if err != nil || len(cc.LifecycleCalendar) != 4 {
		t.Fatalf("CreateCropCycle failed: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM crop_cycles WHERE id = $1::uuid`, cc.ID)
	}()

	// Batched farm decision evaluation benchmark
	t0 := time.Now()
	eval, err := EvaluateFarmDecisions(ctx, pool, nil, ownerID, 0, time.Now().UTC())
	elapsed := time.Since(t0)
	if err != nil || eval.TotalFields == 0 {
		t.Fatalf("EvaluateFarmDecisions failed: %v", err)
	}
	t.Logf("Batched EvaluateFarmDecisions for %d fields completed in %v", eval.TotalFields, elapsed)
}
