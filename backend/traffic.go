package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Traffic is independent of routing: a traffic outage never discards a route.
// Flow measurements apply to the nearby TomTom segment, not the whole OSRM ETA.
type TrafficFlow struct {
	CurrentSpeedKMH     float64   `json:"current_speed_kmh"`
	FreeFlowSpeedKMH    float64   `json:"free_flow_speed_kmh"`
	CurrentTravelTimeS  float64   `json:"current_travel_time_s"`
	FreeFlowTravelTimeS float64   `json:"free_flow_travel_time_s"`
	Confidence          float64   `json:"confidence"`
	RoadClosure         bool      `json:"road_closure"`
	Severity            string    `json:"severity"`
	Geometry            Geometry  `json:"geometry"`
	QueriedAt           time.Time `json:"queried_at"`
}
type TrafficInput struct {
	Position  Coordinate `json:"position"`
	DistanceM float64    `json:"distance_m"`
}
type TrafficSample struct {
	TrafficInput
	Flow  *TrafficFlow `json:"flow"`
	Error string       `json:"error,omitempty"`
}
type TrafficReport struct {
	Provider  string          `json:"provider"`
	Status    string          `json:"status"`
	Samples   []TrafficSample `json:"samples"`
	FetchedAt time.Time       `json:"fetched_at"`
}
type flowEntry struct {
	value   TrafficFlow
	expires time.Time
}
type tileEntry struct {
	data    []byte
	expires time.Time
}
type TrafficClient struct {
	key, baseURL string
	api          *API
	slots        chan struct{}
	mu           sync.Mutex
	flows        map[string]flowEntry
	tiles        map[string]tileEntry
}

func newTrafficClient(a *API) *TrafficClient {
	return &TrafficClient{key: strings.TrimSpace(env("TOMTOM_API_KEY", "")), baseURL: strings.TrimRight(env("TOMTOM_URL", "https://api.tomtom.com"), "/"), api: a, slots: make(chan struct{}, 6), flows: make(map[string]flowEntry), tiles: make(map[string]tileEntry)}
}
func (c *TrafficClient) configured() bool { return c != nil && c.key != "" }
func (a *API) trafficStatus(w http.ResponseWriter, r *http.Request) {
	respond(w, 200, map[string]any{"configured": a.traffic.configured(), "provider": "TomTom", "tiles": "/api/traffic/tiles/{z}/{x}/{y}.png", "attribution": "© TomTom"})
}
func (c *TrafficClient) flow(ctx context.Context, p Coordinate) (TrafficFlow, error) {
	if !c.configured() {
		return TrafficFlow{}, errors.New("not_configured")
	}
	key := fmt.Sprintf("%.5f,%.5f", p.Lat, p.Lon)
	c.mu.Lock()
	cached, ok := c.flows[key]
	c.mu.Unlock()
	if ok && time.Now().Before(cached.expires) {
		return cached.value, nil
	}
	child, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-child.Done():
		return TrafficFlow{}, errors.New("unavailable")
	}
	query := url.Values{"key": {c.key}, "point": {key}, "unit": {"KMPH"}}
	var body struct {
		Data struct {
			Speed       *float64 `json:"currentSpeed"`
			FreeSpeed   *float64 `json:"freeFlowSpeed"`
			Time        *float64 `json:"currentTravelTime"`
			FreeTime    *float64 `json:"freeFlowTravelTime"`
			Confidence  *float64 `json:"confidence"`
			Closed      *bool    `json:"roadClosure"`
			Coordinates struct {
				Points []struct {
					Lat float64 `json:"latitude"`
					Lon float64 `json:"longitude"`
				} `json:"coordinate"`
			} `json:"coordinates"`
		} `json:"flowSegmentData"`
	}
	// Never return raw HTTP errors: provider URLs contain the server-only API key.
	if err := c.api.get(child, c.baseURL+"/traffic/services/4/flowSegmentData/relative0/16/json?"+query.Encode(), &body); err != nil {
		return TrafficFlow{}, errors.New("unavailable")
	}
	v := body.Data
	if v.Speed == nil || v.FreeSpeed == nil || v.Time == nil || v.FreeTime == nil || v.Confidence == nil || v.Closed == nil || *v.Speed < 0 || *v.FreeSpeed <= 0 || *v.Time < 0 || *v.FreeTime <= 0 || *v.Confidence < 0 || *v.Confidence > 1 || len(v.Coordinates.Points) < 2 {
		return TrafficFlow{}, errors.New("no_data")
	}
	geometry := Geometry{Type: "LineString", Coordinates: make([][]float64, 0, len(v.Coordinates.Points))}
	nearest := math.Inf(1)
	for _, point := range v.Coordinates.Points {
		coordinate := Coordinate{Lat: point.Lat, Lon: point.Lon}
		if !coordinate.valid() {
			return TrafficFlow{}, errors.New("no_data")
		}
		geometry.Coordinates = append(geometry.Coordinates, []float64{point.Lon, point.Lat})
	}
	// Coordinates are sometimes sparse. Measure against line segments rather than
	// vertices, so a long but correctly matched road is not classified as missing.
	for i := 1; i < len(geometry.Coordinates); i++ {
		nearest = min(nearest, distanceToSegment(p, geometry.Coordinates[i-1], geometry.Coordinates[i]))
	}
	if nearest > 100 {
		return TrafficFlow{}, errors.New("outside_coverage")
	}
	severity := "free"
	ratio := *v.Speed / *v.FreeSpeed
	if *v.Closed {
		severity = "closed"
	} else if ratio < .35 {
		severity = "heavy"
	} else if ratio < .75 {
		severity = "slow"
	}
	data := TrafficFlow{*v.Speed, *v.FreeSpeed, *v.Time, *v.FreeTime, *v.Confidence, *v.Closed, severity, geometry, time.Now().UTC()}
	c.mu.Lock()
	if len(c.flows) >= 512 {
		clear(c.flows)
	}
	c.flows[key] = flowEntry{data, time.Now().Add(60 * time.Second)}
	c.mu.Unlock()
	return data, nil
}
func distanceToSegment(p Coordinate, a, b []float64) float64 {
	scale := math.Cos(radians(p.Lat))
	r := 6371008.8
	ax, ay := radians(a[0]-p.Lon)*r*scale, radians(a[1]-p.Lat)*r
	bx, by := radians(b[0]-p.Lon)*r*scale, radians(b[1]-p.Lat)*r
	dx, dy := bx-ax, by-ay
	t := 0.0
	if dx*dx+dy*dy > 0 {
		t = max(0, min(1, -(ax*dx+ay*dy)/(dx*dx+dy*dy)))
	}
	return math.Hypot(ax+t*dx, ay+t*dy)
}
func (c *TrafficClient) report(ctx context.Context, points []TrafficInput) TrafficReport {
	report := TrafficReport{Provider: "TomTom", Status: "not_configured", Samples: []TrafficSample{}, FetchedAt: time.Now().UTC()}
	if !c.configured() {
		return report
	}
	report.Status = "available"
	report.Samples = make([]TrafficSample, len(points))
	child, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	jobs := make(chan int)
	var workers sync.WaitGroup
	for range min(3, len(points)) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for i := range jobs {
				item := TrafficSample{TrafficInput: points[i]}
				if child.Err() != nil {
					item.Error = "unavailable"
				} else {
					flow, err := c.flow(child, points[i].Position)
					if err != nil {
						item.Error = err.Error()
					} else {
						item.Flow = &flow
					}
				}
				report.Samples[i] = item
			}
		}()
	}
	for i := range points {
		jobs <- i
	}
	close(jobs)
	workers.Wait()
	known := 0
	for _, sample := range report.Samples {
		if sample.Flow != nil {
			known++
		}
	}
	if known == 0 {
		report.Status = "unavailable"
	} else if known < len(points) {
		report.Status = "partial"
	}
	return report
}
func (a *API) trafficRoute(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Samples []TrafficInput `json:"samples"`
	}
	if !decode(w, r, &body) {
		return
	}
	if len(body.Samples) < 1 || len(body.Samples) > 6 {
		fail(w, 400, "invalid_samples", "Consulte entre 1 e 6 trechos por vez.")
		return
	}
	previous := -1.0
	for _, sample := range body.Samples {
		if !sample.Position.valid() || math.IsNaN(sample.DistanceM) || math.IsInf(sample.DistanceM, 0) || sample.DistanceM < 0 || sample.DistanceM > 40_100_000 || sample.DistanceM < previous {
			fail(w, 400, "invalid_samples", "Pontos de trânsito inválidos.")
			return
		}
		previous = sample.DistanceM
	}
	respond(w, 200, a.traffic.report(r.Context(), body.Samples))
}
func (a *API) trafficTile(w http.ResponseWriter, r *http.Request) {
	if !a.traffic.configured() {
		fail(w, 503, "traffic_not_configured", "Trânsito indisponível no momento.")
		return
	}
	z, e1 := strconv.Atoi(r.PathValue("z"))
	x, e2 := strconv.Atoi(r.PathValue("x"))
	yText := r.PathValue("tile")
	if !strings.HasSuffix(yText, ".png") {
		fail(w, 400, "invalid_tile", "Tile inválido.")
		return
	}
	y, e3 := strconv.Atoi(strings.TrimSuffix(yText, ".png"))
	if e1 != nil || e2 != nil || e3 != nil || z < 0 || z > 22 || x < 0 || y < 0 || x >= 1<<z || y >= 1<<z {
		fail(w, 400, "invalid_tile", "Tile inválido.")
		return
	}
	c := a.traffic
	key := fmt.Sprintf("%d/%d/%d", z, x, y)
	c.mu.Lock()
	cached, ok := c.tiles[key]
	c.mu.Unlock()
	if ok && time.Now().Before(cached.expires) {
		writeTrafficTile(w, cached.data)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-ctx.Done():
		fail(w, 504, "traffic_timeout", "O trânsito demorou para responder.")
		return
	}
	query := url.Values{"key": {c.key}, "tileSize": {"256"}}
	address := c.baseURL + "/traffic/map/4/tile/flow/relative0/" + key + ".png?" + query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		fail(w, 502, "traffic_unavailable", "Trânsito indisponível.")
		return
	}
	request.Header.Set("Accept", "image/png")
	request.Header.Set("User-Agent", userAgent)
	response, err := a.http.Do(request)
	if err != nil {
		fail(w, 502, "traffic_unavailable", "Trânsito indisponível.")
		return
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		fail(w, 502, "traffic_unavailable", "Trânsito indisponível. Tente atualizar.")
		return
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, (2<<20)+1))
	if err != nil || len(data) > 2<<20 || !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		fail(w, 502, "traffic_unavailable", "Camada de trânsito indisponível.")
		return
	}
	c.mu.Lock()
	if len(c.tiles) >= 256 {
		clear(c.tiles)
	}
	c.tiles[key] = tileEntry{data, time.Now().Add(60 * time.Second)}
	c.mu.Unlock()
	writeTrafficTile(w, data)
}
func writeTrafficTile(w http.ResponseWriter, data []byte) {
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=60")
	w.WriteHeader(200)
	_, _ = w.Write(data)
}
