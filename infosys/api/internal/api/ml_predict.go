package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gofiber/fiber/v2"

	"verdant/api/internal/ml"
	"verdant/api/internal/models"
	"verdant/api/internal/pyfmt"
	"verdant/api/internal/services"
)

type MLPredictRequest struct {
	CurrentMoisture      float64  `json:"current_moisture"`
	CropType             string   `json:"crop_type"`
	SoilType             string   `json:"soil_type"`
	GrowthStage          string   `json:"growth_stage"`
	AreaAcres            float64  `json:"area_acres"`
	SoilTemperature      *float64 `json:"soil_temperature"`
	Temperature          *float64 `json:"temperature"`
	Humidity             *float64 `json:"humidity"`
	WindSpeed            *float64 `json:"wind_speed"`
	Rainfall24h          *float64 `json:"rainfall_24h"`
	ForecastRainfallMM   *float64 `json:"forecast_rainfall_mm"`
	PlannedIrrigationMin *float64 `json:"planned_irrigation_min"`
	HoursSinceIrrigation *float64 `json:"hours_since_last_irrigation"`
}

type MLPredictResponse struct {
	ModelName         string                      `json:"model_name"`
	ModelVersion      string                      `json:"model_version"`
	CurrentMoisture   float64                     `json:"current_moisture"`
	PredictedMoisture float64                     `json:"predicted_moisture"`
	MoistureTrend     float64                     `json:"moisture_trend_24h"`
	HorizonHours      int                         `json:"horizon_hours"`
	Confidence        float64                     `json:"confidence"`
	Status            string                      `json:"status"`
	WaterBalance      services.WaterBalanceResult `json:"water_balance"`
	Reason            string                      `json:"reason"`
	EvaluatedAt       string                      `json:"evaluated_at"`
}

func (a *App) MLDirectPredict(c *fiber.Ctx) error {
	var req MLPredictRequest
	if err := c.BodyParser(&req); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid JSON payload")
	}

	if req.CurrentMoisture <= 0 || req.CurrentMoisture > 100 {
		return fail(c, fiber.StatusBadRequest, "current_moisture must be between 0 and 100%")
	}
	if req.CropType == "" {
		req.CropType = "Tomato"
	}
	if req.SoilType == "" {
		req.SoilType = "Clay Loam"
	}
	if req.GrowthStage == "" {
		req.GrowthStage = "Vegetative"
	}
	if req.AreaAcres <= 0 {
		req.AreaAcres = 1.0
	}

	forest, err := ml.Default()
	if err != nil || forest == nil {
		return fail(c, fiber.StatusServiceUnavailable, "ML model artifact not loaded")
	}

	now := time.Now().UTC()
	hour := float64(now.Hour()) + float64(now.Minute())/60.0
	hourRad := 2.0 * math.Pi * hour / 24.0
	hourSin := math.Sin(hourRad)
	hourCos := math.Cos(hourRad)

	doy := float64(now.YearDay())
	doyRad := 2.0 * math.Pi * doy / 365.25
	doySin := math.Sin(doyRad)
	doyCos := math.Cos(doyRad)

	featureMap := make(map[string]*float64)
	featureMap["current_moisture"] = &req.CurrentMoisture
	featureMap["area_acres"] = &req.AreaAcres
	featureMap["hour_sin"] = &hourSin
	featureMap["hour_cos"] = &hourCos
	featureMap["doy_sin"] = &doySin
	featureMap["doy_cos"] = &doyCos

	if req.SoilTemperature != nil {
		featureMap["soil_temperature"] = req.SoilTemperature
	}
	if req.Temperature != nil {
		featureMap["temperature"] = req.Temperature
	}
	if req.Humidity != nil {
		featureMap["humidity"] = req.Humidity
	}
	if req.WindSpeed != nil {
		featureMap["wind_speed"] = req.WindSpeed
	}
	if req.Rainfall24h != nil {
		featureMap["rainfall_24h"] = req.Rainfall24h
	}
	if req.ForecastRainfallMM != nil {
		featureMap["forecast_rainfall_mm"] = req.ForecastRainfallMM
	}
	if req.HoursSinceIrrigation != nil {
		featureMap["hours_since_last_irrigation"] = req.HoursSinceIrrigation
	}

	// One-hot encode crop, soil, stage
	normCrop := strings.ToLower(strings.TrimSpace(req.CropType))
	for _, crop := range []string{"rice", "wheat", "maize", "cotton", "sugarcane", "tomato", "ragi", "other"} {
		v := 0.0
		if (crop == "other" && !isKnownCrop(normCrop)) || normCrop == crop {
			v = 1.0
		}
		featureMap["crop_type="+crop] = &v
	}

	normSoil := strings.ToLower(strings.TrimSpace(req.SoilType))
	for _, soil := range []string{"sandy soil", "red soil", "loamy soil", "black soil", "clay soil", "other"} {
		v := 0.0
		if (soil == "other" && !isKnownSoil(normSoil)) || strings.Contains(normSoil, strings.TrimSuffix(soil, " soil")) {
			v = 1.0
		}
		featureMap["soil_type="+soil] = &v
	}

	normStage := strings.ToLower(strings.TrimSpace(req.GrowthStage))
	for _, stage := range []string{"seedling", "vegetative", "flowering", "maturity", "other"} {
		v := 0.0
		if (stage == "other" && !isKnownStage(normStage)) || normStage == stage {
			v = 1.0
		}
		featureMap["growth_stage="+stage] = &v
	}

	vector := forest.Vector(featureMap)
	predictedMoisture, err := forest.Predict(vector)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, fmt.Sprintf("Inference failed: %v", err))
	}

	// Clamping between physical soil bounds
	predictedMoisture = math.Max(5.0, math.Min(95.0, predictedMoisture))
	predictedMoisture = pyfmt.Round(predictedMoisture, 2)

	delta := pyfmt.Round(predictedMoisture-req.CurrentMoisture, 2)

	// Agronomic FAO-56 Soil Water Balance
	wb := services.ComputeWaterBalance(services.WaterBalanceInput{
		CurrentMoisture:  &predictedMoisture,
		CropType:         &req.CropType,
		SoilType:         &req.SoilType,
		GrowthStage:      &req.GrowthStage,
		AreaAcres:        &req.AreaAcres,
		HorizonDays:      1.0,
		RainfallProvided: req.Rainfall24h != nil,
	})

	reason := fmt.Sprintf(
		"Random Forest model predicts 24h soil moisture at %.1f%% (change of %+.1f%% from current %.1f%%). ",
		predictedMoisture, delta, req.CurrentMoisture,
	)
	if wb.GrossVolumeLitres != nil && *wb.GrossVolumeLitres > 0 {
		reason += fmt.Sprintf("Recommended root zone replenishment is %s L (%.1f mm net depth).",
			fmt.Sprintf("%.0f", *wb.GrossVolumeLitres), *wb.NetRequirementMM)
	} else {
		reason += "Soil moisture remains within or above the optimal aeration band; no irrigation needed."
	}

	status := "provisional"
	confidence := 0.45
	if meets, ok := forest.Metadata.MinimumProductionRequirement["meets_requirements"].(bool); ok && meets {
		status = "validated"
		confidence = 0.65
	}

	return c.JSON(MLPredictResponse{
		ModelName:         forest.Metadata.ModelName,
		ModelVersion:      forest.Metadata.ModelVersion,
		CurrentMoisture:   req.CurrentMoisture,
		PredictedMoisture: predictedMoisture,
		MoistureTrend:     delta,
		HorizonHours:      ml.HorizonHours,
		Confidence:        confidence,
		Status:            status,
		WaterBalance:      wb,
		Reason:            reason,
		EvaluatedAt:       pyfmt.Iso(now),
	})
}

func isKnownCrop(c string) bool {
	switch c {
	case "rice", "wheat", "maize", "cotton", "sugarcane", "tomato", "ragi":
		return true
	}
	return false
}

func isKnownSoil(s string) bool {
	for _, k := range []string{"sand", "red", "loam", "black", "clay"} {
		if strings.Contains(s, k) {
			return true
		}
	}
	return false
}

func isKnownStage(st string) bool {
	switch st {
	case "seedling", "vegetative", "flowering", "maturity":
		return true
	}
	return false
}

var (
	metricsStartedAt = time.Now()
	httpTotalCount   atomic.Int64
	httpErrorCount   atomic.Int64
)

func RecordHTTPMetric(status int) {
	httpTotalCount.Add(1)
	if status >= 500 {
		httpErrorCount.Add(1)
	}
}

// Metrics handles GET /metrics (Prometheus text exposition or ?format=json).
func (a *App) Metrics(c *fiber.Ctx) error {
	uptime := time.Since(metricsStartedAt).Seconds()
	total := httpTotalCount.Load()
	errs := httpErrorCount.Load()
	if c.Query("format") == "json" {
		return c.JSON(fiber.Map{
			"service":             a.Cfg.AppName,
			"env":                 a.Cfg.AppEnv,
			"uptime_seconds":      pyfmt.Round(uptime, 2),
			"http_requests_total": total,
			"http_5xx_total":      errs,
		})
	}
	c.Set(fiber.HeaderContentType, "text/plain; version=0.0.4; charset=utf-8")
	return c.SendString(fmt.Sprintf(
		"# TYPE verdant_uptime_seconds gauge\nverdant_uptime_seconds %.2f\n# TYPE verdant_http_requests_total counter\nverdant_http_requests_total %d\n# TYPE verdant_http_5xx_total counter\nverdant_http_5xx_total %d\n",
		uptime, total, errs,
	))
}

// Milestone2Benchmark handles GET /api/v1/ml/benchmark (serves Milestone 2 multi-model metrics from ML microservice or report artifact).
func (a *App) Milestone2Benchmark(c *fiber.Ctx) error {
	if a.Cfg.MLServiceURL != "" {
		req, err := http.NewRequestWithContext(c.UserContext(), http.MethodGet, strings.TrimRight(a.Cfg.MLServiceURL, "/")+"/api/v1/models/metrics", nil)
		if err == nil {
			req.Header.Set("Authorization", "Bearer "+a.mlAuthToken(c))
			if a.Cfg.MLServiceToken != "" {
				req.Header.Set("X-Internal-Token", a.Cfg.MLServiceToken)
			}
			if resp, rErr := (&http.Client{Timeout: 5 * time.Second}).Do(req); rErr == nil {
				defer resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					body, _ := io.ReadAll(resp.Body)
					c.Set(fiber.HeaderContentType, "application/json")
					return c.Send(body)
				}
			}
		}
	}
	for _, p := range []string{"../../services/ml-irrigation/benchmark_report.json", "services/ml-irrigation/benchmark_report.json"} {
		if raw, err := os.ReadFile(p); err == nil {
			c.Set(fiber.HeaderContentType, "application/json")
			return c.Send(raw)
		}
	}
	return fail(c, fiber.StatusNotFound, "Milestone 2 benchmark report not found")
}

// Milestone2Schedule handles POST /api/v1/irrigation/ml/schedule/:field_id delegating to Milestone 2 ML Serving + Schedule Optimizer.
func (a *App) Milestone2Schedule(c *fiber.Ctx) error {
	ctx := c.UserContext()
	profile := c.Locals("profile").(*models.Profile)
	fieldID, err := strconv.Atoi(c.Params("field_id"))
	if err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid field id")
	}
	field, err := a.fieldForUser(c, fieldID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Database error")
	}
	if field == nil {
		return fail(c, fiber.StatusNotFound, "Field not found")
	}

	var body struct {
		FlowRateLPM *float64 `json:"flow_rate_lpm"`
	}
	_ = c.BodyParser(&body)

	// Load latest telemetry & 24h irrigation history cleanly scoped to this farmer's field
	var moistureNow *float64
	var dataAgeH *float64
	var latestTs time.Time
	if qErr := a.Pool.QueryRow(ctx, `SELECT moisture_percentage, recorded_at FROM sensor_readings WHERE field_id = $1 ORDER BY recorded_at DESC LIMIT 1`, fieldID).Scan(&moistureNow, &latestTs); qErr == nil {
		h := pyfmt.Round(time.Since(latestTs).Hours(), 2)
		dataAgeH = &h
	}
	var hoursSinceIrr float64 = 48.0
	var lastIrrAt time.Time
	if qErr := a.Pool.QueryRow(ctx, `SELECT start_time FROM irrigation_events WHERE field_id = $1 ORDER BY start_time DESC LIMIT 1`, fieldID).Scan(&lastIrrAt); qErr == nil {
		hoursSinceIrr = pyfmt.Round(time.Since(lastIrrAt).Hours(), 2)
	}

	curWeather := a.WeatherSvc.GetCurrent(ctx, *field, false)
	fcWeather := a.WeatherSvc.GetForecast(ctx, *field, false)
	tempC := 28.0
	if curWeather.Temperature != nil {
		tempC = *curWeather.Temperature
	}
	humPct := 62.0
	if curWeather.Humidity != nil {
		humPct = *curWeather.Humidity
	}

	budget := 15000.0
	if profile.DailyWaterBudgetLitres != nil && *profile.DailyWaterBudgetLitres > 0 {
		budget = *profile.DailyWaterBudgetLitres
	}

	reqPayload := map[string]any{
		"field_id":                  field.ID,
		"crop_type":                 field.CropType,
		"growth_stage":              field.GrowthStage,
		"soil_type":                 field.SoilType,
		"area_acres":                field.AreaAcres,
		"moisture_now":              moistureNow,
		"data_age_hours":            dataAgeH,
		"weather_temp_c":            tempC,
		"weather_humidity_pct":      humPct,
		"rain_forecast_24h_mm":      fcWeather.Next24hRainMM,
		"rain_forecast_48h_mm":      fcWeather.Next72hRainMM,
		"hours_since_irr":           hoursSinceIrr,
		"daily_water_budget_litres": budget,
		"flow_rate_lpm":             body.FlowRateLPM,
		"hour_of_day":               time.Now().Hour(),
	}

	rawJSON, _ := json.Marshal(reqPayload)
	mlReq, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(a.Cfg.MLServiceURL, "/")+"/api/v1/irrigation/schedule", bytes.NewReader(rawJSON))
	if err != nil {
		return fail(c, fiber.StatusBadGateway, "Failed to prepare ML serving request")
	}
	mlReq.Header.Set("Content-Type", "application/json")
	mlReq.Header.Set("Authorization", "Bearer "+a.mlAuthToken(c))
	if a.Cfg.MLServiceToken != "" {
		mlReq.Header.Set("X-Internal-Token", a.Cfg.MLServiceToken)
	}

	resp, err := (&http.Client{Timeout: 8 * time.Second}).Do(mlReq)
	if err != nil {
		return fail(c, fiber.StatusServiceUnavailable, "Milestone 2 ML serving service unavailable: "+err.Error())
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return c.Status(resp.StatusCode).Send(respBody)
	}
	c.Set(fiber.HeaderContentType, "application/json")
	return c.Send(respBody)
}

func (a *App) mlAuthToken(c *fiber.Ctx) string {
	hdr := c.Get(fiber.HeaderAuthorization)
	if len(hdr) > 7 && strings.HasPrefix(hdr, "Bearer ") {
		return hdr[7:]
	}
	return "demo-token"
}
