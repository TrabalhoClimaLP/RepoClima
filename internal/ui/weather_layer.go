package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"

	"github.com/fogleman/gg"
	xdraw "golang.org/x/image/draw"

	"github.com/TrabalhoClimaLP/RepoClima/internal/domain"
	"github.com/TrabalhoClimaLP/RepoClima/internal/utils"
	"github.com/TrabalhoClimaLP/RepoClima/internal/weather"
)

func weatherTint(w domain.Weather) color.NRGBA {
	switch {
	case w.Code >= 95:
		return color.NRGBA{R: 137, G: 115, B: 201, A: 66}
	case w.PrecipitationMM > 0 || (w.Code >= 51 && w.Code <= 67) || (w.Code >= 80 && w.Code <= 82):
		return color.NRGBA{R: 64, G: 165, B: 226, A: uint8(32 + min(48, w.PrecipitationMM*12))}
	case w.CloudCoverPct >= 65:
		return color.NRGBA{R: 157, G: 178, B: 200, A: 35}
	case w.CloudCoverPct >= 25:
		return color.NRGBA{R: 167, G: 198, B: 217, A: 19}
	default:
		return color.NRGBA{R: 255, G: 215, B: 126, A: 17}
	}
}

func drawWeatherLayer(dc *gg.Context, s mapState, width, height int, scale float64) {
	cx, cy := utils.WorldPixel(s.center, 0)
	factor := math.Exp2(float64(s.zoom))
	left, top := cx-float64(s.size.Width)/factor/2, cy-float64(s.size.Height)/factor/2
	// A low-resolution transparent field avoids expensive per-screen-pixel work.
	w, h := max(1, width/8), max(1, height/8)
	field := image.NewNRGBA(image.Rect(0, 0, w, h))
	for py := range h {
		for px := range w {
			x := left + (float64(px)+.5)/float64(w)*float64(s.size.Width)/factor
			y := top + (float64(py)+.5)/float64(h)*float64(s.size.Height)/factor
			if value, ok := weather.SampleArea(s.area, x, y); ok {
				field.SetNRGBA(px, py, weatherTint(value))
			}
		}
	}
	layer := image.NewRGBA(image.Rect(0, 0, width, height))
	xdraw.ApproxBiLinear.Scale(layer, layer.Bounds(), field, field.Bounds(), draw.Src, nil)
	dc.DrawImage(layer, 0, 0)
	worldX, worldY := utils.WorldPixel(s.center, s.zoom)
	viewLeft, viewTop := worldX-float64(s.size.Width)/2, worldY-float64(s.size.Height)/2
	stepX, stepY := 280.0, 235.0
	for y := math.Floor(viewTop/stepY)*stepY + stepY/2; y < viewTop+float64(s.size.Height); y += stepY {
		for x := math.Floor(viewLeft/stepX)*stepX + stepX/2; x < viewLeft+float64(s.size.Width); x += stepX {
			px, py := (x-viewLeft)*scale, (y-viewTop)*scale
			if px < 380*scale || px > float64(width)-85*scale || py < 100*scale || py > float64(height)-110*scale {
				continue
			}
			value, ok := weather.SampleArea(s.area, x/factor, y/factor)
			if !ok {
				continue
			}
			drawWeatherIcon(dc, px, py, scale, value)
			dc.SetRGBA(1, 1, 1, .95)
			dc.DrawRoundedRectangle(px-31*scale, py+25*scale, 62*scale, 24*scale, 12*scale)
			dc.Fill()
			dc.SetHexColor("#35566b")
			dc.DrawStringAnchored(fmt.Sprintf("%.0f°", value.TemperatureC), px, py+37*scale, .5, .5)
		}
	}
}

// Weather symbols are geographic artwork, not warning pins or numbered samples.
func drawWeatherIcon(dc *gg.Context, x, y, scale float64, w domain.Weather) {
	dc.Push()
	defer dc.Pop()
	dc.Translate(x, y)
	dc.Scale(scale, scale)
	condition := weather.Condition(w)
	sun := condition == "Ensolarado" || condition == "Céu aberto" || condition == "Entre nuvens"
	if sun {
		sx, sy := 0.0, 0.0
		if condition == "Entre nuvens" {
			sx, sy = -11, -9
		}
		if !w.IsDay {
			dc.SetHexColor("#7a92c9")
			dc.DrawCircle(sx, sy, 15)
			dc.Fill()
			dc.SetHexColor("#f1f5f3")
			dc.DrawCircle(sx+7, sy-5, 13)
			dc.Fill()
		} else {
			dc.SetHexColor("#f4b547")
			dc.SetLineWidth(2.8)
			dc.SetLineCapRound()
			for i := range 8 {
				a := float64(i) * math.Pi / 4
				dc.DrawLine(sx+math.Cos(a)*20, sy+math.Sin(a)*20, sx+math.Cos(a)*25, sy+math.Sin(a)*25)
				dc.Stroke()
			}
			dc.DrawCircle(sx, sy, 14)
			dc.Fill()
			dc.SetHexColor("#ffcf66")
			dc.DrawCircle(sx-3, sy-3, 9)
			dc.Fill()
		}
	}
	if !sun || condition == "Entre nuvens" {
		dc.SetRGBA(.22, .38, .50, .10)
		dc.DrawEllipse(0, 16, 25, 5)
		dc.Fill()
		cloudPath := func() {
			dc.MoveTo(-20, 12)
			dc.CubicTo(-33, 9, -27, -8, -16, -7)
			dc.CubicTo(-13, -26, 12, -25, 16, -8)
			dc.CubicTo(35, -9, 34, 14, 18, 15)
			dc.LineTo(-20, 15)
			dc.ClosePath()
		}
		cloudPath()
		dc.SetHexColor("#ffffff")
		if condition == "Trovoadas" {
			dc.SetHexColor("#c5d1e7")
		}
		dc.FillPreserve()
		dc.SetHexColor("#a4b9cb")
		dc.SetLineWidth(1.4)
		dc.Stroke()
		if condition == "Chuva" || condition == "Trovoadas" {
			dc.SetHexColor("#429cdb")
			dc.SetLineWidth(3)
			dc.SetLineCapRound()
			for _, offset := range []float64{-14, 0, 14} {
				dc.DrawLine(offset, 22, offset-4, 31)
				dc.Stroke()
			}
		}
		if condition == "Trovoadas" {
			dc.SetHexColor("#f3b83e")
			dc.MoveTo(4, 9)
			dc.LineTo(-5, 25)
			dc.LineTo(3, 25)
			dc.LineTo(-2, 38)
			dc.LineTo(15, 18)
			dc.LineTo(7, 18)
			dc.ClosePath()
			dc.Fill()
		}
		if condition == "Nevoeiro" {
			dc.SetHexColor("#9cb4bf")
			dc.SetLineWidth(2)
			for _, v := range []float64{22, 28} {
				dc.DrawLine(-20, v, 20, v)
				dc.Stroke()
			}
		}
		if condition == "Neve" {
			dc.SetHexColor("#72a8ca")
			for _, offset := range []float64{-14, 0, 14} {
				dc.DrawCircle(offset, 26, 2.3)
				dc.Fill()
			}
		}
	}
}
