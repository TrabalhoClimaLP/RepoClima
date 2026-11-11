package routing

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/TrabalhoClimaLP/RepoClima/internal/domain"
	"github.com/TrabalhoClimaLP/RepoClima/internal/utils"
)

// MaxRoutes é o total máximo (principal + alternativas) devolvido por Routes.
const MaxRoutes = 3

type Client struct {
	BaseURL string
	HTTP    *http.Client
}

type osrmRoute struct {
	Distance float64 `json:"distance"`
	Duration float64 `json:"duration"`
	Geometry struct {
		Coordinates [][]float64 `json:"coordinates"`
	} `json:"geometry"`
}

// Route devolve só a rota principal (comportamento original do MVP).
func (c *Client) Route(ctx context.Context, from, to domain.Coordinate) (domain.Route, error) {
	routes, err := c.Routes(ctx, from, to, 1)
	if err != nil {
		return domain.Route{}, err
	}
	return routes[0], nil
}

// Routes devolve a rota principal e até max-1 alternativas. O provedor pode
// devolver menos do que o pedido; uma única rota é um resultado normal.
func (c *Client) Routes(ctx context.Context, from, to domain.Coordinate, max int) ([]domain.Route, error) {
	if max < 1 {
		max = 1
	}
	if max > MaxRoutes {
		max = MaxRoutes
	}
	if err := from.Validate(); err != nil {
		return nil, err
	}
	if err := to.Validate(); err != nil {
		return nil, err
	}
	if utils.DistanceM(from, to) < 1 {
		return nil, fmt.Errorf("escolha origem e destino diferentes")
	}
	alternatives := "false"
	if max > 1 {
		alternatives = strconv.Itoa(max - 1)
	}
	address := fmt.Sprintf("%s/route/v1/driving/%.6f,%.6f;%.6f,%.6f?alternatives=%s&overview=full&geometries=geojson&steps=false",
		strings.TrimRight(c.BaseURL, "/"), from.Lon, from.Lat, to.Lon, to.Lat, alternatives)
	var response struct {
		Code   string      `json:"code"`
		Routes []osrmRoute `json:"routes"`
	}
	if err := utils.GetJSON(ctx, c.HTTP, address, &response); err != nil {
		return nil, err
	}
	if response.Code != "Ok" || len(response.Routes) == 0 {
		return nil, fmt.Errorf("nenhuma rota disponível para esses pontos (%s)", response.Code)
	}
	primary, err := convert(response.Routes[0])
	if err != nil {
		return nil, err
	}
	routes := []domain.Route{primary}
	for _, raw := range response.Routes[1:] {
		if len(routes) >= max {
			break
		}
		alt, err := convert(raw)
		if err != nil || isDuplicate(routes, alt) {
			continue // alternativa inválida ou quase idêntica: ignora, não falha
		}
		routes = append(routes, alt)
	}
	return routes, nil
}

func convert(raw osrmRoute) (domain.Route, error) {
	if len(raw.Geometry.Coordinates) < 2 || raw.Distance <= 0 || raw.Duration <= 0 ||
		math.IsInf(raw.Distance, 0) || math.IsInf(raw.Duration, 0) ||
		raw.Duration > (365*24*time.Hour).Seconds() {
		return domain.Route{}, fmt.Errorf("serviço retornou uma rota incompleta")
	}
	result := domain.Route{
		DistanceM: raw.Distance,
		Duration:  time.Duration(raw.Duration * float64(time.Second)),
		Source:    "OSRM · estimativa sem trânsito em tempo real",
	}
	for _, pair := range raw.Geometry.Coordinates {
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

// isDuplicate considera repetida a rota com distância e duração a menos de
// 0,5% de outra já aceita. É um critério simples, que pode descartar uma
// alternativa legítima com métricas quase iguais; está documentado no PR.
func isDuplicate(accepted []domain.Route, candidate domain.Route) bool {
	for _, r := range accepted {
		if math.Abs(r.DistanceM-candidate.DistanceM) <= 0.005*r.DistanceM &&
			math.Abs((r.Duration-candidate.Duration).Seconds()) <= 0.005*r.Duration.Seconds() {
			return true
		}
	}
	return false
}
