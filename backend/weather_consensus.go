package main

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Segunda fonte (issue #26): MET Norway Locationforecast 2.0, sem chave.
// Os termos de uso pedem no máximo 4 casas decimais e proíbem repetir a mesma
// consulta em menos de 3 horas fora da região nórdica. Por isso a previsão
// horária de cada célula de 0,01° fica em cache e a hora atual é lida dela.
const (
	metSource      = "MET Norway"
	primarySource  = "Open-Meteo"
	metCacheTTL    = 3 * time.Hour
	metRetryAfter  = time.Minute
	maxWeatherAge  = 30 * time.Minute
	consensusAgree = "agree"
	consensusSplit = "disagree"
	consensusOne   = "single"
)

type metHour struct {
	start  time.Time
	tempC  float64
	mm     float64
	symbol string
}
type metForecast struct {
	hours   []metHour
	expires time.Time
}

func (f metForecast) at(now time.Time) *metHour {
	for i := range f.hours {
		if !now.Before(f.hours[i].start) && now.Before(f.hours[i].start.Add(time.Hour)) {
			return &f.hours[i]
		}
	}
	return nil
}

func metKey(p Coordinate) string { return fmt.Sprintf("%.2f,%.2f", p.Lat, p.Lon) }

func (a *API) metEnabled() bool { return a.metURL != "" && a.metURL != "off" }

// Consulta cada célula uma única vez, em paralelo e dentro do limite global de
// slots. Falha ou atraso devolve nil no ponto: a outra fonte segue valendo.
func (a *API) metNorwayBatch(ctx context.Context, points []Coordinate) []*metHour {
	result := make([]*metHour, len(points))
	if !a.metEnabled() {
		return result
	}
	cells := make(map[string][]int)
	for i, p := range points {
		cells[metKey(p)] = append(cells[metKey(p)], i)
	}
	var work sync.WaitGroup
	for key, indices := range cells {
		work.Add(1)
		go func() {
			defer work.Done()
			forecast := a.metCell(ctx, key)
			hour := forecast.at(time.Now())
			for _, i := range indices {
				result[i] = hour
			}
		}()
	}
	work.Wait()
	return result
}

func (a *API) metCell(ctx context.Context, key string) metForecast {
	for {
		a.weatherMu.Lock()
		if cached, ok := a.metCache[key]; ok && time.Now().Before(cached.expires) {
			a.weatherMu.Unlock()
			return cached
		}
		pending, busy := a.metPending[key]
		if !busy {
			pending = make(chan struct{})
			a.metPending[key] = pending
			a.weatherMu.Unlock()
			break
		}
		a.weatherMu.Unlock()
		// Outra goroutine já consulta esta célula: espera o resultado dela.
		select {
		case <-pending:
		case <-ctx.Done():
			return metForecast{}
		}
	}
	forecast, err := a.metFetch(ctx, key)
	a.weatherMu.Lock()
	// Uma consulta cancelada não diz nada sobre o provedor e não entra no cache.
	if err == nil || ctx.Err() == nil {
		if len(a.metCache) > 5000 {
			clear(a.metCache)
		}
		a.metCache[key] = forecast
	}
	close(a.metPending[key])
	delete(a.metPending, key)
	a.weatherMu.Unlock()
	return forecast
}

func (a *API) metFetch(ctx context.Context, key string) (metForecast, error) {
	failed := metForecast{expires: time.Now().Add(metRetryAfter)}
	select {
	case a.slots <- struct{}{}:
		defer func() { <-a.slots }()
	case <-ctx.Done():
		return failed, ctx.Err()
	}
	lat, lon, _ := strings.Cut(key, ",")
	var body struct {
		Properties struct {
			Meta struct {
				Units struct {
					Temperature string `json:"air_temperature"`
					Rain        string `json:"precipitation_amount"`
				} `json:"units"`
			} `json:"meta"`
			Timeseries []struct {
				Time string `json:"time"`
				Data struct {
					Instant struct {
						Details struct {
							Temperature *float64 `json:"air_temperature"`
						} `json:"details"`
					} `json:"instant"`
					NextHour *struct {
						Summary struct {
							Symbol string `json:"symbol_code"`
						} `json:"summary"`
						Details struct {
							Rain *float64 `json:"precipitation_amount"`
						} `json:"details"`
					} `json:"next_1_hours"`
				} `json:"data"`
			} `json:"timeseries"`
		} `json:"properties"`
	}
	address := strings.TrimRight(a.metURL, "/") + "/weatherapi/locationforecast/2.0/compact?" + url.Values{"lat": {lat}, "lon": {lon}}.Encode()
	if err := a.get(ctx, address, &body); err != nil {
		return failed, err
	}
	if body.Properties.Meta.Units.Temperature != "celsius" || body.Properties.Meta.Units.Rain != "mm" {
		return failed, fmt.Errorf("unexpected MET units")
	}
	forecast := metForecast{expires: time.Now().Add(metCacheTTL)}
	horizon := time.Now().Add(metCacheTTL + time.Hour)
	for _, entry := range body.Properties.Timeseries {
		start, err := time.Parse(time.RFC3339, entry.Time)
		next := entry.Data.NextHour
		if err != nil || next == nil || next.Details.Rain == nil || *next.Details.Rain < 0 || entry.Data.Instant.Details.Temperature == nil || start.After(horizon) {
			continue
		}
		forecast.hours = append(forecast.hours, metHour{start.UTC(), *entry.Data.Instant.Details.Temperature, *next.Details.Rain, next.Summary.Symbol})
	}
	if len(forecast.hours) == 0 {
		return failed, fmt.Errorf("MET forecast without hourly precipitation")
	}
	return forecast, nil
}

// Código WMO aproximado para o símbolo do MET, usado só quando ele é a única
// fonte. Símbolo desconhecido não é convertido em tempo bom.
func metCode(symbol string) (int, bool) {
	base, _, _ := strings.Cut(symbol, "_")
	switch {
	case strings.Contains(base, "thunder"):
		return 95, true
	case strings.Contains(base, "snow"):
		return 71, true
	case strings.Contains(base, "showers"):
		return 80, true
	case strings.Contains(base, "rain"), strings.Contains(base, "sleet"):
		return 61, true
	case base == "fog":
		return 45, true
	case base == "clearsky":
		return 0, true
	case base == "fair":
		return 1, true
	case base == "partlycloudy":
		return 2, true
	case base == "cloudy":
		return 3, true
	}
	return 0, false
}

func (h metHour) raining() bool {
	return h.mm >= rainThresholdMM && !strings.Contains(h.symbol, "snow")
}

// Regra de consenso (issue #27), determinística:
//   - radar mostra chuva no ponto: há chuva, mesmo que os modelos discordem;
//   - dois modelos: só há chuva se os dois indicarem chuva; divergência não é chuva;
//   - um modelo: vale o que ele indica, marcado como "single";
//   - nenhum modelo: dado desconhecido (nil), porque o radar não dá temperatura.
//
// Dado da fonte principal com mais de 30 minutos não participa.
// Regra da chuva: o radar (observação, quadro de até 30 min) decide se chove e
// com que intensidade, como a imagem do mapa mostra; o Open-Meteo (previsão de
// 15 em 15 min) dá a temperatura e o céu quando não chove, e decide sozinho
// quando não há radar. O MET Norway, que só atualiza de hora em hora, não vota:
// é a reserva quando o Open-Meteo não responde. Divergência = radar e previsão
// discordam sobre a chuva; vale o radar.
func consolidate(primary *WeatherData, second *metHour, obs radarObs, now time.Time) *WeatherData {
	data := modelWeather(primary, second, now)
	if data == nil {
		return nil // o radar sozinho não informa temperatura nem céu
	}
	model := data.Source
	if obs.sky == radarUnknown {
		data.RainSources = []string{model}
		data.RainConsensus = consensusOne
		return data
	}
	data.RainSources = []string{model, radarSource}
	radarRaining := obs.sky == radarRain
	data.RainConsensus = consensusAgree
	if radarRaining != data.Raining {
		data.RainConsensus = consensusSplit
	}
	data.Raining = radarRaining
	if radarRaining {
		code, cond, mmh := radarIntensity(obs.strength)
		if data.Code >= 95 { // trovoada prevista: o radar não vê raios
			code, cond = data.Code, condition(data.Code, true)
		}
		data.Code, data.Condition = code, cond
		interval := float64(max(data.IntervalS, 900))
		data.PrecipitationMM = max(data.PrecipitationMM, math.Round(mmh*interval/3600*10)/10)
		return data
	}
	if data.Code >= 51 && !snowCode(data.Code) {
		data.Code = 3 // previsão de chuva sem eco no radar: nublado
	}
	data.PrecipitationMM = 0
	data.Condition = condition(data.Code, false)
	if obs.sky == radarEcho && (data.Condition == "Céu limpo" || data.Condition == "Entre nuvens") {
		data.Condition = "Nublado"
	}
	return data
}

// A previsão do ponto: o Open-Meteo, se recente; senão o MET Norway.
func modelWeather(primary *WeatherData, second *metHour, now time.Time) *WeatherData {
	if primary != nil && now.Sub(primary.At) <= maxWeatherAge {
		data := *primary
		return &data
	}
	if second == nil {
		return nil
	}
	code, ok := metCode(second.symbol)
	if !ok {
		return nil
	}
	raining := second.raining()
	return &WeatherData{
		TemperatureC: second.tempC, Code: code, Condition: condition(code, raining),
		PrecipitationMM: second.mm, Raining: raining, IntervalS: 3600,
		IsDay: !strings.HasSuffix(second.symbol, "_night"), At: second.start, Source: metSource,
	}
}
