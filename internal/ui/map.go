package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/widget"
	"github.com/fogleman/gg"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"

	"github.com/TrabalhoClimaLP/RepoClima/internal/domain"
	"github.com/TrabalhoClimaLP/RepoClima/internal/maptiles"
	"github.com/TrabalhoClimaLP/RepoClima/internal/utils"
	"github.com/TrabalhoClimaLP/RepoClima/internal/weather"
)

var routeColor = color.NRGBA{R: 26, G: 155, B: 220, A: 255}

type mapState struct {
	center      domain.Coordinate
	zoom        int
	journey     domain.Journey
	area        domain.WeatherArea
	showWeather bool
	selection   *domain.Coordinate
	size        fyne.Size
}

// Map is a native Go map: vector basemap, weather areas and a road route.
type Map struct {
	widget.BaseWidget
	mu            sync.RWMutex
	state         mapState
	tiles         *maptiles.Cache
	raster        *canvas.Raster
	OnPick        func(domain.Coordinate)
	OnInspect     func(string)
	OnViewChanged func()
}

func NewMap(tiles *maptiles.Cache, center domain.Coordinate) *Map {
	m := &Map{tiles: tiles, state: mapState{center: center, zoom: 13, showWeather: true}}
	m.ExtendBaseWidget(m)
	m.raster = canvas.NewRaster(m.render)
	return m
}

func (m *Map) CreateRenderer() fyne.WidgetRenderer { return &mapRenderer{m: m} }

type mapRenderer struct{ m *Map }

func (r *mapRenderer) Layout(size fyne.Size) {
	r.m.mu.Lock()
	changed := r.m.state.size != size
	r.m.state.size = size
	r.m.mu.Unlock()
	r.m.raster.Resize(size)
	if changed {
		r.m.viewChanged()
	}
}
func (r *mapRenderer) MinSize() fyne.Size           { return fyne.NewSize(800, 580) }
func (r *mapRenderer) Refresh()                     { r.m.raster.Refresh() }
func (r *mapRenderer) Objects() []fyne.CanvasObject { return []fyne.CanvasObject{r.m.raster} }
func (r *mapRenderer) Destroy()                     {}
func (m *Map) snapshot() mapState                   { m.mu.RLock(); defer m.mu.RUnlock(); return m.state }
func (m *Map) viewChanged() {
	if m.OnViewChanged != nil {
		m.OnViewChanged()
	}
}
func (m *Map) Center() domain.Coordinate { return m.snapshot().center }
func (m *Map) Focus(c domain.Coordinate) {
	m.mu.Lock()
	m.state.center = c
	m.state.zoom = 14
	m.mu.Unlock()
	m.Refresh()
	m.viewChanged()
}
func (m *Map) SetJourney(value domain.Journey) {
	m.mu.Lock()
	m.state.journey = value
	m.mu.Unlock()
	m.Fit()
	m.Refresh()
}
func (m *Map) SetArea(area domain.WeatherArea) {
	m.mu.Lock()
	m.state.area = area
	m.mu.Unlock()
	m.Refresh()
}
func (m *Map) SetWeatherVisible(visible bool) {
	m.mu.Lock()
	m.state.showWeather = visible
	m.mu.Unlock()
	m.Refresh()
}
func (m *Map) SetSelection(c domain.Coordinate) {
	m.mu.Lock()
	m.state.selection = &c
	m.mu.Unlock()
	m.Refresh()
}

func (m *Map) ViewBounds() (float64, float64, float64, float64) {
	s := m.snapshot()
	x, y := utils.WorldPixel(s.center, 0)
	factor := math.Exp2(float64(s.zoom))
	halfWidth, halfHeight := float64(max(1, s.size.Width))/factor/2, float64(max(1, s.size.Height))/factor/2
	return x - halfWidth, max(0, y-halfHeight), x + halfWidth, min(256, y+halfHeight)
}

func (m *Map) Fit() {
	m.mu.Lock()
	points := m.state.journey.Route.Points
	if len(points) == 0 {
		m.mu.Unlock()
		return
	}
	minLat, maxLat, minLon, maxLon := points[0].Lat, points[0].Lat, points[0].Lon, points[0].Lon
	for _, p := range points {
		lon := points[0].Lon + utils.WrapLongitude(p.Lon-points[0].Lon)
		minLat, maxLat = min(minLat, p.Lat), max(maxLat, p.Lat)
		minLon, maxLon = min(minLon, lon), max(maxLon, lon)
	}
	center := domain.Coordinate{Lat: (minLat + maxLat) / 2, Lon: utils.WrapLongitude((minLon + maxLon) / 2)}
	width, height := max(300, m.state.size.Width-460), max(300, m.state.size.Height-190)
	m.state.zoom = 2
	for z := 17; z >= 2; z-- {
		x1, y1 := utils.WorldPixel(domain.Coordinate{Lat: minLat, Lon: minLon}, z)
		x2, y2 := utils.WorldPixel(domain.Coordinate{Lat: maxLat, Lon: maxLon}, z)
		if math.Abs(x2-x1) <= float64(width) && math.Abs(y2-y1) <= float64(height) {
			m.state.zoom = z
			break
		}
	}
	cx, cy := utils.WorldPixel(center, m.state.zoom)
	// The floating search card occupies the left side; fit into the open map.
	m.state.center = utils.FromWorldPixel(cx-175, cy-10, m.state.zoom)
	m.mu.Unlock()
	m.Refresh()
	m.viewChanged()
}
func (m *Map) Zoom(delta int) {
	m.mu.Lock()
	m.state.zoom = max(3, min(18, m.state.zoom+delta))
	m.mu.Unlock()
	m.Refresh()
	m.viewChanged()
}
func (m *Map) Scrolled(e *fyne.ScrollEvent) {
	if e.Scrolled.DY > 0 {
		m.Zoom(1)
	} else if e.Scrolled.DY < 0 {
		m.Zoom(-1)
	}
}
func (m *Map) Dragged(e *fyne.DragEvent) {
	m.mu.Lock()
	x, y := utils.WorldPixel(m.state.center, m.state.zoom)
	m.state.center = utils.FromWorldPixel(x-float64(e.Dragged.DX), y-float64(e.Dragged.DY), m.state.zoom)
	m.mu.Unlock()
	m.Refresh()
}
func (m *Map) DragEnd() { m.viewChanged() }
func (m *Map) Tapped(e *fyne.PointEvent) {
	s := m.snapshot()
	cx, cy := utils.WorldPixel(s.center, s.zoom)
	position := utils.FromWorldPixel(cx+float64(e.Position.X-s.size.Width/2), cy+float64(e.Position.Y-s.size.Height/2), s.zoom)
	m.SetSelection(position)
	if m.OnPick != nil {
		m.OnPick(position)
	}
	if m.OnInspect != nil {
		x, y := utils.WorldPixel(position, 0)
		if w, ok := weather.SampleArea(s.area, x, y); ok {
			m.OnInspect(fmt.Sprintf("%s · %.0f °C · chuva %.1f mm · vento %.0f km/h · %s", weather.Condition(w), w.TemperatureC, w.PrecipitationMM, w.WindKMH, w.At.Local().Format("15:04")))
		} else {
			m.OnInspect("Condições desta área ainda indisponíveis. Selecione Atualizar clima para tentar novamente.")
		}
	}
}

func screenPoint(c domain.Coordinate, s mapState, width, height float64) (float64, float64) {
	cx, cy := utils.WorldPixel(s.center, s.zoom)
	x, y := utils.WorldPixel(c, s.zoom)
	world := 256 * math.Exp2(float64(s.zoom))
	dx := x - cx
	if dx > world/2 {
		dx -= world
	}
	if dx < -world/2 {
		dx += world
	}
	return width/2 + dx*width/float64(max(1, s.size.Width)), height/2 + (y-cy)*height/float64(max(1, s.size.Height))
}

func (m *Map) render(width, height int) image.Image {
	width, height = max(1, width), max(1, height)
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	s := m.snapshot()
	sx, sy := float64(width)/float64(max(1, s.size.Width)), float64(height)/float64(max(1, s.size.Height))
	scale := (sx + sy) / 2
	draw.Draw(img, img.Bounds(), image.NewUniform(color.NRGBA{R: 241, G: 245, B: 243, A: 255}), image.Point{}, draw.Src)
	cx, cy := utils.WorldPixel(s.center, s.zoom)
	left, top := cx-float64(s.size.Width)/2, cy-float64(s.size.Height)/2
	loaded := 0
	if m.tiles != nil {
		n := 1 << s.zoom
		for ty := int(math.Floor(top / 256)); float64(ty*256) < top+float64(s.size.Height); ty++ {
			if ty < 0 || ty >= n {
				continue
			}
			for tx := int(math.Floor(left / 256)); float64(tx*256) < left+float64(s.size.Width); tx++ {
				tile := m.tiles.Get(s.zoom, (tx%n+n)%n, ty, func() { fyne.Do(func() { m.Refresh() }) })
				if tile == nil {
					continue
				}
				loaded++
				x, y := float64(tx*256)-left, float64(ty*256)-top
				rect := image.Rect(int(math.Round(x*sx)), int(math.Round(y*sy)), int(math.Round((x+256)*sx)), int(math.Round((y+256)*sy)))
				xdraw.ApproxBiLinear.Scale(img, rect, tile, tile.Bounds(), draw.Src, nil)
			}
		}
	}
	dc := gg.NewContextForRGBA(img)
	parsed, _ := opentype.Parse(goregular.TTF)
	face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: 13 * scale, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return img
	}
	defer face.Close()
	dc.SetFontFace(face)
	if s.showWeather && len(s.area.Cells) > 0 {
		drawWeatherLayer(dc, s, width, height, scale)
	}
	if loaded == 0 {
		dc.SetHexColor("#60798a")
		dc.DrawStringAnchored("Carregando mapa… verifique a conexão se ele não aparecer.", float64(width)*.65, float64(height)*.45, .5, .5)
	}
	points := s.journey.Route.Points
	if len(points) > 1 {
		for pass := range 3 {
			thickness := 14.0
			dc.SetRGBA(.10, .28, .40, .10)
			if pass == 1 {
				thickness = 10
				dc.SetHexColor("#ffffff")
			}
			if pass == 2 {
				thickness = 6
				dc.SetHexColor("#159cdb")
			}
			dc.SetLineWidth(thickness * scale)
			dc.SetLineCapRound()
			dc.SetLineJoinRound()
			for i, p := range points {
				x, y := screenPoint(p, s, float64(width), float64(height))
				if i == 0 {
					dc.MoveTo(x, y)
				} else {
					dc.LineTo(x, y)
				}
			}
			dc.Stroke()
		}
		for i, c := range []domain.Coordinate{points[0], points[len(points)-1]} {
			x, y := screenPoint(c, s, float64(width), float64(height))
			drawPlacePin(dc, x, y, scale, []string{"A", "B"}[i], i == 1)
		}
	}
	if s.selection != nil {
		x, y := screenPoint(*s.selection, s, float64(width), float64(height))
		dc.SetRGBA(.09, .61, .86, .15)
		dc.DrawCircle(x, y, 11*scale)
		dc.Fill()
		dc.SetHexColor("#ffffff")
		dc.DrawCircle(x, y, 5*scale)
		dc.Fill()
		dc.SetHexColor("#159cdb")
		dc.DrawCircle(x, y, 3*scale)
		dc.Fill()
	}
	return dc.Image()
}

func drawPlacePin(dc *gg.Context, x, y, scale float64, letter string, destination bool) {
	dc.Push()
	defer dc.Pop()
	dc.Translate(x, y)
	dc.Scale(scale, scale)
	dc.SetRGBA(.1, .25, .35, .12)
	dc.DrawEllipse(0, 3, 13, 4)
	dc.Fill()
	dc.MoveTo(0, 0)
	dc.CubicTo(-7, -9, -17, -14, -17, -26)
	dc.CubicTo(-17, -48, 17, -48, 17, -26)
	dc.CubicTo(17, -14, 7, -9, 0, 0)
	dc.ClosePath()
	if destination {
		dc.SetHexColor("#163c50")
	} else {
		dc.SetHexColor("#159cdb")
	}
	dc.FillPreserve()
	dc.SetHexColor("#ffffff")
	dc.SetLineWidth(3)
	dc.Stroke()
	dc.SetHexColor("#ffffff")
	dc.DrawStringAnchored(letter, 0, -26, .5, .5)
}
