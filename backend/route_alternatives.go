package main

import (
	"context"
	"errors"
	"math"
	"time"
)

const (
	maxAlternativeRoutes = 3
	rainRateEpsilon      = 1e-6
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

// RouteSelection descreve o resultado da avaliação climática entre rotas alternativas.
type RouteSelection struct {
	AvoidRain             bool    `json:"avoid_rain"`
	AlternativesEvaluated int     `json:"alternatives_evaluated"`
	SelectedIndex         int     `json:"selected_index"`
	AvoidedRain           bool    `json:"avoided_rain"`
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
	index   int
	route   Route
	weather []WeatherSample
	score   routeWeatherScore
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

// betterRouteCandidate retorna true se a for preferível a b quando avoid_rain estiver ativo.
func betterRouteCandidate(a, b evaluatedRoute) bool {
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

// evaluateRouteAlternatives amostra cada rota candidata, consulta o clima em paralelo
// via weatherPool (deduplicando pontos compartilhados) e escolhe o melhor trajeto.
func (a *API) evaluateRouteAlternatives(ctx context.Context, candidates []Route, minSamples int, avoidRain bool) (Route, []WeatherSample, *RouteSelection) {
	if !avoidRain || len(candidates) <= 1 {
		selected := candidates[0]
		samples := a.weatherPool(ctx, routeSamples(selected, minSamples))
		if !avoidRain {
			return selected, samples, nil
		}
		score := scoreRouteWeather(samples, a.currentTime())
		return selected, samples, &RouteSelection{
			AvoidRain:             true,
			AlternativesEvaluated: len(candidates),
			SelectedIndex:         0,
			AvoidedRain:           false,
			RainPoints:            score.RainPoints,
			UnknownPoints:         score.UnknownPoints,
			TotalRainRateMMH:      math.Round(score.TotalRainRateMMH*100) / 100,
		}
	}

	if len(candidates) > maxAlternativeRoutes {
		candidates = candidates[:maxAlternativeRoutes]
	}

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
	now := a.currentTime()
	evaluated := make([]evaluatedRoute, len(candidates))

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
		evaluated[i] = evaluatedRoute{
			index:   i,
			route:   candidates[i],
			weather: samples,
			score:   scoreRouteWeather(samples, now),
		}
	}

	best := evaluated[0]
	for _, candidate := range evaluated[1:] {
		if betterRouteCandidate(candidate, best) {
			best = candidate
		}
	}

	primaryScore := evaluated[0].score
	avoidedRain := best.index != 0 && primaryScore.RainPoints > 0 && (best.score.RainPoints < primaryScore.RainPoints ||
		(best.score.RainPoints == primaryScore.RainPoints && best.score.TotalRainRateMMH+rainRateEpsilon < primaryScore.TotalRainRateMMH))

	return best.route, best.weather, &RouteSelection{
		AvoidRain:             true,
		AlternativesEvaluated: len(evaluated),
		SelectedIndex:         best.index,
		AvoidedRain:           avoidedRain,
		RainPoints:            best.score.RainPoints,
		UnknownPoints:         best.score.UnknownPoints,
		TotalRainRateMMH:      math.Round(best.score.TotalRainRateMMH*100) / 100,
	}
}
