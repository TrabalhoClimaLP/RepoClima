package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Suggestions use semantic POI categories for generic terms and predictive
// name/address search otherwise. The credential is confined to this backend.
type placeSuggestions struct {
	url, key string
	gate     chan struct{}
	next     time.Time
	interval time.Duration
	cache    map[string]placeCacheEntry
}

func newPlaceSuggestions() *placeSuggestions {
	return &placeSuggestions{
		url:  strings.TrimRight(env("TOMTOM_SEARCH_URL", env("TOMTOM_URL", "https://api.tomtom.com")), "/"),
		key:  strings.TrimSpace(env("TOMTOM_API_KEY", "")),
		gate: make(chan struct{}, 1), interval: 1100 * time.Millisecond,
		cache: make(map[string]placeCacheEntry),
	}
}

// Official TomTom category IDs: supermarkets/hypermarkets and grocers.
// Prefixes let "merc" already suggest supermarkets without matching POI names.
func suggestionCategory(query string) int {
	q := strings.Join(strings.Fields(strings.ToLower(query)), "")
	for _, alias := range []string{"mercado", "mercados", "supermercado", "supermercados", "mercadospertodemim"} {
		if len(q) >= 3 && strings.HasPrefix(alias, q) {
			return 7332005
		}
	}
	for _, alias := range []string{"mercearia", "mercearias"} {
		if len(q) >= 3 && strings.HasPrefix(alias, q) {
			return 9361023
		}
	}
	return 0
}

// maxSuggestions is how many nearby places are kept per query, enough to fill
// the map with pins; TomTom is asked for more because some are filtered out.
const maxSuggestions = 30

var bareBuildingName = regexp.MustCompile(`(?i)^(bl(?:oco)?\.?\s+[a-z0-9-]{1,4}|quadra\s+[0-9]+)$`)

func (a *API) suggestPlaces(w http.ResponseWriter, r *http.Request) {
	p, err := queryCoordinate(r)
	if err != nil {
		fail(w, 400, "invalid_coordinates", "Coordenadas inválidas para as sugestões.")
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if n := len([]rune(q)); n < 3 || n > 200 {
		fail(w, 400, "invalid_query", "Digite entre 3 e 200 caracteres.")
		return
	}
	mode := r.URL.Query().Get("mode")
	if mode != "" && mode != "search" {
		fail(w, 400, "invalid_mode", "Modo de busca inválido.")
		return
	}
	// The list shows 6 suggestions; the map asks for more pins with max (up to 30).
	limit := 6
	if raw := r.URL.Query().Get("max"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > maxSuggestions {
			fail(w, 400, "invalid_max", fmt.Sprintf("O máximo de resultados deve ficar entre 1 e %d.", maxSuggestions))
			return
		}
		limit = n
	}
	s := a.suggestions
	if s.key == "" {
		fail(w, 503, "suggestions_unavailable", "Busca indisponível no momento. Escolha o destino no mapa ou tente novamente.")
		return
	}
	select {
	case s.gate <- struct{}{}:
		defer func() { <-s.gate }()
	case <-r.Context().Done():
		fail(w, 504, "timeout", "Consulta de sugestões cancelada.")
		return
	}
	// The gate protects cache/rate state and makes waiting cancellable.
	category := suggestionCategory(q)
	cacheQuery := strings.ToLower(q) + "|" + mode
	if category != 0 {
		cacheQuery = fmt.Sprintf("category:%d", category)
	}
	key := fmt.Sprintf("%s|%.4f|%.4f", cacheQuery, p.Lat, p.Lon)
	if cached, ok := s.cache[key]; ok && time.Now().Before(cached.expires) {
		respond(w, 200, cached.places[:min(limit, len(cached.places))])
		return
	}
	if wait := time.Until(s.next); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-r.Context().Done():
			fail(w, 504, "timeout", "Consulta de sugestões cancelada.")
			return
		}
	}
	s.next = time.Now().Add(s.interval)
	radius := 15000.0
	if category != 0 {
		radius = 5000
	} else if mode == "search" {
		radius = 0
	}
	query := url.Values{"key": {s.key}, "lat": {fmt.Sprint(p.Lat)}, "lon": {fmt.Sprint(p.Lon)}, "limit": {"50"}, "language": {"pt-BR"}, "countrySet": {"BR"}}
	if radius > 0 {
		query.Set("radius", fmt.Sprint(radius))
	}
	path := "/search/2/search/" + url.PathEscape(q) + ".json"
	if category != 0 {
		path = "/search/2/nearbySearch/.json"
		query.Set("categorySet", fmt.Sprint(category))
	} else {
		query.Set("typeahead", fmt.Sprint(mode != "search"))
	}
	var data struct {
		Results []struct {
			Type     string      `json:"type"`
			Position *Coordinate `json:"position"`
			POI      struct {
				Name        string `json:"name"`
				CategorySet []struct {
					ID int `json:"id"`
				} `json:"categorySet"`
			} `json:"poi"`
			Address struct {
				FreeformAddress string `json:"freeformAddress"`
			} `json:"address"`
		} `json:"results"`
	}
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	err = a.get(ctx, s.url+path+"?"+query.Encode(), &data)
	if err != nil || data.Results == nil {
		// Do not return upstream errors: their URLs contain the API credential.
		if ctx.Err() != nil {
			fail(w, 504, "timeout", "A busca demorou demais. Tente novamente.")
		} else {
			fail(w, 502, "suggestions_unavailable", "Busca indisponível no momento. Tente novamente ou escolha o destino no mapa.")
		}
		return
	}
	places := make([]Place, 0, 6)
	seen := make(map[string]bool)
	for _, result := range data.Results {
		if result.Position == nil || !result.Position.valid() {
			continue
		}
		point := *result.Position
		if radius > 0 && distance(p, point) > radius {
			continue
		}
		name := strings.TrimSpace(result.POI.Name)
		if category != 0 {
			allowed := false
			for _, c := range result.POI.CategorySet {
				if c.ID == category {
					allowed = true
					break
				}
			}
			// Reject misclassified building labels rather than presenting them as shops.
			if result.Type != "POI" || !allowed || bareBuildingName.MatchString(name) {
				continue
			}
		}
		address := strings.TrimSpace(result.Address.FreeformAddress)
		if name == "" {
			name = address
		}
		if name == "" {
			continue
		}
		id := fmt.Sprintf("%s|%.6f|%.6f", name, point.Lat, point.Lon)
		if seen[id] {
			continue
		}
		seen[id] = true
		places = append(places, Place{Name: name, Address: address, Position: point})
	}
	sort.SliceStable(places, func(i, j int) bool { return distance(p, places[i].Position) < distance(p, places[j].Position) })
	if len(places) > maxSuggestions {
		places = places[:maxSuggestions]
	}
	if len(s.cache) >= 200 {
		clear(s.cache)
	}
	s.cache[key] = placeCacheEntry{places: places, expires: time.Now().Add(10 * time.Minute)}
	respond(w, 200, places[:min(limit, len(places))])
}
