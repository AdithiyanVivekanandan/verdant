package services

import (
	"context"
	"testing"
	"time"

	"verdant/api/internal/models"
)

func TestMilestone1UnitNormalizationAndTimestamps(t *testing.T) {
	// 1. Fraction v/v normalization -> %
	pct, unit, err := NormalizeMoistureUnit(0.425, "v/v")
	if err != nil || unit != "%" || pct != 42.5 {
		t.Fatalf("expected 0.425 v/v -> 42.5%%, got pct=%.2f unit=%q err=%v", pct, unit, err)
	}
	// 2. Soil tension kPa -> %
	pctKpa, unit2, err := NormalizeMoistureUnit(30, "kPa")
	if err != nil || unit2 != "%" || pctKpa < 40 || pctKpa > 60 {
		t.Fatalf("expected 30 kPa conversion within range, got pct=%.2f unit=%q err=%v", pctKpa, unit2, err)
	}
	// 3. Invalid unit rejected
	if _, _, err := NormalizeMoistureUnit(25, "gallons"); err == nil {
		t.Fatalf("expected unsupported unit error")
	}

	// 4. Out-of-order and Unix epoch timestamps normalized to UTC
	unixStr := "1760000000"
	ts, devTs, err := ParseFlexibleTimestamp(&unixStr, time.Now().UTC())
	if err != nil || devTs == nil || ts.Location() != time.UTC {
		t.Fatalf("expected valid UTC unix parse, got ts=%v dev=%v err=%v", ts, devTs, err)
	}
	isoStr := "2026-10-10T05:30:00+05:30"
	ts2, _, err := ParseFlexibleTimestamp(&isoStr, time.Now().UTC())
	if err != nil || ts2.Hour() != 0 || ts2.Minute() != 0 {
		t.Fatalf("expected +05:30 converted to 00:00 UTC, got %v err=%v", ts2, err)
	}
}

func TestMilestone1MQTTTopicParsing(t *testing.T) {
	farmID, fieldID, sensorID, err := ParseMQTTTopic("verdant/farms/coimbatore-01/fields/4/sensors/PROBE-NE-02/telemetry")
	if err != nil || farmID != "coimbatore-01" || fieldID != 4 || sensorID != "PROBE-NE-02" {
		t.Fatalf("unexpected topic parse: farm=%q field=%d sensor=%q err=%v", farmID, fieldID, sensorID, err)
	}
	if _, _, _, err := ParseMQTTTopic("bad/topic"); err == nil {
		t.Fatalf("expected error on invalid MQTT topic")
	}
}

type mockFailOWM struct{}

func (m *mockFailOWM) Name() string { return "openweathermap" }
func (m *mockFailOWM) FetchCurrent(ctx context.Context, lat, lon float64) (map[string]any, error) {
	return nil, context.DeadlineExceeded
}
func (m *mockFailOWM) FetchForecast(ctx context.Context, lat, lon float64) (map[string]any, error) {
	return nil, context.DeadlineExceeded
}

type mockTomorrowIO struct{}

func (m *mockTomorrowIO) Name() string { return "tomorrow_io" }
func (m *mockTomorrowIO) FetchCurrent(ctx context.Context, lat, lon float64) (map[string]any, error) {
	return map[string]any{
		"data": map[string]any{
			"values": map[string]any{
				"temperature":              29.4,
				"humidity":                 64.0,
				"rainIntensity":            0.5,
				"precipitationProbability": 35.0,
				"windSpeed":                3.2,
				"windDirection":            215.0,
				"cloudCover":               42.0,
				"solarGHI":                 610.0,
				"weatherCode":              1101,
			},
		},
	}, nil
}
func (m *mockTomorrowIO) FetchForecast(ctx context.Context, lat, lon float64) (map[string]any, error) {
	now := time.Now().UTC()
	return map[string]any{
		"timelines": map[string]any{
			"hourly": []any{
				map[string]any{
					"time": now.Add(3 * time.Hour).Format(time.RFC3339),
					"values": map[string]any{
						"temperature":              30.1,
						"humidity":                 61.0,
						"rainAccumulation":         2.4,
						"precipitationProbability": 55.0,
						"windSpeed":                2.8,
						"windDirection":            190.0,
						"cloudCover":               50.0,
						"solarGHI":                 540.0,
						"weatherCode":              4001,
					},
				},
			},
			"daily": []any{
				map[string]any{
					"time": now.Format(time.RFC3339),
					"values": map[string]any{
						"temperatureMin":            22.0,
						"temperatureMax":            33.0,
						"humidityAvg":               63.0,
						"rainAccumulationSum":       4.8,
						"precipitationProbabilityMax": 60.0,
						"windSpeedAvg":              3.1,
						"windDirectionAvg":          200.0,
						"cloudCoverAvg":             45.0,
						"evapotranspirationSum":     4.6,
						"weatherCodeMax":            4001,
					},
				},
			},
		},
	}, nil
}

func TestMilestone1WeatherProviderFailoverToTomorrowIO(t *testing.T) {
	lat, lon := 11.0168, 76.9558
	field := models.Field{ID: 1, Latitude: &lat, Longitude: &lon}
	svc := NewWeatherService(&mockFailOWM{}, nil)
	svc.SecondaryProvider = &mockTomorrowIO{}
	svc.OpenMeteoBaseURL = "-" // Disable Open-Meteo network call in unit test

	cur := svc.GetCurrent(context.Background(), field, true)
	if !cur.Available || cur.Source != "tomorrow_io" || cur.SolarRadiationWM2 == nil || *cur.SolarRadiationWM2 != 610 {
		t.Fatalf("expected Tomorrow.io current failover with solarGHI=610, got %+v", cur)
	}

	fc := svc.GetForecast(context.Background(), field, true)
	if !fc.Available || fc.Source != "tomorrow_io" || len(fc.Forecast) != 1 || fc.Forecast[0].ET0MM == nil || *fc.Forecast[0].ET0MM != 4.6 {
		t.Fatalf("expected Tomorrow.io forecast failover with ET0=4.6, got %+v", fc)
	}
}
