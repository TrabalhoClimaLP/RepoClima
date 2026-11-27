package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func weatherPointJSON(at int64, code int, mm float64, intervalS int) string {
	return fmt.Sprintf(
		`{"current":{"time":%d,"interval":%d,"temperature_2m":23.0,"weather_code":%d,"precipitation":%g,"is_day":1},"current_units":{"temperature_2m":"°C","precipitation":"mm"},"hourly":{"time":[%d],"visibility":[10000]},"hourly_units":{"visibility":"m"}}`,
		at, intervalS, code, mm, at,
	)
}

func TestAvoidRainSelectsDryAlternativeAndDeduplicatesSharedPoints(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Minute)
	recentAt := now.Add(-5 * time.Minute).Unix()

	var sawAlternatives atomic.Bool
	var weatherPointsQueried atomic.Int32

	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/nearest/"):
			fmt.Fprint(w, `{"code":"Ok","waypoints":[{"location":[-47.88,-15.79],"name":"Eixo"}]}`)
		case strings.HasPrefix(r.URL.Path, "/route/"):
			if r.URL.Query().Get("alternatives") == "true" {
				sawAlternatives.Store(true)
			}
			// Rota 0 (mais rápida, 400s): passa por lat -15.790 (com chuva)
			// Rota 1 (um pouco mais longa, 520s): passa por lat -15.810 (seca)
			fmt.Fprint(w, `{"code":"Ok","routes":[
				{"distance":2000,"duration":400,"geometry":{"type":"LineString","coordinates":[[-47.88,-15.79],[-47.89,-15.79],[-47.90,-15.80]]},"legs":[]},
				{"distance":2400,"duration":520,"geometry":{"type":"LineString","coordinates":[[-47.88,-15.79],[-47.89,-15.81],[-47.90,-15.80]]},"legs":[]}
			]}`)
		default:
			lats := strings.Split(r.URL.Query().Get("latitude"), ",")
			weatherPointsQueried.Add(int32(len(lats)))
			out := make([]string, len(lats))
			for i, rawLat := range lats {
				lat, _ := strconv.ParseFloat(rawLat, 64)
				// Meio da rota 0 (~ -15.79..-15.795) chove; rota 1 (~ -15.81) está seca.
				if lat > -15.796 && lat < -15.789 && i > 0 {
					out[i] = weatherPointJSON(recentAt, 61, 2.0, 900)
				} else {
					out[i] = weatherPointJSON(recentAt, 3, 0, 900)
				}
			}
			if len(out) == 1 {
				fmt.Fprint(w, out[0])
				return
			}
			fmt.Fprint(w, "["+strings.Join(out, ",")+"]")
		}
	}))
	defer provider.Close()

	a := newAPI()
	a.osrmURL = provider.URL
	a.weatherURL = provider.URL
	a.metURL = "off"
	a.http = provider.Client()
	a.now = func() time.Time { return now }

	resp := call(t, a.handler(t.TempDir()), "POST", "/api/route-weather",
		`{"origin":{"lat":-15.79,"lon":-47.88},"destination":{"lat":-15.80,"lon":-47.90},"avoid_rain":true}`)
	if resp.Code != 200 {
		t.Fatalf("status %d: %s", resp.Code, resp.Body.String())
	}

	var data RouteResponse
	if err := json.Unmarshal(resp.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	if !sawAlternatives.Load() {
		t.Fatal("OSRM request did not include alternatives=true")
	}
	if data.Route.DurationS != 520 {
		t.Fatalf("expected dry alternative (520s), got %.0fs", data.Route.DurationS)
	}
	if data.RouteSelection == nil || !data.RouteSelection.AvoidedRain || data.RouteSelection.SelectedIndex != 1 || data.RouteSelection.AlternativesEvaluated != 2 || data.RouteSelection.RainPoints != 0 {
		t.Fatalf("unexpected route_selection: %+v", data.RouteSelection)
	}
	// Origem e destino são compartilhados entre as 2 rotas, então devem ser consultados uma única vez.
	// Rota 0: 3 pontos (0, 1km, 2km). Rota 1: 4 pontos (0, 1km, 2km, 2.4km). 2 compartilhados -> 5 únicos.
	if got := weatherPointsQueried.Load(); got != 5 {
		t.Fatalf("expected 5 deduplicated weather coordinates, got %d", got)
	}
}

func TestAvoidRainPicksLeastWetWhenAllAlternativesHaveRain(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Minute)
	recentAt := now.Add(-5 * time.Minute).Unix()

	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/nearest/"):
			fmt.Fprint(w, `{"code":"Ok","waypoints":[{"location":[-47.88,-15.79],"name":"Via"}]}`)
		case strings.HasPrefix(r.URL.Path, "/route/"):
			fmt.Fprint(w, `{"code":"Ok","routes":[
				{"distance":2000,"duration":300,"geometry":{"type":"LineString","coordinates":[[-47.88,-15.79],[-47.89,-15.79],[-47.90,-15.80]]},"legs":[]},
				{"distance":2000,"duration":380,"geometry":{"type":"LineString","coordinates":[[-47.88,-15.79],[-47.89,-15.82],[-47.90,-15.80]]},"legs":[]}
			]}`)
		default:
			lats := strings.Split(r.URL.Query().Get("latitude"), ",")
			out := make([]string, len(lats))
			for i, rawLat := range lats {
				lat, _ := strconv.ParseFloat(rawLat, 64)
				if lat < -15.805 {
					// Alternativa: garoa leve (0.2 mm em 900s = 0.8 mm/h)
					out[i] = weatherPointJSON(recentAt, 51, 0.2, 900)
				} else if lat > -15.796 && i > 0 {
					// Principal: chuva forte (4.0 mm em 900s = 16 mm/h)
					out[i] = weatherPointJSON(recentAt, 65, 4.0, 900)
				} else {
					out[i] = weatherPointJSON(recentAt, 3, 0, 900)
				}
			}
			fmt.Fprint(w, "["+strings.Join(out, ",")+"]")
		}
	}))
	defer provider.Close()

	a := newAPI()
	a.osrmURL = provider.URL
	a.weatherURL = provider.URL
	a.metURL = "off"
	a.http = provider.Client()
	a.now = func() time.Time { return now }

	resp := call(t, a.handler(t.TempDir()), "POST", "/api/route-weather",
		`{"origin":{"lat":-15.79,"lon":-47.88},"destination":{"lat":-15.80,"lon":-47.90},"avoid_rain":true}`)
	if resp.Code != 200 {
		t.Fatalf("status %d: %s", resp.Code, resp.Body.String())
	}
	var data RouteResponse
	if err := json.Unmarshal(resp.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	if data.Route.DurationS != 380 || data.RouteSelection == nil || data.RouteSelection.SelectedIndex != 1 || !data.RouteSelection.AvoidedRain {
		t.Fatalf("expected least wet route (380s), got duration=%.0f selection=%+v", data.Route.DurationS, data.RouteSelection)
	}
}

func TestAvoidRainFollowsTwoSourceConsensus(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Minute)
	recentAt := now.Add(-5 * time.Minute).Unix()
	hour := now.Truncate(time.Hour)

	osrm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/nearest/") {
			fmt.Fprint(w, `{"code":"Ok","waypoints":[{"location":[-47.88,-15.79],"name":"Via"}]}`)
			return
		}
		// Rota 0 (400s): passa por lat -15.77; Rota 1 (520s): passa por lat -15.83.
		fmt.Fprint(w, `{"code":"Ok","routes":[
			{"distance":2000,"duration":400,"geometry":{"type":"LineString","coordinates":[[-47.88,-15.79],[-47.89,-15.77],[-47.90,-15.80]]},"legs":[]},
			{"distance":2400,"duration":520,"geometry":{"type":"LineString","coordinates":[[-47.88,-15.79],[-47.89,-15.83],[-47.90,-15.80]]},"legs":[]}
		]}`)
	}))
	defer osrm.Close()

	// Open-Meteo indica chuva apenas no trecho norte (lat > -15.785).
	openMeteo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lats := strings.Split(r.URL.Query().Get("latitude"), ",")
		out := make([]string, len(lats))
		for i, rawLat := range lats {
			lat, _ := strconv.ParseFloat(rawLat, 64)
			if lat > -15.785 {
				out[i] = weatherPointJSON(recentAt, 61, 1.5, 900)
			} else {
				out[i] = weatherPointJSON(recentAt, 3, 0, 900)
			}
		}
		if len(out) == 1 {
			fmt.Fprint(w, out[0])
			return
		}
		fmt.Fprint(w, "["+strings.Join(out, ",")+"]")
	}))
	defer openMeteo.Close()

	for _, tc := range []struct {
		name          string
		metConfirms   bool
		wantDuration  float64
		wantIndex     int
		wantAvoided   bool
		wantConsensus string
	}{
		{"divergência não desvia da rota mais rápida", false, 400, 0, false, consensusSplit},
		{"consenso de chuva desvia para alternativa seca", true, 520, 1, true, consensusAgree},
	} {
		t.Run(tc.name, func(t *testing.T) {
			met := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				lat, _ := strconv.ParseFloat(r.URL.Query().Get("lat"), 64)
				if tc.metConfirms && lat > -15.785 {
					fmt.Fprint(w, metJSON("rain", 2.0, hour))
					return
				}
				fmt.Fprint(w, metJSON("cloudy_day", 0, hour))
			}))
			defer met.Close()

			a := newAPI()
			a.osrmURL = osrm.URL
			a.weatherURL = openMeteo.URL
			a.metURL = met.URL
			a.now = func() time.Time { return now }

			resp := call(t, a.handler(t.TempDir()), "POST", "/api/route-weather",
				`{"origin":{"lat":-15.79,"lon":-47.88},"destination":{"lat":-15.80,"lon":-47.90},"avoid_rain":true}`)
			if resp.Code != 200 {
				t.Fatalf("status %d: %s", resp.Code, resp.Body.String())
			}
			var data RouteResponse
			if err := json.Unmarshal(resp.Body.Bytes(), &data); err != nil {
				t.Fatal(err)
			}
			if data.Route.DurationS != tc.wantDuration || data.RouteSelection == nil ||
				data.RouteSelection.SelectedIndex != tc.wantIndex ||
				data.RouteSelection.AvoidedRain != tc.wantAvoided ||
				data.RouteSelection.RainPoints != 0 {
				t.Fatalf("unexpected selection: duration=%.0f selection=%+v", data.Route.DurationS, data.RouteSelection)
			}
			mid := data.Weather[1].Weather
			if mid == nil || mid.RainConsensus != tc.wantConsensus {
				t.Fatalf("expected midpoint consensus %q, got %+v", tc.wantConsensus, mid)
			}
		})
	}
}

func TestAvoidRainFallsBackToSecondSourceWhenPrimaryFails(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Minute)
	hour := now.Truncate(time.Hour)

	osrm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/nearest/") {
			fmt.Fprint(w, `{"code":"Ok","waypoints":[{"location":[-47.88,-15.79],"name":"Via"}]}`)
			return
		}
		fmt.Fprint(w, `{"code":"Ok","routes":[
			{"distance":2000,"duration":400,"geometry":{"type":"LineString","coordinates":[[-47.88,-15.79],[-47.89,-15.77],[-47.90,-15.80]]},"legs":[]},
			{"distance":2400,"duration":520,"geometry":{"type":"LineString","coordinates":[[-47.88,-15.79],[-47.89,-15.83],[-47.90,-15.80]]},"legs":[]}
		]}`)
	}))
	defer osrm.Close()

	primaryDown := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer primaryDown.Close()

	met := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lat, _ := strconv.ParseFloat(r.URL.Query().Get("lat"), 64)
		if lat > -15.785 {
			fmt.Fprint(w, metJSON("rain", 2.0, hour))
			return
		}
		fmt.Fprint(w, metJSON("cloudy_day", 0, hour))
	}))
	defer met.Close()

	a := newAPI()
	a.osrmURL = osrm.URL
	a.weatherURL = primaryDown.URL
	a.metURL = met.URL
	a.now = func() time.Time { return now }

	resp := call(t, a.handler(t.TempDir()), "POST", "/api/route-weather",
		`{"origin":{"lat":-15.79,"lon":-47.88},"destination":{"lat":-15.80,"lon":-47.90},"avoid_rain":true}`)
	if resp.Code != 200 {
		t.Fatalf("status %d: %s", resp.Code, resp.Body.String())
	}
	var data RouteResponse
	if err := json.Unmarshal(resp.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	if data.Route.DurationS != 520 || data.RouteSelection == nil || !data.RouteSelection.AvoidedRain || data.RouteSelection.SelectedIndex != 1 || data.RouteSelection.UnknownPoints != 0 {
		t.Fatalf("expected dry fallback route via MET Norway, got duration=%.0f selection=%+v", data.Route.DurationS, data.RouteSelection)
	}
	if data.Weather[1].Weather == nil || data.Weather[1].Weather.Source != metSource || data.Weather[1].Weather.RainConsensus != consensusOne {
		t.Fatalf("expected single-source MET Norway weather, got %+v", data.Weather[1].Weather)
	}
}

func TestRouteRankingTreatsMissingAndStaleWeatherAsUnknown(t *testing.T) {
	now := time.Date(2026, 11, 25, 15, 0, 0, 0, time.UTC)
	fresh := now.Add(-10 * time.Minute)
	stale := now.Add(-45 * time.Minute)

	dryConfirmed := evaluatedRoute{
		index: 1,
		route: Route{DurationS: 500},
		score: scoreRouteWeather([]WeatherSample{
			{Weather: &WeatherData{Raining: false, At: fresh, IntervalS: 900}},
			{Weather: &WeatherData{Raining: false, At: fresh, IntervalS: 900}},
		}, now),
	}
	dryWithUnknown := evaluatedRoute{
		index: 0,
		route: Route{DurationS: 400},
		score: scoreRouteWeather([]WeatherSample{
			{Weather: &WeatherData{Raining: false, At: fresh, IntervalS: 900}},
			{Weather: nil, Error: "indisponível"},
		}, now),
	}
	staleRain := evaluatedRoute{
		index: 2,
		route: Route{DurationS: 350},
		score: scoreRouteWeather([]WeatherSample{
			{Weather: &WeatherData{Raining: true, PrecipitationMM: 3, IntervalS: 900, At: stale}},
		}, now),
	}
	hourlyFallbackRain := evaluatedRoute{
		index: 4,
		route: Route{DurationS: 340},
		score: scoreRouteWeather([]WeatherSample{
			{Weather: &WeatherData{Raining: true, PrecipitationMM: 2, IntervalS: 3600, At: stale}},
		}, now),
	}
	activeRain := evaluatedRoute{
		index: 3,
		route: Route{DurationS: 300},
		score: scoreRouteWeather([]WeatherSample{
			{Weather: &WeatherData{Raining: true, PrecipitationMM: 1, IntervalS: 900, At: fresh}},
		}, now),
	}

	if !betterRouteCandidate(dryConfirmed, dryWithUnknown) {
		t.Fatal("confirmed dry route should beat partial-unknown route")
	}
	if !betterRouteCandidate(dryWithUnknown, activeRain) {
		t.Fatal("partial-dry route should beat confirmed rainy route")
	}
	if staleRain.score.UnknownPoints != 1 || staleRain.score.RainPoints != 0 {
		t.Fatalf("stale 15m sample should be classified as unknown, got %+v", staleRain.score)
	}
	if hourlyFallbackRain.score.RainPoints != 1 || hourlyFallbackRain.score.UnknownPoints != 0 {
		t.Fatalf("active 1h MET Norway fallback should remain valid within its hour, got %+v", hourlyFallbackRain.score)
	}
	if !betterRouteCandidate(activeRain, staleRain) {
		t.Fatal("should not blindly pick a route with zero valid weather data over a known one")
	}
}

func TestDefaultRouteRequestDoesNotEnableAlternatives(t *testing.T) {
	var sawAlternatives atomic.Bool
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/nearest/"):
			fmt.Fprint(w, `{"code":"Ok","waypoints":[{"location":[-47.88,-15.79],"name":"Via"}]}`)
		case strings.HasPrefix(r.URL.Path, "/route/"):
			if r.URL.Query().Get("alternatives") != "" {
				sawAlternatives.Store(true)
			}
			fmt.Fprint(w, `{"code":"Ok","routes":[{"distance":2000,"duration":400,"geometry":{"type":"LineString","coordinates":[[-47.88,-15.79],[-47.90,-15.80]]},"legs":[]}]}`)
		default:
			fmt.Fprint(w, weatherBatchJSON(r, true))
		}
	}))
	defer provider.Close()

	a := newAPI()
	a.osrmURL = provider.URL
	a.weatherURL = provider.URL
	a.metURL = "off"
	a.http = provider.Client()

	resp := call(t, a.handler(t.TempDir()), "POST", "/api/route-weather",
		`{"origin":{"lat":-15.79,"lon":-47.88},"destination":{"lat":-15.80,"lon":-47.90}}`)
	if resp.Code != 200 {
		t.Fatalf("status %d: %s", resp.Code, resp.Body.String())
	}
	var data RouteResponse
	if err := json.Unmarshal(resp.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	if sawAlternatives.Load() {
		t.Fatal("alternatives=true should not be sent when avoid_rain is false")
	}
	if data.RouteSelection != nil {
		t.Fatalf("route_selection should be omitted when avoid_rain is false: %+v", data.RouteSelection)
	}
}
