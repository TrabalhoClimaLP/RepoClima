package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Terceira fonte: o radar RainViewer, que é observação e não previsão. Ele só
// confirma chuva. Pixel transparente pode ser tempo seco ou falta de cobertura,
// então a ausência de eco nunca nega a chuva indicada pelos modelos.
const (
	radarSource = "RainViewer"
	radarZoom   = 7 // zoom máximo da API pública
	radarSize   = 256
)

type radarTile struct {
	once  sync.Once
	image image.Image
}

// Lê e valida o manifesto, com cache de 3 minutos. Sem manifesto, devolve a
// mensagem para o usuário.
func (a *API) radarManifest(ctx context.Context) (*Radar, string) {
	if a.radarURL == "off" {
		return nil, "Radar indisponível. A rota continua disponível."
	}
	a.radarMu.Lock()
	defer a.radarMu.Unlock()
	if a.radarCache != nil && time.Now().Before(a.radarExpires) {
		return a.radarCache, ""
	}
	var data Radar
	if err := a.get(ctx, a.radarURL, &data); err != nil {
		return nil, "Radar indisponível. A rota continua disponível."
	}
	host, err := url.Parse(data.Host)
	if err != nil || host.Scheme != "https" || !strings.HasSuffix(host.Hostname(), ".rainviewer.com") || len(data.Radar.Past) == 0 {
		return nil, "Nenhum quadro de radar disponível."
	}
	for _, frame := range data.Radar.Past {
		if !strings.HasPrefix(frame.Path, "/v2/radar/") || strings.ContainsAny(frame.Path, "?#") || frame.Time <= 0 {
			return nil, "Quadro de radar inválido."
		}
	}
	a.radarCache = &data
	a.radarExpires = time.Now().Add(3 * time.Minute)
	return &data, ""
}

// Posição do ponto na grade Web Mercator: tile "x/y" e pixel dentro dele.
func radarPixel(p Coordinate) (key string, px, py int) {
	n := math.Exp2(radarZoom)
	x := (p.Lon + 180) / 360 * n
	y := (1 - math.Asinh(math.Tan(radians(p.Lat)))/math.Pi) / 2 * n
	x, y = min(max(x, 0), n-1e-9), min(max(y, 0), n-1e-9)
	tx, ty := math.Floor(x), math.Floor(y)
	return fmt.Sprintf("%d/%d", int(tx), int(ty)), int((x - tx) * radarSize), int((y - ty) * radarSize)
}

// Âncoras RGB da escala Universal Blue do RainViewer (esquema 2), a mesma
// tabela que o app usa para desenhar a chuva (frontend/src/lib/radarMask.ts).
// O valor é a intensidade visual da escala, não milímetros por hora.
var radarScale = []struct {
	r, g, b  int
	strength float64
}{
	{99, 97, 89, 0.005}, {130, 123, 105, 0.01}, {206, 192, 135, 0.025},
	{222, 208, 151, 0.04}, {136, 221, 238, 0.07}, {0, 163, 224, 0.13},
	{0, 119, 170, 0.22}, {0, 85, 136, 0.34}, {0, 71, 104, 0.43},
	{255, 238, 0, 0.52}, {255, 170, 0, 0.66}, {255, 68, 0, 0.8},
	{193, 0, 0, 0.9}, {255, 170, 255, 0.97}, {255, 255, 255, 1},
}

// A partir do bege claro (cerca de 10 dBZ) já é chuva fraca ou garoa, que
// aparece no mapa; os cinzas abaixo disso são eco fraco que não chega ao chão.
const radarRainMinStrength = 0.025

// Intensidade da escala para a cor do pixel; 0 para transparente.
func radarColorStrength(c color.Color) float64 {
	px := color.NRGBAModel.Convert(c).(color.NRGBA)
	if px.A < 16 {
		return 0
	}
	best, strength := math.Inf(1), 0.0
	for _, step := range radarScale {
		dr, dg, db := float64(int(px.R)-step.r), float64(int(px.G)-step.g), float64(int(px.B)-step.b)
		if d := dr*dr + dg*dg + db*db; d < best {
			best, strength = d, step.strength
		}
	}
	return strength
}

// O que o radar mostra no ponto. radarUnknown (o valor zero) = sem quadro
// recente ou sem imagem: aí vale só a previsão.
type radarSky int

const (
	radarUnknown radarSky = iota
	radarClear
	radarEcho // nuvem carregada que não chega a chover
	radarRain
)

type radarObs struct {
	sky      radarSky
	strength float64 // intensidade da escala, de 0 a 1
}

func radarSkyAt(tile image.Image, px, py int) radarObs {
	if tile == nil {
		return radarObs{}
	}
	bounds := tile.Bounds()
	at := image.Pt(bounds.Min.X+px, bounds.Min.Y+py)
	if !at.In(bounds) {
		return radarObs{}
	}
	strength := radarColorStrength(tile.At(at.X, at.Y))
	switch {
	case strength >= radarRainMinStrength:
		return radarObs{radarRain, strength}
	case strength > 0:
		return radarObs{radarEcho, strength}
	default:
		return radarObs{radarClear, 0}
	}
}

// Intensidade da chuva pela cor, nas faixas da legenda do mapa. mmh é uma
// estimativa grosseira para não mostrar "0,1 mm" no meio de uma tempestade.
func radarIntensity(strength float64) (code int, cond string, mmh float64) {
	switch {
	case strength < 0.07: // bege: garoa
		return 51, "Garoa", 0.5
	case strength < 0.52: // azuis
		return 63, "Chuva", 4
	case strength < 0.8: // amarelo e laranja
		return 65, "Chuva forte", 15
	default: // vermelho e magenta
		return 95, "Tempestade", 40
	}
}

// Chuva observada = a cor do pixel no ponto, na mesma imagem suavizada que o
// mapa mostra, está na faixa de chuva da escala. Só o ponto: os vizinhos faziam
// trechos sem eco aparecerem como chuva e alternarem com "céu limpo".
func radarShowsRain(tile image.Image, px, py int) bool {
	return radarSkyAt(tile, px, py).sky == radarRain
}

// Para cada ponto, diz se o quadro mais recente do radar mostra chuva. Só
// quadros com até 30 minutos contam. Qualquer falha devolve false no ponto.
func (a *API) radarRainBatch(ctx context.Context, points []Coordinate) []radarObs {
	result := make([]radarObs, len(points))
	manifest, _ := a.radarManifest(ctx)
	if manifest == nil {
		return result
	}
	frame := manifest.Radar.Past[len(manifest.Radar.Past)-1]
	if time.Since(time.Unix(frame.Time, 0)) > maxWeatherAge {
		return result
	}
	type pixel struct{ index, x, y int }
	tiles := make(map[string][]pixel)
	for i, p := range points {
		key, x, y := radarPixel(p)
		tiles[key] = append(tiles[key], pixel{i, x, y})
	}
	var work sync.WaitGroup
	for key, pixels := range tiles {
		work.Add(1)
		go func() {
			defer work.Done()
			tile := a.radarTile(ctx, manifest.Host, frame.Path, key)
			for _, p := range pixels {
				result[p.index] = radarSkyAt(tile, p.x, p.y)
			}
		}()
	}
	work.Wait()
	return result
}

// Cada tile do quadro atual é baixado uma vez e compartilhado entre consultas
// concorrentes. Uma falha não fica em cache: a próxima consulta tenta de novo.
func (a *API) radarTile(ctx context.Context, host, frame, key string) image.Image {
	a.radarTileMu.Lock()
	if a.radarTileFrame != frame {
		a.radarTileFrame = frame
		clear(a.radarTiles)
	}
	entry, ok := a.radarTiles[key]
	if !ok {
		entry = &radarTile{}
		a.radarTiles[key] = entry
	}
	a.radarTileMu.Unlock()
	entry.once.Do(func() {
		if tile, err := a.radarFetch(ctx, host+frame+fmt.Sprintf("/%d/%d/%s/2/1_1.png", radarSize, radarZoom, key)); err == nil {
			entry.image = tile
		}
	})
	if entry.image == nil {
		a.radarTileMu.Lock()
		if a.radarTiles[key] == entry {
			delete(a.radarTiles, key)
		}
		a.radarTileMu.Unlock()
	}
	return entry.image
}

func (a *API) radarFetch(ctx context.Context, address string) (image.Image, error) {
	select {
	case a.slots <- struct{}{}:
		defer func() { <-a.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", userAgent)
	response, err := a.http.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return nil, fmt.Errorf("radar HTTP %d", response.StatusCode)
	}
	tile, err := png.Decode(io.LimitReader(response.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if tile.Bounds().Dx() != radarSize || tile.Bounds().Dy() != radarSize {
		return nil, errors.New("unexpected radar tile size")
	}
	return tile, nil
}
