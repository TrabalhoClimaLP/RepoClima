package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNormalizeDFAddress(t *testing.T) {
	cases := map[string]string{
		"sqn 110 bl a":      "SQN 110 Bloco A, Brasília, DF",
		"SQS 07":            "SQS 7, Brasília, DF",
		"cls 107 Brasília":  "CLS 107 Brasília",
		"Parque da Cidade":  "Parque da Cidade",
		"  qi   23  lago  ": "QI 23 lago, Brasília, DF",
	}
	for in, want := range cases {
		if got := normalizeDFAddress(in); got != want {
			t.Errorf("normalizeDFAddress(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStatusUsesArrivalTime(t *testing.T) {
	tuesday := func(h, m int) time.Time { return time.Date(2026, 12, 1, h, m, 0, 0, brt) }
	saturday := time.Date(2026, 12, 5, 10, 0, 0, 0, brt)
	cases := []struct {
		name   string
		hours  string
		now    time.Time
		travel time.Duration
		want   string
	}{
		{"sempre aberto", "24/7", tuesday(3, 0), 0, StatusAberto24h},
		{"aberto com folga", "Mo-Su 08:00-22:00", tuesday(10, 0), 0, StatusViavel},
		{"fecha em menos de uma hora", "Mo-Su 08:00-22:00", tuesday(21, 30), 0, StatusFechandoEmBreve},
		{"fechado agora", "Mo-Su 08:00-22:00", tuesday(23, 0), 0, StatusFechado},
		{"fecha antes de a pessoa chegar", "Mo-Su 08:00-22:00", tuesday(21, 0), 90 * time.Minute, StatusFechado},
		{"fechado no sábado", "Mo-Fr 08:00-18:00; Sa off", saturday, 0, StatusFechado},
		{"sem horário", "", tuesday(10, 0), 0, StatusDesconhecido},
		{"aberto agora mas fecha exatamente na chegada", "Mo-Su 08:00-22:00", tuesday(21, 30), 30 * time.Minute, StatusFechado},
		{"fechado agora mas abre antes de a pessoa chegar", "Mo-Su 08:00-22:00", tuesday(7, 40), 30 * time.Minute, StatusViavel},
	}
	for _, c := range cases {
		if got := statusFuncionamento(c.hours, c.now, c.travel); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

// A busca pela lupa precisa passar pelo DF (#28, #29) e pela viabilidade (#30).
func TestPlacesSearchIsRestrictedToDFAndRankedByTravelTime(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/search":
			if q.Get("q") != "SQN 110, Brasília, DF" {
				t.Errorf("query not normalized: %q", q.Get("q"))
			}
			if q.Get("bounded") != "1" || q.Get("viewbox") != dfViewbox || q.Get("extratags") != "1" {
				t.Errorf("search not restricted to the DF: %v", q)
			}
			fmt.Fprint(w, `[
				{"name":"Padaria 24h","display_name":"Padaria 24h, SQN 110","lat":"-15.7600","lon":"-47.8900","osm_type":"node","osm_id":1,"extratags":{"opening_hours":"24/7"}},
				{"name":"Banca","display_name":"Banca, SQN 110","lat":"-15.7610","lon":"-47.8910","osm_type":"way","osm_id":2,"category":"shop","extratags":{}},
				{"name":"Fora do DF","display_name":"São Paulo","lat":"-23.5500","lon":"-46.6300","osm_type":"node","osm_id":3}
			]`)
		case "/table/v1/driving/-47.880000,-15.790000;-47.890000,-15.760000;-47.891000,-15.761000":
			if q.Get("sources") != "0" || q.Get("destinations") != "1;2" {
				t.Errorf("unexpected table request: %v", q)
			}
			fmt.Fprint(w, `{"code":"Ok","durations":[[600,120]]}`)
		default:
			t.Errorf("unexpected request: %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	defer provider.Close()
	a := newAPI()
	a.geocodingURL, a.osrmURL = provider.URL, provider.URL

	r := call(t, a.handler(t.TempDir()), "GET", "/api/places?q=sqn+110&lat=-15.79&lon=-47.88", "")
	if r.Code != 200 {
		t.Fatalf("status %d: %s", r.Code, r.Body)
	}
	var places []Place
	if err := json.Unmarshal(r.Body.Bytes(), &places); err != nil {
		t.Fatal(err)
	}
	if len(places) != 2 {
		t.Fatalf("places outside the DF must be dropped: %+v", places)
	}
	first, second := places[0], places[1]
	if first.ID != "W2" || first.DurationS == nil || *first.DurationS != 120 || first.Status != StatusDesconhecido {
		t.Errorf("closest place by travel time must come first: %+v", first)
	}
	if second.ID != "N1" || second.DurationS == nil || *second.DurationS != 600 || second.Status != StatusAberto24h {
		t.Errorf("opening hours must become a status: %+v", second)
	}
}

func TestPlacesSearchKeepsResultsWhenTravelTimeFails(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search" {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		fmt.Fprint(w, `[
			{"name":"Longe","display_name":"Longe","lat":"-15.9000","lon":"-48.0000","osm_type":"node","osm_id":1,"category":"amenity"},
			{"name":"Perto","display_name":"Perto","lat":"-15.7910","lon":"-47.8810","osm_type":"node","osm_id":2,"category":"amenity"},
			{"name":"SQN 110","display_name":"SQN 110, Asa Norte","lat":"-15.7920","lon":"-47.8820","osm_type":"relation","osm_id":3,"category":"place"}
		]`)
	}))
	defer provider.Close()
	a := newAPI()
	a.geocodingURL, a.osrmURL = provider.URL, provider.URL

	r := call(t, a.handler(t.TempDir()), "GET", "/api/places?q=parque&lat=-15.79&lon=-47.88", "")
	var places []Place
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &places) != nil || len(places) != 3 {
		t.Fatalf("search must survive a routing outage: %d %s", r.Code, r.Body)
	}
	if places[0].Name != "Perto" || places[0].DurationS != nil || places[0].Status != StatusDesconhecido {
		t.Errorf("without travel times, results fall back to straight-line distance: %+v", places)
	}
	// A neighbourhood is not an establishment: no "Horário não informado".
	if places[1].Name != "SQN 110" || places[1].Status != "" {
		t.Errorf("an address or region must have no opening status: %+v", places[1])
	}
}
