// Package utils provides shared geographic, formatting and HTTP helpers.
package utils

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/TrabalhoClimaLP/RepoClima/internal/domain"
)

const earthRadiusM = 6371008.8

func radians(degrees float64) float64 { return degrees * math.Pi / 180 }

func WrapLongitude(lon float64) float64 { return math.Mod(math.Mod(lon+180, 360)+360, 360) - 180 }

func DistanceM(a, b domain.Coordinate) float64 {
	dLat, dLon := radians(b.Lat-a.Lat), radians(WrapLongitude(b.Lon-a.Lon))
	h := math.Pow(math.Sin(dLat/2), 2) + math.Cos(radians(a.Lat))*math.Cos(radians(b.Lat))*math.Pow(math.Sin(dLon/2), 2)
	return 2 * earthRadiusM * math.Asin(math.Sqrt(min(1, max(0, h))))
}

// SampleRoute spaces samples by cumulative distance, preserving both endpoints.
func SampleRoute(points []domain.Coordinate, count int) []domain.Coordinate {
	if len(points) == 0 || count <= 0 {
		return nil
	}
	if len(points) == 1 || count == 1 {
		return []domain.Coordinate{points[0]}
	}
	cumulative := make([]float64, len(points))
	for i := 1; i < len(points); i++ {
		cumulative[i] = cumulative[i-1] + DistanceM(points[i-1], points[i])
	}
	total := cumulative[len(cumulative)-1]
	if total < 0.01 {
		return []domain.Coordinate{points[0]}
	}
	out := make([]domain.Coordinate, 0, count)
	segment := 1
	for i := 0; i < count; i++ {
		target := total * float64(i) / float64(count-1)
		for segment < len(points)-1 && cumulative[segment] < target {
			segment++
		}
		a, b := points[segment-1], points[segment]
		length := cumulative[segment] - cumulative[segment-1]
		fraction := 0.0
		if length > 0 {
			fraction = (target - cumulative[segment-1]) / length
		}
		out = append(out, domain.Coordinate{Lat: a.Lat + (b.Lat-a.Lat)*fraction, Lon: WrapLongitude(a.Lon + WrapLongitude(b.Lon-a.Lon)*fraction)})
	}
	out[0], out[len(out)-1] = points[0], points[len(points)-1]
	return out
}

// DistanceToRouteM uses a local metric projection for each segment. The MVP uses
// a 300 m proximity threshold; this is not map matching to an individual road.
func DistanceToRouteM(p domain.Coordinate, route []domain.Coordinate) float64 {
	best := math.Inf(1)
	for i, a := range route {
		best = min(best, DistanceM(p, a))
		if i == 0 {
			continue
		}
		b := route[i-1]
		scale := math.Cos(radians(p.Lat))
		ax, ay := radians(WrapLongitude(a.Lon-p.Lon))*earthRadiusM*scale, radians(a.Lat-p.Lat)*earthRadiusM
		bx, by := radians(WrapLongitude(b.Lon-p.Lon))*earthRadiusM*scale, radians(b.Lat-p.Lat)*earthRadiusM
		dx, dy := bx-ax, by-ay
		if length := dx*dx + dy*dy; length > 0 {
			t := max(0, min(1, -(ax*dx+ay*dy)/length))
			best = min(best, math.Hypot(ax+t*dx, ay+t*dy))
		}
	}
	return best
}

func ParseCoordinate(value string) (domain.Coordinate, error) {
	parts := strings.Split(value, ",")
	if len(parts) != 2 {
		return domain.Coordinate{}, fmt.Errorf("use latitude, longitude com ponto decimal (ex.: -15.7939, -47.8828)")
	}
	lat, errLat := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	lon, errLon := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if errLat != nil || errLon != nil {
		return domain.Coordinate{}, fmt.Errorf("latitude e longitude precisam ser números com ponto decimal")
	}
	c := domain.Coordinate{Lat: lat, Lon: lon}
	return c, c.Validate()
}

// WorldPixel projects WGS84 coordinates into the Web Mercator tile plane.
func WorldPixel(c domain.Coordinate, zoom int) (float64, float64) {
	size := 256 * math.Exp2(float64(zoom))
	lat := radians(max(-85.05112878, min(85.05112878, c.Lat)))
	return (c.Lon + 180) / 360 * size, (1 - math.Asinh(math.Tan(lat))/math.Pi) / 2 * size
}

func FromWorldPixel(x, y float64, zoom int) domain.Coordinate {
	size := 256 * math.Exp2(float64(zoom))
	y = max(0, min(size, y))
	return domain.Coordinate{Lat: math.Atan(math.Sinh(math.Pi*(1-2*y/size))) * 180 / math.Pi, Lon: WrapLongitude(x/size*360 - 180)}
}
