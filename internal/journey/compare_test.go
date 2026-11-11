package journey

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/TrabalhoClimaLP/RepoClima/internal/domain"
)

var testDeparture = time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)

// Rota A: reta no equador. Rota B: desvio de ~55 km ao norte.
func routeA() domain.Route {
	return domain.Route{Points: []domain.Coordinate{{Lat: 0, Lon: 0}, {Lat: 0, Lon: 0.1}}, DistanceM: 11000, Duration: 10 * time.Minute}
}

func routeB() domain.Route {
	return domain.Route{Points: []domain.Coordinate{{Lat: 0, Lon: 0}, {Lat: 0.5, Lon: 0.05}, {Lat: 0, Lon: 0.1}}, DistanceM: 120000, Duration: 90 * time.Minute}
}

type fakeAlternatives struct {
	routes []domain.Route
	err    error
}

func (f fakeAlternatives) Routes(context.Context, domain.Coordinate, domain.Coordinate, int) ([]domain.Route, error) {
	return f.routes, f.err
}

type fakeForecast struct {
	calls atomic.Int32
	block bool
	fn    func(domain.Coordinate) (float64, error)
}

func (f *fakeForecast) ForecastAt(ctx context.Context, p domain.Coordinate, at time.Time) (domain.Weather, error) {
	f.calls.Add(1)
	if f.block {
		<-ctx.Done()
		return domain.Weather{}, ctx.Err()
	}
	mm, err := f.fn(p)
	if err != nil {
		return domain.Weather{}, err
	}
	return domain.Weather{Position: p, PrecipitationMM: mm, TemperatureC: 25, At: at}, nil
}

func rainNorth(p domain.Coordinate) (float64, error) {
	if p.Lat > 0.1 {
		return 2, nil
	}
	return 0, nil
}

var (
	cmpFrom = domain.Coordinate{}
	cmpTo   = domain.Coordinate{Lon: 0.1}
)

func TestCompareSingleRoute(t *testing.T) {
	c := NewComparer(fakeAlternatives{routes: []domain.Route{routeA()}}, &fakeForecast{fn: rainNorth})
	cmp, err := c.Compare(context.Background(), cmpFrom, cmpTo, testDeparture)
	if err != nil {
		t.Fatal(err)
	}
	if len(cmp.Options) != 1 || cmp.ActiveID != "r0" || !cmp.Options[0].Weather.Available() {
		t.Fatalf("unexpected comparison: %+v", cmp)
	}
}

func TestCompareAlternativesSameDeparture(t *testing.T) {
	c := NewComparer(fakeAlternatives{routes: []domain.Route{routeA(), routeB()}}, &fakeForecast{fn: rainNorth})
	cmp, err := c.Compare(context.Background(), cmpFrom, cmpTo, testDeparture)
	if err != nil {
		t.Fatal(err)
	}
	if len(cmp.Options) != 2 || cmp.Options[0].ID != "r0" || cmp.Options[1].ID != "r1" {
		t.Fatalf("wrong options: %+v", cmp.Options)
	}
	for _, o := range cmp.Options {
		if !o.Weather.Departure.Equal(testDeparture) {
			t.Errorf("%s: departure %v", o.ID, o.Weather.Departure)
		}
	}
	a, b := cmp.Options[0].Weather, cmp.Options[1].Weather
	if a.RainFraction != 0 || b.RainFraction <= a.RainFraction {
		t.Errorf("rain fractions: A=%v B=%v", a.RainFraction, b.RainFraction)
	}
}

func TestComparePartialWeatherFailure(t *testing.T) {
	fn := func(p domain.Coordinate) (float64, error) {
		if p.Lat > 0.4 {
			return 0, fmt.Errorf("offline")
		}
		return rainNorth(p)
	}
	c := NewComparer(fakeAlternatives{routes: []domain.Route{routeB()}}, &fakeForecast{fn: fn})
	cmp, err := c.Compare(context.Background(), cmpFrom, cmpTo, testDeparture)
	if err != nil {
		t.Fatal(err)
	}
	s := cmp.Options[0].Weather
	if !s.Partial || s.WithData == 0 || s.WithData >= s.Planned {
		t.Fatalf("expected partial summary: %+v", s)
	}
	if want := float64(s.RainSamples) / float64(s.WithData); s.RainFraction != want {
		t.Errorf("fraction %v must use only valid samples (%v)", s.RainFraction, want)
	}
}

func TestCompareTotalWeatherFailureKeepsRoute(t *testing.T) {
	fn := func(domain.Coordinate) (float64, error) { return 0, fmt.Errorf("offline") }
	c := NewComparer(fakeAlternatives{routes: []domain.Route{routeA()}}, &fakeForecast{fn: fn})
	cmp, err := c.Compare(context.Background(), cmpFrom, cmpTo, testDeparture)
	if err != nil {
		t.Fatal(err)
	}
	s := cmp.Options[0].Weather
	if s.Available() || s.Err == "" || s.Partial || len(cmp.Options[0].Route.Points) == 0 {
		t.Fatalf("route must stay selectable with an explicit error: %+v", s)
	}
}

func TestCompareReusesForecasts(t *testing.T) {
	forecast := &fakeForecast{fn: rainNorth}
	c := NewComparer(fakeAlternatives{routes: []domain.Route{routeA(), routeA()}}, forecast)
	if _, err := c.Compare(context.Background(), cmpFrom, cmpTo, testDeparture); err != nil {
		t.Fatal(err)
	}
	if n := forecast.calls.Load(); n == 0 || n > SamplesPerRoute {
		t.Errorf("expected at most %d provider calls for identical routes, got %d", SamplesPerRoute, n)
	}
}

func TestCompareCancellation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	c := NewComparer(fakeAlternatives{routes: []domain.Route{routeA()}}, &fakeForecast{block: true})
	done := make(chan error, 1)
	go func() {
		_, err := c.Compare(ctx, cmpFrom, cmpTo, testDeparture)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Error("cancellation must return an error, not partial results")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Compare did not stop after cancellation")
	}
}

func TestSelectSwitchesWithoutResidue(t *testing.T) {
	now := time.Now()
	cmp := domain.Comparison{ActiveID: "r0", Options: []domain.RouteOption{
		{ID: "r0", Route: routeA()},
		{ID: "r1", Route: routeB()},
	}}
	incidents := []domain.Incident{
		{ID: "onlyA", Position: domain.Coordinate{Lat: 0, Lon: 0.05}, ExpiresAt: now.Add(time.Hour)},
		{ID: "onlyB", Position: domain.Coordinate{Lat: 0.5, Lon: 0.05}, ExpiresAt: now.Add(time.Hour)},
	}
	cmp, j, err := Select(cmp, "r0", incidents, now)
	if err != nil || cmp.ActiveID != "r0" || len(j.Incidents) != 1 || j.Incidents[0].ID != "onlyA" {
		t.Fatalf("r0: %+v %v", j, err)
	}
	cmp, j, err = Select(cmp, "r1", incidents, now)
	if err != nil || cmp.ActiveID != "r1" || len(j.Incidents) != 1 || j.Incidents[0].ID != "onlyB" {
		t.Fatalf("r1 kept old results: %+v %v", j, err)
	}
	if len(j.Route.Points) != len(routeB().Points) {
		t.Error("route did not change")
	}
	if _, _, err := Select(cmp, "r9", incidents, now); err == nil {
		t.Error("unknown id must fail")
	}
}
