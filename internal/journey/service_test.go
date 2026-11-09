package journey

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/TrabalhoClimaLP/RepoClima/internal/domain"
)

type unavailableWeather struct{}

func (unavailableWeather) Current(context.Context, domain.Coordinate) (domain.Weather, error) {
	return domain.Weather{}, fmt.Errorf("offline")
}

func TestPartialWeatherAndIncidentAssociation(t *testing.T) {
	now := time.Now()
	provider := staticRouter{}
	from, to := domain.Coordinate{}, domain.Coordinate{Lon: 0.1}
	items := []domain.Incident{
		{ID: "near", Position: domain.Coordinate{Lat: 0.001, Lon: 0.05}, ExpiresAt: now.Add(time.Hour)},
		{ID: "far", Position: domain.Coordinate{Lat: 1, Lon: 0.05}, ExpiresAt: now.Add(time.Hour)},
		{ID: "expired", Position: from, ExpiresAt: now},
	}
	result, err := (Service{Router: provider, Weather: unavailableWeather{}}).Plan(context.Background(), from, to, items, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Weather) != 5 || len(result.Incidents) != 1 || result.Incidents[0].ID != "near" {
		t.Fatalf("wrong association: %+v", result)
	}
	for _, point := range result.Weather {
		if point.Weather != nil || point.Error == "" {
			t.Error("missing climate presented as a value")
		}
	}
}

type staticRouter struct{}

func (staticRouter) Route(ctx context.Context, from, to domain.Coordinate) (domain.Route, error) {
	if err := ctx.Err(); err != nil {
		return domain.Route{}, err
	}
	return domain.Route{Points: []domain.Coordinate{from, to}, DistanceM: 2500, Duration: 5 * time.Minute}, nil
}

func TestCoordinatesOutsideBrasiliaAndCancellation(t *testing.T) {
	service := Service{Router: staticRouter{}, Weather: unavailableWeather{}}
	from, to := domain.Coordinate{Lat: 48.8566, Lon: 2.3522}, domain.Coordinate{Lat: 48.8606, Lon: 2.3376}
	result, err := service.Plan(context.Background(), from, to, nil, time.Now())
	if err != nil || len(result.Weather) != 5 {
		t.Fatalf("outside Brasilia: %+v, %v", result, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := service.Plan(ctx, from, to, nil, time.Now()); err == nil {
		t.Error("cancel ignored")
	}
}
