package journey

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/TrabalhoClimaLP/RepoClima/internal/domain"
	"github.com/TrabalhoClimaLP/RepoClima/internal/utils"
)

type Router interface {
	Route(context.Context, domain.Coordinate, domain.Coordinate) (domain.Route, error)
}
type WeatherProvider interface {
	Current(context.Context, domain.Coordinate) (domain.Weather, error)
}

const ProximityM = 300.0

type Service struct {
	Router  Router
	Weather WeatherProvider
}

func (s Service) Plan(ctx context.Context, from, to domain.Coordinate, incidents []domain.Incident, now time.Time) (domain.Journey, error) {
	if err := from.Validate(); err != nil {
		return domain.Journey{}, err
	}
	if err := to.Validate(); err != nil {
		return domain.Journey{}, err
	}
	if utils.DistanceM(from, to) < 1 {
		return domain.Journey{}, fmt.Errorf("origem e destino precisam ser diferentes")
	}
	route, err := s.Router.Route(ctx, from, to)
	if err != nil {
		return domain.Journey{}, fmt.Errorf("consultar rota: %w", err)
	}
	if len(route.Points) < 2 {
		return domain.Journey{}, fmt.Errorf("rota sem geometria suficiente")
	}
	samples := utils.SampleRoute(route.Points, 5)
	result := domain.Journey{Route: route, Weather: make([]domain.WeatherPoint, len(samples))}
	if batch, ok := s.Weather.(interface {
		CurrentMany(context.Context, []domain.Coordinate) ([]domain.WeatherPoint, error)
	}); ok {
		points, err := batch.CurrentMany(ctx, samples)
		if ctx.Err() != nil {
			return domain.Journey{}, ctx.Err()
		}
		if err == nil && len(points) == len(samples) {
			result.Weather = points
		} else {
			message := "resposta meteorológica incompleta"
			if err != nil {
				message = err.Error()
			}
			for i, sample := range samples {
				result.Weather[i] = domain.WeatherPoint{Position: sample, Error: message}
			}
		}
		result.Incidents = Nearby(incidents, route, now)
		return result, nil
	}
	// Two concurrent requests at most. Each worker owns a different result index.
	var workers sync.WaitGroup
	jobs := make(chan int)
	for range 2 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for i := range jobs {
				point := domain.WeatherPoint{Position: samples[i]}
				data, err := s.Weather.Current(ctx, samples[i])
				if err != nil {
					point.Error = err.Error()
				} else {
					point.Weather = &data
				}
				result.Weather[i] = point
			}
		}()
	}
	for i := range samples {
		jobs <- i
	}
	close(jobs)
	workers.Wait()
	if err := ctx.Err(); err != nil {
		return domain.Journey{}, err
	}
	result.Incidents = Nearby(incidents, route, now)
	return result, nil
}

func Nearby(items []domain.Incident, route domain.Route, now time.Time) []domain.Incident {
	var result []domain.Incident
	for _, item := range items {
		if item.ExpiresAt.After(now) && utils.DistanceToRouteM(item.Position, route.Points) <= ProximityM {
			result = append(result, item)
		}
	}
	return result
}
