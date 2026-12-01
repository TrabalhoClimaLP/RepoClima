package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
)

const (
	maxAlternativeRoutes = 3
	rainRateEpsilon      = 1e-6
	minTrafficConfidence = 0.3
	maxTrafficDataAge    = 2 * time.Minute
)

type osrmRoutePayload struct {
	Geometry Geometry `json:"geometry"`
	Distance float64  `json:"distance"`
	Duration float64  `json:"duration"`
	Legs     []struct {
		Steps []struct {
			Name     string  `json:"name"`
			Distance float64 `json:"distance"`
			Duration float64 `json:"duration"`
			Maneuver struct {
				Location []float64 `json:"location"`
				Type     string    `json:"type"`
				Modifier string    `json:"modifier"`
				Exit     int       `json:"exit"`
			} `json:"maneuver"`
		} `json:"steps"`
	} `json:"legs"`
}

// RouteSelection descreve o resultado da avaliação de interdições e clima entre rotas alternativas.
type RouteSelection struct {
	AvoidRain             bool    `json:"avoid_rain"`
	AlternativesEvaluated int     `json:"alternatives_evaluated"`
	SelectedIndex         int     `json:"selected_index"`
	AvoidedRain           bool    `json:"avoided_rain"`
	AvoidedClosure        bool    `json:"avoided_closure"`
	ClosedSegments        int     `json:"closed_segments"`
	RainPoints            int     `json:"rain_points"`
	UnknownPoints         int     `json:"unknown_points"`
	TotalRainRateMMH      float64 `json:"total_rain_rate_mmh"`
}

type routeWeatherScore struct {
	RainPoints       int
	DryPoints        int
	UnknownPoints    int
	KnownPoints      int
	TotalRainRateMMH float64
	MaxRainRateMMH   float64
}

type evaluatedRoute struct {
	index          int
	route          Route
	weather        []WeatherSample
	score          routeWeatherScore
	traffic        TrafficReport
	closedSegments int
}

func parseOSRMRoute(raw osrmRoutePayload) (Route, error) {
	if raw.Distance <= 0 || raw.Duration <= 0 || raw.Duration > 365*86400 || raw.Geometry.Type != "LineString" || len(raw.Geometry.Coordinates) < 2 {
		return Route{}, errors.New("incomplete route")
	}
	for _, pair := range raw.Geometry.Coordinates {
		if len(pair) != 2 || !(Coordinate{Lat: pair[1], Lon: pair[0]}).valid() {
			return Route{}, errors.New("invalid geometry")
		}
	}
	route := Route{
		Geometry:  raw.Geometry,
		DistanceM: raw.Distance,
		DurationS: raw.Duration,
		Steps:     []Maneuver{},
	}
	along := 0.0
	for _, leg := range raw.Legs {
		for _, step := range leg.Steps {
			if len(step.Maneuver.Location) != 2 {
				return Route{}, errors.New("invalid maneuver")
			}
			p := Coordinate{Lat: step.Maneuver.Location[1], Lon: step.Maneuver.Location[0]}
			if !p.valid() {
				return Route{}, errors.New("invalid maneuver position")
			}
			route.Steps = append(route.Steps, Maneuver{
				Position:  p,
				Type:      step.Maneuver.Type,
				Modifier:  step.Maneuver.Modifier,
				Exit:      step.Maneuver.Exit,
				Road:      step.Name,
				DistanceM: step.Distance,
				DurationS: step.Duration,
				AlongM:    along,
			})
			along += step.Distance
		}
	}
	return route, nil
}

func routeSamples(route Route, minSamples int) []WeatherSample {
	samples := spacedRouteSamples(route.Geometry.Coordinates, route.DistanceM)
	if minSamples > len(samples) {
		samples = sampleRoute(route.Geometry.Coordinates, minSamples)
	}
	return samples
}

func routeTrafficInputs(route Route, weatherCount int) []TrafficInput {
	count := min(6, max(3, weatherCount))
	sampled := sampleRoute(route.Geometry.Coordinates, count)
	points := make([]TrafficInput, 0, len(sampled))
	for _, point := range sampled {
		points = append(points, TrafficInput{Position: point.Position, DistanceM: point.DistanceM})
	}
	return points
}

func weatherSampleState(sample WeatherSample, now time.Time) string {
	if sample.Weather == nil {
		return "unknown"
	}
	maxAge := maxWeatherAge
	if interval := time.Duration(sample.Weather.IntervalS) * time.Second; interval > maxAge {
		maxAge = interval
	}
	if !now.IsZero() && (sample.Weather.At.IsZero() || now.Sub(sample.Weather.At) > maxAge) {
		return "unknown"
	}
	if sample.Weather.Raining {
		return "rain"
	}
	return "dry"
}

func isClosedTrafficSample(sample TrafficSample, now time.Time) bool {
	if sample.Flow == nil || sample.Flow.Confidence < minTrafficConfidence {
		return false
	}
	if !now.IsZero() && !sample.Flow.QueriedAt.IsZero() && now.Sub(sample.Flow.QueriedAt) > maxTrafficDataAge {
		return false
	}
	return sample.Flow.RoadClosure || sample.Flow.Severity == "closed"
}

func countClosedSegments(report TrafficReport, now time.Time) int {
	closed := 0
	for _, sample := range report.Samples {
		if isClosedTrafficSample(sample, now) {
			closed++
		}
	}
	return closed
}

func rainRateMMH(w *WeatherData) float64 {
	if w == nil || !w.Raining || w.IntervalS <= 0 || w.PrecipitationMM <= 0 {
		return 0
	}
	return w.PrecipitationMM * 3600 / float64(w.IntervalS)
}

func scoreRouteWeather(samples []WeatherSample, now time.Time) routeWeatherScore {
	var score routeWeatherScore
	for _, s := range samples {
		switch weatherSampleState(s, now) {
		case "rain":
			score.RainPoints++
			score.KnownPoints++
			rate := rainRateMMH(s.Weather)
			score.TotalRainRateMMH += rate
			if rate > score.MaxRainRateMMH {
				score.MaxRainRateMMH = rate
			}
		case "dry":
			score.DryPoints++
			score.KnownPoints++
		default:
			score.UnknownPoints++
		}
	}
	return score
}

func (s routeWeatherScore) tier() int {
	switch {
	case s.RainPoints == 0 && s.UnknownPoints == 0 && s.KnownPoints > 0:
		return 0 // Seca confirmada em todos os trechos
	case s.RainPoints == 0 && s.KnownPoints > 0:
		return 1 // Sem chuva detectada, com pontos sem dados
	case s.RainPoints > 0:
		return 2 // Chuva detectada (desempata por menor exposição)
	default:
		return 3 // Nenhum dado climático válido
	}
}

// betterRouteCandidate compara dois trajetos considerando primeiro vias fechadas
// (TomTom) e, quando avoid_rain estiver ativo, exposição à chuva.
func betterRouteCandidate(a, b evaluatedRoute) bool {
	return betterRouteCandidateWithMode(a, b, true)
}

func betterRouteCandidateWithMode(a, b evaluatedRoute, avoidRain bool) bool {
	if a.closedSegments != b.closedSegments {
		return a.closedSegments < b.closedSegments
	}
	if avoidRain {
		if ta, tb := a.score.tier(), b.score.tier(); ta != tb {
			return ta < tb
		}
		switch a.score.tier() {
		case 1:
			if a.score.UnknownPoints != b.score.UnknownPoints {
				return a.score.UnknownPoints < b.score.UnknownPoints
			}
		case 2:
			if a.score.RainPoints != b.score.RainPoints {
				return a.score.RainPoints < b.score.RainPoints
			}
			if math.Abs(a.score.TotalRainRateMMH-b.score.TotalRainRateMMH) > rainRateEpsilon {
				return a.score.TotalRainRateMMH < b.score.TotalRainRateMMH
			}
			if math.Abs(a.score.MaxRainRateMMH-b.score.MaxRainRateMMH) > rainRateEpsilon {
				return a.score.MaxRainRateMMH < b.score.MaxRainRateMMH
			}
			if a.score.UnknownPoints != b.score.UnknownPoints {
				return a.score.UnknownPoints < b.score.UnknownPoints
			}
		}
	}
	if a.route.DurationS != b.route.DurationS {
		return a.route.DurationS < b.route.DurationS
	}
	if a.route.DistanceM != b.route.DistanceM {
		return a.route.DistanceM < b.route.DistanceM
	}
	return a.index < b.index
}

func (a *API) currentTime() time.Time {
	if a.now != nil {
		return a.now()
	}
	return time.Now().UTC()
}

func (a *API) weatherForCandidates(ctx context.Context, candidates []Route, minSamples int) [][]WeatherSample {
	samplesByRoute := make([][]WeatherSample, len(candidates))
	routeRefs := make([][]int, len(candidates))
	uniqueIndex := make(map[string]int)
	uniqueSamples := make([]WeatherSample, 0)

	for i, candidate := range candidates {
		samples := routeSamples(candidate, minSamples)
		samplesByRoute[i] = samples
		refs := make([]int, len(samples))
		for j, s := range samples {
			key := weatherKey(s.Position)
			idx, ok := uniqueIndex[key]
			if !ok {
				idx = len(uniqueSamples)
				uniqueIndex[key] = idx
				uniqueSamples = append(uniqueSamples, WeatherSample{Position: s.Position})
			}
			refs[j] = idx
		}
		routeRefs[i] = refs
	}

	resolved := a.weatherPool(ctx, uniqueSamples)
	for i, refs := range routeRefs {
		samples := samplesByRoute[i]
		for j, idx := range refs {
			if resolved[idx].Weather != nil {
				data := *resolved[idx].Weather
				samples[j].Weather = &data
				samples[j].Error = ""
			} else {
				samples[j].Weather = nil
				samples[j].Error = resolved[idx].Error
			}
		}
	}
	return samplesByRoute
}

func (a *API) trafficReportsForCandidates(ctx context.Context, candidates []Route, minSamples int) []TrafficReport {
	reports := make([]TrafficReport, len(candidates))
	fetchedAt := time.Now().UTC()
	if !a.traffic.configured() {
		for i := range reports {
			reports[i] = TrafficReport{
				Provider:  "TomTom",
				Status:    "not_configured",
				Samples:   []TrafficSample{},
				FetchedAt: fetchedAt,
			}
		}
		return reports
	}

	inputsByRoute := make([][]TrafficInput, len(candidates))
	refsByRoute := make([][]int, len(candidates))
	uniqueIndex := make(map[string]int)
	uniqueCoords := make([]Coordinate, 0)

	for i, candidate := range candidates {
		weatherCount := len(routeSamples(candidate, minSamples))
		inputs := routeTrafficInputs(candidate, weatherCount)
		inputsByRoute[i] = inputs
		refs := make([]int, len(inputs))
		for j, input := range inputs {
			key := fmt.Sprintf("%.5f,%.5f", input.Position.Lat, input.Position.Lon)
			idx, ok := uniqueIndex[key]
			if !ok {
				idx = len(uniqueCoords)
				uniqueIndex[key] = idx
				uniqueCoords = append(uniqueCoords, input.Position)
			}
			refs[j] = idx
		}
		refsByRoute[i] = refs
	}

	resolvedFlow := make([]*TrafficFlow, len(uniqueCoords))
	resolvedErr := make([]string, len(uniqueCoords))
	child, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	jobs := make(chan int)
	var workers sync.WaitGroup
	for range min(4, len(uniqueCoords)) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for idx := range jobs {
				if child.Err() != nil {
					resolvedErr[idx] = "unavailable"
					continue
				}
				flow, err := a.traffic.flow(child, uniqueCoords[idx])
				if err != nil {
					resolvedErr[idx] = err.Error()
				} else {
					copyFlow := flow
					resolvedFlow[idx] = &copyFlow
				}
			}
		}()
	}
	for idx := range uniqueCoords {
		jobs <- idx
	}
	close(jobs)
	workers.Wait()

	fetchedAt = time.Now().UTC()
	for i, inputs := range inputsByRoute {
		samples := make([]TrafficSample, len(inputs))
		known := 0
		for j, input := range inputs {
			idx := refsByRoute[i][j]
			item := TrafficSample{TrafficInput: input, Error: resolvedErr[idx]}
			if resolvedFlow[idx] != nil {
				copyFlow := *resolvedFlow[idx]
				item.Flow = &copyFlow
				known++
			}
			samples[j] = item
		}
		status := "available"
		if known == 0 {
			status = "unavailable"
		} else if known < len(samples) {
			status = "partial"
		}
		reports[i] = TrafficReport{
			Provider:  "TomTom",
			Status:    status,
			Samples:   samples,
			FetchedAt: fetchedAt,
		}
	}
	return reports
}

// selectBestRoute avalia interdições viárias (TomTom) e, quando avoidRain estiver ativo,
// a exposição à chuva entre as rotas alternativas do OSRM.
func (a *API) selectBestRoute(ctx context.Context, candidates []Route, minSamples int, avoidRain bool, simulated func(Route) bool) (Route, []WeatherSample, TrafficReport, *RouteSelection) {
	closedOn := func(route Route, report TrafficReport, now time.Time) int {
		n := countClosedSegments(report, now)
		if simulated != nil && simulated(route) {
			n++
		}
		return n
	}
	if len(candidates) > maxAlternativeRoutes {
		candidates = candidates[:maxAlternativeRoutes]
	}

	// Sem filtro de chuva: verifica a rota principal em paralelo e só consulta
	// tráfego das alternativas se houver via fechada na rota principal.
	if !avoidRain {
		primary := candidates[0]
		samples0 := routeSamples(primary, minSamples)
		trafficPoints0 := routeTrafficInputs(primary, len(samples0))

		var weather0 []WeatherSample
		var traffic0 TrafficReport
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); weather0 = a.weatherPool(ctx, samples0) }()
		go func() { defer wg.Done(); traffic0 = a.traffic.report(ctx, trafficPoints0) }()
		wg.Wait()

		now := a.currentTime()
		closed0 := closedOn(primary, traffic0, now)
		if closed0 == 0 || len(candidates) <= 1 {
			if closed0 > 0 {
				score0 := scoreRouteWeather(weather0, now)
				return primary, weather0, traffic0, &RouteSelection{
					AvoidRain:             false,
					AlternativesEvaluated: len(candidates),
					SelectedIndex:         0,
					AvoidedRain:           false,
					AvoidedClosure:        false,
					ClosedSegments:        closed0,
					RainPoints:            score0.RainPoints,
					UnknownPoints:         score0.UnknownPoints,
					TotalRainRateMMH:      math.Round(score0.TotalRainRateMMH*100) / 100,
				}
			}
			return primary, weather0, traffic0, nil
		}

		altTraffic := a.trafficReportsForCandidates(ctx, candidates[1:], minSamples)
		evaluated := make([]evaluatedRoute, len(candidates))
		evaluated[0] = evaluatedRoute{
			index:          0,
			route:          primary,
			weather:        weather0,
			traffic:        traffic0,
			closedSegments: closed0,
		}
		for i := 1; i < len(candidates); i++ {
			report := altTraffic[i-1]
			evaluated[i] = evaluatedRoute{
				index:          i,
				route:          candidates[i],
				traffic:        report,
				closedSegments: closedOn(candidates[i], report, now),
			}
		}

		best := evaluated[0]
		for _, candidate := range evaluated[1:] {
			if betterRouteCandidateWithMode(candidate, best, false) {
				best = candidate
			}
		}

		bestWeather := weather0
		if best.index != 0 {
			bestWeather = a.weatherPool(ctx, routeSamples(best.route, minSamples))
		}
		bestScore := scoreRouteWeather(bestWeather, now)
		avoidedClosure := best.index != 0 && best.closedSegments < closed0

		return best.route, bestWeather, best.traffic, &RouteSelection{
			AvoidRain:             false,
			AlternativesEvaluated: len(evaluated),
			SelectedIndex:         best.index,
			AvoidedRain:           false,
			AvoidedClosure:        avoidedClosure,
			ClosedSegments:        best.closedSegments,
			RainPoints:            bestScore.RainPoints,
			UnknownPoints:         bestScore.UnknownPoints,
			TotalRainRateMMH:      math.Round(bestScore.TotalRainRateMMH*100) / 100,
		}
	}

	// Com filtro de chuva ativo: avalia clima e interdições viárias em paralelo.
	var weatherByRoute [][]WeatherSample
	var trafficByRoute []TrafficReport
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); weatherByRoute = a.weatherForCandidates(ctx, candidates, minSamples) }()
	go func() { defer wg.Done(); trafficByRoute = a.trafficReportsForCandidates(ctx, candidates, minSamples) }()
	wg.Wait()

	now := a.currentTime()
	evaluated := make([]evaluatedRoute, len(candidates))
	for i, candidate := range candidates {
		evaluated[i] = evaluatedRoute{
			index:          i,
			route:          candidate,
			weather:        weatherByRoute[i],
			score:          scoreRouteWeather(weatherByRoute[i], now),
			traffic:        trafficByRoute[i],
			closedSegments: closedOn(candidate, trafficByRoute[i], now),
		}
	}

	best := evaluated[0]
	for _, candidate := range evaluated[1:] {
		if betterRouteCandidateWithMode(candidate, best, true) {
			best = candidate
		}
	}

	primary := evaluated[0]
	avoidedClosure := best.index != 0 && primary.closedSegments > 0 && best.closedSegments < primary.closedSegments
	avoidedRain := best.index != 0 && primary.score.RainPoints > 0 && (best.score.RainPoints < primary.score.RainPoints ||
		(best.score.RainPoints == primary.score.RainPoints && best.score.TotalRainRateMMH+rainRateEpsilon < primary.score.TotalRainRateMMH))

	return best.route, best.weather, best.traffic, &RouteSelection{
		AvoidRain:             true,
		AlternativesEvaluated: len(evaluated),
		SelectedIndex:         best.index,
		AvoidedRain:           avoidedRain,
		AvoidedClosure:        avoidedClosure,
		ClosedSegments:        best.closedSegments,
		RainPoints:            best.score.RainPoints,
		UnknownPoints:         best.score.UnknownPoints,
		TotalRainRateMMH:      math.Round(best.score.TotalRainRateMMH*100) / 100,
	}
}

// simulatedClosure returns the closure the demonstration mode asked for, or nil.
func simulatedClosure(kind string) func(Route) bool {
	if kind != "eixao" {
		return nil
	}
	return usesEixao
}

// usesEixao reports whether OSRM routes the trip along the Eixo Rodoviário
// (the Eixão), named "Eixo Rodoviário Norte/Sul" in the route's steps.
func usesEixao(route Route) bool {
	for _, step := range route.Steps {
		if strings.Contains(strings.ToLower(step.Road), "eixo rodoviário") {
			return true
		}
	}
	return false
}
