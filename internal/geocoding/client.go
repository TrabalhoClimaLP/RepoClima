// Package geocoding searches places by explicit user submission (not keystrokes).
package geocoding

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TrabalhoClimaLP/RepoClima/internal/domain"
	"github.com/TrabalhoClimaLP/RepoClima/internal/utils"
)

type cached struct {
	places []domain.Place
	at     time.Time
}

type Client struct {
	BaseURL string
	HTTP    *http.Client
	mu      sync.Mutex
	next    time.Time
	cache   map[string]cached
}

// Search serializes requests and caches repeated queries to respect the public
// Nominatim service's maximum of one request per second, including cancellations.
func (c *Client) Search(ctx context.Context, query string, center domain.Coordinate) ([]domain.Place, error) {
	query = strings.TrimSpace(query)
	if len([]rune(query)) < 3 {
		return nil, fmt.Errorf("digite pelo menos 3 caracteres para buscar")
	}
	if len([]rune(query)) > 200 {
		return nil, fmt.Errorf("use no máximo 200 caracteres na busca")
	}
	if err := center.Validate(); err != nil {
		return nil, err
	}
	key := fmt.Sprintf("%s|%.2f|%.2f", strings.ToLower(query), center.Lat, center.Lon)
	c.mu.Lock()
	defer c.mu.Unlock()
	if value, ok := c.cache[key]; ok && time.Since(value.at) < 10*time.Minute {
		return append([]domain.Place(nil), value.places...), nil
	}
	if wait := time.Until(c.next); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.next = time.Now().Add(1100 * time.Millisecond)
	values := url.Values{"q": {query}, "format": {"jsonv2"}, "limit": {"6"}, "addressdetails": {"1"}, "accept-language": {"pt-BR"}, "bounded": {"0"}}
	// The viewbox is only a ranking hint. Searches can find any country/city.
	left, right := max(-180, center.Lon-0.35), min(180, center.Lon+0.35)
	values.Set("viewbox", fmt.Sprintf("%.5f,%.5f,%.5f,%.5f", left, min(85, center.Lat+0.25), right, max(-85, center.Lat-0.25)))
	var response []struct {
		Name, Lat, Lon string
		DisplayName    string                                                                     `json:"display_name"`
		Address        struct{ City, Town, Village, Municipality, Suburb, State, Country string } `json:"address"`
	}
	if err := utils.GetJSON(ctx, c.HTTP, strings.TrimRight(c.BaseURL, "/")+"/search?"+values.Encode(), &response); err != nil {
		return nil, fmt.Errorf("buscar local: %w", err)
	}
	var places []domain.Place
	for _, result := range response {
		lat, a := strconv.ParseFloat(result.Lat, 64)
		lon, b := strconv.ParseFloat(result.Lon, 64)
		position := domain.Coordinate{Lat: lat, Lon: lon}
		if a != nil || b != nil || position.Validate() != nil {
			continue
		}
		name := strings.TrimSpace(result.Name)
		if name == "" {
			name, _, _ = strings.Cut(result.DisplayName, ",")
		}
		if name == "" {
			continue
		}
		city := result.Address.City
		if city == "" {
			city = result.Address.Town
		}
		if city == "" {
			city = result.Address.Village
		}
		if city == "" {
			city = result.Address.Municipality
		}
		var parts []string
		seen := make(map[string]bool)
		for _, part := range []string{result.Address.Suburb, city, result.Address.State, result.Address.Country} {
			if part != "" && !seen[part] {
				parts = append(parts, part)
				seen[part] = true
			}
		}
		address := strings.Join(parts, " · ")
		if address == "" {
			address = result.DisplayName
		}
		places = append(places, domain.Place{Name: name, Address: address, Position: position})
	}
	if c.cache == nil {
		c.cache = make(map[string]cached)
	}
	if len(c.cache) >= 100 {
		clear(c.cache)
	}
	c.cache[key] = cached{places: places, at: time.Now()}
	return append([]domain.Place(nil), places...), nil
}
