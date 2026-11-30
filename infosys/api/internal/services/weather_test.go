package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"verdant/api/internal/models"
)

func TestOpenMeteoFallbackProvides7DayForecastAndSlotAliases(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"utc_offset_seconds": 19800,
			"current": map[string]any{
				"temperature_2m":       26.4,
				"relative_humidity_2m": 74.0,
				"apparent_temperature": 28.0,
				"precipitation":        0.8,
				"weather_code":         61,
				"surface_pressure":     1011.0,
				"wind_speed_10m":       2.1,
			},
			"daily": map[string]any{
				"time":                          []string{"2026-11-29", "2026-11-30", "2026-12-01", "2026-12-02", "2026-12-03", "2026-12-04", "2026-12-05"},
				"weather_code":                  []int{61, 2, 0, 63, 80, 61, 1},
				"temperature_2m_min":            []float64{21, 20, 19, 20, 21, 21, 20},
				"temperature_2m_max":            []float64{29, 30, 31, 28, 27, 29, 30},
				"precipitation_sum":             []float64{3.2, 0.0, 0.4, 7.1, 12.4, 4.0, 0.0},
				"precipitation_probability_max": []float64{65, 10, 20, 80, 90, 50, 15},
				"wind_speed_10m_max":            []float64{2.4, 1.8, 1.5, 2.9, 3.2, 2.0, 1.6},
				"et0_fao_evapotranspiration":    []float64{4.1, 4.5, 4.7, 3.8, 3.5, 4.2, 4.4},
			},
			"hourly": map[string]any{
				"time":                      []string{"2026-11-29T12:00", "2026-11-29T15:00", "2026-11-29T18:00"},
				"temperature_2m":            []float64{28.2, 25.0, 22.8},
				"relative_humidity_2m":      []float64{70, 78, 84},
				"precipitation":             []float64{0.4, 1.2, 0.8},
				"precipitation_probability": []float64{55, 70, 60},
				"weather_code":              []int{61, 61, 51},
				"wind_speed_10m":            []float64{2.1, 1.9, 1.4},
			},
		})
	}))
	defer srv.Close()

	// Unconfigured OWM key triggers Open-Meteo fallback cleanly
	svc := NewWeatherService(NewOpenWeatherMapProvider("http://127.0.0.1:1", ""), nil)
	svc.OpenMeteoBaseURL = srv.URL

	lat, lon := 11.232, 77.106
	field := models.Field{ID: 4, FieldName: "North east field", Latitude: &lat, Longitude: &lon}

	cur := svc.GetCurrent(context.Background(), field, true)
	if !cur.Available || cur.Source != "open-meteo" || cur.Temperature == nil || *cur.Temperature != 26.4 {
		t.Fatalf("expected live open-meteo current weather, got %+v", cur)
	}

	fc := svc.GetForecast(context.Background(), field, true)
	if !fc.Available || fc.Source != "open-meteo" {
		t.Fatalf("expected live open-meteo forecast, got available=%v source=%s", fc.Available, fc.Source)
	}
	if len(fc.Forecast) != 7 {
		t.Fatalf("expected 7 forecast days, got %d", len(fc.Forecast))
	}
	if fc.Forecast[4].ExpectedRainfallMM != 12.4 {
		t.Fatalf("expected 12.4 mm rainfall on day 5, got %v", fc.Forecast[4].ExpectedRainfallMM)
	}
	if len(fc.Hourly) > 0 && fc.Hourly[0].RainfallMM3h != fc.Hourly[0].ExpectedRainfallMM {
		t.Fatalf("expected RainfallMM3h == ExpectedRainfallMM, got %v vs %v", fc.Hourly[0].RainfallMM3h, fc.Hourly[0].ExpectedRainfallMM)
	}
}
