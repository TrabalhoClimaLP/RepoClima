package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const fakeTrafficKey = "server-only-test-key"

func trafficJSON(speed float64, closed bool, lat, lon float64) string {
	return fmt.Sprintf(`{"flowSegmentData":{"currentSpeed":%v,"freeFlowSpeed":60,"currentTravelTime":120,"freeFlowTravelTime":60,"confidence":0.9,"roadClosure":%v,"coordinates":{"coordinate":[{"latitude":%v,"longitude":%v},{"latitude":%v,"longitude":%v}]}}}`, speed, closed, lat, lon-.002, lat, lon+.002)
}
func configuredTraffic(t *testing.T, provider *httptest.Server) *API {
	t.Helper()
	a := newAPI()
	a.http = provider.Client()
	a.traffic.key = fakeTrafficKey
	a.traffic.baseURL = provider.URL
	return a
}
func TestTrafficWithoutKeyMakesNoProviderRequests(t *testing.T) {
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); http.Error(w, "unexpected", 500) }))
	defer provider.Close()
	a := configuredTraffic(t, provider)
	a.traffic.key = ""
	report := a.traffic.report(context.Background(), []TrafficInput{{Position: Coordinate{Lat: 1, Lon: 2}}})
	if report.Status != "not_configured" || len(report.Samples) != 0 || calls.Load() != 0 {
		t.Fatal("unconfigured traffic made a request or fabricated data")
	}
	response := call(t, a.handler(t.TempDir()), "GET", "/api/traffic/status", "")
	if response.Code != 200 || !strings.Contains(response.Body.String(), `"configured":false`) {
		t.Fatal(response.Body.String())
	}
}
func TestTrafficFlowUsesKMHAndCachesRealSegmentGeometry(t *testing.T) {
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Query().Get("key") != fakeTrafficKey || r.URL.Query().Get("unit") != "KMPH" || r.URL.Query().Get("point") != "-15.79000,-47.88000" {
			t.Error("wrong TomTom parameters")
		}
		fmt.Fprint(w, trafficJSON(15, false, -15.79, -47.88))
	}))
	defer provider.Close()
	a := configuredTraffic(t, provider)
	for range 2 {
		flow, err := a.traffic.flow(context.Background(), Coordinate{Lat: -15.79, Lon: -47.88})
		if err != nil || flow.Severity != "heavy" || flow.CurrentSpeedKMH != 15 || mathAbs(flow.Geometry.Coordinates[0][0]+47.882) > 1e-8 {
			t.Fatalf("wrong flow: %+v %v", flow, err)
		}
	}
	if calls.Load() != 1 {
		t.Fatal("flow cache missed")
	}
}
func TestTrafficPartialUnknownAndFarSegments(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		point := r.URL.Query().Get("point")
		if strings.HasPrefix(point, "2.") {
			http.Error(w, "provider failure "+fakeTrafficKey, 503)
			return
		}
		if strings.HasPrefix(point, "3.") {
			fmt.Fprint(w, trafficJSON(60, false, 40, 40))
			return
		}
		fmt.Fprint(w, trafficJSON(0, true, 1, 1))
	}))
	defer provider.Close()
	a := configuredTraffic(t, provider)
	report := a.traffic.report(context.Background(), []TrafficInput{{Position: Coordinate{1, 1}}, {Position: Coordinate{2, 2}, DistanceM: 1000}, {Position: Coordinate{3, 3}, DistanceM: 2000}})
	if report.Status != "partial" || report.Samples[0].Flow == nil || report.Samples[0].Flow.Severity != "closed" || report.Samples[1].Flow != nil || report.Samples[2].Flow != nil {
		t.Fatalf("incorrect partial report: %+v", report)
	}
	if strings.Contains(report.Samples[1].Error, fakeTrafficKey) {
		t.Fatal("key leaked")
	}
}
func TestTrafficTilesAreValidatedCachedAndKeepKeyOnServer(t *testing.T) {
	var calls atomic.Int32
	png := []byte("\x89PNG\r\n\x1a\nfixture")
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Query().Get("key") != fakeTrafficKey || r.URL.Query().Get("tileSize") != "256" || r.URL.Query().Get("thickness") != "" {
			t.Error("missing server credentials")
		}
		if strings.Contains(r.URL.Path, "/2/2/2.png") {
			http.Error(w, fakeTrafficKey, 401)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(png)
	}))
	defer provider.Close()
	a := configuredTraffic(t, provider)
	handler := a.handler(t.TempDir())
	for range 2 {
		response := call(t, handler, "GET", "/api/traffic/tiles/2/1/1.png", "")
		if response.Code != 200 || response.Header().Get("Content-Type") != "image/png" || response.Body.String() != string(png) {
			t.Fatal(response.Code, response.Body.String())
		}
	}
	if calls.Load() != 1 {
		t.Fatal("tile not cached")
	}
	response := call(t, handler, "GET", "/api/traffic/tiles/2/2/2.png", "")
	if response.Code != 502 || strings.Contains(response.Body.String(), fakeTrafficKey) {
		t.Fatal("provider secret leaked")
	}
	for _, path := range []string{"/api/traffic/tiles/23/0/0.png", "/api/traffic/tiles/2/4/1.png", "/api/traffic/tiles/2/-1/1.png", "/api/traffic/tiles/2/1/1.jpg"} {
		if r := call(t, handler, "GET", path, ""); r.Code != 400 {
			t.Fatal("invalid tile accepted", path, r.Code)
		}
	}
	status := call(t, handler, "GET", "/api/traffic/status", "")
	if strings.Contains(status.Body.String(), fakeTrafficKey) || !strings.Contains(status.Body.String(), `"configured":true`) {
		t.Fatal("invalid public configuration")
	}
}
func TestTrafficCancellationDoesNotLeakSlots(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer provider.Close()
	a := configuredTraffic(t, provider)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	points := make([]TrafficInput, 6)
	for i := range points {
		points[i] = TrafficInput{Position: Coordinate{Lat: float64(i), Lon: 1}}
	}
	done := make(chan struct{})
	go func() { a.traffic.report(ctx, points); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("traffic workers leaked")
	}
	if len(a.traffic.slots) != 0 {
		t.Fatal("traffic semaphore leaked")
	}
}
func TestLocalEnvironmentDoesNotOverrideExportedVariables(t *testing.T) {
	t.Setenv("REPOCLIMA_ENV_TEST", "exported")
	path := filepath.Join(t.TempDir(), ".env.local")
	if err := os.WriteFile(path, []byte("# local configuration\nREPOCLIMA_ENV_TEST=local\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := loadLocalEnv(path); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("REPOCLIMA_ENV_TEST") != "exported" {
		t.Fatal("local file overrode process environment")
	}
}
