package services

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"verdant/api/internal/models"
	"verdant/api/internal/pyfmt"
)

// TomorrowIOProvider fetches real-time and forecast weather including solar radiation and ET0 via Tomorrow.io v4 API.
type TomorrowIOProvider struct {
	BaseURL string
	APIKey  string
	Client  *http.Client
}

func NewTomorrowIOProvider(baseURL, apiKey string) *TomorrowIOProvider {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = "https://api.tomorrow.io/v4"
	}
	return &TomorrowIOProvider{
		BaseURL: strings.TrimRight(baseURL, "/"),
		APIKey:  strings.TrimSpace(apiKey),
		Client:  &http.Client{Timeout: 6 * time.Second},
	}
}

func (p *TomorrowIOProvider) Name() string { return "tomorrow_io" }

func (p *TomorrowIOProvider) FetchCurrent(ctx context.Context, lat, lon float64) (map[string]any, error) {
	return p.get(ctx, "/weather/realtime", lat, lon)
}

func (p *TomorrowIOProvider) FetchForecast(ctx context.Context, lat, lon float64) (map[string]any, error) {
	return p.get(ctx, "/weather/forecast", lat, lon)
}

func (p *TomorrowIOProvider) get(ctx context.Context, path string, lat, lon float64) (map[string]any, error) {
	if p.APIKey == "" {
		return nil, fmt.Errorf("tomorrow.io api key not configured")
	}
	u, err := url.Parse(p.BaseURL + path)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("location", fmt.Sprintf("%.4f,%.4f", lat, lon))
	q.Set("units", "metric")
	q.Set("apikey", p.APIKey)
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := p.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, fmt.Errorf("tomorrow.io rate limit (429)")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tomorrow.io returned HTTP %d", resp.StatusCode)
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

// ParseTomorrowIOCurrent converts Tomorrow.io /weather/realtime JSON into CurrentWeatherResult.
func ParseTomorrowIOCurrent(fieldID int, lat, lon float64, raw map[string]any, now time.Time) (CurrentWeatherResult, bool) {
	data, _ := raw["data"].(map[string]any)
	vals, ok := data["values"].(map[string]any)
	if !ok {
		return CurrentWeatherResult{}, false
	}
	temp := PyRound(toAnyFloat(vals["temperature"]), 1)
	hum := PyRound(toAnyFloat(vals["humidity"]), 1)
	rain := PyRound(toAnyFloat(vals["rainIntensity"]), 1)
	pop := PyRound(toAnyFloat(vals["precipitationProbability"]), 1)
	ws := PyRound(toAnyFloat(vals["windSpeed"]), 1)
	wd := PyRound(toAnyFloat(vals["windDirection"]), 0)
	cloud := PyRound(toAnyFloat(vals["cloudCover"]), 1)
	solar := PyRound(toAnyFloat(vals["solarGHI"]), 1)
	cond := classifyWMOCode(toAnyFloat(vals["weatherCode"]))
	iso := pyfmt.Iso(now)
	zero := 0.0

	var solarPtr *float64
	if solar > 0 {
		solarPtr = &solar
	}
	return CurrentWeatherResult{
		FieldID:             fieldID,
		Available:           true,
		Source:              "tomorrow_io",
		ObservationType:     "observation",
		Reason:              "live",
		Temperature:         &temp,
		Conditions:          &cond,
		Humidity:            &hum,
		RainfallProbability: pop,
		Rainfall:            rain,
		WindSpeed:           &ws,
		WindDirection:       &wd,
		CloudCoverPct:       &cloud,
		SolarRadiationWM2:   solarPtr,
		RecordedAt:          &iso,
		AgeMinutes:          &zero,
		Cached:              false,
		Latitude:            &lat,
		Longitude:           &lon,
	}, true
}

// ParseTomorrowIOForecast converts Tomorrow.io /weather/forecast timelines into ForecastWeatherResult.
func ParseTomorrowIOForecast(field models.Field, raw map[string]any, now time.Time) (ForecastWeatherResult, bool) {
	timelines, ok := raw["timelines"].(map[string]any)
	if !ok {
		return ForecastWeatherResult{}, false
	}
	hourlyRaw, _ := timelines["hourly"].([]any)
	dailyRaw, _ := timelines["daily"].([]any)
	if len(hourlyRaw) == 0 && len(dailyRaw) == 0 {
		return ForecastWeatherResult{}, false
	}

	hourly := make([]ForecastSlot, 0, 16)
	next24hRain := 0.0
	next24hMaxPop := 0.0
	next72hRain := 0.0

	for i, item := range hourlyRaw {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		tsStr, _ := m["time"].(string)
		tsParsed, err := time.Parse(time.RFC3339, tsStr)
		if err != nil {
			continue
		}
		vals, _ := m["values"].(map[string]any)
		rainMM := toAnyFloat(vals["rainAccumulation"])
		pop := toAnyFloat(vals["precipitationProbability"])
		ahead := tsParsed.Sub(now).Hours()
		if ahead >= -1 && ahead <= 24 {
			next24hRain += rainMM
			if pop > next24hMaxPop {
				next24hMaxPop = pop
			}
		}
		if ahead >= -1 && ahead <= 72 {
			next72hRain += rainMM
		}
		if i%3 == 0 && len(hourly) < 16 {
			wd := PyRound(toAnyFloat(vals["windDirection"]), 0)
			cloud := PyRound(toAnyFloat(vals["cloudCover"]), 1)
			solar := PyRound(toAnyFloat(vals["solarGHI"]), 1)
			hourly = append(hourly, ForecastSlot{
				Timestamp:           pyfmt.Iso(tsParsed.UTC()),
				Date:                tsParsed.UTC().Format("2006-01-02"),
				HourLabel:           tsParsed.UTC().Format("15:04"),
				Temperature:         PyRound(toAnyFloat(vals["temperature"]), 1),
				Humidity:            PyRound(toAnyFloat(vals["humidity"]), 1),
				Conditions:          classifyWMOCode(toAnyFloat(vals["weatherCode"])),
				RainfallProbability: PyRound(pop, 1),
				ExpectedRainfallMM:  PyRound(rainMM, 2),
				RainfallMM3h:        PyRound(rainMM, 2),
				WindSpeed:           PyRound(toAnyFloat(vals["windSpeed"]), 1),
				WindDirection:       &wd,
				CloudCoverPct:       &cloud,
				SolarRadiationWM2:   &solar,
			})
		}
	}

	forecast := make([]ForecastDay, 0, len(dailyRaw))
	for i, item := range dailyRaw {
		if i >= 7 {
			break
		}
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		tsStr, _ := m["time"].(string)
		dateStr := tsStr
		if len(tsStr) >= 10 {
			dateStr = tsStr[:10]
		}
		vals, _ := m["values"].(map[string]any)
		minT := PyRound(toAnyFloat(vals["temperatureMin"]), 1)
		maxT := PyRound(toAnyFloat(vals["temperatureMax"]), 1)
		avgT := PyRound(toAnyFloat(vals["temperatureAvg"]), 1)
		if avgT == 0 && (minT != 0 || maxT != 0) {
			avgT = PyRound((minT+maxT)/2.0, 1)
		}
		et0Val := toAnyFloat(vals["evapotranspirationSum"])
		var et0Ptr *float64
		if et0Val > 0 {
			r := PyRound(et0Val, 2)
			et0Ptr = &r
		} else if field.Latitude != nil {
			if dParsed, err := time.Parse("2006-01-02", dateStr); err == nil {
				if val := HargreavesET0(&minT, &maxT, field.Latitude, dParsed); val != nil {
					r := PyRound(*val, 2)
					et0Ptr = &r
				}
			}
		}
		wd := PyRound(toAnyFloat(vals["windDirectionAvg"]), 0)
		cloud := PyRound(toAnyFloat(vals["cloudCoverAvg"]), 1)
		forecast = append(forecast, ForecastDay{
			Date:                dateStr,
			Temperature:         avgT,
			MinTemperature:      minT,
			MaxTemperature:      maxT,
			Conditions:          classifyWMOCode(toAnyFloat(vals["weatherCodeMax"])),
			Humidity:            PyRound(toAnyFloat(vals["humidityAvg"]), 1),
			RainfallProbability: PyRound(toAnyFloat(vals["precipitationProbabilityMax"]), 1),
			ExpectedRainfallMM:  PyRound(toAnyFloat(vals["rainAccumulationSum"]), 1),
			WindSpeed:           PyRound(toAnyFloat(vals["windSpeedAvg"]), 1),
			WindDirection:       &wd,
			CloudCoverPct:       &cloud,
			ET0MM:               et0Ptr,
		})
	}

	iso := pyfmt.Iso(now)
	return ForecastWeatherResult{
		FieldID:           field.ID,
		Available:         true,
		Source:            "tomorrow_io",
		ObservationType:   "forecast",
		Reason:            "live",
		RetrievedAt:       &iso,
		Forecast:          forecast,
		Hourly:            hourly,
		Next24hRainMM:     PyRound(next24hRain, 1),
		Next24hMaxRainPop: PyRound(next24hMaxPop, 1),
		Next72hRainMM:     PyRound(next72hRain, 1),
	}, true
}

// WeatherForecastSnapshot represents an immutable forecast stored at issued_at for point-in-time ML training.
type WeatherForecastSnapshot struct {
	ID                int64     `json:"id"`
	FieldID           int       `json:"field_id"`
	Provider          string    `json:"provider"`
	IssuedAt          time.Time `json:"issued_at"`
	TargetTimestamp   time.Time `json:"target_timestamp"`
	HorizonHours      int       `json:"horizon_hours"`
	TemperatureC      *float64  `json:"temperature_c,omitempty"`
	TempMinC          *float64  `json:"temp_min_c,omitempty"`
	TempMaxC          *float64  `json:"temp_max_c,omitempty"`
	HumidityPct       *float64  `json:"humidity_pct,omitempty"`
	RainfallMM        *float64  `json:"rainfall_mm,omitempty"`
	RainfallProb      *float64  `json:"rainfall_prob,omitempty"`
	WindSpeedMS       *float64  `json:"wind_speed_ms,omitempty"`
	WindDirectionDeg  *float64  `json:"wind_direction_deg,omitempty"`
	SolarRadiationWM2 *float64  `json:"solar_radiation_wm2,omitempty"`
	CloudCoverPct     *float64  `json:"cloud_cover_pct,omitempty"`
	ET0MM             *float64  `json:"et0_mm,omitempty"`
}

func (s *WeatherService) PersistObservationAndSnapshots(ctx context.Context, fieldID int, cur *CurrentWeatherResult, fc *ForecastWeatherResult, now time.Time) {
	if s.Pool == nil {
		return
	}
	if cur != nil && cur.Available && cur.Temperature != nil {
		_, _ = s.Pool.Exec(ctx, `
			INSERT INTO weather_observations (
				field_id, provider, observed_at, temperature_c, temp_min_c, temp_max_c,
				humidity_pct, rainfall_mm, rainfall_prob, wind_speed_ms, wind_direction_deg,
				solar_radiation_wm2, cloud_cover_pct, et0_mm, raw_payload
			) VALUES (
				$1, $2, $3, $4, $5, $6,
				$7, $8, $9, $10, $11,
				$12, $13, $14, '{}'::jsonb
			)`,
			fieldID, cur.Source, now, cur.Temperature, cur.TempMinC, cur.TempMaxC,
			cur.Humidity, &cur.Rainfall, &cur.RainfallProbability, cur.WindSpeed, cur.WindDirection,
			cur.SolarRadiationWM2, cur.CloudCoverPct, cur.ET0MM,
		)
	}
	if fc != nil && fc.Available {
		for _, slot := range fc.Hourly {
			targetTs, err := time.Parse(time.RFC3339, slot.Timestamp)
			if err != nil {
				continue
			}
			horizonH := int(math.Round(targetTs.Sub(now).Hours()))
			if horizonH < 0 {
				horizonH = 0
			}
			_, _ = s.Pool.Exec(ctx, `
				INSERT INTO weather_forecast_snapshots (
					field_id, provider, issued_at, target_timestamp, horizon_hours,
					temperature_c, humidity_pct, rainfall_mm, rainfall_prob, wind_speed_ms,
					wind_direction_deg, solar_radiation_wm2, cloud_cover_pct, raw_payload
				) VALUES (
					$1, $2, $3, $4, $5,
					$6, $7, $8, $9, $10,
					$11, $12, $13, '{}'::jsonb
				)`,
				fieldID, fc.Source, now, targetTs.UTC(), horizonH,
				slot.Temperature, slot.Humidity, slot.ExpectedRainfallMM, slot.RainfallProbability, slot.WindSpeed,
				slot.WindDirection, slot.SolarRadiationWM2, slot.CloudCoverPct,
			)
		}
		for _, day := range fc.Forecast {
			targetDay, err := time.Parse("2006-01-02", day.Date)
			if err != nil {
				continue
			}
			targetTs := time.Date(targetDay.Year(), targetDay.Month(), targetDay.Day(), 12, 0, 0, 0, time.UTC)
			horizonH := int(math.Round(targetTs.Sub(now).Hours()))
			if horizonH < 0 {
				horizonH = 0
			}
			_, _ = s.Pool.Exec(ctx, `
				INSERT INTO weather_forecast_snapshots (
					field_id, provider, issued_at, target_timestamp, horizon_hours,
					temperature_c, temp_min_c, temp_max_c, humidity_pct, rainfall_mm,
					rainfall_prob, wind_speed_ms, wind_direction_deg, solar_radiation_wm2, cloud_cover_pct, et0_mm, raw_payload
				) VALUES (
					$1, $2, $3, $4, $5,
					$6, $7, $8, $9, $10,
					$11, $12, $13, $14, $15, $16, '{}'::jsonb
				)`,
				fieldID, fc.Source, now, targetTs, horizonH,
				day.Temperature, day.MinTemperature, day.MaxTemperature, day.Humidity, day.ExpectedRainfallMM,
				day.RainfallProbability, day.WindSpeed, day.WindDirection, day.SolarRadiationWM2, day.CloudCoverPct, day.ET0MM,
			)
		}
	}
}

// QueryForecastSnapshotsAsOf enforces zero-leakage point-in-time retrieval: only returns forecast snapshots issued at or before asOf.
func (s *WeatherService) QueryForecastSnapshotsAsOf(ctx context.Context, fieldID int, asOf time.Time, limit int) ([]WeatherForecastSnapshot, error) {
	if s.Pool == nil {
		return []WeatherForecastSnapshot{}, nil
	}
	if limit <= 0 || limit > 200 {
		limit = 40
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, field_id, provider, issued_at, target_timestamp, horizon_hours,
		       temperature_c, temp_min_c, temp_max_c, humidity_pct, rainfall_mm, rainfall_prob,
		       wind_speed_ms, wind_direction_deg, solar_radiation_wm2, cloud_cover_pct, et0_mm
		FROM weather_forecast_snapshots
		WHERE field_id = $1 AND issued_at <= $2
		ORDER BY issued_at DESC, target_timestamp ASC
		LIMIT $3`, fieldID, asOf.UTC(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []WeatherForecastSnapshot{}
	for rows.Next() {
		var snap WeatherForecastSnapshot
		if err := rows.Scan(
			&snap.ID, &snap.FieldID, &snap.Provider, &snap.IssuedAt, &snap.TargetTimestamp, &snap.HorizonHours,
			&snap.TemperatureC, &snap.TempMinC, &snap.TempMaxC, &snap.HumidityPct, &snap.RainfallMM, &snap.RainfallProb,
			&snap.WindSpeedMS, &snap.WindDirectionDeg, &snap.SolarRadiationWM2, &snap.CloudCoverPct, &snap.ET0MM,
		); err != nil {
			return nil, err
		}
		out = append(out, snap)
	}
	return out, rows.Err()
}

var _ = strconv.FormatFloat
