package main

import (
	"encoding/json"
	"path/filepath"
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
