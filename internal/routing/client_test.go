package routing

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/TrabalhoClimaLP/RepoClima/internal/domain"
)

func TestRouteCoordinatesUnitsAndFailures(t *testing.T) {
	from, to := domain.Coordinate{Lat: -15.79, Lon: -47.88}, domain.Coordinate{Lat: -15.80, Lon: -47.86}
	for _, tc := range []struct {
		name, body string
		status     int
		valid      bool
	}{
		{"success", `{"code":"Ok","routes":[{"distance":2500,"duration":300,"geometry":{"coordinates":[[-47.88,-15.79],[-47.86,-15.8]]}}]}`, 200, true},
		{"no route", `{"code":"NoRoute","routes":[]}`, 200, false},
		{"bad geometry", `{"code":"Ok","routes":[{"distance":2500,"duration":300,"geometry":{"coordinates":[[500,90],[0,0]]}}]}`, 200, false},
		{"invalid json", `{`, 200, false}, {"unavailable", `{}`, 503, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !strings.Contains(r.URL.Path, "-47.880000,-15.790000;-47.860000,-15.800000") {
					t.Errorf("wrong coordinate order: %s", r.URL.Path)
				}
				if !strings.HasPrefix(r.UserAgent(), "RepoClima/") {
					t.Error("missing app user agent")
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			client := Client{BaseURL: server.URL, HTTP: server.Client()}
			route, err := client.Route(context.Background(), from, to)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v err=%v", tc.valid, err)
			}
			if tc.valid && (route.DistanceM != 2500 || route.Duration != 5*time.Minute || route.Points[0] != from) {
				t.Errorf("wrong route: %+v", route)
			}
		})
	}
}

func TestRouteCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	client := Client{BaseURL: server.URL, HTTP: server.Client()}
	if _, err := client.Route(ctx, domain.Coordinate{}, domain.Coordinate{Lat: 1}); err == nil {
		t.Error("timeout ignored")
	}
}

func routeJSON(distance, duration, midLon float64) string {
	return fmt.Sprintf(`{"distance":%g,"duration":%g,"geometry":{"coordinates":[[-47.88,-15.79],[%g,-15.795],[-47.86,-15.8]]}}`, distance, duration, midLon)
}

func TestRoutesAlternatives(t *testing.T) {
	from, to := domain.Coordinate{Lat: -15.79, Lon: -47.88}, domain.Coordinate{Lat: -15.80, Lon: -47.86}
	invalid := `{"distance":2600,"duration":310,"geometry":{"coordinates":[[500,90],[0,0]]}}`
	for _, tc := range []struct {
		name   string
		routes []string
		max    int
		query  string
		want   []float64
	}{
		{"single route", []string{routeJSON(2500, 300, -47.87)}, 3, "alternatives=2", []float64{2500}},
		{"cuts at three", []string{routeJSON(2500, 300, -47.87), routeJSON(2900, 330, -47.89), routeJSON(3400, 400, -47.85), routeJSON(4000, 500, -47.9)}, 3, "alternatives=2", []float64{2500, 2900, 3400}},
		{"drops near duplicate", []string{routeJSON(2500, 300, -47.87), routeJSON(2510, 301, -47.87), routeJSON(2900, 330, -47.89)}, 3, "alternatives=2", []float64{2500, 2900}},
		{"skips invalid alternative", []string{routeJSON(2500, 300, -47.87), invalid, routeJSON(2900, 330, -47.89)}, 3, "alternatives=2", []float64{2500, 2900}},
		{"max one", []string{routeJSON(2500, 300, -47.87), routeJSON(2900, 330, -47.89)}, 1, "alternatives=false", []float64{2500}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !strings.Contains(r.URL.RawQuery, tc.query) {
					t.Errorf("query %q does not contain %q", r.URL.RawQuery, tc.query)
				}
				fmt.Fprintf(w, `{"code":"Ok","routes":[%s]}`, strings.Join(tc.routes, ","))
			}))
			defer server.Close()
			client := Client{BaseURL: server.URL, HTTP: server.Client()}
			routes, err := client.Routes(context.Background(), from, to, tc.max)
			if err != nil {
				t.Fatal(err)
			}
			if len(routes) != len(tc.want) {
				t.Fatalf("got %d routes, want %d", len(routes), len(tc.want))
			}
			for i, want := range tc.want {
				if routes[i].DistanceM != want {
					t.Errorf("route %d distance %v, want %v", i, routes[i].DistanceM, want)
				}
			}
		})
	}
}
