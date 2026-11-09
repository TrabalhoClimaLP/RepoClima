package weather

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/TrabalhoClimaLP/RepoClima/internal/domain"
)

func TestAreaInterpolationAndMissingCells(t *testing.T) {
	area := domain.WeatherArea{Left: 0, Top: 0, Right: 10, Bottom: 10, Columns: 2, Rows: 1, Cells: []domain.WeatherPoint{{Weather: &domain.Weather{TemperatureC: 20, PrecipitationMM: 0, IsDay: true}}, {Weather: &domain.Weather{TemperatureC: 30, PrecipitationMM: 10, IsDay: true}}}}
	w, ok := SampleArea(area, 5, 5)
	if !ok || w.TemperatureC != 25 || w.PrecipitationMM != 5 {
		t.Fatalf("interpolation: %+v %v", w, ok)
	}
	if _, ok := SampleArea(area, 11, 5); ok {
		t.Error("weather invented outside coverage")
	}
	area.Cells[1].Weather = nil
	if _, ok := SampleArea(area, 5, 5); ok {
		t.Error("missing cell presented as dry weather")
	}
	if _, ok := SampleArea(area, 2, 5); !ok {
		t.Error("known cell unnecessarily hidden")
	}
}

func TestAreaBatchCoverageCacheAndPartialData(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		count := len(strings.Split(r.URL.Query().Get("latitude"), ","))
		if count != 12 {
			t.Errorf("batch size: %d", count)
		}
		fmt.Fprint(w, "[")
		for i := 0; i < count; i++ {
			if i > 0 {
				fmt.Fprint(w, ",")
			}
			precipitation := "0"
			if i == 4 {
				precipitation = "null"
			}
			fmt.Fprintf(w, `{"current":{"time":1731168000,"temperature_2m":25,"precipitation":%s,"wind_speed_10m":8,"cloud_cover":80,"weather_code":3,"is_day":1,"interval":900},"current_units":{"temperature_2m":"°C","precipitation":"mm","wind_speed_10m":"km/h"}}`, precipitation)
		}
		fmt.Fprint(w, "]")
	}))
	defer server.Close()
	client := AreaClient{Client: &Client{BaseURL: server.URL, HTTP: server.Client()}}
	area, err := client.Area(context.Background(), 93, 140, 93.03, 140.02)
	if err != nil {
		t.Fatal(err)
	}
	if area.Left > 93 || area.Right < 93.03 || area.Top > 140 || area.Bottom < 140.02 {
		t.Errorf("viewport not covered: %+v", area)
	}
	if area.Cells[4].Weather != nil || area.Cells[4].Error == "" || area.Cells[0].Weather == nil {
		t.Error("partial data lost")
	}
	if _, err := client.Area(context.Background(), 93, 140, 93.03, 140.02); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Error("weather cache ignored")
	}
}

func TestWeatherConditionUsesProviderData(t *testing.T) {
	for _, tc := range []struct {
		w    domain.Weather
		want string
	}{
		{domain.Weather{IsDay: true}, "Ensolarado"}, {domain.Weather{}, "Céu aberto"}, {domain.Weather{CloudCoverPct: 40}, "Entre nuvens"}, {domain.Weather{CloudCoverPct: 90}, "Nublado"}, {domain.Weather{Code: 61}, "Chuva"}, {domain.Weather{Code: 95}, "Trovoadas"}, {domain.Weather{Code: 73}, "Neve"}, {domain.Weather{Code: 45}, "Nevoeiro"},
	} {
		if got := Condition(tc.w); got != tc.want {
			t.Errorf("%+v: %s != %s", tc.w, got, tc.want)
		}
	}
}
