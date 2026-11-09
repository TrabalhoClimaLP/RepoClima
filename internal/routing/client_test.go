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
