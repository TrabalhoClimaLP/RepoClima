package main

import (
	"context"
	"fmt"
	"math"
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

// poiCategory maps generic words ("farmácia", "posto") to official TomTom POI
// category IDs (search/2/poiCategories). A category search returns the nearest
// places of that kind; a text search would rank by name and miss nearby places
// whose names lack the word, such as "Drogasil" for "farmácia".
type poiCategory struct {
	ids       []int
	aliases   []string // lowercase, no accents, no spaces
	minPrefix int      // letters needed before a prefix triggers the category
	radiusM   float64
}

var poiCategories = []poiCategory{
	{ids: []int{7332005}, aliases: []string{"mercado", "mercados", "supermercado", "supermercados", "mercadospertodemim"}, minPrefix: 3, radiusM: 5000},
	{ids: []int{9361023}, aliases: []string{"mercearia", "mercearias"}, minPrefix: 3, radiusM: 5000},
	{ids: []int{7326}, aliases: []string{"farmacia", "farmacias", "drogaria", "drogarias"}, minPrefix: 4, radiusM: 5000},
	{ids: []int{7311}, aliases: []string{"posto", "postos", "postodegasolina", "postodecombustivel", "gasolina", "combustivel"}, minPrefix: 4, radiusM: 5000},
	{ids: []int{9361018}, aliases: []string{"padaria", "padarias", "panificadora"}, minPrefix: 4, radiusM: 5000},
	{ids: []int{7321}, aliases: []string{"hospital", "hospitais", "prontosocorro"}, minPrefix: 4, radiusM: 15000},
	{ids: []int{7315015}, aliases: []string{"lanchonete", "lanchonetes", "fastfood"}, minPrefix: 4, radiusM: 5000},
	{ids: []int{7315}, aliases: []string{"restaurante", "restaurantes"}, minPrefix: 4, radiusM: 5000},
	{ids: []int{9376002, 9376006}, aliases: []string{"cafe", "cafes", "cafeteria", "cafeterias"}, minPrefix: 4, radiusM: 5000},
	{ids: []int{7328}, aliases: []string{"banco", "bancos"}, minPrefix: 4, radiusM: 5000},
	{ids: []int{7397}, aliases: []string{"caixaeletronico", "caixaseletronicos", "24horas"}, minPrefix: 4, radiusM: 5000},
	{ids: []int{7313, 7369}, aliases: []string{"estacionamento", "estacionamentos"}, minPrefix: 4, radiusM: 5000},
	{ids: []int{7320002}, aliases: []string{"academia", "academias"}, minPrefix: 4, radiusM: 5000},
	{ids: []int{7310004}, aliases: []string{"oficina", "oficinas", "oficinamecanica", "mecanico", "mecanica"}, minPrefix: 4, radiusM: 5000},
	{ids: []int{9361064}, aliases: []string{"petshop", "petshops"}, minPrefix: 4, radiusM: 5000},
	{ids: []int{9379004}, aliases: []string{"bar", "bares"}, minPrefix: 4, radiusM: 5000},
	{ids: []int{7373}, aliases: []string{"shopping", "shoppings"}, minPrefix: 4, radiusM: 15000},
}

var foldAccents = strings.NewReplacer("á", "a", "à", "a", "â", "a", "ã", "a", "é", "e", "ê", "e", "í", "i", "ó", "o", "ô", "o", "õ", "o", "ú", "u", "ü", "u", "ç", "c", "-", "")

// suggestionCategory returns the category a generic query stands for, if any.
// Prefixes let "farm" already suggest pharmacies; a short alias such as "bar"
// must be typed whole, so names like "Barra" never become a category.
func suggestionCategory(query string) (poiCategory, bool) {
	q := foldAccents.Replace(strings.Join(strings.Fields(strings.ToLower(query)), ""))
	for _, c := range poiCategories {
		for _, alias := range c.aliases {
			if strings.HasPrefix(alias, q) && len(q) >= min(len(alias), c.minPrefix) {
				return c, true
			}
		}
	}
	return poiCategory{}, false
}

// matches accepts the category itself and its subcategories: TomTom tags a
// pizzeria 7315xxx under Restaurant (7315).
func (c poiCategory) matches(id int) bool {
	for _, want := range c.ids {
		if id == want || (want < 10000 && id/1000 == want) {
			return true
		}
	}
	return false
}

func (c poiCategory) set() string {
	ids := make([]string, len(c.ids))
	for i, id := range c.ids {
		ids[i] = fmt.Sprint(id)
	}
	return strings.Join(ids, ",")
}

// maxSuggestions is how many nearby candidates are evaluated for travel time
// and opening status; TomTom is asked for up to 100 so open places further
// away are still found when nearby shops are closed.
const (
	maxSuggestions = 60
	// The list shows this many suggestions; it is also how many open places a
	// generic search tries to find before widening the radius.
	listSuggestions = 6
)

// TomTom POIs that are not establishments: residential buildings and blocks
// (category 7303, where "SQN 110" falls), geographic features, residential
// entrances and landmarks such as "Superquadra 308 Sul" (7376).
var nonEstablishment = poiCategory{ids: []int{7303, 8099, 9999, 7376}}

func (c poiCategory) matchesAny(set []struct {
	ID int `json:"id"`
}) bool {
	for _, item := range set {
		if c.matches(item.ID) {
			return true
		}
	}
	return false
}

var bareBuildingName = regexp.MustCompile(`(?i)^(bl(?:oco)?\.?\s+[a-z0-9-]{1,4}|quadra\s+[0-9]+)$`)

// TomTom files some beauty businesses under unrelated categories, such as a
// hair salon tagged as a pharmacy. None of our categories is a beauty one.
var beautyBusinessName = regexp.MustCompile(`(?i)\b(hair|cabeleireir[oa]s?|sal[aã]o|barbearia|est[eé]tica|nails?|unhas|maquiagem|make ?up|consultora)\b`)

// Ranking (rule proposed by Davi): a place with unknown hours is listed first
// only when it is closer than the nearest place known to be open; if it turns
// out closed, the next one is open for sure. Distance is straight-line: at
// short range the drive time is distorted by one-way streets.
//  0. unknown hours, closer than the nearest open place
//  1. open on arrival or 24h
//  2. closing soon after arrival
//  3. unknown hours, farther away
//  4. closed on arrival
//
// Inside each group the nearest comes first, as the list shows the distance;
// the drive time only breaks ties.
func availabilityGroup(place Place, origin Coordinate, nearestOpenM float64) int {
	switch place.Status {
	case StatusAberto24h, StatusViavel:
		return 1
	case StatusFechandoEmBreve:
		return 2
	case StatusFechado:
		return 4
	default:
		if distance(origin, place.Position) < nearestOpenM {
			return 0
		}
		return 3
	}
}

func sortPlacesByAvailability(places []Place, origin Coordinate) []Place {
	nearestOpenM := math.Inf(1)
	for _, place := range places {
		if place.Status == StatusAberto24h || place.Status == StatusViavel {
			nearestOpenM = min(nearestOpenM, distance(origin, place.Position))
		}
	}
	sort.SliceStable(places, func(i, j int) bool {
		gi := availabilityGroup(places[i], origin, nearestOpenM)
		gj := availabilityGroup(places[j], origin, nearestOpenM)
		if gi != gj {
			return gi < gj
		}
		if mi, mj := distance(origin, places[i].Position), distance(origin, places[j].Position); mi != mj {
			return mi < mj
		}
		di, dj := places[i].DurationS, places[j].DurationS
		return di != nil && dj != nil && *di < *dj
	})
	return places
}

func countWithHours(places []Place) int {
	n := 0
	for _, pl := range places {
		if len(pl.openRanges) > 0 {
			n++
		}
	}
	return n
}

func countOpenPlaces(places []Place) int {
	n := 0
	for _, pl := range places {
		if pl.Status == StatusAberto24h || pl.Status == StatusViavel {
			n++
		}
	}
	return n
}

func (a *API) fetchTomTomCandidates(ctx context.Context, p Coordinate, q, mode string, category poiCategory, generic bool, radius float64) ([]Place, error) {
	s := a.suggestions
	query := url.Values{
		"key":          {s.key},
		"lat":          {fmt.Sprint(p.Lat)},
		"lon":          {fmt.Sprint(p.Lon)},
		"limit":        {"100"},
		"language":     {"pt-BR"},
		"countrySet":   {"BR"},
		"openingHours": {"nextSevenDays"},
	}
	if radius > 0 {
		query.Set("radius", fmt.Sprint(radius))
	}
	path := "/search/2/search/" + url.PathEscape(q) + ".json"
	if generic {
		path = "/search/2/nearbySearch/.json"
		query.Set("categorySet", category.set())
	} else {
		query.Set("typeahead", fmt.Sprint(mode != "search"))
	}
	var data struct {
		Results []struct {
			Type     string      `json:"type"`
			Position *Coordinate `json:"position"`
			POI      struct {
				OpeningHours *tomtomOpeningHours `json:"openingHours"`
				Name         string              `json:"name"`
				CategorySet  []struct {
					ID int `json:"id"`
				} `json:"categorySet"`
			} `json:"poi"`
			Address struct {
				FreeformAddress string `json:"freeformAddress"`
			} `json:"address"`
		} `json:"results"`
	}
	if err := a.get(ctx, s.url+path+"?"+query.Encode(), &data); err != nil || data.Results == nil {
		return nil, fmt.Errorf("tomtom search failed: %w", err)
	}
	places := make([]Place, 0, len(data.Results))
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
		if generic {
			allowed := false
			for _, c := range result.POI.CategorySet {
				if category.matches(c.ID) {
					allowed = true
					break
				}
			}
			if result.Type != "POI" || !allowed || bareBuildingName.MatchString(name) || beautyBusinessName.MatchString(name) {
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
		places = append(places, Place{
			Name:       name,
			Address:    address,
			Position:   point,
			openRanges: result.POI.OpeningHours.openRanges(),
			establishment: result.Type == "POI" &&
				!nonEstablishment.matchesAny(result.POI.CategorySet),
		})
	}
	sort.SliceStable(places, func(i, j int) bool {
		return distance(p, places[i].Position) < distance(p, places[j].Position)
	})
	if len(places) > maxSuggestions {
		places = places[:maxSuggestions]
	}
	return places, nil
}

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
	limit := listSuggestions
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
	category, generic := suggestionCategory(q)
	cacheQuery := strings.ToLower(q) + "|" + mode
	if generic {
		cacheQuery = "category:" + category.set()
	}
	key := fmt.Sprintf("%s|%.4f|%.4f", cacheQuery, p.Lat, p.Lon)
	if cached, ok := s.cache[key]; ok && time.Now().Before(cached.expires) {
		ranked := sortPlacesByAvailability(withOpeningStatus(cached.places, time.Now()), p)
		respond(w, 200, ranked[:min(limit, len(ranked))])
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
	if generic {
		radius = category.radiusM
	} else if mode == "search" {
		radius = 0
	}

	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	places, err := a.fetchTomTomCandidates(ctx, p, q, mode, category, generic, radius)
	if err != nil {
		if ctx.Err() != nil {
			fail(w, 504, "timeout", "A busca demorou demais. Tente novamente.")
		} else {
			fail(w, 502, "suggestions_unavailable", "Busca indisponível no momento. Tente novamente ou escolha o destino no mapa.")
		}
		return
	}

	// A generic search with fewer open places than the list shows widens the
	// radius once. Only when TomTom knows some opening hours: otherwise a wider
	// radius cannot find "open" places and would only cost a second request.
	if generic && radius > 0 && radius < 20000 && countWithHours(places) > 0 &&
		countOpenPlaces(withOpeningStatus(places, time.Now())) < listSuggestions {
		expandedRadius := min(radius*3, 20000.0)
		if expanded, expErr := a.fetchTomTomCandidates(ctx, p, q, mode, category, generic, expandedRadius); expErr == nil && len(expanded) > len(places) {
			places = expanded
		}
	}

	if len(s.cache) >= 200 {
		clear(s.cache)
	}
	dests := make([]Coordinate, len(places))
	for i, place := range places {
		dests[i] = place.Position
	}
	travelCtx, cancelTravel := context.WithTimeout(r.Context(), 3*time.Second)
	if durations, err := a.travelTimes(travelCtx, p, dests); err == nil {
		for i, d := range durations {
			if d != nil {
				seconds := *d
				places[i].DurationS = &seconds
			}
		}
	}
	cancelTravel()
	s.cache[key] = placeCacheEntry{places: places, expires: time.Now().Add(10 * time.Minute)}
	ranked := sortPlacesByAvailability(withOpeningStatus(places, time.Now()), p)
	respond(w, 200, ranked[:min(limit, len(ranked))])
}
