package utils

import (
	"fmt"
	"math"
	"time"

	"github.com/TrabalhoClimaLP/RepoClima/internal/domain"
)

func FormatCoordinate(c domain.Coordinate) string { return fmt.Sprintf("%.5f, %.5f", c.Lat, c.Lon) }

func FormatDistance(meters float64) string {
	if meters < 1000 {
		return fmt.Sprintf("%.0f m", meters)
	}
	return fmt.Sprintf("%.1f km", meters/1000)
}

func FormatDuration(d time.Duration) string {
	minutes := int(math.Ceil(d.Minutes()))
	if minutes < 60 {
		return fmt.Sprintf("%d min", minutes)
	}
	return fmt.Sprintf("%dh %02dmin", minutes/60, minutes%60)
}
