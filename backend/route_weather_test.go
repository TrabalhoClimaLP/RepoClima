package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestWeatherSamplingDensityAndExactKilometres(t *testing.T) {
	geometry := [][]float64{{0, 0}, {.2, 0}}
	for _, tc := range []struct {
		km    float64
		count int
		step  float64
	}{{10, 11, 1000}, {25, 26, 1000}, {26, 12, 2500}, {100, 41, 2500}, {110, 12, 10000}, {500, 51, 10000}} {
		samples := spacedRouteSamples(geometry, tc.km*1000)
		if len(samples) != tc.count || samples[0].DistanceM != 0 || samples[len(samples)-1].DistanceM != tc.km*1000 || samples[len(samples)-1].Position.Lon != .2 {
			t.Fatalf("%.0f km: wrong density or endpoint: %d points", tc.km, len(samples))
		}
		for i := 1; i < len(samples)-1; i++ {
			if samples[i].DistanceM != float64(i)*tc.step {
				t.Fatal("samples not placed on kilometre marks")
			}
		}
	}
}
func TestRouteWeatherRefreshUsesBatchesAndUpdatesExpiredCache(t *testing.T) {
	temperature := 20
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Use a fixed batch shape for two point queries, preserving per-point values.
		body := weatherJSON(true)
		var one map[string]any
		_ = json.Unmarshal([]byte(body), &one)
		one["current"].(map[string]any)["temperature_2m"] = temperature
		values := []any{one, one}
		_ = json.NewEncoder(w).Encode(values)
	}))
	defer provider.Close()
	a := newAPI()
	a.http = provider.Client()
	a.weatherURL = provider.URL
	handler := a.handler(t.TempDir())
	body := `{"samples":[{"position":{"lat":1,"lon":1},"distance_m":0},{"position":{"lat":2,"lon":2},"distance_m":1000}]}`
	first := call(t, handler, "POST", "/api/weather/route", body)
	if first.Code != 200 {
		t.Fatal(first.Code, first.Body.String())
	}
	a.weatherMu.Lock()
	for key, entry := range a.weatherCache {
		entry.expires = time.Now().Add(-time.Second)
		a.weatherCache[key] = entry
	}
	a.weatherMu.Unlock()
	temperature = 24
	second := call(t, handler, "POST", "/api/weather/route", body)
	var result struct {
		Weather []WeatherSample `json:"weather"`
	}
	if err := json.Unmarshal(second.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Weather) != 2 || result.Weather[1].Weather == nil || result.Weather[1].Weather.TemperatureC != 24 || result.Weather[1].DistanceM != 1000 {
		t.Fatal("refresh did not replace expired point data", second.Body.String())
	}
	for _, invalid := range []string{`{"samples":[]}`, `{"samples":[{"position":{"lat":500,"lon":1},"distance_m":0}]}`} {
		if response := call(t, handler, "POST", "/api/weather/route", invalid); response.Code != 400 {
			t.Fatal(fmt.Sprint("invalid points accepted: ", response.Code))
		}
	}
}
