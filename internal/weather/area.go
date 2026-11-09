package weather

import (
	"context"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/TrabalhoClimaLP/RepoClima/internal/domain"
	"github.com/TrabalhoClimaLP/RepoClima/internal/utils"
)

type AreaClient struct {
	Client *Client
	mu     sync.Mutex
	cache  map[string]domain.WeatherArea
}

// Area expands tiny views to a city-scale grid rather than implying that the
// weather model resolves every street. It caches each geographic grid for 5 min.
func (a *AreaClient) Area(ctx context.Context, left, top, right, bottom float64) (domain.WeatherArea, error) {
	if right <= left || bottom <= top || right-left > 256 {
		return domain.WeatherArea{}, fmt.Errorf("área meteorológica inválida")
	}
	spanX, spanY := max(right-left, 0.06), max(bottom-top, 0.045)
	// Quantize the view to increase reuse while still covering the full viewport.
	stepX, stepY := spanX/4, spanY/3
	left, top = math.Floor(left/stepX)*stepX, max(0, math.Floor(top/stepY)*stepY)
	right, bottom = left+spanX+stepX, min(256, top+spanY+stepY)
	key := fmt.Sprintf("%.5f/%.5f/%.5f/%.5f", left, top, right, bottom)
	a.mu.Lock()
	cached, ok := a.cache[key]
	a.mu.Unlock()
	if ok && time.Since(cached.FetchedAt) < 5*time.Minute {
		return cached, nil
	}
	area := domain.WeatherArea{Left: left, Top: top, Right: right, Bottom: bottom, Columns: 4, Rows: 3}
	positions := make([]domain.Coordinate, 0, 12)
	for y := range area.Rows {
		for x := range area.Columns {
			px := left + (float64(x)+0.5)*(right-left)/float64(area.Columns)
			py := top + (float64(y)+0.5)*(bottom-top)/float64(area.Rows)
			positions = append(positions, utils.FromWorldPixel(px, py, 0))
		}
	}
	cells, err := a.Client.CurrentMany(ctx, positions)
	if err != nil {
		return domain.WeatherArea{}, err
	}
	area.Cells, area.FetchedAt = cells, time.Now()
	a.mu.Lock()
	if a.cache == nil || len(a.cache) >= 40 {
		a.cache = make(map[string]domain.WeatherArea)
	}
	a.cache[key] = area
	a.mu.Unlock()
	return area, nil
}

func Condition(w domain.Weather) string {
	switch {
	case w.Code >= 95:
		return "Trovoadas"
	case (w.Code >= 71 && w.Code <= 77) || w.Code == 85 || w.Code == 86:
		return "Neve"
	case w.PrecipitationMM > 0 || (w.Code >= 51 && w.Code <= 82):
		return "Chuva"
	case w.Code == 45 || w.Code == 48:
		return "Nevoeiro"
	case w.CloudCoverPct >= 65:
		return "Nublado"
	case w.CloudCoverPct >= 25:
		return "Entre nuvens"
	case !w.IsDay:
		return "Céu aberto"
	default:
		return "Ensolarado"
	}
}

// SampleArea bilinearly blends measured model values only within the fetched
// grid. Missing contributing cells make the interpolated value unknown.
func SampleArea(area domain.WeatherArea, x, y float64) (domain.Weather, bool) {
	if area.Columns < 1 || area.Rows < 1 || len(area.Cells) != area.Columns*area.Rows || area.Right <= area.Left || area.Bottom <= area.Top {
		return domain.Weather{}, false
	}
	for x < area.Left-128 {
		x += 256
	}
	for x > area.Right+128 {
		x -= 256
	}
	if x < area.Left || x > area.Right || y < area.Top || y > area.Bottom {
		return domain.Weather{}, false
	}
	gx := max(0, min(float64(area.Columns-1), (x-area.Left)/(area.Right-area.Left)*float64(area.Columns)-.5))
	gy := max(0, min(float64(area.Rows-1), (y-area.Top)/(area.Bottom-area.Top)*float64(area.Rows)-.5))
	x0, y0 := int(math.Floor(gx)), int(math.Floor(gy))
	x1, y1 := min(x0+1, area.Columns-1), min(y0+1, area.Rows-1)
	fx, fy := gx-float64(x0), gy-float64(y0)
	nearest := area.Cells[int(math.Round(gy))*area.Columns+int(math.Round(gx))].Weather
	if nearest == nil {
		return domain.Weather{}, false
	}
	result := *nearest
	result.TemperatureC, result.PrecipitationMM, result.CloudCoverPct, result.WindKMH = 0, 0, 0, 0
	for _, sample := range []struct {
		x, y   int
		weight float64
	}{{x0, y0, (1 - fx) * (1 - fy)}, {x1, y0, fx * (1 - fy)}, {x0, y1, (1 - fx) * fy}, {x1, y1, fx * fy}} {
		if sample.weight < .00001 {
			continue
		}
		w := area.Cells[sample.y*area.Columns+sample.x].Weather
		if w == nil {
			return domain.Weather{}, false
		}
		result.TemperatureC += w.TemperatureC * sample.weight
		result.PrecipitationMM += w.PrecipitationMM * sample.weight
		result.CloudCoverPct += w.CloudCoverPct * sample.weight
		result.WindKMH += w.WindKMH * sample.weight
	}
	result.Position = utils.FromWorldPixel(x, y, 0)
	return result, true
}
