package services

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"verdant/api/internal/models"
	"verdant/api/internal/pyfmt"
)

// CurrentWeatherResult represents a current weather observation or cached fallback.
type CurrentWeatherResult struct {
	FieldID             int      `json:"field_id"`
	Available           bool     `json:"available"`
	Source              string   `json:"source"`
	ObservationType     string   `json:"observation_type"` // "observation" | "cached_observation" | "unavailable"
	Reason              string   `json:"reason"`
	Message             string   `json:"message,omitempty"`
	Temperature         *float64 `json:"temperature,omitempty"`
	TempMinC            *float64 `json:"temp_min_c,omitempty"`
	TempMaxC            *float64 `json:"temp_max_c,omitempty"`
	FeelsLike           *float64 `json:"feels_like,omitempty"`
	Conditions          *string  `json:"conditions,omitempty"`
	Humidity            *float64 `json:"humidity,omitempty"`
	PressureHPa         *float64 `json:"pressure_hpa,omitempty"`
	RainfallProbability float64  `json:"rainfall_probability"`
	Rainfall            float64  `json:"rainfall"`
	WindSpeed           *float64 `json:"wind_speed,omitempty"`
	WindDirection       *float64 `json:"wind_direction,omitempty"`
	SolarRadiationWM2   *float64 `json:"solar_radiation_wm2,omitempty"`
	CloudCoverPct       *float64 `json:"cloud_cover_pct,omitempty"`
	ET0MM               *float64 `json:"et0_mm,omitempty"`
	RecordedAt          *string  `json:"recorded_at,omitempty"`
	AgeMinutes          *float64 `json:"age_minutes,omitempty"`
	Cached              bool     `json:"cached"`
	Latitude            *float64 `json:"latitude,omitempty"`
	Longitude           *float64 `json:"longitude,omitempty"`
	ProviderError       string   `json:"-"`
}

// ForecastDay represents a daily weather forecast summary.
type ForecastDay struct {
	Date                string   `json:"date"`
	Temperature         float64  `json:"temperature"`
	MinTemperature      float64  `json:"min_temperature"`
	MaxTemperature      float64  `json:"max_temperature"`
	Conditions          string   `json:"conditions"`
	Humidity            float64  `json:"humidity"`
	RainfallProbability float64  `json:"rainfall_probability"`
	ExpectedRainfallMM  float64  `json:"expected_rainfall_mm"`
	WindSpeed           float64  `json:"wind_speed"`
	WindDirection       *float64 `json:"wind_direction,omitempty"`
	SolarRadiationWM2   *float64 `json:"solar_radiation_wm2,omitempty"`
	CloudCoverPct       *float64 `json:"cloud_cover_pct,omitempty"`
	ET0MM               *float64 `json:"et0_mm,omitempty"`
}

// ForecastSlot represents an individual 3-hour forecast interval.
type ForecastSlot struct {
	Timestamp           string   `json:"timestamp"`
	Date                string   `json:"date"`
	HourLabel           string   `json:"hour_label"`
	Temperature         float64  `json:"temperature"`
	Humidity            float64  `json:"humidity"`
	Conditions          string   `json:"conditions"`
	RainfallProbability float64  `json:"rainfall_probability"`
	ExpectedRainfallMM  float64  `json:"expected_rainfall_mm"`
	RainfallMM3h        float64  `json:"rainfall_mm_3h"`
	WindSpeed           float64  `json:"wind_speed"`
	WindDirection       *float64 `json:"wind_direction,omitempty"`
	SolarRadiationWM2   *float64 `json:"solar_radiation_wm2,omitempty"`
	CloudCoverPct       *float64 `json:"cloud_cover_pct,omitempty"`
}

// ForecastWeatherResult holds daily and 3-hourly forecast slots.
type ForecastWeatherResult struct {
	FieldID           int            `json:"field_id"`
	Available         bool           `json:"available"`
	Source            string         `json:"source"`
	ObservationType   string         `json:"observation_type"` // "forecast" | "cached_forecast" | "unavailable"
	Reason            string         `json:"reason"`
	Message           string         `json:"message,omitempty"`
	RetrievedAt       *string        `json:"retrieved_at,omitempty"`
	TimezoneOffsetSec int            `json:"timezone_offset_sec"`
	Cached            bool           `json:"cached"`
	Forecast          []ForecastDay  `json:"forecast"`
	Hourly            []ForecastSlot `json:"hourly"`
	Next24hRainMM     float64        `json:"next_24h_rain_mm"`
	Next24hMaxRainPop float64        `json:"next_24h_max_rain_prob"`
	Next72hRainMM     float64        `json:"next_72h_rain_mm"`
	ProviderError     string         `json:"-"`
}

// WeatherProvider abstracts external weather APIs so providers can be swapped cleanly.
type WeatherProvider interface {
	Name() string
	FetchCurrent(ctx context.Context, lat, lon float64) (map[string]any, error)
	FetchForecast(ctx context.Context, lat, lon float64) (map[string]any, error)
}

type OpenWeatherMapProvider struct {
	BaseURL string
	APIKey  string
	Client  *http.Client
}

func NewOpenWeatherMapProvider(baseURL, apiKey string) *OpenWeatherMapProvider {
	return &OpenWeatherMapProvider{
		BaseURL: baseURL,
		APIKey:  apiKey,
		Client:  &http.Client{Timeout: 4 * time.Second},
	}
}

func (p *OpenWeatherMapProvider) Name() string { return "openweathermap" }

func (p *OpenWeatherMapProvider) FetchCurrent(ctx context.Context, lat, lon float64) (map[string]any, error) {
	return p.get(ctx, "/weather", lat, lon)
}

func (p *OpenWeatherMapProvider) FetchForecast(ctx context.Context, lat, lon float64) (map[string]any, error) {
	return p.get(ctx, "/forecast", lat, lon)
}

func (p *OpenWeatherMapProvider) get(ctx context.Context, path string, lat, lon float64) (map[string]any, error) {
	if p.APIKey == "" {
		return nil, fmt.Errorf("weather provider api key not configured")
	}
	u, err := url.Parse(p.BaseURL + path)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("lat", strconv.FormatFloat(lat, 'f', 4, 64))
	q.Set("lon", strconv.FormatFloat(lon, 'f', 4, 64))
	q.Set("appid", p.APIKey)
	q.Set("units", "metric")
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := p.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("weather request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, fmt.Errorf("weather provider rate limit (429)")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("weather provider returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var parsed map[string]any
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("invalid weather JSON: %w", err)
	}
	return parsed, nil
}

type cachedCurrentEntry struct {
	result    CurrentWeatherResult
	fetchedAt time.Time
}

type cachedForecastEntry struct {
	result    ForecastWeatherResult
	fetchedAt time.Time
}

// WeatherService provides cached, coordinate-validated weather intelligence.
type WeatherService struct {
	Provider          WeatherProvider
	SecondaryProvider WeatherProvider
	Pool              *pgxpool.Pool
	CurrentTTL        time.Duration
	ForecastTTL       time.Duration
	OpenMeteoBaseURL  string
	FallbackClient    *http.Client

	mu            sync.RWMutex
	currentCache  map[string]cachedCurrentEntry
	forecastCache map[string]cachedForecastEntry
	cooldownUntil map[string]time.Time
}

func NewWeatherService(provider WeatherProvider, pool *pgxpool.Pool) *WeatherService {
	return &WeatherService{
		Provider:         provider,
		Pool:             pool,
		CurrentTTL:       15 * time.Minute,
		ForecastTTL:      30 * time.Minute,
		OpenMeteoBaseURL: "https://api.open-meteo.com/v1/forecast",
		FallbackClient:   &http.Client{Timeout: 8 * time.Second},
		currentCache:     make(map[string]cachedCurrentEntry),
		forecastCache:    make(map[string]cachedForecastEntry),
		cooldownUntil:    make(map[string]time.Time),
	}
}

func (s *WeatherService) inCooldown(providerName string, now time.Time) bool {
	s.mu.RLock()
	until, ok := s.cooldownUntil[providerName]
	s.mu.RUnlock()
	return ok && now.Before(until)
}

func (s *WeatherService) markRateLimitCooldown(providerName string, err error, now time.Time) {
	if err != nil && (strings.Contains(err.Error(), "429") || strings.Contains(strings.ToLower(err.Error()), "rate limit")) {
		s.mu.Lock()
		if s.cooldownUntil == nil {
			s.cooldownUntil = make(map[string]time.Time)
		}
		s.cooldownUntil[providerName] = now.Add(5 * time.Minute)
		s.mu.Unlock()
	}
}

func (s *WeatherService) openMeteoEnabled() bool {
	if s.OpenMeteoBaseURL == "" || s.OpenMeteoBaseURL == "-" {
		return false
	}
	if s.Provider == nil {
		return true
	}
	// Keep mock unit-test providers deterministic unless they explicitly enable OpenMeteoBaseURL in tests
	return s.Provider.Name() == "openweathermap"
}

func coordCacheKey(lat, lon float64) string {
	return fmt.Sprintf("%.3f,%.3f", lat, lon)
}

func (s *WeatherService) GetCurrent(ctx context.Context, field models.Field, forceRefresh bool) CurrentWeatherResult {
	if field.Latitude == nil || field.Longitude == nil {
		return CurrentWeatherResult{
			FieldID:         field.ID,
			Available:       false,
			Source:          "unavailable",
			ObservationType: "unavailable",
			Reason:          "no_location",
			Message:         "Field coordinates are not configured. Add latitude and longitude to retrieve field-specific weather.",
		}
	}

	lat, lon := *field.Latitude, *field.Longitude
	key := coordCacheKey(lat, lon)
	now := time.Now().UTC()

	if !forceRefresh {
		s.mu.RLock()
		entry, ok := s.currentCache[key]
		s.mu.RUnlock()
		if ok && now.Sub(entry.fetchedAt) < s.CurrentTTL {
			res := entry.result
			res.FieldID = field.ID
			res.Cached = true
			res.Reason = "cached_memory"
			ageMin := pyfmt.Round(now.Sub(entry.fetchedAt).Minutes(), 1)
			res.AgeMinutes = &ageMin
			return res
		}
	}

	t0 := time.Now()
	var data map[string]any
	var err error
	if s.Provider != nil && !s.inCooldown(s.Provider.Name(), now) {
		data, err = s.Provider.FetchCurrent(ctx, lat, lon)
		s.markRateLimitCooldown(s.Provider.Name(), err, now)
	} else if err == nil {
		err = fmt.Errorf("primary weather provider not configured")
	}
	if err == nil && data != nil {
		if parsed, ok := parseCurrentOWM(field.ID, lat, lon, s.Provider.Name(), data, now); ok {
			log.Printf("weather current live field=%d coords=%.3f,%.3f dur=%dms",
				field.ID, lat, lon, time.Since(t0).Milliseconds())
			s.persistCurrentWeather(ctx, field.ID, parsed, now)
			s.PersistObservationAndSnapshots(ctx, field.ID, &parsed, nil, now)
			s.mu.Lock()
			s.currentCache[key] = cachedCurrentEntry{result: parsed, fetchedAt: now}
			s.mu.Unlock()
			return parsed
		}
		err = fmt.Errorf("weather payload missing required fields")
	}

	if s.SecondaryProvider != nil && !s.inCooldown(s.SecondaryProvider.Name(), now) {
		if tData, tErr := s.SecondaryProvider.FetchCurrent(ctx, lat, lon); tErr == nil && tData != nil {
			if parsed, ok := ParseTomorrowIOCurrent(field.ID, lat, lon, tData, now); ok {
				s.persistCurrentWeather(ctx, field.ID, parsed, now)
				s.PersistObservationAndSnapshots(ctx, field.ID, &parsed, nil, now)
				s.mu.Lock()
				s.currentCache[key] = cachedCurrentEntry{result: parsed, fetchedAt: now}
				s.mu.Unlock()
				return parsed
			}
		} else {
			s.markRateLimitCooldown(s.SecondaryProvider.Name(), tErr, now)
		}
	}

	if s.openMeteoEnabled() {
		if omCur, omErr := s.fetchOpenMeteoCurrent(ctx, field.ID, lat, lon, now); omErr == nil {
			log.Printf("weather current open-meteo fallback field=%d coords=%.3f,%.3f dur=%dms",
				field.ID, lat, lon, time.Since(t0).Milliseconds())
			s.persistCurrentWeather(ctx, field.ID, omCur, now)
			s.PersistObservationAndSnapshots(ctx, field.ID, &omCur, nil, now)
			s.mu.Lock()
			s.currentCache[key] = cachedCurrentEntry{result: omCur, fetchedAt: now}
			s.mu.Unlock()
			return omCur
		}
	}

	errMsg := ""
	if err != nil {
		errMsg = err.Error()
		log.Printf("weather current fallback field=%d err=%v", field.ID, err)
	}

	// Fallback 1: stale in-memory cache (up to 6h)
	s.mu.RLock()
	entry, ok := s.currentCache[key]
	s.mu.RUnlock()
	if ok && now.Sub(entry.fetchedAt) < 6*time.Hour {
		res := entry.result
		res.FieldID = field.ID
		res.Cached = true
		res.ObservationType = "cached_observation"
		res.Reason = "cached_after_provider_error"
		ageMin := pyfmt.Round(now.Sub(entry.fetchedAt).Minutes(), 1)
		res.AgeMinutes = &ageMin
		res.ProviderError = errMsg
		return res
	}

	// Fallback 2: PostgreSQL cached weather_records (within 24h)
	if s.Pool != nil {
		cutoff := now.Add(-24 * time.Hour)
		var cached models.WeatherRow
		dbErr := s.Pool.QueryRow(ctx,
			`SELECT temperature, humidity, wind_speed, rainfall_probability, rainfall, provider, recorded_at
			 FROM weather_records WHERE field_id = $1 AND recorded_at >= $2
			 ORDER BY recorded_at DESC LIMIT 1`, field.ID, cutoff).
			Scan(&cached.Temperature, &cached.Humidity, &cached.WindSpeed,
				&cached.RainfallProbability, &cached.Rainfall, &cached.Provider, &cached.RecordedAt)
		if dbErr == nil {
			rainProb := 0.0
			if cached.RainfallProbability != nil {
				rainProb = *cached.RainfallProbability
			}
			rainfall := 0.0
			if cached.Rainfall != nil {
				rainfall = *cached.Rainfall
			}
			iso := pyfmt.Iso(cached.RecordedAt)
			ageMin := pyfmt.Round(now.Sub(cached.RecordedAt.UTC()).Minutes(), 1)
			return CurrentWeatherResult{
				FieldID:             field.ID,
				Available:           true,
				Source:              cached.Provider,
				ObservationType:     "cached_observation",
				Reason:              "cached_db",
				Message:             "Live weather provider unavailable; showing most recent stored observation.",
				Temperature:         cached.Temperature,
				Humidity:            cached.Humidity,
				RainfallProbability: rainProb,
				Rainfall:            rainfall,
				WindSpeed:           cached.WindSpeed,
				RecordedAt:          &iso,
				AgeMinutes:          &ageMin,
				Cached:              true,
				Latitude:            &lat,
				Longitude:           &lon,
				ProviderError:       errMsg,
			}
		}
	}

	return CurrentWeatherResult{
		FieldID:         field.ID,
		Available:       false,
		Source:          "unavailable",
		ObservationType: "unavailable",
		Reason:          "provider_unavailable",
		Message:         "Live weather is unavailable and no recent cached reading exists.",
		Latitude:        &lat,
		Longitude:       &lon,
		ProviderError:   errMsg,
	}
}

func (s *WeatherService) GetForecast(ctx context.Context, field models.Field, forceRefresh bool) ForecastWeatherResult {
	if field.Latitude == nil || field.Longitude == nil {
		return ForecastWeatherResult{
			FieldID:         field.ID,
			Available:       false,
			Source:          "unavailable",
			ObservationType: "unavailable",
			Reason:          "no_location",
			Message:         "Field coordinates are not configured. Add latitude and longitude to retrieve a weather forecast.",
			Forecast:        []ForecastDay{},
			Hourly:          []ForecastSlot{},
		}
	}

	lat, lon := *field.Latitude, *field.Longitude
	key := coordCacheKey(lat, lon)
	now := time.Now().UTC()

	if !forceRefresh {
		s.mu.RLock()
		entry, ok := s.forecastCache[key]
		s.mu.RUnlock()
		if ok && now.Sub(entry.fetchedAt) < s.ForecastTTL {
			res := entry.result
			res.FieldID = field.ID
			res.Cached = true
			res.Reason = "cached_memory"
			return res
		}
	}

	t0 := time.Now()
	var data map[string]any
	var err error
	if s.Provider != nil && !s.inCooldown(s.Provider.Name(), now) {
		data, err = s.Provider.FetchForecast(ctx, lat, lon)
		s.markRateLimitCooldown(s.Provider.Name(), err, now)
	} else {
		err = fmt.Errorf("primary forecast provider not configured")
	}
	if err == nil && data != nil {
		if parsed, ok := parseForecastOWM(field, s.Provider.Name(), data, now); ok {
			// Extend 5-day OpenWeatherMap response up to 7 days with Open-Meteo when available.
			if len(parsed.Forecast) < 7 && s.openMeteoEnabled() {
				if omFc, omErr := s.fetchOpenMeteoForecast(ctx, field, now); omErr == nil && len(omFc.Forecast) > 0 {
					parsed = mergeForecastDays(parsed, omFc)
				}
			}
			log.Printf("weather forecast live field=%d coords=%.3f,%.3f days=%d slots=%d source=%s dur=%dms",
				field.ID, lat, lon, len(parsed.Forecast), len(parsed.Hourly), parsed.Source, time.Since(t0).Milliseconds())
			s.PersistObservationAndSnapshots(ctx, field.ID, nil, &parsed, now)
			s.mu.Lock()
			s.forecastCache[key] = cachedForecastEntry{result: parsed, fetchedAt: now}
			s.mu.Unlock()
			return parsed
		}
		err = fmt.Errorf("forecast payload invalid or empty")
	}

	if s.SecondaryProvider != nil && !s.inCooldown(s.SecondaryProvider.Name(), now) {
		if tData, tErr := s.SecondaryProvider.FetchForecast(ctx, lat, lon); tErr == nil && tData != nil {
			if parsed, ok := ParseTomorrowIOForecast(field, tData, now); ok {
				s.PersistObservationAndSnapshots(ctx, field.ID, nil, &parsed, now)
				s.mu.Lock()
				s.forecastCache[key] = cachedForecastEntry{result: parsed, fetchedAt: now}
				s.mu.Unlock()
				return parsed
			}
		} else {
			s.markRateLimitCooldown(s.SecondaryProvider.Name(), tErr, now)
		}
	}

	if s.openMeteoEnabled() {
		if omFc, omErr := s.fetchOpenMeteoForecast(ctx, field, now); omErr == nil {
			log.Printf("weather forecast open-meteo field=%d coords=%.3f,%.3f days=%d slots=%d dur=%dms",
				field.ID, lat, lon, len(omFc.Forecast), len(omFc.Hourly), time.Since(t0).Milliseconds())
			s.PersistObservationAndSnapshots(ctx, field.ID, nil, &omFc, now)
			s.mu.Lock()
			s.forecastCache[key] = cachedForecastEntry{result: omFc, fetchedAt: now}
			s.mu.Unlock()
			return omFc
		}
	}

	errMsg := ""
	if err != nil {
		errMsg = err.Error()
		log.Printf("weather forecast fallback field=%d err=%v", field.ID, err)
	}

	s.mu.RLock()
	entry, ok := s.forecastCache[key]
	s.mu.RUnlock()
	if ok && now.Sub(entry.fetchedAt) < 12*time.Hour {
		res := entry.result
		res.FieldID = field.ID
		res.Cached = true
		res.ObservationType = "cached_forecast"
		res.Reason = "cached_after_provider_error"
		res.Message = "Live forecast refresh failed; showing cached forecast with retrieval timestamp."
		res.ProviderError = errMsg
		return res
	}

	return ForecastWeatherResult{
		FieldID:         field.ID,
		Available:       false,
		Source:          "unavailable",
		ObservationType: "unavailable",
		Reason:          "provider_unavailable",
		Message:         "Live weather forecast is unavailable. Recommendations proceed without fresh forecast data.",
		Forecast:        []ForecastDay{},
		Hourly:          []ForecastSlot{},
		ProviderError:   errMsg,
	}
}

func parseCurrentOWM(fieldID int, lat, lon float64, provider string, data map[string]any, now time.Time) (CurrentWeatherResult, bool) {
	mainMap, ok := data["main"].(map[string]any)
	if !ok {
		return CurrentWeatherResult{}, false
	}
	weatherList, _ := data["weather"].([]any)
	wind, _ := data["wind"].(map[string]any)
	rain, _ := data["rain"].(map[string]any)

	temp := PyRound(toAnyFloat(mainMap["temp"]), 1)
	humidity := PyRound(toAnyFloat(mainMap["humidity"]), 1)
	feelsLike := PyRound(toAnyFloat(mainMap["feels_like"]), 1)
	pressure := PyRound(toAnyFloat(mainMap["pressure"]), 0)
	rainfall := PyRound(toAnyFloat(rain["1h"]), 1)
	rainProb := PyRound(toAnyFloat(data["pop"])*100.0, 1)
	windSpeed := PyRound(toAnyFloat(wind["speed"]), 1)
	cond := classifyWeatherCode(firstWeatherCode(weatherList))
	iso := pyfmt.Iso(now)
	zero := 0.0

	return CurrentWeatherResult{
		FieldID:             fieldID,
		Available:           true,
		Source:              provider,
		ObservationType:     "observation",
		Reason:              "live",
		Temperature:         &temp,
		FeelsLike:           &feelsLike,
		Conditions:          &cond,
		Humidity:            &humidity,
		PressureHPa:         &pressure,
		RainfallProbability: rainProb,
		Rainfall:            rainfall,
		WindSpeed:           &windSpeed,
		RecordedAt:          &iso,
		AgeMinutes:          &zero,
		Cached:              false,
		Latitude:            &lat,
		Longitude:           &lon,
	}, true
}

func parseForecastOWM(field models.Field, provider string, data map[string]any, now time.Time) (ForecastWeatherResult, bool) {
	list, ok := data["list"].([]any)
	if !ok || len(list) == 0 {
		return ForecastWeatherResult{}, false
	}

	tzOffset := 0
	if city, ok := data["city"].(map[string]any); ok {
		tzOffset = int(toAnyFloat(city["timezone"]))
	}
	loc := time.FixedZone("field_local", tzOffset)

	hourly := make([]ForecastSlot, 0, len(list))
	type dayAgg struct {
		date      string
		minT      float64
		maxT      float64
		tempSum   float64
		humSum    float64
		windSum   float64
		rainSum   float64
		maxPop    float64
		count     int
		cond      string
		condPrio  int
	}
	dayOrder := []string{}
	days := map[string]*dayAgg{}

	next24hRain := 0.0
	next24hMaxPop := 0.0
	next72hRain := 0.0

	for _, raw := range list {
		entry, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		dt := int64(toAnyFloat(entry["dt"]))
		tsUTC := time.Unix(dt, 0).UTC()
		tsLocal := tsUTC.In(loc)
		dateStr := tsLocal.Format("2006-01-02")

		mainMap, _ := entry["main"].(map[string]any)
		weatherList, _ := entry["weather"].([]any)
		wind, _ := entry["wind"].(map[string]any)
		rainMap, _ := entry["rain"].(map[string]any)

		temp := PyRound(toAnyFloat(mainMap["temp"]), 1)
		tempMin := PyRound(toAnyFloat(mainMap["temp_min"]), 1)
		tempMax := PyRound(toAnyFloat(mainMap["temp_max"]), 1)
		hum := PyRound(toAnyFloat(mainMap["humidity"]), 1)
		ws := PyRound(toAnyFloat(wind["speed"]), 1)
		pop := PyRound(toAnyFloat(entry["pop"])*100.0, 1)
		rain3h := PyRound(toAnyFloat(rainMap["3h"]), 2)
		code := firstWeatherCode(weatherList)
		cond := classifyWeatherCode(code)

		hoursAhead := tsUTC.Sub(now).Hours()
		if hoursAhead >= -3 && hoursAhead <= 24 {
			next24hRain += rain3h
			if pop > next24hMaxPop {
				next24hMaxPop = pop
			}
		}
		if hoursAhead >= -3 && hoursAhead <= 72 {
			next72hRain += rain3h
		}

		if len(hourly) < 16 {
			hourly = append(hourly, ForecastSlot{
				Timestamp:           pyfmt.Iso(tsUTC),
				Date:                dateStr,
				HourLabel:           tsLocal.Format("15:04"),
				Temperature:         temp,
				Humidity:            hum,
				Conditions:          cond,
				RainfallProbability: pop,
				ExpectedRainfallMM:  rain3h,
				RainfallMM3h:        rain3h,
				WindSpeed:           ws,
			})
		}

		agg, exists := days[dateStr]
		if !exists {
			if len(dayOrder) >= 5 {
				continue
			}
			agg = &dayAgg{
				date: dateStr,
				minT: tempMin,
				maxT: tempMax,
				cond: cond,
			}
			days[dateStr] = agg
			dayOrder = append(dayOrder, dateStr)
		}
		agg.minT = math.Min(agg.minT, tempMin)
		agg.maxT = math.Max(agg.maxT, tempMax)
		agg.tempSum += temp
		agg.humSum += hum
		agg.windSum += ws
		agg.rainSum += rain3h
		if pop > agg.maxPop {
			agg.maxPop = pop
		}
		prio := condSeverity(cond)
		if prio > agg.condPrio {
			agg.condPrio = prio
			agg.cond = cond
		}
		agg.count++
	}

	forecast := make([]ForecastDay, 0, len(dayOrder))
	for _, dateStr := range dayOrder {
		agg := days[dateStr]
		c := float64(agg.count)
		minT := PyRound(agg.minT, 1)
		maxT := PyRound(agg.maxT, 1)
		var et0 *float64
		if field.Latitude != nil {
			if dParsed, err := time.Parse("2006-01-02", dateStr); err == nil {
				if val := HargreavesET0(&minT, &maxT, field.Latitude, dParsed); val != nil {
					r := PyRound(*val, 2)
					et0 = &r
				}
			}
		}
		forecast = append(forecast, ForecastDay{
			Date:                dateStr,
			Temperature:         PyRound(agg.tempSum/c, 1),
			MinTemperature:      minT,
			MaxTemperature:      maxT,
			Conditions:          agg.cond,
			Humidity:            PyRound(agg.humSum/c, 1),
			RainfallProbability: PyRound(agg.maxPop, 1),
			ExpectedRainfallMM:  PyRound(agg.rainSum, 1),
			WindSpeed:           PyRound(agg.windSum/c, 1),
			ET0MM:               et0,
		})
	}

	iso := pyfmt.Iso(now)
	return ForecastWeatherResult{
		FieldID:           field.ID,
		Available:         true,
		Source:            provider,
		ObservationType:   "forecast",
		Reason:            "live",
		RetrievedAt:       &iso,
		TimezoneOffsetSec: tzOffset,
		Cached:            false,
		Forecast:          forecast,
		Hourly:            hourly,
		Next24hRainMM:     PyRound(next24hRain, 1),
		Next24hMaxRainPop: PyRound(next24hMaxPop, 1),
		Next72hRainMM:     PyRound(next72hRain, 1),
	}, true
}

func condSeverity(c string) int {
	switch c {
	case "Thunderstorm":
		return 5
	case "Rain":
		return 4
	case "Drizzle":
		return 3
	case "Clouds":
		return 2
	default:
		return 1
	}
}

func firstWeatherCode(list []any) float64 {
	if len(list) == 0 {
		return 800
	}
	item, _ := list[0].(map[string]any)
	return toAnyFloat(item["id"])
}

func classifyWeatherCode(code float64) string {
	c := int(code)
	switch {
	case 200 <= c && c < 300:
		return "Thunderstorm"
	case 300 <= c && c < 400:
		return "Drizzle"
	case 500 <= c && c < 600:
		return "Rain"
	case 600 <= c && c < 700:
		return "Snow"
	case 700 <= c && c < 800:
		return "Atmosphere"
	case c == 800:
		return "Clear"
	case 801 <= c && c < 805:
		return "Clouds"
	}
	return "Clear"
}

func (s *WeatherService) persistCurrentWeather(ctx context.Context, fieldID int, parsed CurrentWeatherResult, now time.Time) {
	if s.Pool == nil || parsed.Temperature == nil || parsed.Humidity == nil || parsed.WindSpeed == nil {
		return
	}
	_, _ = s.Pool.Exec(ctx,
		`INSERT INTO weather_records (field_id, provider, temperature, humidity, rainfall_probability, rainfall, wind_speed, recorded_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		fieldID, parsed.Source, *parsed.Temperature, *parsed.Humidity,
		parsed.RainfallProbability, parsed.Rainfall, *parsed.WindSpeed, now)
}

func (s *WeatherService) fetchOpenMeteoJSON(ctx context.Context, q url.Values) (map[string]any, error) {
	u, err := url.Parse(s.OpenMeteoBaseURL)
	if err != nil {
		return nil, err
	}
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	client := s.FallbackClient
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("open-meteo HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var parsed map[string]any
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	return parsed, nil
}

func (s *WeatherService) fetchOpenMeteoCurrent(ctx context.Context, fieldID int, lat, lon float64, now time.Time) (CurrentWeatherResult, error) {
	q := url.Values{}
	q.Set("latitude", strconv.FormatFloat(lat, 'f', 4, 64))
	q.Set("longitude", strconv.FormatFloat(lon, 'f', 4, 64))
	q.Set("current", "temperature_2m,relative_humidity_2m,apparent_temperature,precipitation,weather_code,surface_pressure,wind_speed_10m,wind_direction_10m,cloud_cover,shortwave_radiation")
	q.Set("hourly", "precipitation_probability")
	q.Set("wind_speed_unit", "ms")
	q.Set("forecast_days", "1")
	q.Set("timezone", "auto")

	raw, err := s.fetchOpenMeteoJSON(ctx, q)
	if err != nil {
		return CurrentWeatherResult{}, err
	}
	cur, ok := raw["current"].(map[string]any)
	if !ok {
		return CurrentWeatherResult{}, fmt.Errorf("open-meteo missing current object")
	}
	temp := PyRound(toAnyFloat(cur["temperature_2m"]), 1)
	humidity := PyRound(toAnyFloat(cur["relative_humidity_2m"]), 1)
	feels := PyRound(toAnyFloat(cur["apparent_temperature"]), 1)
	rain := PyRound(toAnyFloat(cur["precipitation"]), 1)
	pressure := PyRound(toAnyFloat(cur["surface_pressure"]), 0)
	wind := PyRound(toAnyFloat(cur["wind_speed_10m"]), 1)
	windDir := PyRound(toAnyFloat(cur["wind_direction_10m"]), 0)
	cloudCover := PyRound(toAnyFloat(cur["cloud_cover"]), 1)
	solar := PyRound(toAnyFloat(cur["shortwave_radiation"]), 1)
	cond := classifyWMOCode(toAnyFloat(cur["weather_code"]))
	rainProb := 0.0
	if hourly, ok := raw["hourly"].(map[string]any); ok {
		if pops, ok := hourly["precipitation_probability"].([]any); ok && len(pops) > 0 {
			rainProb = PyRound(toAnyFloat(pops[0]), 1)
		}
	}
	iso := pyfmt.Iso(now)
	zero := 0.0
	return CurrentWeatherResult{
		FieldID:             fieldID,
		Available:           true,
		Source:              "open-meteo",
		ObservationType:     "observation",
		Reason:              "live",
		Temperature:         &temp,
		FeelsLike:           &feels,
		Conditions:          &cond,
		Humidity:            &humidity,
		PressureHPa:         &pressure,
		RainfallProbability: rainProb,
		Rainfall:            rain,
		WindSpeed:           &wind,
		WindDirection:       &windDir,
		CloudCoverPct:       &cloudCover,
		SolarRadiationWM2:   &solar,
		RecordedAt:          &iso,
		AgeMinutes:          &zero,
		Cached:              false,
		Latitude:            &lat,
		Longitude:           &lon,
	}, nil
}

func (s *WeatherService) fetchOpenMeteoForecast(ctx context.Context, field models.Field, now time.Time) (ForecastWeatherResult, error) {
	lat, lon := *field.Latitude, *field.Longitude
	q := url.Values{}
	q.Set("latitude", strconv.FormatFloat(lat, 'f', 4, 64))
	q.Set("longitude", strconv.FormatFloat(lon, 'f', 4, 64))
	q.Set("daily", "weather_code,temperature_2m_max,temperature_2m_min,precipitation_sum,precipitation_probability_max,wind_speed_10m_max,et0_fao_evapotranspiration")
	q.Set("hourly", "temperature_2m,relative_humidity_2m,precipitation,precipitation_probability,weather_code,wind_speed_10m,wind_direction_10m,cloud_cover,shortwave_radiation")
	q.Set("wind_speed_unit", "ms")
	q.Set("forecast_days", "7")
	q.Set("timezone", "auto")

	raw, err := s.fetchOpenMeteoJSON(ctx, q)
	if err != nil {
		return ForecastWeatherResult{}, err
	}
	tzOffset := int(toAnyFloat(raw["utc_offset_seconds"]))
	loc := time.FixedZone("field_local", tzOffset)

	dailyMap, ok := raw["daily"].(map[string]any)
	if !ok {
		return ForecastWeatherResult{}, fmt.Errorf("open-meteo missing daily forecast")
	}
	dates, _ := dailyMap["time"].([]any)
	if len(dates) == 0 {
		return ForecastWeatherResult{}, fmt.Errorf("open-meteo empty daily forecast")
	}
	tMaxs, _ := dailyMap["temperature_2m_max"].([]any)
	tMins, _ := dailyMap["temperature_2m_min"].([]any)
	codes, _ := dailyMap["weather_code"].([]any)
	rainSums, _ := dailyMap["precipitation_sum"].([]any)
	popMaxs, _ := dailyMap["precipitation_probability_max"].([]any)
	windMaxs, _ := dailyMap["wind_speed_10m_max"].([]any)
	et0s, _ := dailyMap["et0_fao_evapotranspiration"].([]any)

	// Derive daily average humidity & rainfall windows from hourly arrays
	hourlyMap, _ := raw["hourly"].(map[string]any)
	hTimes, _ := hourlyMap["time"].([]any)
	hTemps, _ := hourlyMap["temperature_2m"].([]any)
	hHums, _ := hourlyMap["relative_humidity_2m"].([]any)
	hPrecip, _ := hourlyMap["precipitation"].([]any)
	hPop, _ := hourlyMap["precipitation_probability"].([]any)
	hCode, _ := hourlyMap["weather_code"].([]any)
	hWind, _ := hourlyMap["wind_speed_10m"].([]any)
	hWindDir, _ := hourlyMap["wind_direction_10m"].([]any)
	hCloud, _ := hourlyMap["cloud_cover"].([]any)
	hSolar, _ := hourlyMap["shortwave_radiation"].([]any)

	dayHumSum := map[string]float64{}
	dayHumCount := map[string]int{}
	hourly := make([]ForecastSlot, 0, 16)
	next24hRain := 0.0
	next24hMaxPop := 0.0
	next72hRain := 0.0

	for i := 0; i < len(hTimes); i++ {
		tsStr, _ := hTimes[i].(string)
		parsedLocal, parseErr := time.ParseInLocation("2006-01-02T15:04", tsStr, loc)
		if parseErr != nil {
			continue
		}
		tsUTC := parsedLocal.UTC()
		dateStr := parsedLocal.Format("2006-01-02")
		hum := sliceFloat(hHums, i)
		if hum > 0 {
			dayHumSum[dateStr] += hum
			dayHumCount[dateStr]++
		}
		rainMM := sliceFloat(hPrecip, i)
		pop := sliceFloat(hPop, i)
		hoursAhead := tsUTC.Sub(now).Hours()
		if hoursAhead >= -1 && hoursAhead <= 24 {
			next24hRain += rainMM
			if pop > next24hMaxPop {
				next24hMaxPop = pop
			}
		}
		if hoursAhead >= -1 && hoursAhead <= 72 {
			next72hRain += rainMM
		}
		// Keep 3-hour stride starting near now for charts
		if hoursAhead >= -1 && i%3 == 0 && len(hourly) < 16 {
			r3 := PyRound(rainMM, 2)
			wd := PyRound(sliceFloat(hWindDir, i), 0)
			cl := PyRound(sliceFloat(hCloud, i), 1)
			sol := PyRound(sliceFloat(hSolar, i), 1)
			hourly = append(hourly, ForecastSlot{
				Timestamp:           pyfmt.Iso(tsUTC),
				Date:                dateStr,
				HourLabel:           parsedLocal.Format("15:04"),
				Temperature:         PyRound(sliceFloat(hTemps, i), 1),
				Humidity:            PyRound(hum, 1),
				Conditions:          classifyWMOCode(sliceFloat(hCode, i)),
				RainfallProbability: PyRound(pop, 1),
				ExpectedRainfallMM:  r3,
				RainfallMM3h:        r3,
				WindSpeed:           PyRound(sliceFloat(hWind, i), 1),
				WindDirection:       &wd,
				CloudCoverPct:       &cl,
				SolarRadiationWM2:   &sol,
			})
		}
	}

	forecast := make([]ForecastDay, 0, len(dates))
	for i := 0; i < len(dates) && i < 7; i++ {
		dateStr, _ := dates[i].(string)
		minT := PyRound(sliceFloat(tMins, i), 1)
		maxT := PyRound(sliceFloat(tMaxs, i), 1)
		avgT := PyRound((minT+maxT)/2.0, 1)
		humAvg := 70.0
		if c := dayHumCount[dateStr]; c > 0 {
			humAvg = PyRound(dayHumSum[dateStr]/float64(c), 1)
		}
		var et0Ptr *float64
		if val := sliceFloat(et0s, i); val > 0 {
			r := PyRound(val, 2)
			et0Ptr = &r
		} else if field.Latitude != nil {
			if dParsed, pErr := time.Parse("2006-01-02", dateStr); pErr == nil {
				if val := HargreavesET0(&minT, &maxT, field.Latitude, dParsed); val != nil {
					r := PyRound(*val, 2)
					et0Ptr = &r
				}
			}
		}
		forecast = append(forecast, ForecastDay{
			Date:                dateStr,
			Temperature:         avgT,
			MinTemperature:      minT,
			MaxTemperature:      maxT,
			Conditions:          classifyWMOCode(sliceFloat(codes, i)),
			Humidity:            humAvg,
			RainfallProbability: PyRound(sliceFloat(popMaxs, i), 1),
			ExpectedRainfallMM:  PyRound(sliceFloat(rainSums, i), 1),
			WindSpeed:           PyRound(sliceFloat(windMaxs, i), 1),
			ET0MM:               et0Ptr,
		})
	}

	iso := pyfmt.Iso(now)
	return ForecastWeatherResult{
		FieldID:           field.ID,
		Available:         true,
		Source:            "open-meteo",
		ObservationType:   "forecast",
		Reason:            "live",
		RetrievedAt:       &iso,
		TimezoneOffsetSec: tzOffset,
		Cached:            false,
		Forecast:          forecast,
		Hourly:            hourly,
		Next24hRainMM:     PyRound(next24hRain, 1),
		Next24hMaxRainPop: PyRound(next24hMaxPop, 1),
		Next72hRainMM:     PyRound(next72hRain, 1),
	}, nil
}

func mergeForecastDays(primary ForecastWeatherResult, ext ForecastWeatherResult) ForecastWeatherResult {
	seen := make(map[string]bool, len(primary.Forecast))
	for _, d := range primary.Forecast {
		seen[d.Date] = true
	}
	for _, d := range ext.Forecast {
		if len(primary.Forecast) >= 7 {
			break
		}
		if !seen[d.Date] {
			primary.Forecast = append(primary.Forecast, d)
			seen[d.Date] = true
		}
	}
	if len(primary.Forecast) > 5 && primary.Source == "openweathermap" {
		primary.Source = "openweathermap+open-meteo"
	}
	return primary
}

func sliceFloat(arr []any, idx int) float64 {
	if idx < 0 || idx >= len(arr) {
		return 0
	}
	return toAnyFloat(arr[idx])
}

func classifyWMOCode(code float64) string {
	c := int(code)
	switch {
	case c == 0:
		return "Clear"
	case c == 1 || c == 2 || c == 3:
		return "Clouds"
	case c == 45 || c == 48:
		return "Atmosphere"
	case (c >= 51 && c <= 57):
		return "Drizzle"
	case (c >= 61 && c <= 67) || (c >= 80 && c <= 82):
		return "Rain"
	case (c >= 71 && c <= 77) || c == 85 || c == 86:
		return "Snow"
	case c >= 95:
		return "Thunderstorm"
	}
	return "Clear"
}

func toAnyFloat(v any) float64 {
	switch value := v.(type) {
	case float64:
		return value
	case int:
		return float64(value)
	case int64:
		return float64(value)
	case json.Number:
		if f, err := value.Float64(); err == nil {
			return f
		}
	case string:
		if f, err := strconv.ParseFloat(value, 64); err == nil {
			return f
		}
	}
	return 0
}
