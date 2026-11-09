package ui

import (
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/TrabalhoClimaLP/RepoClima/internal/domain"
	"github.com/TrabalhoClimaLP/RepoClima/internal/utils"
)

func TestMapPickingAfterZoomAndDrag(t *testing.T) {
	test.NewTempApp(t)
	center := domain.Coordinate{Lat: -15.7939, Lon: -47.8828}
	m := NewMap(nil, center)
	m.Resize(fyne.NewSize(800, 400))
	var picked domain.Coordinate
	m.OnPick = func(c domain.Coordinate) { picked = c }
	test.TapAt(m, fyne.NewPos(400, 200))
	if utils.DistanceM(center, picked) > 0.01 {
		t.Fatalf("center tap: %v", picked)
	}
	m.Zoom(1)
	m.Dragged(&fyne.DragEvent{Dragged: fyne.Delta{DX: 80, DY: 40}})
	m.DragEnd()
	test.TapAt(m, fyne.NewPos(480, 240))
	if utils.DistanceM(center, picked) > 0.01 {
		t.Fatalf("zoom/drag lost coordinate alignment: %v", picked)
	}
}

func TestMapInspectsWeatherAreaWithoutWarningPins(t *testing.T) {
	test.NewTempApp(t)
	center := domain.Coordinate{Lat: -15.8, Lon: -47.88}
	m := NewMap(nil, center)
	m.Resize(fyne.NewSize(800, 400))
	x, y := utils.WorldPixel(center, 0)
	m.SetArea(domain.WeatherArea{Left: x - .02, Top: y - .02, Right: x + .02, Bottom: y + .02, Columns: 1, Rows: 1, Cells: []domain.WeatherPoint{{Weather: &domain.Weather{TemperatureC: 24.5, CloudCoverPct: 10, IsDay: true, At: time.Now()}}}})
	var detail string
	m.OnInspect = func(text string) { detail = text }
	test.TapAt(m, fyne.NewPos(400, 200))
	if !strings.Contains(detail, "24 °C") && !strings.Contains(detail, "25 °C") {
		t.Errorf("area not inspected: %s", detail)
	}
	if img := m.render(800, 400); img.Bounds().Dx() != 800 {
		t.Error("map did not render")
	}
}
