package services

import (
	"fmt"
	"math"
	"time"
)

const (
	AcreToHectare          = 0.40468564224
	LitresPerMMPerHectare  = 10000.0
	LitresPerKilolitre     = 1000.0
	MJToMMEvaporation      = 0.408
	DefaultCalculationVers = "soil-water-balance/1.0"
)

func AcresToHectares(acres *float64) *float64 {
	if acres == nil {
		return nil
	}
	value := *acres * AcreToHectare
	return &value
}

func DepthMMToLitres(depthMM, areaHA *float64) *float64 {
	if depthMM == nil || areaHA == nil {
		return nil
	}
	value := *depthMM * *areaHA * LitresPerMMPerHectare
	return &value
}

func LitresToDepthMM(litres, areaHA *float64) *float64 {
	if litres == nil || areaHA == nil || *areaHA <= 0 {
		return nil
	}
	value := *litres / (*areaHA * LitresPerMMPerHectare)
	return &value
}

func LitresPerAcre(litres, areaAcres *float64) *float64 {
	if litres == nil || areaAcres == nil || *areaAcres <= 0 {
		return nil
	}
	value := *litres / *areaAcres
	return &value
}

func LitresToKilolitres(litres *float64) *float64 {
	if litres == nil {
		return nil
	}
	value := *litres / LitresPerKilolitre
	return &value
}

var stageGroups = map[string]string{
	"seedling":               "initial",
	"emergence":              "initial",
	"establishment":          "initial",
	"vegetative":             "development",
	"vegetative growth":      "development",
	"development":            "development",
	"flowering":              "mid",
	"flowering and fruiting": "mid",
	"fruiting":               "mid",
	"tillering":              "mid",
	"maturity":               "late",
	"late":                   "late",
	"ripening":               "late",
	"harvest":                "late",
}

// CropParameters holds the FAO-56 style reference parameters for one crop.
type CropParameters struct {
	Name          string
	KC            map[string]float64
	MaxRootDepthM float64
	PeakDailyMM   float64
	Source        string
	Notes         string
}

var cropParametersByName = map[string]CropParameters{
	"rice": {Name: "Rice", KC: map[string]float64{"initial": 1.05, "development": 1.20, "mid": 1.20, "late": 0.90},
		MaxRootDepthM: 0.5, PeakDailyMM: 6.0,
		Notes: "Rice is normally kept in a wet or saturated soil; deficit scheduling is not usual."},
	"wheat": {Name: "Wheat", KC: map[string]float64{"initial": 0.40, "development": 0.80, "mid": 1.15, "late": 0.35},
		MaxRootDepthM: 1.2, PeakDailyMM: 5.0},
	"maize": {Name: "Maize", KC: map[string]float64{"initial": 0.35, "development": 0.70, "mid": 1.20, "late": 0.60},
		MaxRootDepthM: 1.3, PeakDailyMM: 6.0},
	"cotton": {Name: "Cotton", KC: map[string]float64{"initial": 0.35, "development": 0.75, "mid": 1.15, "late": 0.70},
		MaxRootDepthM: 1.2, PeakDailyMM: 6.0},
	"sugarcane": {Name: "Sugarcane", KC: map[string]float64{"initial": 0.40, "development": 0.90, "mid": 1.20, "late": 0.70},
		MaxRootDepthM: 1.8, PeakDailyMM: 7.0},
	"tomato": {Name: "Tomato", KC: map[string]float64{"initial": 0.60, "development": 0.85, "mid": 1.15, "late": 0.80},
		MaxRootDepthM: 0.9, PeakDailyMM: 5.0},
	"ragi": {Name: "Ragi", KC: map[string]float64{"initial": 0.35, "development": 0.70, "mid": 1.05, "late": 0.50},
		MaxRootDepthM: 1.0, PeakDailyMM: 4.0,
		Notes: "Ragi (finger millet) is commonly grown under rainfed conditions."},
}

var defaultCropParameters = CropParameters{
	Name:          "Unspecified crop",
	KC:            map[string]float64{"initial": 0.40, "development": 0.80, "mid": 1.10, "late": 0.60},
	MaxRootDepthM: 1.0,
	PeakDailyMM:   5.0,
	Notes:         "No reviewed parameter set for this crop; a generic set is used and flagged.",
}

func CropParametersFor(cropType *string) (CropParameters, bool) {
	if cropType == nil {
		return defaultCropParameters, false
	}
	params, ok := cropParametersByName[normaliseKey(*cropType)]
	if !ok {
		return defaultCropParameters, false
	}
	return params, true
}

// SoilParameters holds volumetric water content constants (%).
type SoilParameters struct {
	Name              string
	FieldCapacity     float64
	WiltingPoint      float64
	MaxEffectiveDepth float64
	InfiltrationMMH   float64
	Source            string
	Notes             string
}

var soilParametersByName = map[string]SoilParameters{
	"sandy soil": {Name: "Sandy soil", FieldCapacity: 18.0, WiltingPoint: 6.0, MaxEffectiveDepth: 0.6,
		InfiltrationMMH: 25.0, Notes: "Low water holding, drains fast."},
	"red soil":   {Name: "Red soil", FieldCapacity: 30.0, WiltingPoint: 12.0, MaxEffectiveDepth: 1.0, InfiltrationMMH: 12.0},
	"loamy soil": {Name: "Loamy soil", FieldCapacity: 33.0, WiltingPoint: 13.0, MaxEffectiveDepth: 1.2, InfiltrationMMH: 10.0},
	"black soil": {Name: "Black soil", FieldCapacity: 39.0, WiltingPoint: 18.0, MaxEffectiveDepth: 1.2, InfiltrationMMH: 6.0,
		Notes: "Heavy clay; slow infiltration."},
	"clay soil": {Name: "Clay soil", FieldCapacity: 40.0, WiltingPoint: 17.0, MaxEffectiveDepth: 1.0, InfiltrationMMH: 5.0},
}

var defaultSoilParameters = SoilParameters{Name: "Unspecified soil", FieldCapacity: 32.0, WiltingPoint: 12.0,
	MaxEffectiveDepth: 1.0, InfiltrationMMH: 10.0}

func SoilParametersFor(soilType *string) (SoilParameters, bool) {
	if soilType == nil {
		return defaultSoilParameters, false
	}
	params, ok := soilParametersByName[normaliseKey(*soilType)]
	if !ok {
		return defaultSoilParameters, false
	}
	return params, true
}

func StageGroup(growthStage *string) string {
	if growthStage == nil {
		return "mid"
	}
	if group, ok := stageGroups[normaliseKey(*growthStage)]; ok {
		return group
	}
	return "mid"
}

func RootDepthM(crop CropParameters, growthStage *string) float64 {
	fractions := map[string]float64{"initial": 0.25, "development": 0.60, "mid": 0.90, "late": 1.00}
	return math.Max(0.15, crop.MaxRootDepthM*fractions[StageGroup(growthStage)])
}

func CropCoefficient(crop CropParameters, growthStage *string) float64 {
	return crop.KC[StageGroup(growthStage)]
}

// ExtraterrestrialRadiationMJ implements FAO-56 equation 21.
func ExtraterrestrialRadiationMJ(latDeg float64, day time.Time) float64 {
	phi := latDeg * math.Pi / 180.0
	doy := float64(day.YearDay())
	dr := 1 + 0.033*math.Cos(2*math.Pi*doy/365)
	delta := 0.409 * math.Sin(2*math.Pi*doy/365-1.39)
	argument := -math.Tan(phi) * math.Tan(delta)
	argument = math.Max(-1.0, math.Min(1.0, argument))
	omega := math.Acos(argument)
	gsc := 0.0820
	ra := (24 * 60 / math.Pi) * gsc * dr *
		(omega*math.Sin(phi)*math.Sin(delta) + math.Cos(phi)*math.Cos(delta)*math.Sin(omega))
	return math.Max(0.0, ra)
}

// HargreavesET0 implements the Hargreaves-Samani reference evapotranspiration.
func HargreavesET0(tMin, tMax, latDeg *float64, day time.Time) *float64 {
	if tMin == nil || tMax == nil || latDeg == nil {
		return nil
	}
	low, high := *tMin, *tMax
	if high < low {
		low, high = high, low
	}
	ra := ExtraterrestrialRadiationMJ(*latDeg, day)
	if ra <= 0 {
		return nil
	}
	tMean := (low + high) / 2.0
	dtr := high - low
	value := math.Max(0.0, 0.0023*ra*(tMean+17.8)*math.Sqrt(dtr))
	return &value
}

// PenmanMonteithET0 implements the FAO-56 Penman-Monteith reference evapotranspiration (Equation 6)
// using daily Tmin/Tmax, mean relative humidity (%), wind speed at 10m (converted to u2 via Eq. 47),
// elevation (m), and latitude (deg). Automatically falls back to Hargreaves-Samani if wind or humidity
// is unavailable, returning both ET0 (mm/day) and the exact calculation source string.
func PenmanMonteithET0(tMin, tMax, humidityPct, windSpeed10m, latDeg *float64, elevationM float64, day time.Time) (*float64, string) {
	if tMin == nil || tMax == nil || latDeg == nil {
		return nil, ""
	}
	low, high := *tMin, *tMax
	if high < low {
		low, high = high, low
	}
	if humidityPct == nil || windSpeed10m == nil {
		hg := HargreavesET0(&low, &high, latDeg, day)
		if hg == nil {
			return nil, ""
		}
		return hg, "hargreaves_fallback_missing_wind_humidity"
	}

	tMean := (low + high) / 2.0
	ra := ExtraterrestrialRadiationMJ(*latDeg, day)
	if ra <= 0 {
		return nil, ""
	}

	// Saturation & actual vapor pressure (kPa) - FAO-56 Eq. 11, 12, 19
	e0 := func(t float64) float64 { return 0.6108 * math.Exp((17.27*t)/(t+237.3)) }
	es := 0.5 * (e0(high) + e0(low))
	rh := math.Max(5.0, math.Min(100.0, *humidityPct))
	ea := es * (rh / 100.0)

	// Slope of vapor pressure curve Delta (kPa/C) - Eq. 13
	delta := (4098.0 * e0(tMean)) / math.Pow(tMean+237.3, 2)

	// Atmospheric pressure (kPa) & psychrometric constant gamma - Eq. 7, 8
	p := 101.3 * math.Pow((293.0-0.0065*elevationM)/293.0, 5.26)
	gamma := 0.000665 * p

	// Wind speed conversion from 10m weather station height to 2m standard - Eq. 47
	u10 := math.Max(0.2, *windSpeed10m)
	u2 := u10 * 4.87 / math.Log(67.8*10.0-5.42)
	u2 = math.Max(0.5, u2)

	// Solar radiation via Hargreaves radiation estimate & net radiation - Eq. 50, 37, 38, 39
	dtr := math.Max(0.2, high-low)
	rs := math.Min(ra, 0.16*math.Sqrt(dtr)*ra)
	rso := (0.75 + 2e-5*elevationM) * ra
	if rso <= 0 {
		rso = ra * 0.75
	}
	rns := 0.77 * rs
	tMaxK4 := math.Pow(high+273.16, 4)
	tMinK4 := math.Pow(low+273.16, 4)
	sigma := 4.903e-9 // Stefan-Boltzmann MJ K^-4 m^-2 day^-1
	rnl := sigma * ((tMaxK4 + tMinK4) / 2.0) * (0.34 - 0.14*math.Sqrt(math.Max(0.0, ea))) * (1.35*math.Min(1.0, rs/rso) - 0.35)
	rn := rns - rnl
	g := 0.0 // Daily soil heat flux ~ 0

	numerator := 0.408*delta*(rn-g) + gamma*(900.0/(tMean+273.0))*u2*(es-ea)
	denominator := delta + gamma*(1.0+0.34*u2)
	if denominator <= 0 {
		return HargreavesET0(&low, &high, latDeg, day), "hargreaves_fallback"
	}
	et0 := math.Max(0.0, numerator/denominator)
	return &et0, "fao56_penman_monteith"
}

// SCSEffectiveRainfall implements the USDA-SCS single-event approximation.
func SCSEffectiveRainfall(rainfallMM float64) float64 {
	if rainfallMM <= 0 {
		return 0.0
	}
	if rainfallMM > 250 {
		return 125.0
	}
	return math.Max(0.0, rainfallMM*(125.0-0.2*rainfallMM)/125.0)
}

// EffectiveRainfallMM sums SCS effective rainfall; nil means "not observed".
func EffectiveRainfallMM(events []*float64) *float64 {
	total := 0.0
	observed := false
	for _, value := range events {
		if value == nil {
			continue
		}
		observed = true
		total += SCSEffectiveRainfall(*value)
	}
	if !observed {
		return nil
	}
	return &total
}

// WaterBalanceResult mirrors WaterBalanceResult.to_dict().
type WaterBalanceResult struct {
	CurrentMoisture       *float64 `json:"current_moisture"`
	FieldCapacity         *float64 `json:"field_capacity"`
	WiltingPoint          *float64 `json:"wilting_point"`
	RootDepthMM           *float64 `json:"root_depth_mm"`
	RootDepthM            *float64 `json:"root_depth_m"`
	KC                    *float64 `json:"kc"`
	ET0MM                 *float64 `json:"et0_mm"`
	ET0Source             *string  `json:"et0_source"`
	CropWaterUseMM        *float64 `json:"crop_water_use_mm"`
	DepletionMM           *float64 `json:"depletion_mm"`
	EffectiveRainfallMM   *float64 `json:"effective_rainfall_mm"`
	NetRequirementMM      *float64 `json:"net_requirement_mm"`
	GrossRequirementMM    *float64 `json:"gross_requirement_mm"`
	ApplicationEfficiency *float64 `json:"application_efficiency"`
	AreaHA                *float64 `json:"area_ha"`
	NetVolumeLitres       *float64 `json:"net_volume_litres"`
	GrossVolumeLitres     *float64 `json:"gross_volume_litres"`
	Assumptions           []string `json:"assumptions"`
	MissingInputs         []string `json:"missing_inputs"`
	Confidence            string   `json:"confidence"`
	CalculationVersion    string   `json:"calculation_version"`
}

// WaterBalanceInput groups compute_water_balance() arguments.
type WaterBalanceInput struct {
	CurrentMoisture       *float64
	CropType              *string
	SoilType              *string
	GrowthStage           *string
	AreaAcres             *float64
	ET0MM                 *float64
	ET0Source             *string
	RainfallEvents        []*float64
	RainfallProvided      bool
	HorizonDays           float64
	ApplicationEfficiency *float64
	TargetMoisture        *float64
}

// ComputeWaterBalance mirrors compute_water_balance().
func ComputeWaterBalance(in WaterBalanceInput) WaterBalanceResult {
	crop, cropKnown := CropParametersFor(in.CropType)
	soil, soilKnown := SoilParametersFor(in.SoilType)
	horizon := in.HorizonDays
	if horizon == 0 {
		horizon = 1.0
	}

	result := WaterBalanceResult{
		Assumptions:        []string{},
		MissingInputs:      []string{},
		Confidence:         "low",
		CalculationVersion: DefaultCalculationVers,
	}
	result.Assumptions = append(result.Assumptions, fmtSoilAssumption(soil))
	if !cropKnown {
		result.Assumptions = append(result.Assumptions,
			"No reviewed crop parameter set for this crop; a generic parameter set is used.")
	}
	if !soilKnown {
		result.Assumptions = append(result.Assumptions,
			"No reviewed soil parameter set for this soil; a generic parameter set is used.")
	}

	fieldCapacity := soil.FieldCapacity
	wiltingPoint := soil.WiltingPoint
	result.FieldCapacity = &fieldCapacity
	result.WiltingPoint = &wiltingPoint
	result.AreaHA = AcresToHectares(in.AreaAcres)

	kc := CropCoefficient(crop, in.GrowthStage)
	result.KC = &kc
	rootM := RootDepthM(crop, in.GrowthStage)
	rootMRounded := PyRound(rootM, 3)
	rootMM := rootM * 1000.0
	result.RootDepthM = &rootMRounded
	result.RootDepthMM = &rootMM

	if in.ET0MM != nil {
		et0 := PyRound(*in.ET0MM, 3)
		result.ET0MM = &et0
		source := "measured"
		if in.ET0Source != nil {
			source = *in.ET0Source
		}
		result.ET0Source = &source
		use := PyRound(kc**in.ET0MM*horizon, 2)
		result.CropWaterUseMM = &use
	} else {
		result.MissingInputs = append(result.MissingInputs, "reference_evapotranspiration")
		result.Assumptions = append(result.Assumptions,
			"No reference evapotranspiration is available, so crop water use is excluded "+
				"from the balance and the estimate reflects the depletion only.")
	}

	if !in.RainfallProvided {
		result.MissingInputs = append(result.MissingInputs, "rainfall_observations")
		result.Assumptions = append(result.Assumptions,
			"No rainfall observations are available for the window, so no rainfall credit is applied.")
	} else {
		effective := EffectiveRainfallMM(in.RainfallEvents)
		if effective == nil {
			result.MissingInputs = append(result.MissingInputs, "rainfall_observations")
			result.Assumptions = append(result.Assumptions,
				"Rainfall records exist but none carry a measured amount, so no rainfall credit is applied.")
		} else {
			value := PyRound(*effective, 2)
			result.EffectiveRainfallMM = &value
		}
	}

	if in.CurrentMoisture == nil {
		result.MissingInputs = append(result.MissingInputs, "current_soil_moisture")
		result.Confidence = "low"
		return result
	}
	result.CurrentMoisture = in.CurrentMoisture

	target := in.TargetMoisture
	isRicePaddy := normaliseKey(crop.Name) == "rice"
	var requirement float64
	if isRicePaddy {
		// Rice paddy saturated/standing-water balance: maintains saturated profile + daily percolation
		percolationDailyMM := 5.0
		switch normaliseKey(soil.Name) {
		case "black soil", "clay soil":
			percolationDailyMM = 2.5
		case "sandy soil":
			percolationDailyMM = 10.0
		}
		percolationMM := percolationDailyMM * horizon
		targetSat := soil.FieldCapacity + 5.0
		if target != nil {
			targetSat = *target
		}
		depletion := math.Max(0.0, (targetSat-*in.CurrentMoisture)/100.0*rootMM)
		depletionRounded := PyRound(depletion, 2)
		result.DepletionMM = &depletionRounded

		requirement = depletion + percolationMM
		if result.CropWaterUseMM != nil {
			requirement += *result.CropWaterUseMM
		}
		if result.EffectiveRainfallMM != nil {
			bundOverflowCapMM := 75.0
			creditedRain := math.Min(bundOverflowCapMM, *result.EffectiveRainfallMM)
			requirement -= creditedRain
		}
		result.CalculationVersion = "fao56-pm+paddy/2.0"
		result.Assumptions = append(result.Assumptions,
			fmt.Sprintf("Rice paddy saturated/percolation water balance active (percolation %.1f mm/day, bund cap 75 mm).", percolationDailyMM))
	} else {
		if target == nil {
			capacity := soil.FieldCapacity
			target = &capacity
			result.Assumptions = append(result.Assumptions,
				"Target is the soil field capacity, i.e. the wettest moisture the soil holds "+
					"against gravity.")
		}
		depletion := math.Max(0.0, (*target-*in.CurrentMoisture)/100.0*rootMM)
		depletionRounded := PyRound(depletion, 2)
		result.DepletionMM = &depletionRounded

		requirement = depletion
		if result.CropWaterUseMM != nil {
			requirement += *result.CropWaterUseMM
		}
		if result.EffectiveRainfallMM != nil {
			requirement -= *result.EffectiveRainfallMM
		}
	}
	requirement = math.Max(0.0, requirement)
	net := PyRound(requirement, 2)
	result.NetRequirementMM = &net

	if in.ApplicationEfficiency != nil && *in.ApplicationEfficiency > 0 && *in.ApplicationEfficiency <= 1 {
		efficiency := *in.ApplicationEfficiency
		result.ApplicationEfficiency = &efficiency
		gross := PyRound(requirement/efficiency, 2)
		result.GrossRequirementMM = &gross
		result.Assumptions = append(result.Assumptions,
			fmtEfficiencyAssumption(efficiency))
	} else {
		result.GrossRequirementMM = result.NetRequirementMM
		result.Assumptions = append(result.Assumptions,
			"No application efficiency is recorded for this field, so the gross requirement "+
				"equals the net requirement and the applied volume may need to be higher in practice.")
	}

	result.NetVolumeLitres = DepthMMToLitres(result.NetRequirementMM, result.AreaHA)
	result.GrossVolumeLitres = DepthMMToLitres(result.GrossRequirementMM, result.AreaHA)

	sanityFailed := false
	if result.GrossRequirementMM != nil && *result.GrossRequirementMM > 100 {
		result.Assumptions = append(result.Assumptions,
			"The computed refill depth is larger than 100 mm. Verify the sensor calibration "+
				"and the root depth assumption before applying this volume.")
		sanityFailed = true
	}
	if result.WiltingPoint != nil && *in.CurrentMoisture < *result.WiltingPoint {
		result.Assumptions = append(result.Assumptions,
			"The moisture reading is below the wilting point for this soil, which usually "+
				"points to a sensor problem rather than a real reading.")
		sanityFailed = true
	}

	complete := result.CropWaterUseMM != nil && result.EffectiveRainfallMM != nil && cropKnown && soilKnown
	switch {
	case sanityFailed:
		result.Confidence = "low"
	case complete:
		result.Confidence = "medium"
	default:
		result.Confidence = "low"
	}
	return result
}

// DurationMinutesForVolume mirrors duration_minutes_for_volume().
func DurationMinutesForVolume(volumeLitres, applicationRate *float64) *float64 {
	if volumeLitres == nil || applicationRate == nil || *applicationRate <= 0 {
		return nil
	}
	value := PyRound(*volumeLitres / *applicationRate * 60.0, 1)
	return &value
}

func fmtSoilAssumption(soil SoilParameters) string {
	return fmt.Sprintf("Soil moisture readings are treated as volumetric water content (%%): "+
		"field capacity %.1f%%, wilting point %.1f%% for %s.", soil.FieldCapacity,
		soil.WiltingPoint, normaliseKey(soil.Name))
}

func fmtEfficiencyAssumption(efficiency float64) string {
	return fmt.Sprintf("Application efficiency of %.0f%% (supplied by the farmer) "+
		"converts the net requirement into the gross depth to apply.", efficiency*100)
}
