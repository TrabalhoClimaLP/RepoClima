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

func trafficSegmentJSON(lat, lon float64, closed bool) string {
	speed := 60.0
	if closed {
		speed = 0
	}
	return fmt.Sprintf(
		`{"flowSegmentData":{"currentSpeed":%g,"freeFlowSpeed":80,"currentTravelTime":60,"freeFlowTravelTime":60,"confidence":1,"roadClosure":%t,"coordinates":{"coordinate":[{"latitude":%f,"longitude":%f},{"latitude":%f,"longitude":%f}]}}}`,
		speed, closed, lat, lon-0.0002, lat, lon+0.0002,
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
	a.traffic.key = ""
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
					out[i] = weatherPointJSON(recentAt, 51, 0.2, 900)
				} else if lat > -15.796 && i > 0 {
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
	a.traffic.key = ""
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

func TestAvoidClosureSelectsOpenAlternativeWithoutAvoidRain(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Minute)
	recentAt := now.Add(-5 * time.Minute).Unix()

	var sawAlternatives atomic.Bool

	osrm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/nearest/") {
			fmt.Fprint(w, `{"code":"Ok","waypoints":[{"location":[-47.88,-15.79],"name":"Eixão"}]}`)
			return
		}
		if r.URL.Query().Get("alternatives") == "true" {
			sawAlternatives.Store(true)
		}
		// Rota 0 (Eixão, 360s, passa por lat -15.75): fechada no domingo.
		// Rota 1 (Eixinho/L2, 480s, passa por lat -15.83): aberta.
		fmt.Fprint(w, `{"code":"Ok","routes":[
			{"distance":2000,"duration":360,"geometry":{"type":"LineString","coordinates":[[-47.88,-15.79],[-47.89,-15.75],[-47.90,-15.79]]},"legs":[]},
			{"distance":2400,"duration":480,"geometry":{"type":"LineString","coordinates":[[-47.88,-15.79],[-47.89,-15.83],[-47.90,-15.79]]},"legs":[]}
		]}`)
	}))
	defer osrm.Close()

	weather := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lats := strings.Split(r.URL.Query().Get("latitude"), ",")
		out := make([]string, len(lats))
		for i := range lats {
			out[i] = weatherPointJSON(recentAt, 0, 0, 900)
		}
		if len(out) == 1 {
			fmt.Fprint(w, out[0])
			return
		}
		fmt.Fprint(w, "["+strings.Join(out, ",")+"]")
	}))
	defer weather.Close()

	tomtom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		latStr, lonStr, _ := strings.Cut(r.URL.Query().Get("point"), ",")
		lat, _ := strconv.ParseFloat(latStr, 64)
		lon, _ := strconv.ParseFloat(lonStr, 64)
		closed := lat > -15.77
		fmt.Fprint(w, trafficSegmentJSON(lat, lon, closed))
	}))
	defer tomtom.Close()

	a := newAPI()
	a.osrmURL = osrm.URL
	a.weatherURL = weather.URL
	a.metURL = "off"
	a.traffic.key = "test-tomtom-key"
	a.traffic.baseURL = tomtom.URL
	a.now = func() time.Time { return now }

	resp := call(t, a.handler(t.TempDir()), "POST", "/api/route-weather",
		`{"origin":{"lat":-15.79,"lon":-47.88},"destination":{"lat":-15.79,"lon":-47.90}}`)
	if resp.Code != 200 {
		t.Fatalf("status %d: %s", resp.Code, resp.Body.String())
	}

	var data RouteResponse
	if err := json.Unmarshal(resp.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	if !sawAlternatives.Load() {
		t.Fatal("expected alternatives=true when TomTom traffic is configured")
	}
	if data.Route.DurationS != 480 {
		t.Fatalf("expected open alternative (480s), got %.0fs", data.Route.DurationS)
	}
	if data.RouteSelection == nil || !data.RouteSelection.AvoidedClosure || data.RouteSelection.ClosedSegments != 0 || data.RouteSelection.SelectedIndex != 1 {
		t.Fatalf("unexpected route_selection: %+v", data.RouteSelection)
	}
}

func TestAvoidRainAndClosurePrioritizesOpenRoadOverDryClosedRoad(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Minute)
	recentAt := now.Add(-5 * time.Minute).Unix()

	osrm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/nearest/") {
			fmt.Fprint(w, `{"code":"Ok","waypoints":[{"location":[-47.88,-15.79],"name":"Eixão"}]}`)
			return
		}
		// Rota 0 (350s, passa por lat -15.75): seca, mas FECHADA.
		// Rota 1 (420s, passa por lat -15.83): aberta, mas com CHUVA.
		// Rota 2 (500s, passa por lat -15.79): aberta e SECA.
		fmt.Fprint(w, `{"code":"Ok","routes":[
			{"distance":2000,"duration":350,"geometry":{"type":"LineString","coordinates":[[-47.88,-15.79],[-47.89,-15.75],[-47.90,-15.79]]},"legs":[]},
			{"distance":2000,"duration":420,"geometry":{"type":"LineString","coordinates":[[-47.88,-15.79],[-47.89,-15.83],[-47.90,-15.79]]},"legs":[]},
			{"distance":2000,"duration":500,"geometry":{"type":"LineString","coordinates":[[-47.88,-15.79],[-47.89,-15.79],[-47.90,-15.79]]},"legs":[]}
		]}`)
	}))
	defer osrm.Close()

	weather := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lats := strings.Split(r.URL.Query().Get("latitude"), ",")
		out := make([]string, len(lats))
		for i, rawLat := range lats {
			lat, _ := strconv.ParseFloat(rawLat, 64)
			if lat < -15.81 {
				out[i] = weatherPointJSON(recentAt, 61, 1.8, 900)
			} else {
				out[i] = weatherPointJSON(recentAt, 0, 0, 900)
			}
		}
		if len(out) == 1 {
			fmt.Fprint(w, out[0])
			return
		}
		fmt.Fprint(w, "["+strings.Join(out, ",")+"]")
	}))
	defer weather.Close()

	tomtom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		latStr, lonStr, _ := strings.Cut(r.URL.Query().Get("point"), ",")
		lat, _ := strconv.ParseFloat(latStr, 64)
		lon, _ := strconv.ParseFloat(lonStr, 64)
		closed := lat > -15.77
		fmt.Fprint(w, trafficSegmentJSON(lat, lon, closed))
	}))
	defer tomtom.Close()

	a := newAPI()
	a.osrmURL = osrm.URL
	a.weatherURL = weather.URL
	a.metURL = "off"
	a.traffic.key = "test-tomtom-key"
	a.traffic.baseURL = tomtom.URL
	a.now = func() time.Time { return now }

	resp := call(t, a.handler(t.TempDir()), "POST", "/api/route-weather",
		`{"origin":{"lat":-15.79,"lon":-47.88},"destination":{"lat":-15.79,"lon":-47.90},"avoid_rain":true}`)
	if resp.Code != 200 {
		t.Fatalf("status %d: %s", resp.Code, resp.Body.String())
	}

	var data RouteResponse
	if err := json.Unmarshal(resp.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	if data.Route.DurationS != 500 || data.RouteSelection == nil || data.RouteSelection.SelectedIndex != 2 || !data.RouteSelection.AvoidedClosure || data.RouteSelection.ClosedSegments != 0 || data.RouteSelection.RainPoints != 0 {
		t.Fatalf("expected open and dry route (index 2, 500s), got duration=%.0f selection=%+v", data.Route.DurationS, data.RouteSelection)
	}
}

// O MET Norway não vota sobre a chuva: com ou sem ele confirmar, a chuva do
// Open-Meteo na rota mais rápida faz o app desviar para a alternativa seca.
func TestAvoidRainFollowsOpenMeteoWithoutMetNorwayVoting(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Minute)
	recentAt := now.Add(-5 * time.Minute).Unix()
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
		{"MET Norway seco não impede o desvio", false, 520, 1, true, consensusOne},
		{"MET Norway com chuva desvia igual", true, 520, 1, true, consensusOne},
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
			a.traffic.key = ""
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
	a.traffic.key = ""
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

	dryClosed := evaluatedRoute{
		index:          0,
		route:          Route{DurationS: 200},
		closedSegments: 1,
		score: scoreRouteWeather([]WeatherSample{
			{Weather: &WeatherData{Raining: false, At: fresh, IntervalS: 900}},
		}, now),
	}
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

	if !betterRouteCandidate(activeRain, dryClosed) {
		t.Fatal("open rainy route should still beat a closed road")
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
	a.traffic.key = ""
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
		t.Fatal("alternatives=true should not be sent when avoid_rain is false and TomTom is not configured")
	}
	if data.RouteSelection != nil {
		t.Fatalf("route_selection should be omitted when avoid_rain is false and no closure is present: %+v", data.RouteSelection)
	}
}

// Demonstration mode: simulate_closure "eixao" treats routes on the Eixo
// Rodoviário as closed and lets the real detour logic pick another one, even
// without TomTom configured. Without the field nothing changes.
func TestSimulatedEixaoClosureUsesTheRealDetour(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Minute)
	recentAt := now.Add(-5 * time.Minute).Unix()
	osrm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/nearest/") {
			fmt.Fprint(w, `{"code":"Ok","waypoints":[{"location":[-47.88,-15.79],"name":"SQN 111"}]}`)
			return
		}
		step := func(name string) string {
			return fmt.Sprintf(`{"name":%q,"distance":1000,"duration":120,"maneuver":{"location":[-47.88,-15.79],"type":"depart","modifier":""}}`, name)
		}
		fmt.Fprintf(w, `{"code":"Ok","routes":[
			{"distance":2000,"duration":360,"geometry":{"type":"LineString","coordinates":[[-47.88,-15.79],[-47.89,-15.75],[-47.90,-15.79]]},"legs":[{"steps":[%s]}]},
			{"distance":2400,"duration":480,"geometry":{"type":"LineString","coordinates":[[-47.88,-15.79],[-47.89,-15.83],[-47.90,-15.79]]},"legs":[{"steps":[%s]}]}
		]}`, step("Eixo Rodoviário Sul"), step("W3 Sul"))
	}))
	defer osrm.Close()
	weather := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lats := strings.Split(r.URL.Query().Get("latitude"), ",")
		out := make([]string, len(lats))
		for i := range lats {
			out[i] = weatherPointJSON(recentAt, 0, 0, 900)
		}
		if len(out) == 1 {
			fmt.Fprint(w, out[0])
			return
		}
		fmt.Fprint(w, "["+strings.Join(out, ",")+"]")
	}))
	defer weather.Close()
	a := newAPI()
	a.osrmURL, a.weatherURL, a.metURL = osrm.URL, weather.URL, "off"
	a.traffic.key = "" // TomTom off: the closure comes only from the simulation
	a.now = func() time.Time { return now }
	plan := func(body string) RouteResponse {
		resp := call(t, a.handler(t.TempDir()), "POST", "/api/route-weather", body)
		var data RouteResponse
		if resp.Code != 200 || json.Unmarshal(resp.Body.Bytes(), &data) != nil {
			t.Fatalf("status %d: %s", resp.Code, resp.Body.String())
		}
		return data
	}
	trip := `"origin":{"lat":-15.79,"lon":-47.88},"destination":{"lat":-15.79,"lon":-47.90}`

	data := plan(`{` + trip + `,"simulate_closure":"eixao"}`)
	if data.Route.DurationS != 480 || data.RouteSelection == nil || !data.RouteSelection.AvoidedClosure {
		t.Fatalf("expected the detour off the Eixão: %.0fs %+v", data.Route.DurationS, data.RouteSelection)
	}
	if plain := plan(`{` + trip + `}`); plain.Route.DurationS != 360 || plain.RouteSelection != nil {
		t.Fatalf("without the simulation the fastest route stays: %.0fs %+v", plain.Route.DurationS, plain.RouteSelection)
	}
}
