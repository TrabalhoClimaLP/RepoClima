// Package domain contains the application models, without GUI dependencies.
package domain

import (
	"fmt"
	"math"
	"time"
)

type Coordinate struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

func (c Coordinate) Validate() error {
	if math.IsNaN(c.Lat) || math.IsNaN(c.Lon) || math.IsInf(c.Lat, 0) || math.IsInf(c.Lon, 0) || c.Lat < -90 || c.Lat > 90 || c.Lon < -180 || c.Lon > 180 {
		return fmt.Errorf("coordenada inválida: latitude entre -90 e 90; longitude entre -180 e 180")
	}
	return nil
}

type Place struct {
	Name     string
	Address  string
	Position Coordinate
}

type Route struct {
	Points    []Coordinate
	DistanceM float64
	Duration  time.Duration
	Source    string
}

type Weather struct {
	Position        Coordinate
	TemperatureC    float64
	PrecipitationMM float64
	WindKMH         float64
	At              time.Time
	Source          string
	CloudCoverPct   float64
	Code            int
	IsDay           bool
	Interval        time.Duration
}

type WeatherPoint struct {
	Position Coordinate
	Weather  *Weather
	Error    string
}

type IncidentKind string

const (
	SlowTraffic IncidentKind = "Lentidão"
	RoadBlock   IncidentKind = "Bloqueio"
	FloodReport IncidentKind = "Alagamento relatado"
)

func (k IncidentKind) Valid() bool {
	return k == SlowTraffic || k == RoadBlock || k == FloodReport
}

type Incident struct {
	ID          string       `json:"id"`
	Kind        IncidentKind `json:"kind"`
	Position    Coordinate   `json:"position"`
	Description string       `json:"description"`
	CreatedAt   time.Time    `json:"created_at"`
	ExpiresAt   time.Time    `json:"expires_at"`
}

// WeatherArea is a regular grid in Web Mercator. Unknown cells stay empty.
// Bounds use world pixels at zoom 0, allowing the layer to follow pan and zoom.
type WeatherArea struct {
	Left, Top, Right, Bottom float64
	Columns, Rows            int
	Cells                    []WeatherPoint
	FetchedAt                time.Time
}

type Journey struct {
	Route     Route
	Weather   []WeatherPoint
	Incidents []Incident
}
