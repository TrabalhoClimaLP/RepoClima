package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type overpassSearch struct {
	urls  []string
	mu    sync.Mutex
	gate  chan struct{}
	next  time.Time
	cache map[string]placeCacheEntry
}

func newOverpassSearch() *overpassSearch {
	custom := strings.TrimRight(env("OVERPASS_URL", ""), "/")
	urls := []string{
		"https://overpass.kumi.systems/api/interpreter",
		"https://overpass-api.de/api/interpreter",
		"https://maps.mail.ru/osm/tools/overpass/api/interpreter",
	}
	if custom != "" {
		urls = []string{custom}
	}
	return &overpassSearch{
		urls:  urls,
		gate:  make(chan struct{}, 1),
		cache: make(map[string]placeCacheEntry),
	}
}

var overpassCategories = map[string]string{
	"farmacia":    `["amenity"="pharmacy"]`,
	"mercado":     `["shop"~"^(supermarket|convenience|greengrocer)$"]`,
	"padaria":     `["shop"="bakery"]`,
	"posto":       `["amenity"="fuel"]`,
	"restaurante": `["amenity"~"^(restaurant|fast_food|cafe)$"]`,
	"banco":       `["amenity"~"^(bank|atm)$"]`,
}

var sanitizeOverpassRegex = regexp.MustCompile(`["\\\[\]();]`)

func stripAccents(s string) string {
	r := strings.NewReplacer(
		"á", "a", "à", "a", "ã", "a", "â", "a",
		"é", "e", "ê", "e",
		"í", "i",
		"ó", "o", "ô", "o", "õ", "o",
		"ú", "u", "ü", "u",
		"ç", "c",
	)
	return r.Replace(strings.ToLower(strings.TrimSpace(s)))
}

func buildOverpassQL(p Coordinate, radiusM int, q string) string {
	norm := stripAccents(q)
	filter, isCategory := overpassCategories[norm]
	if !isCategory {
		clean := sanitizeOverpassRegex.ReplaceAllString(strings.TrimSpace(q), "")
		filter = fmt.Sprintf(`["name"~"%s",i]`, clean)
	}
	return fmt.Sprintf(`[out:json][timeout:15];
nwr%s(around:%d,%.6f,%.6f);
out center 25;`, filter, radiusM, p.Lat, p.Lon)
}

type overpassResponse struct {
	Elements []struct {
		Type   string  `json:"type"`
		ID     int64   `json:"id"`
		Lat    float64 `json:"lat"`
		Lon    float64 `json:"lon"`
		Center *struct {
			Lat float64 `json:"lat"`
			Lon float64 `json:"lon"`
		} `json:"center"`
		Tags map[string]string `json:"tags"`
	} `json:"elements"`
}

func (a *API) queryOverpassEndpoints(ctx context.Context, ql string) (*overpassResponse, error) {
	bodyEncoded := url.Values{"data": {ql}}.Encode()
	var lastErr error

	for _, endpoint := range a.overpass.urls {
		attemptCtx, cancel := context.WithTimeout(ctx, 9*time.Second)
		req, err := http.NewRequestWithContext(attemptCtx, http.MethodPost, endpoint, bytes.NewBufferString(bodyEncoded))
		if err != nil {
			cancel()
			lastErr = err
			continue
		}
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept", "application/json")

		resp, err := a.http.Do(req)
		if err != nil {
			cancel()
			lastErr = err
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			continue
		}

		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			cancel()
			lastErr = fmt.Errorf("HTTP %d em %s", resp.StatusCode, endpoint)
			continue
		}

		var payload overpassResponse
		err = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&payload)
		_ = resp.Body.Close()
		cancel()
		if err != nil {
			lastErr = err
			continue
		}
		return &payload, nil
	}

	return nil, lastErr
}

func (a *API) nearbyPlaces(w http.ResponseWriter, r *http.Request) {
	p, err := queryCoordinate(r)
	if err != nil {
		fail(w, 400, "invalid_coordinates", err.Error())
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if n := len([]rune(q)); n < 2 || n > 100 {
		fail(w, 400, "invalid_query", "Informe uma categoria ou termo entre 2 e 100 caracteres.")
		return
	}
	radiusM := 3000
	if rawRadius := strings.TrimSpace(r.URL.Query().Get("radius")); rawRadius != "" {
		parsed, err := strconv.Atoi(rawRadius)
		if err != nil || parsed < 500 || parsed > 25000 {
			fail(w, 400, "invalid_radius", "O raio deve estar entre 500 e 25000 metros.")
			return
		}
		radiusM = parsed
	}

	ov := a.overpass
	select {
	case ov.gate <- struct{}{}:
		defer func() { <-ov.gate }()
	case <-r.Context().Done():
		fail(w, 504, "timeout", "Busca rápida cancelada.")
		return
	}

	key := fmt.Sprintf("ov|%s|%d|%.3f|%.3f", strings.ToLower(q), radiusM, p.Lat, p.Lon)
	ov.mu.Lock()
	cached, ok := ov.cache[key]
	ov.mu.Unlock()
	if ok && time.Now().Before(cached.expires) {
		respond(w, 200, a.enrichViability(r.Context(), p, cached.places))
		return
	}

	if wait := time.Until(ov.next); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-r.Context().Done():
			fail(w, 504, "timeout", "Busca rápida cancelada.")
			return
		}
	}
	ov.next = time.Now().Add(800 * time.Millisecond)

	ql := buildOverpassQL(p, radiusM, q)
	payload, err := a.queryOverpassEndpoints(r.Context(), ql)
	if err != nil || payload == nil {
		if r.Context().Err() != nil {
			fail(w, 504, "timeout", "A busca demorou demais. Tente novamente.")
		} else {
			fail(w, 502, "overpass_unavailable", "Não foi possível consultar estabelecimentos próximos no momento.")
		}
		return
	}

	places := make([]Place, 0, 12)
	seen := make(map[string]bool)
	for _, el := range payload.Elements {
		lat, lon := el.Lat, el.Lon
		if el.Center != nil {
			lat, lon = el.Center.Lat, el.Center.Lon
		}
		pos := Coordinate{Lat: lat, Lon: lon}
		if !pos.valid() || distance(p, pos) > float64(radiusM) {
			continue
		}
		name := strings.TrimSpace(el.Tags["name"])
		if name == "" {
			continue
		}
		id := osmID(el.Type, el.ID)
		if seen[id] {
			continue
		}
		seen[id] = true

		street := strings.TrimSpace(el.Tags["addr:street"])
		suburb := strings.TrimSpace(el.Tags["addr:suburb"])
		addr := strings.Trim(strings.Join([]string{street, suburb}, ", "), ", ")
		if addr == "" {
			addr = fmt.Sprintf("%.5f, %.5f", pos.Lat, pos.Lon)
		}

		places = append(places, Place{
			ID:           id,
			Name:         name,
			Address:      addr,
			Position:     pos,
			OpeningHours: el.Tags["opening_hours"],
		})
		if len(places) >= 12 {
			break
		}
	}

	ov.mu.Lock()
	if len(ov.cache) >= 150 {
		clear(ov.cache)
	}
	ov.cache[key] = placeCacheEntry{places: places, expires: time.Now().Add(10 * time.Minute)}
	ov.mu.Unlock()

	respond(w, 200, a.enrichViability(r.Context(), p, places))
}
