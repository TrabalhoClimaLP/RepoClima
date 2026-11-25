package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAppointmentsEndpointsAndPersistence(t *testing.T) {
	t.Setenv("APPOINTMENTS_FILE", filepath.Join(t.TempDir(), "appointments.json"))

	a := newAPI()
	handler := a.handler(t.TempDir())

	// 1. Validações de entrada (400 Bad Request)
	for _, invalid := range []string{
		`{}`,
		`{"title":"A","origin":{"lat":-15.79,"lon":-47.88},"destination":{"lat":-15.80,"lon":-47.90},"event_time":"2099-01-01T12:00:00Z"}`,
		`{"title":"Reunião","origin":{"lat":99,"lon":-47.88},"destination":{"lat":-15.80,"lon":-47.90},"event_time":"2099-01-01T12:00:00Z"}`,
		`{"title":"Passado","origin":{"lat":-15.79,"lon":-47.88},"destination":{"lat":-15.80,"lon":-47.90},"event_time":"2020-01-01T12:00:00Z"}`,
	} {
		if r := call(t, handler, "POST", "/api/appointments", invalid); r.Code != 400 {
			t.Fatalf("esperado 400 para %s, recebido %d: %s", invalid, r.Code, r.Body.String())
		}
	}

	// 2. Cadastro válido (201 Created)
	future := time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)
	payload := `{"title":"Parque da Cidade","origin":{"lat":-15.7939,"lon":-47.8828},"destination":{"lat":-15.8032,"lon":-47.9084},"event_time":"` + future + `","is_outdoor":true}`
	res := call(t, handler, "POST", "/api/appointments", payload)
	if res.Code != 201 {
		t.Fatalf("esperado 201, recebido %d: %s", res.Code, res.Body.String())
	}

	var created Appointment
	if err := json.Unmarshal(res.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.Title != "Parque da Cidade" || !created.IsOutdoor {
		t.Fatalf("compromisso inesperado: %+v", created)
	}

	// 3. Listagem de compromissos e notificações (200 OK)
	listRes := call(t, handler, "GET", "/api/appointments", "")
	if listRes.Code != 200 {
		t.Fatalf("esperado 200, recebido %d", listRes.Code)
	}
	var listBody struct {
		Appointments []Appointment `json:"appointments"`
	}
	if err := json.Unmarshal(listRes.Body.Bytes(), &listBody); err != nil || len(listBody.Appointments) != 1 {
		t.Fatalf("listagem inválida: %s (%v)", listRes.Body.String(), err)
	}

	notifRes := call(t, handler, "GET", "/api/notifications", "")
	if notifRes.Code != 200 {
		t.Fatalf("esperado 200 em /api/notifications, recebido %d", notifRes.Code)
	}

	// 4. Recarregamento do disco (valida persistência JSON da #32)
	reloaded := newAPI()
	if items := reloaded.appointments.listAppointments(); len(items) != 1 || items[0].ID != created.ID {
		t.Fatalf("persistência falhou ao recarregar: %+v", items)
	}
}

func TestAppointmentWorkerPoolAlertsAndDeduplication(t *testing.T) {
	t.Setenv("APPOINTMENTS_FILE", filepath.Join(t.TempDir(), "appointments.json"))

	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/nearest/"):
			fmt.Fprint(w, `{"code":"Ok","waypoints":[{"location":[-47.88,-15.79],"name":"Via inicial"}]}`)
		case strings.HasPrefix(r.URL.Path, "/route/"):
			// Simula trajeto de 30 minutos (1800s)
			fmt.Fprint(w, `{"code":"Ok","routes":[{"distance":15000,"duration":1800,"geometry":{"type":"LineString","coordinates":[[-47.88,-15.79],[-47.90,-15.80]]},"legs":[]}]}`)
		default:
			// weatherJSON(true) já retorna precipitation: 1.2mm e code: 61 (chuva ativa)
			fmt.Fprint(w, weatherBatchJSON(r, true))
		}
	}))
	defer provider.Close()

	a := newAPI()
	a.osrmURL = provider.URL
	a.weatherURL = provider.URL
	a.http = provider.Client()

	now := time.Now().UTC()
	// Compromisso ao ar livre daqui a 35 min (com trajeto de 30 min + 10 min margem, já passou da hora de sair)
	appt, err := a.appointments.addAppointment(Appointment{
		Title:       "Futebol no Parque",
		Origin:      Coordinate{Lat: -15.79, Lon: -47.88},
		Destination: Coordinate{Lat: -15.80, Lon: -47.90},
		EventTime:   now.Add(35 * time.Minute),
		IsOutdoor:   true,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Executa duas rodadas seguidas para garantir que não gera notificações duplicadas
	a.checkAppointments(context.Background(), now)
	a.checkAppointments(context.Background(), now)

	notifs := a.appointments.listNotifications()
	if len(notifs) != 2 {
		t.Fatalf("esperado exatamente 2 notificações (departure + weather), recebido %d: %+v", len(notifs), notifs)
	}

	stored := a.appointments.listAppointments()
	if stored[0].ID != appt.ID || !stored[0].DepartureNotified || !stored[0].WeatherNotified {
		t.Fatalf("flags de notificação não foram atualizadas: %+v", stored[0])
	}
}
