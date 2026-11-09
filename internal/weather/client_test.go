package weather

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/TrabalhoClimaLP/RepoClima/internal/domain"
)

func TestCurrentDoesNotTreatMissingDataAsZero(t *testing.T) {
	for _, tc := range []struct {
		name, precipitation, windUnit string
		valid                         bool
	}{
		{"zero is valid", "0", "km/h", true}, {"missing is unavailable", "null", "km/h", false}, {"unexpected units", "0", "m/s", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("timeformat") != "unixtime" || r.URL.Query().Get("timezone") != "GMT" {
					t.Error("timestamp options missing")
				}
				fmt.Fprintf(w, `{"current":{"time":1731168000,"temperature_2m":24.5,"precipitation":%s,"wind_speed_10m":12,"cloud_cover":40,"weather_code":2,"is_day":1,"interval":900},"current_units":{"temperature_2m":"°C","precipitation":"mm","wind_speed_10m":"%s"}}`, tc.precipitation, tc.windUnit)
			}))
			defer server.Close()
			client := Client{BaseURL: server.URL, HTTP: server.Client()}
			value, err := client.Current(context.Background(), domain.Coordinate{Lat: -15.79, Lon: -47.88})
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v err=%v", tc.valid, err)
			}
			if tc.valid && (value.TemperatureC != 24.5 || value.PrecipitationMM != 0 || value.At.Location().String() != "UTC") {
				t.Errorf("wrong weather: %+v", value)
			}
		})
	}
}
