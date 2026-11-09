package routing

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/TrabalhoClimaLP/RepoClima/internal/domain"
	"github.com/TrabalhoClimaLP/RepoClima/internal/utils"
)

type Client struct {
	BaseURL string
	HTTP    *http.Client
}

func (c *Client) Route(ctx context.Context, from, to domain.Coordinate) (domain.Route, error) {
	if err := from.Validate(); err != nil {
		return domain.Route{}, err
	}
	if err := to.Validate(); err != nil {
		return domain.Route{}, err
	}
	if utils.DistanceM(from, to) < 1 {
		return domain.Route{}, fmt.Errorf("escolha origem e destino diferentes")
	}
	address := fmt.Sprintf("%s/route/v1/driving/%.6f,%.6f;%.6f,%.6f?overview=full&geometries=geojson&steps=false", strings.TrimRight(c.BaseURL, "/"), from.Lon, from.Lat, to.Lon, to.Lat)
	var response struct {
		Code   string `json:"code"`
		Routes []struct {
			Distance float64 `json:"distance"`
			Duration float64 `json:"duration"`
			Geometry struct {
				Coordinates [][]float64 `json:"coordinates"`
			} `json:"geometry"`
		} `json:"routes"`
	}
	if err := utils.GetJSON(ctx, c.HTTP, address, &response); err != nil {
		return domain.Route{}, err
	}
	if response.Code != "Ok" || len(response.Routes) == 0 {
		return domain.Route{}, fmt.Errorf("nenhuma rota disponível para esses pontos (%s)", response.Code)
	}
	first := response.Routes[0]
	if len(first.Geometry.Coordinates) < 2 || first.Distance <= 0 || first.Duration <= 0 || math.IsInf(first.Distance, 0) || math.IsInf(first.Duration, 0) || first.Duration > (365*24*time.Hour).Seconds() {
		return domain.Route{}, fmt.Errorf("serviço retornou uma rota incompleta")
	}
	result := domain.Route{DistanceM: first.Distance, Duration: time.Duration(first.Duration * float64(time.Second)), Source: "OSRM · estimativa sem trânsito em tempo real"}
	for _, pair := range first.Geometry.Coordinates {
		if len(pair) < 2 {
			return domain.Route{}, fmt.Errorf("geometria inválida na rota")
		}
		point := domain.Coordinate{Lat: pair[1], Lon: pair[0]}
		if err := point.Validate(); err != nil {
			return domain.Route{}, err
		}
		result.Points = append(result.Points, point)
	}
	return result, nil
}
