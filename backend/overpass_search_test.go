package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestBuildOverpassQL(t *testing.T) {
	origin := Coordinate{Lat: -15.793889, Lon: -47.882778}

	catQL := buildOverpassQL(origin, 3000, "farmácia")
	if !strings.Contains(catQL, `nwr["amenity"="pharmacy"](around:3000,-15.793889,-47.882778);`) {
		t.Fatalf("query de categoria inesperada: %s", catQL)
	}

	freeQL := buildOverpassQL(origin, 5000, `Pão "Especial" [Centro];`)
	if !strings.Contains(freeQL, `["name"~"Pão Especial Centro",i]`) {
		t.Fatalf("caracteres especiais não foram sanitizados: %s", freeQL)
	}
}

func TestNearbyPlacesEndpoint(t *testing.T) {
	var overpassHits atomic.Int32

	overpassSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		overpassHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"elements": [
				{
					"type": "node",
					"id": 1001,
					"lat": -15.7945,
					"lon": -47.8835,
					"tags": {
						"name": "Farmácia Aberta 24h",
						"amenity": "pharmacy",
						"opening_hours": "24/7",
						"addr:street": "CLS 102",
						"addr:suburb": "Asa Sul"
					}
				},
				{
					"type": "way",
					"id": 2002,
					"center": { "lat": -15.7960, "lon": -47.8850 },
					"tags": {
						"name": "Drogaria Sempre Fechada",
						"amenity": "pharmacy",
						"opening_hours": "Mo-Su off"
					}
				},
				{
					"type": "node",
					"id": 4004,
					"lat": -15.7970,
					"lon": -47.8860,
					"tags": {
						"name": "Farmácia Sem Horário",
						"amenity": "pharmacy"
					}
				},
				{
					"type": "node",
					"id": 3003,
					"lat": -15.9500,
					"lon": -47.9500,
					"tags": {
						"name": "Farmácia Fora do Raio",
						"amenity": "pharmacy",
						"opening_hours": "24/7"
					}
				}
			]
		}`))
	}))
	defer overpassSrv.Close()

	osrmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code": "Ok",
			"durations": [[180.0, 420.0, 600.0]]
		}`))
	}))
	defer osrmSrv.Close()

	api := newAPI()
	api.overpass.urls = []string{overpassSrv.URL}
	api.osrmURL = osrmSrv.URL
	handler := api.handler(t.TempDir())

	// 1. Validação de raio inválido
	reqBad := httptest.NewRequest(http.MethodGet, "/api/places/nearby?lat=-15.7939&lon=-47.8828&q=farmacia&radius=100", nil)
	recBad := httptest.NewRecorder()
	handler.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("esperado 400 para raio inválido, obteve %d", recBad.Code)
	}

	// 2. Consulta válida
	req := httptest.NewRequest(http.MethodGet, "/api/places/nearby?lat=-15.7939&lon=-47.8828&q=farmacia&radius=3000", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obteve %d: %s", rec.Code, rec.Body.String())
	}

	var places []Place
	if err := json.Unmarshal(rec.Body.Bytes(), &places); err != nil {
		t.Fatalf("erro ao decodificar resposta: %v", err)
	}
	if len(places) != 3 {
		t.Fatalf("esperado 3 lugares dentro do raio de 3000m, obteve %d", len(places))
	}
	if places[0].ID != "N1001" || places[0].Status != StatusAberto24h {
		t.Errorf("primeiro lugar inesperado: %+v", places[0])
	}
	if places[0].DurationS == nil || *places[0].DurationS != 180.0 {
		t.Errorf("duration_s esperada 180s, obteve %v", places[0].DurationS)
	}
	if places[1].ID != "W2002" || places[1].Status != StatusFechado {
		t.Errorf("segundo lugar inesperado: %+v", places[1])
	}
	if places[2].ID != "N4004" || places[2].Status != StatusDesconhecido {
		t.Errorf("terceiro lugar inesperado: %+v", places[2])
	}

	// 3. Segunda chamada idêntica deve usar o cache
	recCached := httptest.NewRecorder()
	handler.ServeHTTP(recCached, req)
	if recCached.Code != http.StatusOK || overpassHits.Load() != 1 {
		t.Fatalf("esperado reaproveitamento de cache com 1 hit na Overpass, obteve %d hits", overpassHits.Load())
	}
}
