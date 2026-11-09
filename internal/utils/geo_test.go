package utils

import (
	"math"
	"testing"

	"github.com/TrabalhoClimaLP/RepoClima/internal/domain"
)

func TestCoordinateValidationAndProjection(t *testing.T) {
	for _, value := range []string{"NaN, 0", "0, +Inf", "91, 0", "0, -181", "Brasília", "1, 2, 3"} {
		if _, err := ParseCoordinate(value); err == nil {
			t.Errorf("accepted %q", value)
		}
	}
	for _, c := range []domain.Coordinate{{Lat: -15.7939, Lon: -47.8828}, {Lat: 48.8566, Lon: 2.3522}, {Lat: -33.8688, Lon: 151.2093}} {
		x, y := WorldPixel(c, 14)
		roundtrip := FromWorldPixel(x, y, 14)
		if DistanceM(c, roundtrip) > 0.001 {
			t.Errorf("projection roundtrip: %v -> %v", c, roundtrip)
		}
	}
}

func TestSamplingUsesDistanceAndPreservesEndpoints(t *testing.T) {
	points := []domain.Coordinate{{Lat: 0, Lon: 0}, {Lat: 0, Lon: 0.001}, {Lat: 0, Lon: 0.1}}
	samples := SampleRoute(points, 5)
	if len(samples) != 5 || samples[0] != points[0] || samples[4] != points[2] {
		t.Fatalf("invalid samples: %v", samples)
	}
	if math.Abs(samples[2].Lon-0.05) > 0.00001 {
		t.Errorf("midpoint follows vertex count, not distance: %v", samples[2])
	}
	if len(SampleRoute([]domain.Coordinate{points[0], points[0]}, 5)) != 1 {
		t.Error("duplicate points not collapsed")
	}
	dateline := SampleRoute([]domain.Coordinate{{Lat: 0, Lon: 179.9}, {Lat: 0, Lon: -179.9}}, 3)
	if math.Abs(math.Abs(dateline[1].Lon)-180) > 0.00001 {
		t.Errorf("dateline interpolation: %v", dateline)
	}
}

func TestProximityUsesSegmentInterior(t *testing.T) {
	route := []domain.Coordinate{{Lat: 0, Lon: 0}, {Lat: 0, Lon: 0.1}}
	if d := DistanceToRouteM(domain.Coordinate{Lat: 0.001, Lon: 0.05}, route); d < 110 || d > 112 {
		t.Errorf("distance to segment: %f", d)
	}
	if d := DistanceToRouteM(domain.Coordinate{Lat: 0.01, Lon: 0.05}, route); d < 1000 {
		t.Errorf("far point classified near: %f", d)
	}
}
