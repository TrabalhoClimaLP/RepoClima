package geocoding

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/TrabalhoClimaLP/RepoClima/internal/domain"
)

func TestSearchByNameWithWorldwideResultsAndCache(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Query().Get("q") != "Museu do Louvre, Paris" || r.URL.Query().Get("bounded") != "0" || r.URL.Query().Get("viewbox") == "" {
			t.Errorf("query: %s", r.URL.RawQuery)
		}
		if !strings.HasPrefix(r.UserAgent(), "RepoClima/") {
			t.Error("missing identification")
		}
		fmt.Fprint(w, `[{"name":"Musée du Louvre","display_name":"Musée du Louvre, Paris, France","lat":"48.8606","lon":"2.3376"},{"name":"Invalid","lat":"NaN","lon":"0"}]`)
	}))
	defer server.Close()
	client := Client{BaseURL: server.URL, HTTP: server.Client()}
	center := domain.Coordinate{Lat: -15.79, Lon: -47.88}
	places, err := client.Search(context.Background(), "Museu do Louvre, Paris", center)
	if err != nil || len(places) != 1 || places[0].Position.Lon != 2.3376 || places[0].Address == "" {
		t.Fatalf("search results: %v %v", places, err)
	}
	places[0].Name = "mutated"
	cached, err := client.Search(context.Background(), "Museu do Louvre, Paris", center)
	if err != nil || calls.Load() != 1 || cached[0].Name == "mutated" {
		t.Errorf("cache: %v, %v, calls=%d", cached, err, calls.Load())
	}
}

func TestRateLimitWaitHonorsCancellation(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); fmt.Fprint(w, `[]`) }))
	defer server.Close()
	client := Client{BaseURL: server.URL, HTTP: server.Client()}
	if _, err := client.Search(context.Background(), "Brasília", domain.Coordinate{}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := client.Search(ctx, "Rio de Janeiro", domain.Coordinate{}); err == nil {
		t.Error("cancel ignored")
	}
	if calls.Load() != 1 {
		t.Error("rate limit bypassed")
	}
}
