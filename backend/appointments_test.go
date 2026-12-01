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

// TestAppointmentsEndpointsAndPersistence valida o fluxo completo das Issues #32 e #33:
// regras de validação da entrada, criação via POST, listagem via GET e persistência no arquivo JSON.
func TestAppointmentsEndpointsAndPersistence(t *testing.T) {
	// Direciona o arquivo de persistência para um diretório temporário isolado do teste,
	// garantindo que o teste não altere dados reais nem deixe lixo no disco ao terminar.
	t.Setenv("APPOINTMENTS_FILE", filepath.Join(t.TempDir(), "appointments.json"))

	a := newAPI()
	handler := a.handler(t.TempDir())

	// 1. Validações de entrada (deve retornar 400 Bad Request para payloads inválidos):
	// - Objeto vazio
	// - Título curto demais (menos de 2 caracteres)
	// - Latitude fora do intervalo válido (-85 a 85)
	// - Horário do compromisso no passado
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

	// 2. Cadastro válido (deve retornar 201 Created com ID e timestamps preenchidos):
	// Define um compromisso ao ar livre para 2 horas no futuro em Brasília.
	future := time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)
	payload := `{"title":"Parque da Cidade","origin":{"lat":-15.7939,"lon":-47.8828},"destination":{"lat":-15.8032,"lon":-47.9084},"event_time":"` + future + `","is_outdoor":true}`
	res := call(t, handler, "POST", "/api/appointments", payload)
	if res.Code != 201 {
		t.Fatalf("esperado 201, recebido %d: %s", res.Code, res.Body.String())
	}

	// Decodifica a resposta JSON para verificar se o ID e os campos foram salvos corretamente.
	var created Appointment
	if err := json.Unmarshal(res.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.Title != "Parque da Cidade" || !created.IsOutdoor {
		t.Fatalf("compromisso inesperado: %+v", created)
	}

	// 3. Consulta dos endpoints de listagem (deve retornar 200 OK):
	// Verifica se GET /api/appointments retorna o compromisso recém-criado.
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

	// Verifica se GET /api/notifications responde com sucesso (inicialmente vazio).
	notifRes := call(t, handler, "GET", "/api/notifications", "")
	if notifRes.Code != 200 {
		t.Fatalf("esperado 200 em /api/notifications, recebido %d", notifRes.Code)
	}

	// 4. Simulação de reinicialização do servidor (valida a persistência atômica da Issue #32):
	// Cria uma nova instância da API lendo o mesmo arquivo JSON do disco e confirma que o compromisso sobreviveu.
	reloaded := newAPI()
	if items := reloaded.appointments.listAppointments(); len(items) != 1 || items[0].ID != created.ID {
		t.Fatalf("persistência falhou ao recarregar: %+v", items)
	}
}

// TestAppointmentWorkerPoolAlertsAndDeduplication valida a Issue #34:
// execução concorrente dos workers para rota e clima, disparo dos alertas de saída e chuva,
// e bloqueio de notificações duplicadas em execuções consecutivas do scheduler.
func TestAppointmentWorkerPoolAlertsAndDeduplication(t *testing.T) {
	t.Setenv("APPOINTMENTS_FILE", filepath.Join(t.TempDir(), "appointments.json"))

	// Sobe um servidor HTTP falso (httptest) para simular as respostas externas de OSRM e Open-Meteo
	// sem depender de internet ou sofrer com instabilidade de APIs externas durante o teste.
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/nearest/"):
			// Simula a via transitável mais próxima do ponto de origem.
			fmt.Fprint(w, `{"code":"Ok","waypoints":[{"location":[-47.88,-15.79],"name":"Via inicial"}]}`)
		case strings.HasPrefix(r.URL.Path, "/route/"):
			// Simula um trajeto de 30 minutos (1800 segundos) entre origem e destino.
			fmt.Fprint(w, `{"code":"Ok","routes":[{"distance":15000,"duration":1800,"geometry":{"type":"LineString","coordinates":[[-47.88,-15.79],[-47.90,-15.80]]},"legs":[]}]}`)
		default:
			// Simula previsão meteorológica com chuva ativa (1.2 mm de precipitação e código WMO 61).
			fmt.Fprint(w, weatherBatchJSON(r, true))
		}
	}))
	defer provider.Close()

	// Redireciona as URLs de rota e clima da API para o servidor falso local.
	a := newAPI()
	a.osrmURL = provider.URL
	a.weatherURL = provider.URL
	a.http = provider.Client()

	now := time.Now().UTC()
	// Cadastra um compromisso ao ar livre marcado para daqui a 35 minutos.
	// Como o trajeto leva 30 min + 10 min de margem de segurança (40 min no total),
	// o horário ideal de saída já foi ultrapassado e o worker deve disparar o alerta imediatamente.
	appt, err := a.appointments.addAppointment(Appointment{
		Title:       "Futebol no Parque",
		Origin:      &Coordinate{Lat: -15.79, Lon: -47.88},
		Destination: Coordinate{Lat: -15.80, Lon: -47.90},
		EventTime:   now.Add(35 * time.Minute),
		IsOutdoor:   true,
		LeadMinutes: 10,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Executa duas rodadas seguidas do scheduler no mesmo instante para garantir
	// que as flags DepartureNotified e WeatherNotified impedem alertas duplicados.
	a.checkAppointments(context.Background(), now)
	a.checkAppointments(context.Background(), now)

	// Deve existir exatamente 1 notificação de partida ("departure") e 1 de chuva ("weather").
	notifs := a.appointments.listNotifications()
	if len(notifs) != 2 {
		t.Fatalf("esperado exatamente 2 notificações (departure + weather), recebido %d: %+v", len(notifs), notifs)
	}

	// Confirma que as duas flags de controle foram gravadas como true no compromisso.
	stored := a.appointments.listAppointments()
	if stored[0].ID != appt.ID || !stored[0].DepartureNotified || !stored[0].WeatherNotified {
		t.Fatalf("flags de notificação não foram atualizadas: %+v", stored[0])
	}
}

// TestDeleteAppointmentRemovesNotificationsAndPersists valida a exclusão via DELETE /api/appointments/{id},
// garantindo que as notificações vinculadas ao compromisso também sejam removidas no disco.
func TestDeleteAppointmentRemovesNotificationsAndPersists(t *testing.T) {
	t.Setenv("APPOINTMENTS_FILE", filepath.Join(t.TempDir(), "appointments.json"))

	a := newAPI()
	handler := a.handler(t.TempDir())

	appt, err := a.appointments.addAppointment(Appointment{
		Title:       "Compromisso Temporário",
		Origin:      &Coordinate{Lat: -15.79, Lon: -47.88},
		Destination: Coordinate{Lat: -15.80, Lon: -47.90},
		EventTime:   time.Now().Add(1 * time.Hour).UTC(),
		IsOutdoor:   true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.appointments.recordNotification(appt.ID, "weather", "Alerta de chuva", "Chuva prevista"); err != nil {
		t.Fatal(err)
	}

	// 1. Excluir ID inexistente deve retornar 404 Not Found
	if res := call(t, handler, "DELETE", "/api/appointments/id-inexistente", ""); res.Code != 404 {
		t.Fatalf("esperado 404, recebido %d", res.Code)
	}

	// 2. Excluir compromisso existente deve retornar 204 No Content
	if res := call(t, handler, "DELETE", "/api/appointments/"+appt.ID, ""); res.Code != 204 {
		t.Fatalf("esperado 204, recebido %d: %s", res.Code, res.Body.String())
	}

	// 3. Confirma remoção em memória e após recarregar o arquivo JSON
	reloaded := newAPI()
	if len(reloaded.appointments.listAppointments()) != 0 || len(reloaded.appointments.listNotifications()) != 0 {
		t.Fatalf("esperado listas vazias após exclusão, recebido appts=%d notifs=%d",
			len(reloaded.appointments.listAppointments()),
			len(reloaded.appointments.listNotifications()))
	}
}

func TestRainAlertUsesForecastAtEventTime(t *testing.T) {
	nowHour := time.Now().UTC().Truncate(time.Hour)
	eventHour := nowHour.Add(2 * time.Hour)
	nowStr := nowHour.Format("2006-01-02T15:04")
	eventStr := eventHour.Format("2006-01-02T15:04")

	t.Run("sol agora e chuva no horario do compromisso", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"current": map[string]any{
					"temperature_2m": 28.0,
					"precipitation":  0.0,
					"weather_code":   0,
					"is_day":         1,
					"time":           nowStr,
					"interval":       900,
				},
				"hourly": map[string]any{
					"time":          []string{nowStr, eventStr},
					"precipitation": []float64{0.0, 8.5},
					"weather_code":  []int{0, 63},
				},
			})
		}))
		defer srv.Close()

		api := newAPI()
		api.weatherURL = srv.URL

		got, err := api.forecastAt(context.Background(), Coordinate{Lat: -15.79, Lon: -47.88}, eventHour)
		if err != nil {
			t.Fatalf("forecastAt falhou: %v", err)
		}
		if !got.Raining {
			t.Fatalf("esperava Raining=true no horario do compromisso (%s), mas obteve false (condition=%q)", eventStr, got.Condition)
		}
		if got.PrecipitationMM != 8.5 {
			t.Fatalf("esperava PrecipitationMM=8.5, mas obteve %.1f", got.PrecipitationMM)
		}
	})

	t.Run("chuva agora e sol no horario do compromisso", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"current": map[string]any{
					"temperature_2m": 21.0,
					"precipitation":  10.0,
					"weather_code":   65,
					"is_day":         1,
					"time":           nowStr,
					"interval":       900,
				},
				"hourly": map[string]any{
					"time":          []string{nowStr, eventStr},
					"precipitation": []float64{10.0, 0.0},
					"weather_code":  []int{65, 1},
				},
			})
		}))
		defer srv.Close()

		api := newAPI()
		api.weatherURL = srv.URL

		got, err := api.forecastAt(context.Background(), Coordinate{Lat: -15.79, Lon: -47.88}, eventHour)
		if err != nil {
			t.Fatalf("forecastAt falhou: %v", err)
		}
		if got.Raining {
			t.Fatalf("esperava Raining=false no horario do compromisso (%s), mas obteve true (condition=%q)", eventStr, got.Condition)
		}
	})
}

func TestAppointmentCustomOriginAndSnooze(t *testing.T) {
	osrmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": "Ok",
			"routes": []map[string]any{
				{
					"distance": 5000.0,
					"duration": 600.0,
					"geometry": map[string]any{
						"type":        "LineString",
						"coordinates": [][]float64{{-47.88, -15.79}, {-47.92, -15.81}},
					},
					"legs": []any{},
				},
			},
		})
	}))
	defer osrmSrv.Close()

	api := newAPI()
	api.osrmURL = osrmSrv.URL
	store, err := newAppointmentStore(filepath.Join(t.TempDir(), "appointments.json"))
	if err != nil {
		t.Fatal(err)
	}
	api.appointments = store
	h := api.handler("")

	// 1. Cria compromisso com ponto de saída personalizado
	eventTime := time.Now().UTC().Add(15 * time.Minute)
	payload := fmt.Sprintf(`{
		"title": "Consulta Médica",
		"origin": {"lat": -15.7938, "lon": -47.8827},
		"origin_label": "Biblioteca Central UnB",
		"destination": {"lat": -15.8100, "lon": -47.9200},
		"destination_label": "Hospital Santa Lúcia",
		"event_time": %q,
		"is_outdoor": false
	}`, eventTime.Format(time.RFC3339))

	req := httptest.NewRequest(http.MethodPost, "/api/appointments", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("esperava 201, obteve %d: %s", rec.Code, rec.Body.String())
	}

	var created Appointment
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.OriginLabel != "Biblioteca Central UnB" || created.DestinationLabel != "Hospital Santa Lúcia" {
		t.Fatalf("rótulos não preservados: %+v", created)
	}

	// 2. Dispara o alerta inicial de saída
	now := time.Now().UTC()
	api.checkAppointments(context.Background(), now)
	if len(store.listNotifications()) != 1 {
		t.Fatalf("esperava 1 notificação inicial, obteve %d", len(store.listNotifications()))
	}

	// 3. Rejeita minuto inválido (ex.: 3 min)
	badSnooze := httptest.NewRequest(http.MethodPost, "/api/appointments/"+created.ID+"/snooze", strings.NewReader(`{"minutes":3}`))
	badSnooze.Header.Set("Content-Type", "application/json")
	badRec := httptest.NewRecorder()
	h.ServeHTTP(badRec, badSnooze)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("esperava 400 para 3 min, obteve %d", badRec.Code)
	}

	// 4. Adia por 2 minutos
	snoozeReq := httptest.NewRequest(http.MethodPost, "/api/appointments/"+created.ID+"/snooze", strings.NewReader(`{"minutes":2}`))
	snoozeReq.Header.Set("Content-Type", "application/json")
	snoozeRec := httptest.NewRecorder()
	h.ServeHTTP(snoozeRec, snoozeReq)
	if snoozeRec.Code != http.StatusOK {
		t.Fatalf("esperava 200 no snooze, obteve %d: %s", snoozeRec.Code, snoozeRec.Body.String())
	}
	if len(store.listNotifications()) != 0 {
		t.Fatalf("esperava notificações antigas limpas durante soneca")
	}

	// 5. Antes de vencer os 2 minutos, não dispara novo alerta
	api.checkAppointments(context.Background(), now.Add(1*time.Minute))
	if len(store.listNotifications()) != 0 {
		t.Fatalf("não deveria disparar alerta antes de vencer o snooze")
	}

	// 6. Após vencer os 2 minutos, dispara novamente
	api.checkAppointments(context.Background(), now.Add(3*time.Minute))
	if len(store.listNotifications()) != 1 {
		t.Fatalf("esperava novo alerta após expirar snooze, obteve %d", len(store.listNotifications()))
	}
}

func TestUpdateAppointmentOriginRecalculatesDeparture(t *testing.T) {
	// Mock OSRM: retorna 5 min (300s) para a origem antiga (-15.79) e 25 min (1500s) para a nova (-15.85)
	osrmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		duration := 300.0
		if strings.Contains(r.URL.Path, "-15.8500") {
			duration = 1500.0
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": "Ok",
			"routes": []map[string]any{
				{
					"distance": 10000.0,
					"duration": duration,
					"geometry": map[string]any{
						"type":        "LineString",
						"coordinates": [][]float64{{-47.88, -15.79}, {-47.92, -15.81}},
					},
					"legs": []any{},
				},
			},
		})
	}))
	defer osrmSrv.Close()

	api := newAPI()
	api.osrmURL = osrmSrv.URL
	store, err := newAppointmentStore(filepath.Join(t.TempDir(), "appointments.json"))
	if err != nil {
		t.Fatal(err)
	}
	api.appointments = store
	h := api.handler("")

	// Compromisso daqui a 30 min: com trajeto de 5 min (+10 min buffer = 15 min), ainda NÃO é hora de sair
	eventTime := time.Now().UTC().Add(30 * time.Minute)
	payload := fmt.Sprintf(`{
		"title": "Reunião",
		"origin": {"lat": -15.7900, "lon": -47.8800},
		"origin_label": "Asa Norte",
		"destination": {"lat": -15.8100, "lon": -47.9200},
		"destination_label": "Esplanada",
		"event_time": %q,
		"is_outdoor": false
	}`, eventTime.Format(time.RFC3339))

	req := httptest.NewRequest(http.MethodPost, "/api/appointments", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("esperava 201, obteve %d: %s", rec.Code, rec.Body.String())
	}

	var created Appointment
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	api.checkAppointments(context.Background(), now)
	if len(store.listNotifications()) != 0 {
		t.Fatalf("não deveria notificar saída ainda com origem próxima")
	}

	// Rejeita origem inválida (400) e ID inexistente (404)
	badReq := httptest.NewRequest(http.MethodPatch, "/api/appointments/"+created.ID+"/origin", strings.NewReader(`{"origin":{"lat":999,"lon":0}}`))
	badReq.Header.Set("Content-Type", "application/json")
	badRec := httptest.NewRecorder()
	h.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("esperava 400 para coordenada inválida, obteve %d", badRec.Code)
	}

	notFoundReq := httptest.NewRequest(http.MethodPatch, "/api/appointments/inexistente/origin", strings.NewReader(`{"origin":{"lat":-15.85,"lon":-47.95}}`))
	notFoundReq.Header.Set("Content-Type", "application/json")
	notFoundRec := httptest.NewRecorder()
	h.ServeHTTP(notFoundRec, notFoundReq)
	if notFoundRec.Code != http.StatusNotFound {
		t.Fatalf("esperava 404 para ID inexistente, obteve %d", notFoundRec.Code)
	}

	// Atualiza origem para um local mais distante (-15.85 -> 25 min + 10 min buffer = 35 min > 30 min)
	patchBody := `{"origin":{"lat":-15.8500,"lon":-47.9500},"origin_label":"Taguatinga"}`
	patchReq := httptest.NewRequest(http.MethodPatch, "/api/appointments/"+created.ID+"/origin", strings.NewReader(patchBody))
	patchReq.Header.Set("Content-Type", "application/json")
	patchRec := httptest.NewRecorder()
	h.ServeHTTP(patchRec, patchReq)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("esperava 200 no PATCH origin, obteve %d: %s", patchRec.Code, patchRec.Body.String())
	}

	var updated Appointment
	if err := json.Unmarshal(patchRec.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.OriginLabel != "Taguatinga" {
		t.Fatalf("esperava origin_label 'Taguatinga', obteve %q", updated.OriginLabel)
	}

	// Com a nova origem mais distante, o worker deve disparar o alerta de saída imediatamente
	api.checkAppointments(context.Background(), now)
	if len(store.listNotifications()) != 1 {
		t.Fatalf("esperava 1 alerta de saída após atualizar origem, obteve %d", len(store.listNotifications()))
	}
}

func TestWeatherAlertSnoozeAndPermanentDismiss(t *testing.T) {
	// Mock Open-Meteo retornando chuva (weather_code 63, 4.2 mm)
	weatherSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		nowUTC := time.Now().UTC().Truncate(time.Hour)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"hourly": map[string]any{
				"time": []string{
					nowUTC.Format("2006-01-02T15:04"),
					nowUTC.Add(time.Hour).Format("2006-01-02T15:04"),
				},
				"precipitation": []float64{4.2, 3.5},
				"weather_code":  []int{63, 63},
			},
		})
	}))
	defer weatherSrv.Close()

	// Mock OSRM retornando trajeto curto (5 min) para que o alerta de saída ainda não dispare
	osrmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": "Ok",
			"routes": []map[string]any{
				{
					"distance": 3000.0,
					"duration": 300.0,
					"geometry": map[string]any{
						"type":        "LineString",
						"coordinates": [][]float64{{-47.88, -15.79}, {-47.90, -15.80}},
					},
					"legs": []any{},
				},
			},
		})
	}))
	defer osrmSrv.Close()

	api := newAPI()
	api.weatherURL = weatherSrv.URL
	api.osrmURL = osrmSrv.URL

	store, err := newAppointmentStore(filepath.Join(t.TempDir(), "appointments.json"))
	if err != nil {
		t.Fatal(err)
	}
	api.appointments = store
	h := api.handler("")

	// 1. Cria compromisso ao ar livre daqui a 45 minutos
	eventTime := time.Now().UTC().Add(45 * time.Minute)
	payload := fmt.Sprintf(`{
		"title": "Treino no Parque",
		"origin": {"lat": -15.7900, "lon": -47.8800},
		"origin_label": "Casa",
		"destination": {"lat": -15.8000, "lon": -47.9000},
		"destination_label": "Parque da Cidade",
		"event_time": %q,
		"is_outdoor": true
	}`, eventTime.Format(time.RFC3339))

	req := httptest.NewRequest(http.MethodPost, "/api/appointments", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("esperava 201, obteve %d: %s", rec.Code, rec.Body.String())
	}

	var created Appointment
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	// 2. Dispara o alerta inicial de chuva
	now := time.Now().UTC()
	api.checkAppointments(context.Background(), now)
	notifs := store.listNotifications()
	if len(notifs) != 1 || notifs[0].Type != "weather" {
		t.Fatalf("esperava 1 notificação de chuva, obteve %+v", notifs)
	}

	// 3. Silencia temporariamente apenas o alerta de chuva por 1 minuto
	snoozeReq := httptest.NewRequest(
		http.MethodPost,
		"/api/appointments/"+created.ID+"/snooze",
		strings.NewReader(`{"minutes":1,"type":"weather"}`),
	)
	snoozeReq.Header.Set("Content-Type", "application/json")
	snoozeRec := httptest.NewRecorder()
	h.ServeHTTP(snoozeRec, snoozeReq)
	if snoozeRec.Code != http.StatusOK {
		t.Fatalf("esperava 200 ao silenciar chuva, obteve %d: %s", snoozeRec.Code, snoozeRec.Body.String())
	}

	var snoozed Appointment
	if err := json.Unmarshal(snoozeRec.Body.Bytes(), &snoozed); err != nil {
		t.Fatal(err)
	}
	if snoozed.DepartureNotified {
		t.Fatalf("silenciar chuva não deveria marcar DepartureNotified como true")
	}
	if len(store.listNotifications()) != 0 {
		t.Fatalf("esperava notificação de chuva limpa durante soneca")
	}

	// 4. Antes de vencer 1 minuto, não dispara novamente
	api.checkAppointments(context.Background(), now.Add(30*time.Second))
	if len(store.listNotifications()) != 0 {
		t.Fatalf("não deveria disparar alerta de chuva antes de expirar 1 minuto")
	}

	// 5. Após vencer 1 minuto, o alerta de chuva volta a disparar
	api.checkAppointments(context.Background(), now.Add(2*time.Minute))
	notifs = store.listNotifications()
	if len(notifs) != 1 || notifs[0].Type != "weather" {
		t.Fatalf("esperava reenvio do alerta de chuva após 1 minuto, obteve %+v", notifs)
	}

	// 6. Dispensa permanentemente apenas a notificação (DELETE /api/notifications/{id})
	delNotifReq := httptest.NewRequest(http.MethodDelete, "/api/notifications/"+notifs[0].ID, nil)
	delNotifRec := httptest.NewRecorder()
	h.ServeHTTP(delNotifRec, delNotifReq)
	if delNotifRec.Code != http.StatusNoContent {
		t.Fatalf("esperava 204 ao dispensar notificação, obteve %d: %s", delNotifRec.Code, delNotifRec.Body.String())
	}

	// Segunda chamada para o mesmo ID deve retornar 404
	delAgainReq := httptest.NewRequest(http.MethodDelete, "/api/notifications/"+notifs[0].ID, nil)
	delAgainRec := httptest.NewRecorder()
	h.ServeHTTP(delAgainRec, delAgainReq)
	if delAgainRec.Code != http.StatusNotFound {
		t.Fatalf("esperava 404 para notificação já dispensada, obteve %d", delAgainRec.Code)
	}

	// 7. Confirma que o compromisso continua ativo na agenda e que o alerta de chuva não volta a tocar
	appts := store.listAppointments()
	if len(appts) != 1 || appts[0].ID != created.ID {
		t.Fatalf("esperava compromisso preservado na agenda, obteve %+v", appts)
	}
	api.checkAppointments(context.Background(), now.Add(5*time.Minute))
	if len(store.listNotifications()) != 0 {
		t.Fatalf("alerta de chuva dispensado permanentemente não deveria reaparecer")
	}
}

func TestAppointmentConfigurableLeadTime(t *testing.T) {
	t.Setenv("APPOINTMENTS_FILE", filepath.Join(t.TempDir(), "appointments.json"))

	// Mock OSRM retornando trajeto de exatamente 15 minutos (900 segundos)
	osrmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/nearest/"):
			fmt.Fprint(w, `{"code":"Ok","waypoints":[{"location":[-47.88,-15.79],"name":"Via inicial"}]}`)
		default:
			fmt.Fprint(w, `{"code":"Ok","routes":[{"distance":8000,"duration":900,"geometry":{"type":"LineString","coordinates":[[-47.88,-15.79],[-47.90,-15.80]]},"legs":[]}]}`)
		}
	}))
	defer osrmSrv.Close()

	a := newAPI()
	a.osrmURL = osrmSrv.URL
	a.http = osrmSrv.Client()
	handler := a.handler(t.TempDir())

	now := time.Now().UTC()
	eventTime := now.Add(40 * time.Minute).Format(time.RFC3339)

	// 1. Deve rejeitar valores não permitidos (400 Bad Request)
	for _, invalidLead := range []int{-5, 7, 20, 45, 90} {
		badPayload := fmt.Sprintf(`{
			"title": "Teste Inválido",
			"origin": {"lat": -15.79, "lon": -47.88},
			"destination": {"lat": -15.80, "lon": -47.90},
			"event_time": %q,
			"lead_minutes": %d
		}`, eventTime, invalidLead)

		if res := call(t, handler, "POST", "/api/appointments", badPayload); res.Code != http.StatusBadRequest {
			t.Fatalf("esperado 400 para lead_minutes=%d, recebido %d: %s", invalidLead, res.Code, res.Body.String())
		}
	}

	// 2. Deve aceitar todas as opções válidas (0, 5, 10, 15, 30, 60)
	for _, validLead := range []int{0, 5, 10, 15, 30, 60} {
		payload := fmt.Sprintf(`{
			"title": "Compromisso %d min",
			"origin": {"lat": -15.79, "lon": -47.88},
			"destination": {"lat": -15.80, "lon": -47.90},
			"event_time": %q,
			"lead_minutes": %d
		}`, validLead, eventTime, validLead)

		res := call(t, handler, "POST", "/api/appointments", payload)
		if res.Code != http.StatusCreated {
			t.Fatalf("esperado 201 para lead_minutes=%d, recebido %d: %s", validLead, res.Code, res.Body.String())
		}
		var created Appointment
		if err := json.Unmarshal(res.Body.Bytes(), &created); err != nil {
			t.Fatal(err)
		}
		if created.LeadMinutes != validLead {
			t.Fatalf("esperado LeadMinutes=%d, obtido %d", validLead, created.LeadMinutes)
		}
	}

	// 3. Verifica disparo seletivo no scheduler (evento em 40 min, trajeto de 15 min):
	// - lead_minutes=0  -> precisa sair em 25 min (NÃO dispara)
	// - lead_minutes=5  -> precisa sair em 20 min (NÃO dispara)
	// - lead_minutes=10 -> precisa sair em 15 min (NÃO dispara)
	// - lead_minutes=15 -> precisa sair em 10 min (NÃO dispara)
	// - lead_minutes=30 -> precisa sair há 5 min  (DISPARA)
	// - lead_minutes=60 -> precisa sair há 35 min (DISPARA)
	a.checkAppointments(context.Background(), now)

	notifs := a.appointments.listNotifications()
	if len(notifs) != 2 {
		t.Fatalf("esperado exatamente 2 notificações (30 min e 60 min), obtido %d: %+v", len(notifs), notifs)
	}
}
