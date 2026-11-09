package maptiles

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"image"
	"io"
	"math"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fogleman/gg"
	"github.com/paulmach/orb"
	"github.com/paulmach/orb/encoding/mvt"
	"github.com/paulmach/orb/geojson"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"

	"github.com/TrabalhoClimaLP/RepoClima/internal/utils"
)

type vectorSource struct {
	mu            sync.Mutex
	rawMu         sync.Mutex
	url, template string
	maxZoom       int
}

// NewVector renders real OpenMapTiles vector geometry using a native Go style.
// No browser, JavaScript runtime or API key is involved.
func NewVector(dir, tileJSON string) *Cache {
	c := New(dir, "repoclima-vector-light-v1|"+tileJSON)
	c.vector = &vectorSource{url: tileJSON}
	return c
}

func (s *vectorSource) info(ctx context.Context, client *http.Client) (string, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.template != "" {
		return s.template, s.maxZoom, nil
	}
	var info struct {
		Tiles   []string `json:"tiles"`
		MaxZoom int      `json:"maxzoom"`
	}
	if err := utils.GetJSON(ctx, client, s.url, &info); err != nil {
		return "", 0, err
	}
	if len(info.Tiles) == 0 || info.MaxZoom < 1 || info.MaxZoom > 20 {
		return "", 0, fmt.Errorf("fonte vetorial inválida")
	}
	s.template, s.maxZoom = info.Tiles[0], info.MaxZoom
	return s.template, s.maxZoom, nil
}

func (s *vectorSource) fetch(ctx context.Context, client *http.Client, dir string, task job) (image.Image, time.Time, error) {
	template, maxZoom, err := s.info(ctx, client)
	if err != nil {
		return nil, time.Time{}, err
	}
	z := min(task.z, maxZoom)
	factor := 1 << (task.z - z)
	x, y := task.x/factor, task.y/factor
	address := strings.NewReplacer("{z}", strconv.Itoa(z), "{x}", strconv.Itoa(x), "{y}", strconv.Itoa(y)).Replace(template)
	revision := fmt.Sprintf("%x", sha256.Sum256([]byte(template)))[:12]
	path := filepath.Join(dir, fmt.Sprintf("raw-%s-%d-%d-%d.pbf", revision, z, x, y))
	// Child tiles at high zoom share one cached parent. Serializing only raw
	// retrieval avoids duplicate downloads while allowing parallel rendering.
	s.rawMu.Lock()
	data, expiry, err := fetchBytes(ctx, client, address, path, 8<<20)
	s.rawMu.Unlock()
	if err != nil {
		return nil, time.Time{}, err
	}
	if len(data) > 2 && data[0] == 0x1f && data[1] == 0x8b {
		reader, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, time.Time{}, err
		}
		data, err = io.ReadAll(io.LimitReader(reader, 32<<20))
		reader.Close()
		if err != nil || len(data) >= 32<<20 {
			return nil, time.Time{}, fmt.Errorf("tile vetorial comprimido inválido")
		}
	}
	layers, err := mvt.Unmarshal(data)
	if err != nil {
		return nil, time.Time{}, err
	}
	img, err := renderVector(layers, task.z, factor, task.x%factor, task.y%factor)
	return img, expiry, err
}

func renderVector(layers mvt.Layers, zoom, factor, childX, childY int) (image.Image, error) {
	const pixels = 512
	dc := gg.NewContext(pixels, pixels)
	dc.SetHexColor("#f3f5f3")
	dc.Clear()
	index := make(map[string]*mvt.Layer)
	for _, layer := range layers {
		if layer.Extent > 0 {
			index[layer.Name] = layer
		}
	}
	project := func(layer *mvt.Layer, p orb.Point) (float64, float64) {
		return (p[0]/float64(layer.Extent)*float64(factor) - float64(childX)) * pixels, (p[1]/float64(layer.Extent)*float64(factor) - float64(childY)) * pixels
	}
	fill := func(name, defaultColor string, choose func(*geojson.Feature) string) {
		layer := index[name]
		if layer == nil {
			return
		}
		for _, feature := range layer.Features {
			shade := defaultColor
			if choose != nil {
				shade = choose(feature)
			}
			if shade == "" {
				continue
			}
			dc.SetHexColor(shade)
			pathGeometry(dc, feature.Geometry, func(p orb.Point) (float64, float64) { return project(layer, p) })
			dc.SetFillRule(gg.FillRuleEvenOdd)
			dc.Fill()
		}
	}
	fill("landcover", "", func(f *geojson.Feature) string {
		switch text(f, "class") {
		case "wood", "grass", "farmland":
			return "#e4eddf"
		}
		return ""
	})
	fill("landuse", "", func(f *geojson.Feature) string {
		switch text(f, "class") {
		case "park", "recreation_ground", "cemetery":
			return "#dcebd7"
		case "residential":
			return "#f0f2f0"
		case "commercial", "industrial":
			return "#ebeef0"
		case "hospital", "school", "university":
			return "#e7edf1"
		}
		return ""
	})
	fill("park", "#dbead6", nil)
	fill("water", "#b8dae7", nil)
	if zoom >= 14 {
		fill("building", "#dde3e4", nil)
	}
	if layer := index["transportation"]; layer != nil {
		for pass := range 2 {
			for _, f := range layer.Features {
				class := text(f, "class")
				width := roadWidth(class, zoom) * 2
				if width == 0 {
					continue
				}
				shade := "#ffffff"
				if pass == 0 {
					width += 2.3
					shade = "#d8dfe1"
				}
				if pass == 1 && (class == "motorway" || class == "trunk" || class == "primary") {
					shade = "#fff0d7"
				}
				if class == "rail" || class == "transit" {
					shade = "#c8d2d7"
					width = 1.5
				}
				dc.SetHexColor(shade)
				dc.SetLineWidth(width)
				dc.SetLineCapRound()
				pathGeometry(dc, f.Geometry, func(p orb.Point) (float64, float64) { return project(layer, p) })
				dc.Stroke()
			}
		}
	}
	parsed, err := opentype.Parse(goregular.TTF)
	if err != nil {
		return nil, err
	}
	face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: 20, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil, err
	}
	defer face.Close()
	dc.SetFontFace(face)
	var occupied [][4]float64
	for _, name := range []string{"place", "transportation_name", "water_name", "poi"} {
		layer := index[name]
		if layer == nil {
			continue
		}
		if name == "poi" && zoom < 17 {
			continue
		}
		for _, f := range layer.Features {
			nameText := text(f, "name:pt")
			if nameText == "" {
				nameText = text(f, "name")
			}
			if nameText == "" {
				nameText = text(f, "ref")
			}
			if nameText == "" || len([]rune(nameText)) > 48 {
				continue
			}
			p, angle, ok := labelPoint(f.Geometry)
			if !ok {
				continue
			}
			x, y := project(layer, p)
			width, _ := dc.MeasureString(nameText)
			// Keep labels inside this raster tile; adjacent tiles place theirs.
			if x < width/2+4 || x > pixels-width/2-4 || y < 18 || y > pixels-18 {
				continue
			}
			if name != "transportation_name" {
				angle = 0
			}
			boxW := math.Abs(math.Cos(angle))*width + math.Abs(math.Sin(angle))*22 + 14
			boxH := math.Abs(math.Sin(angle))*width + math.Abs(math.Cos(angle))*22 + 10
			box := [4]float64{x - boxW/2, y - boxH/2, x + boxW/2, y + boxH/2}
			collision := false
			for _, other := range occupied {
				if box[0] < other[2] && box[2] > other[0] && box[1] < other[3] && box[3] > other[1] {
					collision = true
					break
				}
			}
			if collision {
				continue
			}
			occupied = append(occupied, box)
			dc.Push()
			dc.Translate(x, y)
			dc.Rotate(angle)
			dc.SetRGBA(1, 1, 1, 0.9)
			for _, offset := range [][2]float64{{-1.4, 0}, {1.4, 0}, {0, -1.4}, {0, 1.4}} {
				dc.DrawStringAnchored(nameText, offset[0], offset[1], .5, .5)
			}
			dc.SetHexColor("#637b86")
			if name == "place" {
				dc.SetHexColor("#42616d")
			}
			dc.DrawStringAnchored(nameText, 0, 0, .5, .5)
			dc.Pop()
		}
	}
	return dc.Image(), nil
}

func text(f *geojson.Feature, key string) string {
	value, _ := f.Properties[key].(string)
	return value
}

func roadWidth(class string, zoom int) float64 {
	base := map[string]float64{"motorway": 6, "trunk": 5, "primary": 4.8, "secondary": 4, "tertiary": 3.6, "minor": 3, "service": 1.8, "path": 1, "track": 1, "rail": 1, "transit": 1}[class]
	if (class == "path" || class == "service" || class == "track") && zoom < 14 {
		return 0
	}
	if base == 0 {
		return 0
	}
	return max(.5, base*math.Pow(1.23, float64(zoom-14)))
}

func pathGeometry(dc *gg.Context, geometry orb.Geometry, project func(orb.Point) (float64, float64)) {
	addLine := func(points []orb.Point, closed bool) {
		if len(points) == 0 {
			return
		}
		x, y := project(points[0])
		dc.MoveTo(x, y)
		for _, p := range points[1:] {
			x, y = project(p)
			dc.LineTo(x, y)
		}
		if closed {
			dc.ClosePath()
		}
	}
	switch g := geometry.(type) {
	case orb.LineString:
		addLine(g, false)
	case orb.MultiLineString:
		for _, line := range g {
			addLine(line, false)
		}
	case orb.Polygon:
		for _, ring := range g {
			addLine(ring, true)
		}
	case orb.MultiPolygon:
		for _, poly := range g {
			for _, ring := range poly {
				addLine(ring, true)
			}
		}
	}
}

func labelPoint(geometry orb.Geometry) (orb.Point, float64, bool) {
	switch g := geometry.(type) {
	case orb.Point:
		return g, 0, true
	case orb.LineString:
		if len(g) < 2 {
			break
		}
		i := len(g) / 2
		a, b := g[i-1], g[i]
		angle := math.Atan2(b[1]-a[1], b[0]-a[0])
		if angle > math.Pi/2 {
			angle -= math.Pi
		}
		if angle < -math.Pi/2 {
			angle += math.Pi
		}
		return orb.Point{(a[0] + b[0]) / 2, (a[1] + b[1]) / 2}, angle, true
	case orb.MultiLineString:
		if len(g) > 0 {
			return labelPoint(g[0])
		}
	}
	return orb.Point{}, 0, false
}
