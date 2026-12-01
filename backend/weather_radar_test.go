package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Desvia todas as requisições para um servidor local. O manifesto do radar
// continua anunciando o host real, que é o que a validação exige.
type localTransport struct{ target *url.URL }

func (t localTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	clone := r.Clone(r.Context())
	clone.URL.Scheme, clone.URL.Host = t.target.Scheme, t.target.Host
	return http.DefaultTransport.RoundTrip(clone)
}

type radarWorld struct {
	primaryWet, secondWet bool
	modelsDown            bool
	frameAge              time.Duration
	tileStatus            int
	rainAt                []Coordinate
	tileHits              atomic.Int32
}

// Tile com eco muito fraco (cinza, que não chega ao chão) em toda a área e
// chuva (azul da escala) nos pontos pedidos.
func (w *radarWorld) tile() []byte {
	tile := image.NewNRGBA(image.Rect(0, 0, radarSize, radarSize))
	for i := 0; i < len(tile.Pix); i += 4 {
		copy(tile.Pix[i:], []byte{130, 123, 105, 150})
	}
	for _, p := range w.rainAt {
		_, x, y := radarPixel(p)
		tile.SetNRGBA(x, y, color.NRGBA{0, 163, 224, 255})
	}
	var out bytes.Buffer
	_ = png.Encode(&out, tile)
	return out.Bytes()
}

func (w *radarWorld) api(t *testing.T) *API {
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/manifest":
			fmt.Fprintf(rw, `{"host":"https://tilecache.rainviewer.com","generated":1,"radar":{"past":[{"time":%d,"path":"/v2/radar/old"},{"time":%d,"path":"/v2/radar/now"}]}}`, time.Now().Add(-w.frameAge-10*time.Minute).Unix(), time.Now().Add(-w.frameAge).Unix())
		case strings.HasPrefix(r.URL.Path, "/v2/radar/now/256/7/") && strings.HasSuffix(r.URL.Path, "/2/1_1.png"):
			w.tileHits.Add(1)
			if w.tileStatus != 0 {
				rw.WriteHeader(w.tileStatus)
				return
			}
			_, _ = rw.Write(w.tile())
		case w.modelsDown:
			rw.WriteHeader(503)
		case r.URL.Path == "/v1/forecast":
			if w.primaryWet {
				fmt.Fprint(rw, openMeteoJSON(r, 61, 1.2))
			} else {
				fmt.Fprint(rw, openMeteoJSON(r, 2, 0))
			}
		case strings.HasPrefix(r.URL.Path, "/weatherapi/"):
			if w.secondWet {
				fmt.Fprint(rw, metJSON("rain", 2, time.Now().Truncate(time.Hour)))
			} else {
				fmt.Fprint(rw, metJSON("partlycloudy_day", 0, time.Now().Truncate(time.Hour)))
			}
		default:
			rw.WriteHeader(404)
		}
	}))
	t.Cleanup(server.Close)
	target, _ := url.Parse(server.URL)
	a := newAPI()
	a.http = &http.Client{Transport: localTransport{target}}
	a.weatherURL, a.metURL, a.radarURL = "https://modelo.test", "https://segundo.test", "https://radar.test/manifest"
	return a
}

func TestRadarObservationConfirmsRain(t *testing.T) {
	asaNorte, gama := Coordinate{Lat: -15.757, Lon: -47.886}, Coordinate{Lat: -16.01, Lon: -48.06}
	if key, _, _ := radarPixel(Coordinate{Lat: -15.79, Lon: -47.88}); key != "46/69" {
		t.Fatal("tile errado para Brasília:", key)
	}
	weather := func(w *radarWorld, p Coordinate) *WeatherData {
		return w.api(t).weatherPool(context.Background(), []WeatherSample{{Position: p}})[0].Weather
	}
	// A previsão diz tempo seco e o radar mostra chuva no ponto: vale o radar.
	seen := weather(&radarWorld{rainAt: []Coordinate{asaNorte}}, asaNorte)
	if seen == nil || !seen.Raining || seen.Condition != "Chuva" || seen.RainConsensus != "disagree" || fmt.Sprint(seen.RainSources) != "[Open-Meteo RainViewer]" {
		t.Fatalf("chuva observada no radar foi ignorada: %+v", seen)
	}
	// Longe da chuva só há eco fraco: sem chuva, e radar e previsão concordam.
	if far := weather(&radarWorld{rainAt: []Coordinate{asaNorte}}, gama); far == nil || far.Raining || far.RainConsensus != "agree" {
		t.Fatalf("eco fraco virou chuva: %+v", far)
	}
	// A previsão diz chuva e o radar não mostra chuva no ponto: vale o radar.
	if wet := weather(&radarWorld{primaryWet: true, secondWet: true}, asaNorte); wet == nil || wet.Raining || wet.RainConsensus != "disagree" {
		t.Fatalf("o radar sem chuva deve prevalecer sobre a previsão: %+v", wet)
	}
	// Quadro antigo e tile indisponível não contam: vale só o Open-Meteo.
	for name, world := range map[string]*radarWorld{
		"quadro antigo":     {rainAt: []Coordinate{asaNorte}, frameAge: 2 * time.Hour, primaryWet: true},
		"tile indisponível": {rainAt: []Coordinate{asaNorte}, tileStatus: 500, primaryWet: true},
		"tile não é imagem": {rainAt: []Coordinate{asaNorte}, tileStatus: 204, primaryWet: true},
	} {
		if w := weather(world, asaNorte); w == nil || !w.Raining || w.RainConsensus != "single" || w.Source != "Open-Meteo" {
			t.Errorf("%s: %+v", name, w)
		}
	}
	// Sem nenhum modelo não há temperatura nem condição: o radar sozinho não cria o dado.
	if w := weather(&radarWorld{modelsDown: true, rainAt: []Coordinate{asaNorte}}, asaNorte); w != nil {
		t.Fatalf("radar sozinho inventou um dado: %+v", w)
	}
}

func TestRadarTileIsFetchedOncePerFrame(t *testing.T) {
	center := Coordinate{Lat: -15.757, Lon: -47.886}
	world := &radarWorld{rainAt: []Coordinate{center}}
	a := world.api(t)
	samples := make([]WeatherSample, 40)
	for i := range samples {
		samples[i] = WeatherSample{Position: Coordinate{Lat: center.Lat, Lon: center.Lon + float64(i)*0.001}}
	}
	done := make(chan []WeatherSample, 6)
	for range 6 {
		go func() { done <- a.weatherPool(context.Background(), samples) }()
	}
	for range 6 {
		result := <-done
		if result[0].Weather == nil || !result[0].Weather.Raining || result[0].Weather.RainConsensus != "disagree" {
			t.Fatal("ponto com chuva no radar não foi marcado", result[0].Error)
		}
		if last := result[len(result)-1].Weather; last == nil || last.Raining {
			t.Fatal("ponto distante herdou a chuva de outro ponto")
		}
	}
	if hits := world.tileHits.Load(); hits != 1 {
		t.Fatalf("tile do radar baixado %d vezes", hits)
	}
	if len(a.slots) != 0 {
		t.Fatal("slot global preso")
	}
}

// O critério é a cor do pixel no ponto, como o mapa do app desenha: bege claro
// (chuva fraca) e azul contam; cinza (eco que não chega ao chão) e transparente
// não; um vizinho com chuva não contamina o ponto ao lado.
func TestRadarRainFollowsTheColourAtThePoint(t *testing.T) {
	tile := image.NewNRGBA(image.Rect(0, 0, radarSize, radarSize))
	tile.SetNRGBA(10, 10, color.NRGBA{206, 192, 135, 150}) // bege claro: chuva fraca
	tile.SetNRGBA(20, 20, color.NRGBA{0, 119, 170, 255})   // azul: chuva
	tile.SetNRGBA(30, 30, color.NRGBA{130, 123, 105, 200}) // cinza: eco fraco
	tile.SetNRGBA(40, 40, color.NRGBA{0, 119, 170, 10})    // quase transparente
	cases := []struct {
		x, y int
		want bool
	}{{10, 10, true}, {20, 20, true}, {30, 30, false}, {40, 40, false}, {21, 20, false}, {0, 0, false}}
	for _, c := range cases {
		if got := radarShowsRain(tile, c.x, c.y); got != c.want {
			t.Errorf("pixel (%d,%d): got %v, want %v", c.x, c.y, got, c.want)
		}
	}
}

// A regra da chuva: o radar decide se chove e com que intensidade; o Open-Meteo
// dá o céu quando não chove e decide sozinho sem radar; o MET Norway só entra
// quando o Open-Meteo falta.
func TestRainRuleRadarDecidesWithOpenMeteo(t *testing.T) {
	now := time.Now()
	om := func(code int, raining bool) *WeatherData {
		return &WeatherData{Code: code, Condition: condition(code, raining), Raining: raining,
			PrecipitationMM: map[bool]float64{true: 0.2, false: 0}[raining], IntervalS: 900, At: now, Source: "Open-Meteo"}
	}
	obs := func(sky radarSky, strength float64) radarObs { return radarObs{sky, strength} }
	cases := []struct {
		name      string
		model     *WeatherData
		radar     radarObs
		cond      string
		raining   bool
		consensus string
	}{
		{"radar chuva, previsão seca", om(1, false), obs(radarRain, 0.13), "Chuva", true, "disagree"},
		{"radar garoa", om(1, false), obs(radarRain, 0.025), "Garoa", true, "disagree"},
		{"radar amarelo", om(63, true), obs(radarRain, 0.66), "Chuva forte", true, "agree"},
		{"radar vermelho", om(63, true), obs(radarRain, 0.9), "Tempestade", true, "agree"},
		{"trovoada prevista e chuva no radar", om(95, true), obs(radarRain, 0.13), "Trovoadas", true, "agree"},
		{"previsão de chuva sem eco", om(61, true), obs(radarClear, 0), "Nublado", false, "disagree"},
		{"eco fraco, previsão de céu limpo", om(0, false), obs(radarEcho, 0.01), "Nublado", false, "agree"},
		{"sem eco, céu limpo", om(0, false), obs(radarClear, 0), "Céu limpo", false, "agree"},
		{"sem radar: vale a previsão", om(61, true), radarObs{}, "Chuva", true, "single"},
	}
	for _, c := range cases {
		w := consolidate(c.model, nil, c.radar, now)
		if w == nil || w.Condition != c.cond || w.Raining != c.raining || w.RainConsensus != c.consensus {
			t.Errorf("%s: got %+v", c.name, w)
		}
	}
	storm := consolidate(om(1, false), nil, obs(radarRain, 0.9), now)
	if storm.Code < 95 || storm.PrecipitationMM < 5 {
		t.Errorf("a tempestade do radar deve ter código de trovoada e milímetros: %+v", storm)
	}
	if echo := consolidate(om(0, false), nil, obs(radarEcho, 0.01), now); echo.Code != 3 {
		t.Errorf("eco fraco vira nublado também no código, para o ícone não mostrar sol: %+v", echo)
	}
	if dry := consolidate(om(61, true), nil, obs(radarClear, 0), now); dry.PrecipitationMM != 0 {
		t.Errorf("sem eco no radar não há milímetros de chuva: %+v", dry)
	}
	// MET Norway não vota: só é usado quando o Open-Meteo falta.
	metRain := &metHour{start: now.Truncate(time.Hour), symbol: "rain", mm: 1, tempC: 20}
	if w := consolidate(om(0, false), metRain, obs(radarClear, 0), now); w.Raining || w.Source != "Open-Meteo" {
		t.Errorf("MET Norway não pode votar com o Open-Meteo presente: %+v", w)
	}
	if w := consolidate(nil, metRain, radarObs{}, now); w == nil || !w.Raining || w.Source != "MET Norway" {
		t.Errorf("sem Open-Meteo, o MET Norway é a reserva: %+v", w)
	}
	tile := image.NewNRGBA(image.Rect(0, 0, radarSize, radarSize))
	tile.SetNRGBA(5, 5, color.NRGBA{130, 123, 105, 200})
	if radarSkyAt(tile, 5, 5).sky != radarEcho || radarSkyAt(tile, 6, 6).sky != radarClear {
		t.Fatal("cinza é eco fraco e transparente é céu sem eco")
	}
}
