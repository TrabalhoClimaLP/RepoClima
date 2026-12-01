package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type weatherResponse struct {
	Current struct {
		Time        *int64   `json:"time"`
		Interval    int      `json:"interval"`
		Temperature *float64 `json:"temperature_2m"`
		Code        *int     `json:"weather_code"`
		Rain        *float64 `json:"precipitation"`
		IsDay       *int     `json:"is_day"`
	} `json:"current"`
	Units struct {
		Temperature string `json:"temperature_2m"`
		Rain        string `json:"precipitation"`
	} `json:"current_units"`
	Hourly struct {
		Time       []int64    `json:"time"`
		Visibility []*float64 `json:"visibility"`
	} `json:"hourly"`
	HourlyUnits struct {
		Visibility string `json:"visibility"`
	} `json:"hourly_units"`
}

func decodeWeather(body weatherResponse) (WeatherData, error) {
	c := body.Current
	if c.Time == nil || c.Temperature == nil || c.Code == nil || c.Rain == nil || c.IsDay == nil || body.Units.Temperature != "°C" || body.Units.Rain != "mm" || *c.Rain < 0 || *c.Code < 0 || *c.Code > 99 || (*c.IsDay != 0 && *c.IsDay != 1) || c.Interval <= 0 {
		return WeatherData{}, errors.New("missing weather data or invalid units")
	}
	raining := isRaining(*c.Code, *c.Rain)
	data := WeatherData{TemperatureC: *c.Temperature, Code: *c.Code, Condition: condition(*c.Code, raining), PrecipitationMM: *c.Rain, Raining: raining, IntervalS: c.Interval, IsDay: *c.IsDay == 1, At: time.Unix(*c.Time, 0).UTC(), Source: primarySource}
	// Visibility is hourly model output. Keep its own timestamp and never replace
	// a missing observation with zero visibility or a made-up clear-sky value.
	best := int64(3601)
	if body.HourlyUnits.Visibility == "m" {
		for i, t := range body.Hourly.Time {
			if i >= len(body.Hourly.Visibility) || body.Hourly.Visibility[i] == nil || *body.Hourly.Visibility[i] < 0 {
				continue
			}
			delta := t - *c.Time
			if delta < 0 {
				delta = -delta
			}
			if delta < best {
				best = delta
				data.VisibilityM = body.Hourly.Visibility[i]
				at := time.Unix(t, 0).UTC()
				data.VisibilityAt = &at
			}
		}
	}
	return data, nil
}

// Cache individual positions, but query misses in batches of up to 25 locations.
// Four workers process batches; output order and per-point unknowns are preserved.
func (a *API) weatherPool(ctx context.Context, points []WeatherSample) []WeatherSample {
	result := append([]WeatherSample(nil), points...)
	missing := make([]int, 0, len(points))
	now := time.Now()
	a.weatherMu.Lock()
	for i, p := range points {
		cached, ok := a.weatherCache[weatherKey(p.Position)]
		if ok && now.Before(cached.expires) {
			data := cached.data
			result[i].Weather = &data
			result[i].Error = ""
		} else {
			missing = append(missing, i)
		}
	}
	a.weatherMu.Unlock()
	jobs := make(chan []int)
	var workers sync.WaitGroup
	for range min(a.workers, (len(missing)+24)/25) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for indices := range jobs {
				positions := make([]Coordinate, len(indices))
				for j, i := range indices {
					positions[j] = points[i].Position
				}
				values := a.weatherBatch(ctx, positions)
				for j, i := range indices {
					result[i].Weather = values[j].Weather
					result[i].Error = values[j].Error
				}
			}
		}()
	}
	for i := 0; i < len(missing); i += 25 {
		jobs <- missing[i:min(i+25, len(missing))]
	}
	close(jobs)
	workers.Wait()
	return result
}
func weatherKey(p Coordinate) string { return fmt.Sprintf("%.4f,%.4f", p.Lat, p.Lon) }

// Consulta os dois modelos e o radar em paralelo e guarda no cache o resultado
// consolidado. Se uma fonte falhar ou estourar o tempo, as outras respondem.
func (a *API) weatherBatch(ctx context.Context, points []Coordinate) []WeatherSample {
	result := make([]WeatherSample, len(points))
	for i, p := range points {
		result[i] = WeatherSample{Position: p, Error: "Clima indisponível neste trecho."}
	}
	child, cancel := context.WithTimeout(ctx, a.weatherTimeout)
	defer cancel()
	var primary []*WeatherData
	var second []*metHour
	var radar []radarObs
	var sources sync.WaitGroup
	sources.Add(3)
	go func() { defer sources.Done(); primary = a.openMeteoBatch(child, points) }()
	go func() { defer sources.Done(); second = a.metNorwayBatch(child, points) }()
	go func() { defer sources.Done(); radar = a.radarRainBatch(child, points) }()
	sources.Wait()
	now := time.Now()
	for i := range points {
		data := consolidate(primary[i], second[i], radar[i], now)
		if data == nil {
			continue
		}
		result[i].Weather = data
		result[i].Error = ""
		a.weatherMu.Lock()
		if len(a.weatherCache) > 5000 {
			clear(a.weatherCache)
		}
		a.weatherCache[weatherKey(points[i])] = weatherCacheEntry{*data, now.Add(time.Minute)}
		a.weatherMu.Unlock()
	}
	return result
}

// Fonte principal: um lote de até 25 pontos por requisição. nil = sem dado.
func (a *API) openMeteoBatch(ctx context.Context, points []Coordinate) []*WeatherData {
	result := make([]*WeatherData, len(points))
	select {
	case a.slots <- struct{}{}:
		defer func() { <-a.slots }()
	case <-ctx.Done():
		return result
	}
	lat, lon := make([]string, len(points)), make([]string, len(points))
	for i, p := range points {
		lat[i] = fmt.Sprintf("%.5f", p.Lat)
		lon[i] = fmt.Sprintf("%.5f", p.Lon)
	}
	query := url.Values{"latitude": {strings.Join(lat, ",")}, "longitude": {strings.Join(lon, ",")}, "current": {"temperature_2m,weather_code,precipitation,is_day"}, "hourly": {"visibility"}, "forecast_days": {"1"}, "timezone": {"GMT"}, "timeformat": {"unixtime"}}
	var raw json.RawMessage
	if err := a.get(ctx, strings.TrimRight(a.weatherURL, "/")+"/v1/forecast?"+query.Encode(), &raw); err != nil {
		return result
	}
	var bodies []weatherResponse
	trimmed := strings.TrimSpace(string(raw))
	if len(points) == 1 && strings.HasPrefix(trimmed, "{") {
		var body weatherResponse
		if json.Unmarshal(raw, &body) != nil {
			return result
		}
		bodies = []weatherResponse{body}
	} else if json.Unmarshal(raw, &bodies) != nil {
		return result
	}
	if len(bodies) != len(points) {
		return result
	}
	for i, body := range bodies {
		if data, err := decodeWeather(body); err == nil {
			result[i] = &data
		}
	}
	return result
}
func (a *API) weather(ctx context.Context, p Coordinate) (WeatherData, error) {
	result := a.weatherPool(ctx, []WeatherSample{{Position: p}})
	if result[0].Weather == nil {
		return WeatherData{}, errors.New(result[0].Error)
	}
	return *result[0].Weather, nil
}
func (a *API) refreshRouteWeather(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Samples []TrafficInput `json:"samples"`
	}
	if !decode(w, r, &body) {
		return
	}
	if len(body.Samples) < 1 || len(body.Samples) > 100 {
		fail(w, 400, "invalid_samples", "Consulte entre 1 e 100 pontos por lote.")
		return
	}
	samples := make([]WeatherSample, len(body.Samples))
	last := -1.0
	for i, p := range body.Samples {
		if !p.Position.valid() || math.IsNaN(p.DistanceM) || math.IsInf(p.DistanceM, 0) || p.DistanceM < last || p.DistanceM < 0 {
			fail(w, 400, "invalid_samples", "Pontos meteorológicos inválidos.")
			return
		}
		last = p.DistanceM
		samples[i] = WeatherSample{Position: p.Position, DistanceM: p.DistanceM}
	}
	data := a.weatherPool(r.Context(), samples)
	partial := false
	for _, point := range data {
		if point.Weather == nil {
			partial = true
		}
	}
	respond(w, 200, map[string]any{"weather": data, "partial": partial, "fetched_at": time.Now().UTC()})
}

// Choose density for the entire trip. Always include departure and destination;
// spacing is measured along road geometry rather than a straight endpoint line.
func spacedRouteSamples(geometry [][]float64, distanceM float64) []WeatherSample {
	spacing := 1000.0
	if distanceM > 100000 {
		spacing = 10000
	} else if distanceM > 25000 {
		spacing = 2500
	}
	cumulative := make([]float64, len(geometry))
	for i := 1; i < len(geometry); i++ {
		cumulative[i] = cumulative[i-1] + distance(Coordinate{geometry[i-1][1], geometry[i-1][0]}, Coordinate{geometry[i][1], geometry[i][0]})
	}
	total := cumulative[len(cumulative)-1]
	// The provider's measured road length determines the kilometre labels. The
	// same fraction of geometry determines the actual geographic sample position.
	targets := []float64{0}
	for target := spacing; target < distanceM-.01; target += spacing {
		targets = append(targets, target)
	}
	targets = append(targets, distanceM)
	result := make([]WeatherSample, len(targets))
	segment := 1
	for i, target := range targets {
		geometric := total * target / distanceM
		for segment < len(geometry)-1 && cumulative[segment] < geometric {
			segment++
		}
		length := cumulative[segment] - cumulative[segment-1]
		fraction := 0.0
		if length > 0 {
			fraction = (geometric - cumulative[segment-1]) / length
		}
		p, q := geometry[segment-1], geometry[segment]
		result[i] = WeatherSample{Position: Coordinate{p[1] + (q[1]-p[1])*fraction, p[0] + (q[0]-p[0])*fraction}, DistanceM: target}
	}
	result[0].Position = Coordinate{Lat: geometry[0][1], Lon: geometry[0][0]}
	last := geometry[len(geometry)-1]
	result[len(result)-1].Position = Coordinate{Lat: last[1], Lon: last[0]}

	return result
}
