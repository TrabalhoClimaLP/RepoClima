package journey

import (
	"context"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/TrabalhoClimaLP/RepoClima/internal/domain"
	"github.com/TrabalhoClimaLP/RepoClima/internal/utils"
)

const (
	MaxOptions             = 3
	SamplesPerRoute        = 5
	RainThresholdMM        = 0.1 // precipitação mínima para contar como chuva
	maxConcurrentForecasts = 4
	cacheStepDeg           = 0.05 // ~5,5 km: coordenadas próximas dividem a consulta
)

// AlternativesRouter é satisfeito por *routing.Client.
type AlternativesRouter interface {
	Routes(ctx context.Context, from, to domain.Coordinate, max int) ([]domain.Route, error)
}

// ForecastProvider é o contrato com a issue #4: previsão do modelo para um
// ponto e horário. Ajuste o nome/assinatura ao que a #4 publicar.
type ForecastProvider interface {
	ForecastAt(ctx context.Context, p domain.Coordinate, at time.Time) (domain.Weather, error)
}

type Comparer struct {
	Router   AlternativesRouter
	Forecast ForecastProvider
	cache    *forecastCache
	sem      chan struct{}
}

func NewComparer(r AlternativesRouter, f ForecastProvider) *Comparer {
	return &Comparer{Router: r, Forecast: f, cache: newForecastCache(), sem: make(chan struct{}, maxConcurrentForecasts)}
}

// Compare pede as rotas e calcula o resumo de clima de cada uma com o mesmo
// horário de saída. Se ctx for cancelado, devolve o erro e nenhum resultado parcial.
func (c *Comparer) Compare(ctx context.Context, from, to domain.Coordinate, departure time.Time) (domain.Comparison, error) {
	if err := from.Validate(); err != nil {
		return domain.Comparison{}, err
	}
	if err := to.Validate(); err != nil {
		return domain.Comparison{}, err
	}
	if utils.DistanceM(from, to) < 1 {
		return domain.Comparison{}, fmt.Errorf("origem e destino precisam ser diferentes")
	}
	routes, err := c.Router.Routes(ctx, from, to, MaxOptions)
	if err != nil {
		return domain.Comparison{}, fmt.Errorf("consultar rotas: %w", err)
	}
	if len(routes) == 0 {
		return domain.Comparison{}, fmt.Errorf("nenhuma rota disponível")
	}
	if len(routes) > MaxOptions {
		routes = routes[:MaxOptions]
	}
	for _, r := range routes {
		if len(r.Points) < 2 {
			return domain.Comparison{}, fmt.Errorf("rota sem geometria suficiente")
		}
	}
	options := make([]domain.RouteOption, len(routes))
	var wg sync.WaitGroup
	for i, route := range routes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			options[i] = domain.RouteOption{
				ID:      fmt.Sprintf("r%d", i),
				Route:   route,
				Weather: c.summarizeRoute(ctx, route, departure),
			}
		}()
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return domain.Comparison{}, err
	}
	return domain.Comparison{Departure: departure, Options: options, ActiveID: options[0].ID}, nil
}

func (c *Comparer) summarizeRoute(ctx context.Context, route domain.Route, departure time.Time) domain.RouteWeatherSummary {
	samples := utils.SampleRoute(route.Points, SamplesPerRoute)
	points := make([]domain.WeatherPoint, len(samples))
	var wg sync.WaitGroup
	for i, p := range samples {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Hora estimada de passagem: saída + duração × posição relativa
			// da amostra (assume amostras igualmente espaçadas, com extremos).
			fraction := 0.0
			if len(samples) > 1 {
				fraction = float64(i) / float64(len(samples)-1)
			}
			at := departure.Add(time.Duration(fraction * float64(route.Duration)))
			points[i] = c.forecastPoint(ctx, p, at)
		}()
	}
	wg.Wait()
	return summarize(departure, points)
}

func (c *Comparer) forecastPoint(ctx context.Context, p domain.Coordinate, at time.Time) domain.WeatherPoint {
	point := domain.WeatherPoint{Position: p}
	weather, err := c.cache.get(ctx, p, at, func() (domain.Weather, error) {
		select {
		case c.sem <- struct{}{}:
			defer func() { <-c.sem }()
		case <-ctx.Done():
			return domain.Weather{}, ctx.Err()
		}
		return c.Forecast.ForecastAt(ctx, p, at)
	})
	if err != nil {
		point.Error = err.Error()
		return point
	}
	point.Weather = &weather
	return point
}

func summarize(departure time.Time, points []domain.WeatherPoint) domain.RouteWeatherSummary {
	s := domain.RouteWeatherSummary{Departure: departure, Planned: len(points), Points: points}
	var tempSum float64
	firstErr := ""
	for _, p := range points {
		if p.Weather == nil {
			if firstErr == "" {
				firstErr = p.Error
			}
			continue
		}
		s.WithData++
		tempSum += p.Weather.TemperatureC
		if p.Weather.PrecipitationMM >= RainThresholdMM {
			s.RainSamples++
		}
		s.MaxPrecipMM = math.Max(s.MaxPrecipMM, p.Weather.PrecipitationMM)
	}
	if s.WithData > 0 {
		s.RainFraction = float64(s.RainSamples) / float64(s.WithData)
		s.AvgTempC = tempSum / float64(s.WithData)
	} else {
		s.Err = "previsão indisponível"
		if firstErr != "" {
			s.Err += ": " + firstErr
		}
	}
	s.Partial = s.WithData > 0 && s.WithData < s.Planned
	return s
}

// Select troca a rota ativa. O Journey é montado do zero a partir da opção
// escolhida (rota, clima e ocorrências a até ProximityM), sem reaproveitar
// nada da seleção anterior.
func Select(cmp domain.Comparison, id string, incidents []domain.Incident, now time.Time) (domain.Comparison, domain.Journey, error) {
	option, ok := cmp.Option(id)
	if !ok {
		return cmp, domain.Journey{}, fmt.Errorf("rota %q não existe na comparação", id)
	}
	cmp.ActiveID = id
	return cmp, domain.Journey{
		Route:     option.Route,
		Weather:   option.Weather.Points,
		Incidents: Nearby(incidents, option.Route, now),
	}, nil
}

type cacheKey struct {
	lat, lon int
	hour     int64
}

type cacheEntry struct {
	done    chan struct{}
	weather domain.Weather
	err     error
}

type forecastCache struct {
	mu      sync.Mutex
	entries map[cacheKey]*cacheEntry
}

func newForecastCache() *forecastCache { return &forecastCache{entries: map[cacheKey]*cacheEntry{}} }

// get reaproveita resultados da mesma célula (~0,05°) e hora cheia. Chamadas
// simultâneas à mesma chave esperam a primeira. Falhas não ficam em cache.
func (fc *forecastCache) get(ctx context.Context, p domain.Coordinate, at time.Time, load func() (domain.Weather, error)) (domain.Weather, error) {
	key := cacheKey{
		lat:  int(math.Round(p.Lat / cacheStepDeg)),
		lon:  int(math.Round(p.Lon / cacheStepDeg)),
		hour: at.UTC().Truncate(time.Hour).Unix(),
	}
	fc.mu.Lock()
	if e, ok := fc.entries[key]; ok {
		fc.mu.Unlock()
		select {
		case <-e.done:
			return e.weather, e.err
		case <-ctx.Done():
			return domain.Weather{}, ctx.Err()
		}
	}
	e := &cacheEntry{done: make(chan struct{})}
	fc.entries[key] = e
	fc.mu.Unlock()

	e.weather, e.err = load()
	if e.err != nil {
		fc.mu.Lock()
		delete(fc.entries, key)
		fc.mu.Unlock()
	}
	close(e.done)
	return e.weather, e.err
}
