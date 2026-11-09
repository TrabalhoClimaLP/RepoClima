// Package weather queries current conditions from Open-Meteo.
package weather

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/TrabalhoClimaLP/RepoClima/internal/domain"
	"github.com/TrabalhoClimaLP/RepoClima/internal/utils"
)

type Client struct {
	BaseURL string
	HTTP    *http.Client
}

type response struct {
	Current struct {
		At            *int64   `json:"time"`
		Interval      int      `json:"interval"`
		Temperature   *float64 `json:"temperature_2m"`
		Precipitation *float64 `json:"precipitation"`
		Wind          *float64 `json:"wind_speed_10m"`
		CloudCover    *float64 `json:"cloud_cover"`
		Code          *int     `json:"weather_code"`
		IsDay         *int     `json:"is_day"`
	} `json:"current"`
	Units struct {
		Temperature   string `json:"temperature_2m"`
		Precipitation string `json:"precipitation"`
		Wind          string `json:"wind_speed_10m"`
	} `json:"current_units"`
}

func (c *Client) Current(ctx context.Context, position domain.Coordinate) (domain.Weather, error) {
	points, err := c.CurrentMany(ctx, []domain.Coordinate{position})
	if err != nil {
		return domain.Weather{}, err
	}
	if points[0].Weather == nil {
		return domain.Weather{}, fmt.Errorf("%s", points[0].Error)
	}
	return *points[0].Weather, nil
}

// CurrentMany requests a small area in one HTTP call. Missing cells remain
// unknown; a missing precipitation value is never interpreted as dry weather.
func (c *Client) CurrentMany(ctx context.Context, positions []domain.Coordinate) ([]domain.WeatherPoint, error) {
	if len(positions) == 0 || len(positions) > 25 {
		return nil, fmt.Errorf("consulte entre 1 e 25 posições por vez")
	}
	latitudes, longitudes := make([]string, len(positions)), make([]string, len(positions))
	for i, p := range positions {
		if err := p.Validate(); err != nil {
			return nil, err
		}
		latitudes[i] = strconv.FormatFloat(p.Lat, 'f', 5, 64)
		longitudes[i] = strconv.FormatFloat(p.Lon, 'f', 5, 64)
	}
	query := url.Values{
		"latitude": {strings.Join(latitudes, ",")}, "longitude": {strings.Join(longitudes, ",")},
		"current":  {"temperature_2m,precipitation,wind_speed_10m,cloud_cover,weather_code,is_day"},
		"timezone": {"GMT"}, "timeformat": {"unixtime"},
		"temperature_unit": {"celsius"}, "wind_speed_unit": {"kmh"}, "precipitation_unit": {"mm"},
	}
	var raw json.RawMessage
	if err := utils.GetJSON(ctx, c.HTTP, strings.TrimRight(c.BaseURL, "/")+"/v1/forecast?"+query.Encode(), &raw); err != nil {
		return nil, err
	}
	var decoded []response
	if len(positions) == 1 && len(raw) > 0 && raw[0] == '{' {
		var value response
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, err
		}
		decoded = []response{value}
	} else if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, fmt.Errorf("resposta meteorológica inválida: %w", err)
	}
	if len(decoded) != len(positions) {
		return nil, fmt.Errorf("quantidade inesperada de posições na resposta meteorológica")
	}
	result := make([]domain.WeatherPoint, len(positions))
	for i, data := range decoded {
		result[i].Position = positions[i]
		value, err := decode(data, positions[i])
		if err != nil {
			result[i].Error = err.Error()
		} else {
			result[i].Weather = &value
		}
	}
	return result, nil
}

func decode(r response, p domain.Coordinate) (domain.Weather, error) {
	data := r.Current
	if data.At == nil || data.Temperature == nil || data.Precipitation == nil || data.Wind == nil || data.CloudCover == nil || data.Code == nil || data.IsDay == nil {
		return domain.Weather{}, fmt.Errorf("dados meteorológicos ausentes nessa região")
	}
	if r.Units.Temperature != "°C" || r.Units.Precipitation != "mm" || r.Units.Wind != "km/h" || *data.Precipitation < 0 || *data.Wind < 0 || *data.CloudCover < 0 || *data.CloudCover > 100 || *data.Code < 0 || *data.Code > 99 || (*data.IsDay != 0 && *data.IsDay != 1) {
		return domain.Weather{}, fmt.Errorf("unidades ou valores meteorológicos inesperados")
	}
	return domain.Weather{Position: p, TemperatureC: *data.Temperature, PrecipitationMM: *data.Precipitation, WindKMH: *data.Wind, CloudCoverPct: *data.CloudCover, Code: *data.Code, IsDay: *data.IsDay == 1, Interval: time.Duration(data.Interval) * time.Second, At: time.Unix(*data.At, 0).UTC(), Source: "Open-Meteo"}, nil
}
