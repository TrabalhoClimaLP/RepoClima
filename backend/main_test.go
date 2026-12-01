package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Os testes não consultam a segunda fonte nem o radar reais; os de consenso
// apontam essas URLs para servidores locais.
func init() { os.Setenv("MET_URL", "off"); os.Setenv("RADAR_URL", "off") }

func weatherJSON(visibility bool) string {
	// O provedor simulado responde com a hora atual: dado antigo não vale.
	now := fmt.Sprint(time.Now().Unix() / 900 * 900)
	hourly := `"time":[` + now + `],"visibility":[12500]`
	if !visibility {
		hourly = `"time":[` + now + `],"visibility":[null]`
	}
	return `{"current":{"time":` + now + `,"interval":900,"temperature_2m":24.5,"weather_code":61,"precipitation":1.2,"is_day":1},"current_units":{"temperature_2m":"°C","precipitation":"mm"},"hourly":{` + hourly + `},"hourly_units":{"visibility":"m"}}`
}

func weatherBatchJSON(r *http.Request, visibility bool) string {
	count := len(strings.Split(r.URL.Query().Get("latitude"), ","))
	if count == 1 {
		return weatherJSON(visibility)
	}
	values := make([]string, count)
	for i := range values {
		values[i] = weatherJSON(visibility)
	}
	return "[" + strings.Join(values, ",") + "]"
}
func call(t *testing.T, handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, r)
	return response
}
func TestHandlerStartsAndValidatesRequests(t *testing.T) {
	a := newAPI()
	handler := a.handler(t.TempDir())
	if r := call(t, handler, "GET", "/api/health", ""); r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	for _, body := range []string{`{}`, `{"origin":{"lat":1,"lon":2}}`, `{"origin":{"lat":90,"lon":2},"destination":{"lat":1,"lon":2}}`, `{"origin":{"lat":1,"lon":2},"destination":{"lat":1,"lon":2}}`, `{"points":[{"lat":1,"lon":2}]}`, `{"origin":{"lat":1,"lon":2},"destination":{"lat":2,"lon":3},"samples":100}`, `{"unexpected":true}`, `{} {}`} {
		if r := call(t, handler, "POST", "/api/route-weather", body); r.Code != 400 {
			t.Errorf("body %s: %d %s", body, r.Code, r.Body.String())
		}
	}
	r := httptest.NewRequest("POST", "/api/route-weather", strings.NewReader(`{}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://untrusted.example")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, r)
	if response.Code != 403 {
		t.Fatal("cross-origin request accepted")
	}
	r = httptest.NewRequest("POST", "/api/route-weather", strings.NewReader(`{}`))
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, r)
	if response.Code != 415 {
		t.Fatal("non-JSON request accepted")
	}
}
func TestWorkerPoolIsConcurrentBoundedOrderedAndCached(t *testing.T) {
	var active, maximum, calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.UserAgent(), "Paondi/") {
			t.Error("missing provider identification")
		}
		calls.Add(1)
		n := active.Add(1)
		defer active.Add(-1)
		for old := maximum.Load(); n > old; old = maximum.Load() {
			if maximum.CompareAndSwap(old, n) {
				break
			}
		}
		select {
		case <-time.After(35 * time.Millisecond):
		case <-r.Context().Done():
			return
		}
		fmt.Fprint(w, weatherBatchJSON(r, true))
	}))
	defer provider.Close()
	a := newAPI()
	a.weatherURL = provider.URL
	a.http = provider.Client()
	points := make([]WeatherSample, 75)
	for i := range points {
		points[i] = WeatherSample{Position: Coordinate{Lat: float64(i), Lon: 2}, DistanceM: float64(i) * 1000}
	}
	result := a.weatherPool(context.Background(), points)
	if maximum.Load() < 2 || maximum.Load() > int32(a.workers) {
		t.Fatalf("expected parallelism <=%d; got %d", a.workers, maximum.Load())
	}
	for i, p := range result {
		if p.Position != points[i].Position || p.DistanceM != points[i].DistanceM || p.Weather == nil || p.Weather.VisibilityM == nil || *p.Weather.VisibilityM != 12500 {
			t.Fatalf("invalid sample %d: %+v", i, p)
		}
	}
	before := calls.Load()
	a.weatherPool(context.Background(), points)
	if calls.Load() != before {
		t.Fatal("weather cache not reused")
	}
}
func TestMissingVisibilityAndFailedWeatherStayUnknown(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "["+weatherJSON(false)+",{}]")
	}))
	defer provider.Close()
	a := newAPI()
	a.weatherURL = provider.URL
	a.http = provider.Client()
	result := a.weatherPool(context.Background(), []WeatherSample{{Position: Coordinate{Lat: 1, Lon: 1}}, {Position: Coordinate{Lat: 2, Lon: 2}}})
	if result[0].Weather == nil || result[0].Weather.VisibilityM != nil || result[0].Weather.VisibilityAt != nil {
		t.Fatal("missing visibility was fabricated")
	}
	if result[1].Weather != nil || result[1].Error == "" {
		t.Fatal("failed weather was reported as clear")
	}
}
func TestCancellationReleasesWorkersAndGlobalSlots(t *testing.T) {
	var active atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		active.Add(1)
		defer active.Add(-1)
		<-r.Context().Done()
	}))
	defer provider.Close()
	a := newAPI()
	a.weatherURL = provider.URL
	a.http = provider.Client()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	points := make([]WeatherSample, 16)
	for i := range points {
		points[i].Position = Coordinate{Lat: float64(i), Lon: 1}
	}
	done := make(chan struct{})
	go func() { a.weatherPool(ctx, points); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("workers did not finish after cancellation")
	}
	if len(a.slots) != 0 {
		t.Fatal("global semaphore leaked")
	}
	deadline := time.Now().Add(time.Second)
	for active.Load() != 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if active.Load() != 0 {
		t.Fatal("upstream request was not cancelled")
	}
}
func TestRouteCoordinatesManeuversAndPartialWeather(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/nearest/") {
			fmt.Fprint(w, `{"code":"Ok","waypoints":[{"location":[-47.88,-15.79],"name":"Via inicial"}]}`)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/route/") {
			if !strings.Contains(r.URL.Path, "-47.880000,-15.790000;-47.900000,-15.800000") || r.URL.Query().Get("steps") != "true" {
				t.Error("wrong OSRM coordinates or maneuver options")
			}
			fmt.Fprint(w, `{"code":"Ok","routes":[{"distance":2800,"duration":600,"geometry":{"type":"LineString","coordinates":[[-47.88,-15.79],[-47.89,-15.795],[-47.90,-15.80]]},"legs":[{"steps":[{"name":"Via inicial","distance":1400,"duration":300,"maneuver":{"location":[-47.88,-15.79],"type":"depart","modifier":"straight"}},{"name":"Via final","distance":1400,"duration":300,"maneuver":{"location":[-47.89,-15.795],"type":"turn","modifier":"right"}},{"name":"","distance":0,"duration":0,"maneuver":{"location":[-47.90,-15.80],"type":"arrive"}}]}]}]}`)
		} else {
			http.Error(w, "weather offline", 503)
		}
	}))
	defer provider.Close()
	a := newAPI()
	a.osrmURL = provider.URL
	a.weatherURL = provider.URL
	a.http = provider.Client()
	response := call(t, a.handler(t.TempDir()), "POST", "/api/route-weather", `{"origin":{"lat":-15.79,"lon":-47.88},"destination":{"lat":-15.80,"lon":-47.90}}`)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	var data RouteResponse
	if err := json.Unmarshal(response.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	if !data.Partial || data.Route.DistanceM != 2800 || len(data.Route.Steps) != 3 || data.Route.Steps[1].AlongM != 1400 || len(data.Weather) != 4 {
		t.Fatalf("bad response: %+v", data)
	}
	if data.Weather[0].Weather != nil || data.Weather[0].Error == "" {
		t.Fatal("weather failure hidden")
	}
}
func TestSamplingUsesRoadDistanceAndKeepsEndpoints(t *testing.T) {
	points := [][]float64{{0, 0}, {.001, 0}, {.1, 0}}
	samples := sampleRoute(points, 3)
	if samples[0].Position != (Coordinate{Lat: 0, Lon: 0}) || samples[2].Position != (Coordinate{Lat: 0, Lon: .1}) || mathAbs(samples[1].Position.Lon-.05) > .000001 {
		t.Fatalf("samples are not spaced by road distance: %+v", samples)
	}
}
func mathAbs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
func TestRadarCachesManifestAndValidatesHost(t *testing.T) {
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		fmt.Fprint(w, `{"host":"https://tilecache.rainviewer.com","generated":1794394800,"radar":{"past":[{"time":1794394800,"path":"/v2/radar/hashed-frame"}]}}`)
	}))
	defer provider.Close()
	a := newAPI()
	a.radarURL = provider.URL
	a.http = provider.Client()
	handler := a.handler(t.TempDir())
	for range 2 {
		if r := call(t, handler, "GET", "/api/radar", ""); r.Code != 200 {
			t.Fatal(r.Code, r.Body.String())
		}
	}
	if calls.Load() != 1 {
		t.Fatal("manifest was not cached")
	}
}

func TestOffRoadOriginStartsOnNearestRoadWithoutChangingGPS(t *testing.T) {
	var nearestCalls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/nearest/"):
			nearestCalls.Add(1)
			if !strings.Contains(r.URL.Path, "-47.880000,-15.785000") {
				t.Error("nearest query lost original GPS fix")
			}
			fmt.Fprint(w, `{"code":"Ok","waypoints":[{"location":[-47.88,-15.79],"name":"Via mais próxima"}]}`)
		case strings.HasPrefix(r.URL.Path, "/route/"):
			if !strings.Contains(r.URL.Path, "-47.880000,-15.790000;-47.900000,-15.800000") {
				t.Error("route did not start on snapped road")
			}
			if r.URL.Query().Get("radiuses") != "unlimited;unlimited" {
				t.Error("road snapping radii restricted")
			}
			fmt.Fprint(w, `{"code":"Ok","routes":[{"distance":2800,"duration":600,"geometry":{"type":"LineString","coordinates":[[-47.88,-15.79],[-47.90,-15.80]]},"legs":[]}]}`)
		default:
			fmt.Fprint(w, weatherBatchJSON(r, true))
		}
	}))
	defer provider.Close()
	a := newAPI()
	a.osrmURL = provider.URL
	a.weatherURL = provider.URL
	a.http = provider.Client()
	response := call(t, a.handler(t.TempDir()), "POST", "/api/route-weather", `{"origin":{"lat":-15.785,"lon":-47.88},"destination":{"lat":-15.8,"lon":-47.9}}`)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	var result RouteResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	access := result.Route.OriginAccess
	if nearestCalls.Load() != 1 || access == nil || access.Requested.Lat != -15.785 || access.RoadPosition.Lat != -15.79 || access.DistanceM < 500 || access.DistanceM > 600 {
		t.Fatalf("incorrect road access: %+v", access)
	}
}

func TestIsolatedNearestSegmentFallsBackToConnectedRoad(t *testing.T) {
	var routeCalls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/nearest/") {
			fmt.Fprint(w, `{"code":"Ok","waypoints":[{"location":[-47.88,-15.79],"name":"Via isolada"}]}`)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/route/") {
			n := routeCalls.Add(1)
			if n == 1 {
				fmt.Fprint(w, `{"code":"NoRoute","routes":[]}`)
				return
			}
			if !strings.Contains(r.URL.Path, "-47.880000,-15.785000") {
				t.Error("retry did not use the original GPS")
			}
			fmt.Fprint(w, `{"code":"Ok","routes":[{"distance":2800,"duration":600,"geometry":{"type":"LineString","coordinates":[[-47.881,-15.791],[-47.9,-15.8]]},"legs":[]}]}`)
			return
		}
		fmt.Fprint(w, weatherBatchJSON(r, true))
	}))
	defer provider.Close()
	a := newAPI()
	a.osrmURL = provider.URL
	a.weatherURL = provider.URL
	a.http = provider.Client()
	result, err := a.route(context.Background(), []Coordinate{{Lat: -15.785, Lon: -47.88}, {Lat: -15.8, Lon: -47.9}})
	if err != nil || routeCalls.Load() != 2 || result.OriginAccess == nil || result.OriginAccess.RoadPosition.Lat != -15.791 {
		t.Fatalf("connected-road fallback failed: %+v, %v", result, err)
	}
}
