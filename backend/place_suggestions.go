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

// maxSuggestions is how many nearby places are kept per query, enough to fill
// the map with pins; TomTom is asked for more because some are filtered out.
const maxSuggestions = 30

var bareBuildingName = regexp.MustCompile(`(?i)^(bl(?:oco)?\.?\s+[a-z0-9-]{1,4}|quadra\s+[0-9]+)$`)

// TomTom files some beauty businesses under unrelated categories, such as a
// hair salon tagged as a pharmacy. None of our categories is a beauty one.
var beautyBusinessName = regexp.MustCompile(`(?i)\b(hair|cabeleireir[oa]s?|sal[aã]o|barbearia|est[eé]tica|nails?|unhas|maquiagem|make ?up|consultora)\b`)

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
	category, generic := suggestionCategory(q)
	cacheQuery := strings.ToLower(q) + "|" + mode
	if generic {
		cacheQuery = "category:" + category.set()
	}
	key := fmt.Sprintf("%s|%.4f|%.4f", cacheQuery, p.Lat, p.Lon)
	if cached, ok := s.cache[key]; ok && time.Now().Before(cached.expires) {
		respond(w, 200, withOpeningStatus(cached.places[:min(limit, len(cached.places))], time.Now()))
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
	query := url.Values{"key": {s.key}, "lat": {fmt.Sprint(p.Lat)}, "lon": {fmt.Sprint(p.Lon)}, "limit": {"50"}, "language": {"pt-BR"}, "countrySet": {"BR"}}
	query.Set("openingHours", "nextSevenDays")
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
		if generic {
			allowed := false
			for _, c := range result.POI.CategorySet {
				if category.matches(c.ID) {
					allowed = true
					break
				}
			}
			// Reject misclassified building labels rather than presenting them as shops.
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
		places = append(places, Place{Name: name, Address: address, Position: point, openRanges: result.POI.OpeningHours.openRanges()})
	}
	sort.SliceStable(places, func(i, j int) bool { return distance(p, places[i].Position) < distance(p, places[j].Position) })
	if len(places) > maxSuggestions {
		places = places[:maxSuggestions]
	}
	if len(s.cache) >= 200 {
		clear(s.cache)
	}
	// One OSRM /table call gives the drive to every place, so the status says
	// whether each one is open on arrival. Without it the status uses now.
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
	respond(w, 200, withOpeningStatus(places[:min(limit, len(places))], time.Now()))
}
