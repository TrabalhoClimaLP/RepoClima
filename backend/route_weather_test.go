package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestWeatherSamplingDensityAndExactKilometres(t *testing.T) {
	geometry := [][]float64{{0, 0}, {.2, 0}}
	for _, tc := range []struct {
		km    float64
		count int
		step  float64
	}{{10, 11, 1000}, {25, 26, 1000}, {26, 12, 2500}, {100, 41, 2500}, {110, 12, 10000}, {500, 51, 10000}} {
		samples := spacedRouteSamples(geometry, tc.km*1000)
		if len(samples) != tc.count || samples[0].DistanceM != 0 || samples[len(samples)-1].DistanceM != tc.km*1000 || samples[len(samples)-1].Position.Lon != .2 {
			t.Fatalf("%.0f km: wrong density or endpoint: %d points", tc.km, len(samples))
		}
		for i := 1; i < len(samples)-1; i++ {
			if samples[i].DistanceM != float64(i)*tc.step {
				t.Fatal("samples not placed on kilometre marks")
			}
		}
	}
}
func TestRouteWeatherRefreshUsesBatchesAndUpdatesExpiredCache(t *testing.T) {
	temperature := 20
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Use a fixed batch shape for two point queries, preserving per-point values.
		body := weatherJSON(true)
		var one map[string]any
		_ = json.Unmarshal([]byte(body), &one)
		one["current"].(map[string]any)["temperature_2m"] = temperature
		values := []any{one, one}
		_ = json.NewEncoder(w).Encode(values)
	}))
	defer provider.Close()
	a := newAPI()
	a.http = provider.Client()
	a.weatherURL = provider.URL
	handler := a.handler(t.TempDir())
	body := `{"samples":[{"position":{"lat":1,"lon":1},"distance_m":0},{"position":{"lat":2,"lon":2},"distance_m":1000}]}`
	first := call(t, handler, "POST", "/api/weather/route", body)
	if first.Code != 200 {
		t.Fatal(first.Code, first.Body.String())
	}
	a.weatherMu.Lock()
	for key, entry := range a.weatherCache {
		entry.expires = time.Now().Add(-time.Second)
		a.weatherCache[key] = entry
	}
	a.weatherMu.Unlock()
	temperature = 24
	second := call(t, handler, "POST", "/api/weather/route", body)
	var result struct {
		Weather []WeatherSample `json:"weather"`
	}
	if err := json.Unmarshal(second.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Weather) != 2 || result.Weather[1].Weather == nil || result.Weather[1].Weather.TemperatureC != 24 || result.Weather[1].DistanceM != 1000 {
		t.Fatal("refresh did not replace expired point data", second.Body.String())
	}
	for _, invalid := range []string{`{"samples":[]}`, `{"samples":[{"position":{"lat":500,"lon":1},"distance_m":0}]}`} {
		if response := call(t, handler, "POST", "/api/weather/route", invalid); response.Code != 400 {
			t.Fatal(fmt.Sprint("invalid points accepted: ", response.Code))
		}
	}
}

func TestRainRequiresMeasuredPrecipitation(t *testing.T) {
	for _, tc := range []struct {
		name      string
		code      int
		mm        float64
		raining   bool
		condition string
	}{
		{"código de chuva sem precipitação", 61, 0, false, "Nublado"},
		{"pancada prevista sem precipitação", 80, 0, false, "Nublado"},
		{"chuva medida", 61, 1.2, true, "Chuva"},
		{"limiar da resolução", 51, 0.1, true, "Chuva"},
		{"precipitação com código nublado", 3, 0.4, true, "Chuva"},
		{"céu limpo", 0, 0, false, "Céu limpo"},
		{"trovoada seca", 95, 0, false, "Trovoadas"},
		{"trovoada com chuva", 95, 3, true, "Trovoadas"},
		{"neve não é chuva", 73, 0.5, false, "Neve"},
		{"nevoeiro", 45, 0, false, "Nevoeiro"},
	} {
		var body weatherResponse
		raw := fmt.Sprintf(`{"current":{"time":1794394800,"interval":900,"temperature_2m":20,"weather_code":%d,"precipitation":%g,"is_day":1},"current_units":{"temperature_2m":"°C","precipitation":"mm"}}`, tc.code, tc.mm)
		if err := json.Unmarshal([]byte(raw), &body); err != nil {
			t.Fatal(err)
		}
		data, err := decodeWeather(body)
		if err != nil {
			t.Fatal(tc.name, err)
		}
		if data.Raining != tc.raining || data.Condition != tc.condition {
			t.Errorf("%s: raining=%v condition=%q", tc.name, data.Raining, data.Condition)
		}
	}
	// Precipitação ausente é dado desconhecido, nunca "sem chuva".
	var missing weatherResponse
	_ = json.Unmarshal([]byte(`{"current":{"time":1794394800,"interval":900,"temperature_2m":20,"weather_code":0,"is_day":1},"current_units":{"temperature_2m":"°C","precipitation":"mm"}}`), &missing)
	if _, err := decodeWeather(missing); err == nil {
		t.Fatal("missing precipitation was decoded as dry weather")
	}
}

// metJSON simula o MET Norway: a primeira hora da série cobre o instante atual.
func metJSON(symbol string, mm float64, start time.Time) string {
	entry := func(t time.Time) string {
		return fmt.Sprintf(`{"time":%q,"data":{"instant":{"details":{"air_temperature":22.5}},"next_1_hours":{"summary":{"symbol_code":%q},"details":{"precipitation_amount":%g}}}}`, t.UTC().Format(time.RFC3339), symbol, mm)
	}
	return `{"properties":{"meta":{"units":{"air_temperature":"celsius","precipitation_amount":"mm"}},"timeseries":[` + entry(start) + `,` + entry(start.Add(time.Hour)) + `]}}`
}

// openMeteoJSON devolve um lote com o mesmo dado atual para cada coordenada pedida.
func openMeteoJSON(r *http.Request, code int, mm float64) string {
	now := time.Now().Unix() / 900 * 900
	one := fmt.Sprintf(`{"current":{"time":%d,"interval":900,"temperature_2m":24.5,"weather_code":%d,"precipitation":%g,"is_day":1},"current_units":{"temperature_2m":"°C","precipitation":"mm"}}`, now, code, mm)
	count := len(strings.Split(r.URL.Query().Get("latitude"), ","))
	if count == 1 {
		return one
	}
	return "[" + strings.TrimSuffix(strings.Repeat(one+",", count), ",") + "]"
}

type sourceMock struct {
	status int
	body   func(r *http.Request) string
	hits   atomic.Int32
}

func (m *sourceMock) server(t *testing.T) *httptest.Server {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.hits.Add(1)
		if m.status != 0 && m.status != 200 {
			w.WriteHeader(m.status)
			return
		}
		fmt.Fprint(w, m.body(r))
	}))
	t.Cleanup(s.Close)
	return s
}

func consensusAPI(t *testing.T, primary, second *sourceMock) *API {
	a := newAPI()
	a.weatherURL = primary.server(t).URL
	a.metURL = second.server(t).URL
	return a
}

// Sem radar (desligado nos testes), o Open-Meteo decide sozinho; o MET Norway,
// que só atualiza de hora em hora, não vota e só é a reserva.
func TestOpenMeteoDecidesAndMetNorwayIsOnlyAFallback(t *testing.T) {
	hour := time.Now().Truncate(time.Hour)
	wet := func(r *http.Request) string { return openMeteoJSON(r, 61, 1.2) }
	dry := func(r *http.Request) string { return openMeteoJSON(r, 3, 0) }
	metWet := func(*http.Request) string { return metJSON("rain", 2, hour) }
	metDry := func(*http.Request) string { return metJSON("cloudy_day", 0, hour) }
	om := []string{"Open-Meteo"}
	for _, tc := range []struct {
		name            string
		primary, second *sourceMock
		known, raining  bool
		condition       string
		consensus       string
		sources         []string
		source          string
	}{
		{"as duas indicam chuva", &sourceMock{body: wet}, &sourceMock{body: metWet}, true, true, "Chuva", "single", om, "Open-Meteo"},
		{"as duas indicam tempo seco", &sourceMock{body: dry}, &sourceMock{body: metDry}, true, false, "Nublado", "single", om, "Open-Meteo"},
		{"só o Open-Meteo indica chuva: vale ele", &sourceMock{body: wet}, &sourceMock{body: metDry}, true, true, "Chuva", "single", om, "Open-Meteo"},
		{"só o MET Norway indica chuva: não vota", &sourceMock{body: dry}, &sourceMock{body: metWet}, true, false, "Nublado", "single", om, "Open-Meteo"},
		{"segunda fonte fora do ar", &sourceMock{body: wet}, &sourceMock{status: 500}, true, true, "Chuva", "single", []string{"Open-Meteo"}, "Open-Meteo"},
		{"segunda fonte com resposta inválida", &sourceMock{body: wet}, &sourceMock{body: func(*http.Request) string { return `{"properties":{}}` }}, true, true, "Chuva", "single", []string{"Open-Meteo"}, "Open-Meteo"},
		{"segunda fonte só com horas passadas", &sourceMock{body: wet}, &sourceMock{body: func(*http.Request) string { return metJSON("cloudy", 0, hour.Add(-5*time.Hour)) }}, true, true, "Chuva", "single", []string{"Open-Meteo"}, "Open-Meteo"},
		{"principal fora do ar", &sourceMock{status: 503}, &sourceMock{body: metWet}, true, true, "Chuva", "single", []string{"MET Norway"}, "MET Norway"},
		{"principal fora do ar e segunda seca", &sourceMock{status: 503}, &sourceMock{body: metDry}, true, false, "Nublado", "single", []string{"MET Norway"}, "MET Norway"},
		{"as duas fora do ar", &sourceMock{status: 500}, &sourceMock{status: 500}, false, false, "", "", nil, ""},
	} {
		a := consensusAPI(t, tc.primary, tc.second)
		result := a.weatherPool(context.Background(), []WeatherSample{{Position: Coordinate{Lat: -15.79, Lon: -47.88}}})[0]
		if !tc.known {
			if result.Weather != nil || result.Error == "" {
				t.Errorf("%s: falha total virou dado", tc.name)
			}
			continue
		}
		w := result.Weather
		if w == nil {
			t.Errorf("%s: sem dado (%s)", tc.name, result.Error)
			continue
		}
		if w.Raining != tc.raining || w.Condition != tc.condition || w.RainConsensus != tc.consensus || fmt.Sprint(w.RainSources) != fmt.Sprint(tc.sources) || w.Source != tc.source {
			t.Errorf("%s: raining=%v condition=%q consensus=%q sources=%v source=%q", tc.name, w.Raining, w.Condition, w.RainConsensus, w.RainSources, w.Source)
		}
	}
}

func TestSourcesRunInParallelAndSlowSourceDegrades(t *testing.T) {
	// Cada servidor só responde depois que o outro recebeu a requisição:
	// isso só termina se as duas consultas estiverem em andamento ao mesmo tempo.
	primaryIn, secondIn := make(chan struct{}), make(chan struct{})
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(primaryIn)
		select {
		case <-secondIn:
		case <-r.Context().Done():
			return
		}
		fmt.Fprint(w, openMeteoJSON(r, 61, 1.2))
	}))
	defer primary.Close()
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(secondIn)
		select {
		case <-primaryIn:
		case <-r.Context().Done():
			return
		}
		fmt.Fprint(w, metJSON("rain", 2, time.Now().Truncate(time.Hour)))
	}))
	defer second.Close()
	a := newAPI()
	a.weatherURL, a.metURL, a.weatherTimeout = primary.URL, second.URL, 3*time.Second
	if w := a.weatherPool(context.Background(), []WeatherSample{{Position: Coordinate{Lat: 1, Lon: 1}}})[0].Weather; w == nil || w.Source != "Open-Meteo" || !w.Raining {
		t.Fatal("as fontes não foram consultadas em paralelo")
	}

	// Segunda fonte travada: a principal responde sozinha quando o tempo estoura,
	// e nenhum slot global fica preso.
	stuck := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer stuck.Close()
	fast := sourceMock{body: func(r *http.Request) string { return openMeteoJSON(r, 61, 1.2) }}
	b := newAPI()
	b.weatherURL, b.metURL, b.weatherTimeout = fast.server(t).URL, stuck.URL, 300*time.Millisecond
	started := time.Now()
	w := b.weatherPool(context.Background(), []WeatherSample{{Position: Coordinate{Lat: 1, Lon: 1}}})[0].Weather
	if w == nil || !w.Raining || w.RainConsensus != "single" {
		t.Fatal("fonte lenta derrubou a consulta")
	}
	if time.Since(started) > 2*time.Second || len(b.slots) != 0 {
		t.Fatal("fonte lenta prendeu a consulta ou os slots", time.Since(started), len(b.slots))
	}
}

func TestConsolidatedCacheIsSharedWithoutRaces(t *testing.T) {
	primary := sourceMock{body: func(r *http.Request) string { return openMeteoJSON(r, 61, 1.2) }}
	second := sourceMock{body: func(*http.Request) string { return metJSON("rain", 2, time.Now().Truncate(time.Hour)) }}
	a := consensusAPI(t, &primary, &second)
	// 30 pontos em 3 células de 0,01°: a segunda fonte é consultada uma vez por célula.
	samples := make([]WeatherSample, 30)
	for i := range samples {
		samples[i] = WeatherSample{Position: Coordinate{Lat: -15.79 + float64(i%3)*0.01, Lon: -47.88 + float64(i)*0.00001}}
	}
	done := make(chan []WeatherSample, 8)
	for range 8 {
		go func() { done <- a.weatherPool(context.Background(), samples) }()
	}
	for range 8 {
		for _, s := range <-done {
			if s.Weather == nil || !s.Weather.Raining || s.Weather.RainConsensus != "single" {
				t.Fatal("consulta concorrente sem consenso", s.Error)
			}
		}
	}
	if got := second.hits.Load(); got != 3 {
		t.Fatalf("segunda fonte consultada %d vezes para 3 células", got)
	}
	before := primary.hits.Load() + second.hits.Load()
	for _, s := range a.weatherPool(context.Background(), samples) {
		if s.Weather == nil || s.Weather.RainConsensus != "single" {
			t.Fatal("cache não guardou o resultado consolidado")
		}
	}
	if primary.hits.Load()+second.hits.Load() != before {
		t.Fatal("consulta em cache voltou aos provedores")
	}
	// Com o cache consolidado vencido, a previsão da segunda fonte ainda vale:
	// só a principal é consultada de novo.
	a.weatherMu.Lock()
	clear(a.weatherCache)
	a.weatherMu.Unlock()
	a.weatherPool(context.Background(), samples)
	if second.hits.Load() != 3 || primary.hits.Load() == 0 {
		t.Fatal("previsão da segunda fonte não foi reaproveitada")
	}
}

func TestStalePrimaryDataDoesNotVote(t *testing.T) {
	now := time.Now()
	old := &WeatherData{Code: 61, Raining: true, PrecipitationMM: 2, At: now.Add(-2 * time.Hour), Source: "Open-Meteo"}
	if consolidate(old, nil, radarObs{}, now) != nil {
		t.Fatal("dado antigo foi aceito como atual")
	}
	dry := &metHour{start: now.Truncate(time.Hour), symbol: "cloudy_night", mm: 0, tempC: 20}
	w := consolidate(old, dry, radarObs{}, now)
	if w == nil || w.Raining || w.Source != "MET Norway" || w.RainConsensus != "single" || w.IsDay {
		t.Fatal("dado antigo participou do consenso")
	}
	if consolidate(nil, &metHour{start: now, symbol: "simbolo_novo", mm: 0}, radarObs{}, now) != nil {
		t.Fatal("símbolo desconhecido virou condição inventada")
	}
	if (metHour{symbol: "snow", mm: 1}).raining() {
		t.Fatal("neve contou como chuva")
	}
}
