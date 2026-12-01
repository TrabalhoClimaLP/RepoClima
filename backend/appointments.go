package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Appointment representa um compromisso com ponto de partida, ponto de destino,
// horário, indicador de evento ao ar livre e flags de notificação para evitar
// alertas duplicados de partida ou de clima.
type Appointment struct {
	ID                 string      `json:"id"`
	Title              string      `json:"title"`
	Origin             *Coordinate `json:"origin,omitempty"`
	OriginLabel        string      `json:"origin_label,omitempty"`
	Destination        Coordinate  `json:"destination"`
	DestinationLabel   string      `json:"destination_label"`
	EventTime          time.Time   `json:"event_time"`
	IsOutdoor          bool        `json:"is_outdoor"`
	LeadMinutes        int         `json:"lead_minutes"`
	DepartureNotified  bool        `json:"departure_notified"`
	WeatherNotified    bool        `json:"weather_notified"`
	SnoozeUntil        *time.Time  `json:"snooze_until,omitempty"`
	WeatherSnoozeUntil *time.Time  `json:"weather_snooze_until,omitempty"`
	CreatedAt          time.Time   `json:"created_at"`
}

// Notification representa um alerta gerado para um compromisso específico,
// podendo ser de hora de sair ("departure") ou de previsão de chuva ("weather").
type Notification struct {
	ID            string    `json:"id"`
	AppointmentID string    `json:"appointment_id"`
	Type          string    `json:"type"`
	Title         string    `json:"title"`
	Message       string    `json:"message"`
	CreatedAt     time.Time `json:"created_at"`
}

// persistedState agrupa compromissos e notificações em um único objeto
// para serializar e carregar o arquivo JSON.
type persistedState struct {
	Appointments  []Appointment  `json:"appointments"`
	Notifications []Notification `json:"notifications"`
}

// AppointmentStore gerencia os compromissos e notificações em memória
// sincronizados com o arquivo data/appointments.json.
type AppointmentStore struct {
	mu   sync.RWMutex // Cadeado de leitura e escrita: permite leitura simultânea, mas trava outras goroutines durante alterações.
	path string       // Caminho do arquivo JSON no disco.

	// Slices em memória dos compromissos e notificações para acesso rápido.
	appointments  []Appointment
	notifications []Notification
}

// newAppointmentStore inicializa o repositório de compromissos carregando
// os dados existentes no disco, caso o arquivo já tenha sido criado.
func newAppointmentStore(path string) (*AppointmentStore, error) {
	store := &AppointmentStore{
		path:          path,
		appointments:  []Appointment{},
		notifications: []Notification{},
	}

	// Tenta ler o arquivo de compromissos no caminho especificado.
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return store, nil // Se o arquivo não existe, retorna um repositório vazio.
	}
	if err != nil {
		return nil, fmt.Errorf("ler arquivo de compromissos: %w", err)
	}
	if len(data) == 0 {
		return store, nil
	}

	var state persistedState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("decodificar compromissos: %w", err)
	}
	if state.Appointments != nil {
		store.appointments = state.Appointments
	}
	if state.Notifications != nil {
		store.notifications = state.Notifications
	}
	return store, nil
}

// saveLocked grava no disco o estado atual em memória de forma atômica.
// O sufixo Locked comunica por convenção que o método exige que store.mu.Lock()
// já esteja adquirido antes da chamada.
func (s *AppointmentStore) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}

	// Formata o payload JSON com indentação.
	payload, err := json.MarshalIndent(persistedState{
		Appointments:  s.appointments,
		Notifications: s.notifications,
	}, "", "  ")
	if err != nil {
		return err
	}

	// Cria um arquivo temporário na mesma pasta para garantir substituição atômica.
	tmpFile, err := os.CreateTemp(filepath.Dir(s.path), "appointments-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()

	// Escreve no arquivo temporário, fecha-o e o renomeia para substituir o arquivo antigo.
	if _, err := tmpFile.Write(payload); err != nil {
		tmpFile.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}

	return os.Rename(tmpPath, s.path)
}

// addAppointment adiciona um novo compromisso em memória e persiste no disco.
func (s *AppointmentStore) addAppointment(appt Appointment) (Appointment, error) {
	// Adquire o cadeado exclusivo de escrita.
	s.mu.Lock()
	defer s.mu.Unlock()

	// Gera um ID baseado no timestamp em nanossegundos.
	if appt.ID == "" {
		appt.ID = fmt.Sprintf("apt-%d", time.Now().UnixNano())
	}
	if appt.CreatedAt.IsZero() {
		appt.CreatedAt = time.Now().UTC()
	}

	// Salva no slice em memória e persiste via saveLocked(). Se houver erro no disco, desfaz a inserção.
	s.appointments = append(s.appointments, appt)
	if err := s.saveLocked(); err != nil {
		s.appointments = s.appointments[:len(s.appointments)-1]
		return Appointment{}, err
	}
	return appt, nil
}

// listAppointments retorna uma cópia segura dos compromissos armazenados.
func (s *AppointmentStore) listAppointments() []Appointment {
	// Adquire apenas o cadeado de leitura.
	s.mu.RLock()
	defer s.mu.RUnlock()

	// Cria um novo slice e copia os elementos para evitar alterações externas sem lock.
	out := make([]Appointment, len(s.appointments))
	copy(out, s.appointments)
	return out
}

// deleteAppointment remove um compromisso pelo ID e limpa suas notificações vinculadas.
func (s *AppointmentStore) deleteAppointment(id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i := range s.appointments {
		if s.appointments[i].ID == id {
			idx = i
			break
		}
	}
	if idx == -1 {
		return false, nil
	}

	prevAppts := append([]Appointment(nil), s.appointments...)
	prevNotifs := append([]Notification(nil), s.notifications...)

	s.appointments = append(s.appointments[:idx], s.appointments[idx+1:]...)
	filteredNotifs := s.notifications[:0]
	for _, n := range s.notifications {
		if n.AppointmentID != id {
			filteredNotifs = append(filteredNotifs, n)
		}
	}
	s.notifications = filteredNotifs

	if err := s.saveLocked(); err != nil {
		s.appointments = prevAppts
		s.notifications = prevNotifs
		return false, err
	}
	return true, nil
}

// snoozeAppointment adia apenas o tipo de alerta especificado ("departure" ou "weather")
// pelo número de minutos informado e remove as notificações daquele tipo.
func (s *AppointmentStore) snoozeAppointment(id, kind string, minutes int) (Appointment, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i := range s.appointments {
		if s.appointments[i].ID == id {
			idx = i
			break
		}
	}
	if idx == -1 {
		return Appointment{}, false, nil
	}

	prevAppt := s.appointments[idx]
	prevNotifs := append([]Notification(nil), s.notifications...)
	until := time.Now().UTC().Add(time.Duration(minutes) * time.Minute)

	if kind == "weather" {
		s.appointments[idx].WeatherSnoozeUntil = &until
		s.appointments[idx].WeatherNotified = true
	} else {
		s.appointments[idx].SnoozeUntil = &until
		s.appointments[idx].DepartureNotified = true
	}

	filtered := s.notifications[:0]
	for _, n := range s.notifications {
		if n.AppointmentID == id && (kind == "" || n.Type == kind) {
			continue
		}
		filtered = append(filtered, n)
	}
	s.notifications = filtered

	if err := s.saveLocked(); err != nil {
		s.appointments[idx] = prevAppt
		s.notifications = prevNotifs
		return Appointment{}, false, err
	}
	return s.appointments[idx], true, nil
}

// upcomingAppointments verifica separadamente se a soneca de partida ou a soneca
// de clima expirou, sem que uma interfira na outra.
func (s *AppointmentStore) upcomingAppointments(now time.Time, window time.Duration) []Appointment {
	s.mu.Lock()
	defer s.mu.Unlock()

	limit := now.Add(window)
	dirty := false
	var due []Appointment

	for i := range s.appointments {
		appt := &s.appointments[i]

		if appt.SnoozeUntil != nil && !now.Before(*appt.SnoozeUntil) {
			appt.SnoozeUntil = nil
			appt.DepartureNotified = false
			dirty = true
		}
		if appt.WeatherSnoozeUntil != nil && !now.Before(*appt.WeatherSnoozeUntil) {
			appt.WeatherSnoozeUntil = nil
			appt.WeatherNotified = false
			dirty = true
		}

		if appt.EventTime.Before(now) || appt.EventTime.After(limit) {
			continue
		}

		needsDeparture := !appt.DepartureNotified && appt.SnoozeUntil == nil
		needsWeather := appt.IsOutdoor && !appt.WeatherNotified && appt.WeatherSnoozeUntil == nil
		if needsDeparture || needsWeather {
			due = append(due, *appt)
		}
	}

	if dirty {
		_ = s.saveLocked()
	}
	return due
}

// recordNotification registra uma notificação de partida ou clima em uma única operação atômica.
// Se a gravação no disco falhar, o estado em memória é revertido.
func (s *AppointmentStore) recordNotification(apptID, kind, title, message string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Localiza o compromisso por ID.
	idx := -1
	for i := range s.appointments {
		if s.appointments[i].ID == apptID {
			idx = i
			break
		}
	}
	if idx == -1 {
		return false, nil
	}

	// Se o compromisso ainda não tiver sido notificado, marca-o para evitar alertas duplicados.
	switch kind {
	case "departure":
		if s.appointments[idx].DepartureNotified {
			return false, nil
		}
		s.appointments[idx].DepartureNotified = true
	case "weather":
		if s.appointments[idx].WeatherNotified {
			return false, nil
		}
		s.appointments[idx].WeatherNotified = true
	default:
		return false, fmt.Errorf("tipo de notificação inválido: %s", kind)
	}

	// Cria a notificação.
	notif := Notification{
		ID:            fmt.Sprintf("ntf-%d", time.Now().UnixNano()),
		AppointmentID: apptID,
		Type:          kind,
		Title:         title,
		Message:       message,
		CreatedAt:     time.Now().UTC(),
	}
	s.notifications = append(s.notifications, notif)

	// Reverte o estado em memória se a gravação no disco falhar.
	if err := s.saveLocked(); err != nil {
		if kind == "departure" {
			s.appointments[idx].DepartureNotified = false
		} else {
			s.appointments[idx].WeatherNotified = false
		}
		s.notifications = s.notifications[:len(s.notifications)-1]
		return false, err
	}
	return true, nil
}

// listNotifications retorna uma cópia segura das notificações armazenadas.
func (s *AppointmentStore) listNotifications() []Notification {
	// Adquire apenas o cadeado de leitura.
	s.mu.RLock()
	defer s.mu.RUnlock()

	// Cria um novo slice e copia os elementos para evitar alterações externas sem lock.
	out := make([]Notification, len(s.notifications))
	copy(out, s.notifications)
	return out
}

// CreateAppointmentRequest define o payload esperado em POST /api/appointments.
type CreateAppointmentRequest struct {
	Title            string      `json:"title"`
	Origin           *Coordinate `json:"origin"`
	OriginLabel      string      `json:"origin_label"`
	Destination      *Coordinate `json:"destination"`
	DestinationLabel string      `json:"destination_label"`
	EventTime        time.Time   `json:"event_time"`
	IsOutdoor        bool        `json:"is_outdoor"`
	LeadMinutes      *int        `json:"lead_minutes,omitempty"`
}

// createAppointment valida os dados recebidos e cadastra um novo compromisso.
func (a *API) createAppointment(w http.ResponseWriter, r *http.Request) {
	var req CreateAppointmentRequest
	if !decode(w, r, &req) {
		return
	}

	title := strings.TrimSpace(req.Title)
	if n := len([]rune(title)); n < 2 || n > 120 {
		fail(w, 400, "invalid_title", "Informe um título entre 2 e 120 caracteres.")
		return
	}
	if req.Destination == nil || !req.Destination.valid() {
		fail(w, 400, "invalid_coordinates", "Informe um destino válido.")
		return
	}
	if req.Origin != nil && !req.Origin.valid() {
		fail(w, 400, "invalid_coordinates", "O ponto de saída informado é inválido.")
		return
	}
	if req.EventTime.IsZero() || !req.EventTime.After(time.Now()) {
		fail(w, 400, "invalid_event_time", "O horário do compromisso deve estar no futuro.")
		return
	}

	leadMinutes := int(departureBuffer / time.Minute) // padrão 10 min
	if req.LeadMinutes != nil {
		switch *req.LeadMinutes {
		case 0, 5, 10, 15, 30, 60:
			leadMinutes = *req.LeadMinutes
		default:
			fail(w, 400, "invalid_lead_minutes", "A antecedência deve ser 0, 5, 10, 15, 30 ou 60 minutos.")
			return
		}
	}

	created, err := a.appointments.addAppointment(Appointment{
		Title:            title,
		Origin:           req.Origin,
		OriginLabel:      strings.TrimSpace(req.OriginLabel),
		Destination:      *req.Destination,
		DestinationLabel: strings.TrimSpace(req.DestinationLabel),
		EventTime:        req.EventTime.UTC(),
		IsOutdoor:        req.IsOutdoor,
		LeadMinutes:      leadMinutes,
	})
	if err != nil {
		fail(w, 500, "storage_unavailable", "Não foi possível salvar o compromisso.")
		return
	}

	respond(w, 201, created)
}

// SnoozeAppointmentRequest define o payload esperado em POST /api/appointments/{id}/snooze.
type SnoozeAppointmentRequest struct {
	Minutes int    `json:"minutes"`
	Type    string `json:"type"`
}

// dismissNotification remove apenas a notificação do armazenamento sem excluir o compromisso.
// Como DepartureNotified / WeatherNotified já está true no compromisso, o alerta não volta a tocar.
func (s *AppointmentStore) dismissNotification(notifID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i := range s.notifications {
		if s.notifications[i].ID == notifID {
			idx = i
			break
		}
	}
	if idx == -1 {
		return false, nil
	}

	prevNotifs := append([]Notification(nil), s.notifications...)
	s.notifications = append(s.notifications[:idx], s.notifications[idx+1:]...)

	if err := s.saveLocked(); err != nil {
		s.notifications = prevNotifs
		return false, err
	}
	return true, nil
}

// listAppointments responde com a lista de compromissos cadastrados.
func (a *API) listAppointments(w http.ResponseWriter, r *http.Request) {
	respond(w, 200, map[string]any{
		"appointments": a.appointments.listAppointments(),
	})
}

// deleteAppointment exclui um compromisso cadastrado pelo seu identificador.
func (a *API) deleteAppointment(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		fail(w, 400, "invalid_id", "Informe o identificador do compromisso.")
		return
	}

	deleted, err := a.appointments.deleteAppointment(id)
	if err != nil {
		fail(w, 500, "storage_unavailable", "Não foi possível excluir o compromisso.")
		return
	}
	if !deleted {
		fail(w, 404, "not_found", "Compromisso não encontrado.")
		return
	}

	w.WriteHeader(204)
}

func (a *API) snoozeAppointment(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		fail(w, 400, "invalid_id", "Informe o identificador do compromisso.")
		return
	}

	var req SnoozeAppointmentRequest
	if !decode(w, r, &req) {
		return
	}
	switch req.Minutes {
	case 1, 2, 5, 10:
	default:
		fail(w, 400, "invalid_snooze_minutes", "O adiamento deve ser de 1, 2, 5 ou 10 minutos.")
		return
	}

	kind := strings.TrimSpace(req.Type)
	if kind == "" {
		kind = "departure"
	}
	if kind != "departure" && kind != "weather" {
		fail(w, 400, "invalid_type", "Tipo de alerta inválido.")
		return
	}

	updated, found, err := a.appointments.snoozeAppointment(id, kind, req.Minutes)
	if err != nil {
		fail(w, 500, "storage_unavailable", "Não foi possível adiar o alerta.")
		return
	}
	if !found {
		fail(w, 404, "not_found", "Compromisso não encontrado.")
		return
	}

	respond(w, 200, updated)
}

func (a *API) dismissNotification(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		fail(w, 400, "invalid_id", "Informe o identificador da notificação.")
		return
	}

	deleted, err := a.appointments.dismissNotification(id)
	if err != nil {
		fail(w, 500, "storage_unavailable", "Não foi possível dispensar o alerta.")
		return
	}
	if !deleted {
		fail(w, 404, "not_found", "Notificação não encontrada.")
		return
	}

	w.WriteHeader(204)
}

// listNotifications responde com a lista de notificações geradas pelo monitoramento.
func (a *API) listNotifications(w http.ResponseWriter, r *http.Request) {
	respond(w, 200, map[string]any{
		"notifications": a.appointments.listNotifications(),
	})
}

const (
	defaultCheckInterval = 15 * time.Second
	lookaheadWindow      = 3 * time.Hour
	departureBuffer      = 10 * time.Minute
	schedulerWorkers     = 3
)

// startAppointmentScheduler inicia o loop periódico de monitoramento em background
// e encerra graciosamente quando ctx for cancelado.
func (a *API) startAppointmentScheduler(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = defaultCheckInterval
	}

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				a.checkAppointments(ctx, time.Now().UTC())
			}
		}
	}()
}

// checkAppointments busca compromissos próximos e os distribui para um worker pool fixo.
func (a *API) checkAppointments(ctx context.Context, now time.Time) {
	due := a.appointments.upcomingAppointments(now, lookaheadWindow)
	if len(due) == 0 {
		return
	}

	jobs := make(chan Appointment, len(due))
	var wg sync.WaitGroup

	workerCount := min(schedulerWorkers, len(due))
	for range workerCount {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for appt := range jobs {
				if ctx.Err() != nil {
					return
				}
				a.evaluateAppointment(ctx, appt, now)
			}
		}()
	}

	for _, appt := range due {
		jobs <- appt
	}
	close(jobs)
	wg.Wait()
}

// evaluateAppointment verifica em paralelo o tempo de trajeto (OSRM) e a previsão
// de chuva no destino para decidir se dispara notificações de saída ou de clima.
func (a *API) evaluateAppointment(ctx context.Context, appt Appointment, now time.Time) {
	var wg sync.WaitGroup

	if !appt.DepartureNotified && appt.Origin != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			checkCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()

			route, err := a.route(checkCtx, []Coordinate{*appt.Origin, appt.Destination})
			if err != nil {
				return
			}

			travelDuration := time.Duration(route.DurationS) * time.Second
			lead := time.Duration(appt.LeadMinutes) * time.Minute
			if lead < 0 {
				lead = 0
			}
			leaveBy := appt.EventTime.Add(-(travelDuration + lead))
			if !now.Before(leaveBy) {
				travelMins := max(1, int(travelDuration.Minutes()))
				var msg string
				if appt.LeadMinutes > 0 {
					msg = fmt.Sprintf(
						"Saia agora para %s: trajeto estimado de ~%d min (+ %d min de antecedência).",
						appt.Title, travelMins, appt.LeadMinutes,
					)
				} else {
					msg = fmt.Sprintf(
						"Saia agora para %s: trajeto estimado de ~%d min (sem antecedência extra).",
						appt.Title, travelMins,
					)
				}
				_, _ = a.appointments.recordNotification(appt.ID, "departure", "Hora de sair", msg)
			}
		}()
	}

	if appt.IsOutdoor && !appt.WeatherNotified {
		wg.Add(1)
		go func() {
			defer wg.Done()
			checkCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()

			weather, err := a.forecastAt(checkCtx, appt.Destination, appt.EventTime)
			if err != nil || !weather.Raining {
				return
			}

			msg := fmt.Sprintf("Previsão de chuva (%.1f mm) no destino de %s.", weather.PrecipitationMM, appt.Title)
			_, _ = a.appointments.recordNotification(appt.ID, "weather", "Alerta de chuva", msg)
		}()
	}

	wg.Wait()
}

// updateOrigin atualiza o ponto de saída de um compromisso existente e reativa
// o cálculo de alerta de saída para o novo trajeto.
func (s *AppointmentStore) updateOrigin(id string, origin Coordinate, originLabel string) (Appointment, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i := range s.appointments {
		if s.appointments[i].ID == id {
			idx = i
			break
		}
	}
	if idx == -1 {
		return Appointment{}, false, nil
	}

	prev := s.appointments[idx]
	s.appointments[idx].Origin = &origin
	s.appointments[idx].OriginLabel = originLabel
	s.appointments[idx].DepartureNotified = false
	s.appointments[idx].SnoozeUntil = nil

	if err := s.saveLocked(); err != nil {
		s.appointments[idx] = prev
		return Appointment{}, false, err
	}
	return s.appointments[idx], true, nil
}

type UpdateOriginRequest struct {
	Origin      *Coordinate `json:"origin"`
	OriginLabel string      `json:"origin_label"`
}

// updateAppointmentOrigin atualiza o ponto de origem de um compromisso existente
// com a localização atual do usuário e força o recálculo do horário de saída.
func (a *API) updateAppointmentOrigin(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		fail(w, 400, "invalid_id", "Informe o identificador do compromisso.")
		return
	}

	var req UpdateOriginRequest
	if !decode(w, r, &req) {
		return
	}
	if req.Origin == nil || !req.Origin.valid() {
		fail(w, 400, "invalid_coordinates", "Informe uma localização de origem válida.")
		return
	}

	label := strings.TrimSpace(req.OriginLabel)
	if label == "" {
		label = "Localização atual"
	}

	updated, found, err := a.appointments.updateOrigin(id, *req.Origin, label)
	if err != nil {
		fail(w, 500, "storage_unavailable", "Não foi possível atualizar o ponto de saída.")
		return
	}
	if !found {
		fail(w, 404, "not_found", "Compromisso não encontrado.")
		return
	}

	respond(w, 200, updated)
}

// forecastAt consulta a previsão horária da Open-Meteo para o horário exato do compromisso (target).
// Se a previsão horária falhar, faz fallback para o clima atual (a.weather).
func (a *API) forecastAt(ctx context.Context, pos Coordinate, target time.Time) (WeatherData, error) {
	query := url.Values{
		"latitude":      {fmt.Sprintf("%.4f", pos.Lat)},
		"longitude":     {fmt.Sprintf("%.4f", pos.Lon)},
		"hourly":        {"precipitation,weather_code"},
		"forecast_days": {"2"},
		"timezone":      {"UTC"},
	}
	endpoint := strings.TrimRight(a.weatherURL, "/") + "/v1/forecast?" + query.Encode()

	var body struct {
		Hourly struct {
			Time          []string  `json:"time"`
			Precipitation []float64 `json:"precipitation"`
			WeatherCode   []int     `json:"weather_code"`
		} `json:"hourly"`
	}

	if err := a.get(ctx, endpoint, &body); err != nil {
		return a.weather(ctx, pos)
	}

	n := min(len(body.Hourly.Time), len(body.Hourly.Precipitation), len(body.Hourly.WeatherCode))
	if n == 0 {
		return a.weather(ctx, pos)
	}

	targetUTC := target.UTC()
	bestIdx := 0
	bestDiff := time.Duration(1<<63 - 1)
	for i := 0; i < n; i++ {
		t, err := time.Parse("2006-01-02T15:04", body.Hourly.Time[i])
		if err != nil {
			continue
		}
		diff := t.Sub(targetUTC)
		if diff < 0 {
			diff = -diff
		}
		if diff < bestDiff {
			bestDiff = diff
			bestIdx = i
		}
	}

	code := body.Hourly.WeatherCode[bestIdx]
	precip := body.Hourly.Precipitation[bestIdx]
	raining := isRaining(code, precip)

	return WeatherData{
		Code:            code,
		Condition:       condition(code, raining),
		PrecipitationMM: precip,
		Raining:         raining,
		At:              targetUTC,
		Source:          "open-meteo-hourly",
	}, nil
}
