package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Struct de um compromisso, com as informações de ponto de partida, ponto de destino, horário, se o evento é ao ar livre e flags de notificação, para evitar notificação duplicada da hora de partir ou do tempo

type Appointment struct {
	ID                string     `json:"id"`
	Title             string     `json:"title"`
	Origin            Coordinate `json:"origin"`
	Destination       Coordinate `json:"destination"`
	EventTime         time.Time  `json:"event_time"`
	IsOutdoor         bool       `json:"is_outdoor"`
	DepartureNotified bool       `json:"departure_notified"`
	WeatherNotified   bool       `json:"weather_notified"`
	CreatedAt         time.Time  `json:"created_at"`
}

// Struct de uma notificação para um compromisso específico. Pode ser uma notificação de partida (departure), ou de tempo (weather)

type Notification struct {
	ID            string    `json:"id"`
	AppointmentID string    `json:"appointment_id"`
	Type          string    `json:"type"`
	Title         string    `json:"title"`
	Message       string    `json:"message"`
	CreatedAt     time.Time `json:"created_at"`
}

// Struct auxiliar que agrupa compromissos e notificações em um único objeto, para

type persistedState struct {
	Appointments  []Appointment  `json:"appointments"`
	Notifications []Notification `json:"notifications"`
}

// Gerencia a memória dos compromissos no arquivo data/appontments.json

type AppointmentStore struct {
	mu   sync.RWMutex // Cadeado de leitura e escrite. Permite litura simultânea de vários compromissos, mas trava outras rotinas quando uma precisa alterar dados
	path string       // Caminho do arquivo

	// Slices de memória dos compromissos e notificações para acesso rápido
	appointments  []Appointment
	notifications []Notification
}

// Construtor do repositório de compromissos

func newAppointmentStore(path string) (*AppointmentStore, error) {
	store := &AppointmentStore{
		path:          path,
		appointments:  []Appointment{},
		notifications: []Notification{},
	}

	//Tenta ler o arquivo de compromissos no caminho especificado
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return store, nil // Se o arquivo não existe, retorna um repositório vazio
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

// Método que grava em memória uma instância de compromisso

func (s *AppointmentStore) saveLocked() error {
	// O sufixo Locked está aqui por convenção. Ele comunica que o método exige que a rotina esteja travada andes da função poder ser chamada
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}

	// Formata o arquivo JSON com indentação

	payload, err := json.MarshalIndent(persistedState{
		Appointments:  s.appointments,
		Notifications: s.notifications,
	}, "", "  ")
	if err != nil {
		return err
	}
	// Cria um arquivo temporário

	tmpFile, err := os.CreateTemp(filepath.Dir(s.path), "appointments-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()

	// Escreve no arquivo temporário, fecha ele e o renomeia para substituir o arquivo antigo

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

// Método que adiciona um novo compromisso

func (s *AppointmentStore) addAppointment(appt Appointment) (Appointment, error) {
	// Adquire os cadeados de leitura e escrita do compromisso

	s.mu.Lock()
	defer s.mu.Unlock()

	// Gera um ID baseado no TimeStamp em nanossegundos

	if appt.ID == "" {
		appt.ID = fmt.Sprintf("apt-%d", time.Now().UnixNano())
	}
	if appt.CreatedAt.IsZero() {
		appt.CreatedAt = time.Now().UTC()
	}

	// Chama saveLocked() para salvar o compromisso no slice de memória. Se houver erro, desfaz a inserção.

	s.appointments = append(s.appointments, appt)
	if err := s.saveLocked(); err != nil {
		s.appointments = s.appointments[:len(s.appointments)-1]
		return Appointment{}, err
	}
	return appt, nil
}

// Retorna uma cópia dos compromissos no slice

func (s *AppointmentStore) listAppointments() []Appointment {
	// Adquire apenas o cadeado de leitura
	s.mu.RLock()
	defer s.mu.RUnlock()

	// Cria um novo slice e copia os elementos para ele
	out := make([]Appointment, len(s.appointments))
	copy(out, s.appointments)
	return out
}

// Método que retorna cópias dos compromissos ativos dentro da janela informada que ainda possuem alguma notificação pendente

func (s *AppointmentStore) upcomingAppointments(now time.Time, window time.Duration) []Appointment {
	s.mu.RLock()
	defer s.mu.RUnlock()

	limit := now.Add(window)
	var due []Appointment
	for _, appt := range s.appointments {
		if appt.EventTime.Before(now) || appt.EventTime.After(limit) {
			continue
		}
		needsDeparture := !appt.DepartureNotified
		needsWeather := appt.IsOutdoor && !appt.WeatherNotified
		if needsDeparture || needsWeather {
			due = append(due, appt)
		}
	}
	return due
}

// Método que lança uma notificação quando detecta a hora de sair ou chuva no local de destino. A notificação é uma única operação atômica. Se a gravação falhar, o compromisso é marcado como não notificado

func (s *AppointmentStore) recordNotification(apptID, kind, title, message string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Localiza o compromisso por ID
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

	// Se o compromisso não tiver sido notificado, marca-o como notificado (para evitar alertas duplicados)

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

	// Cria a notificaçõa

	notif := Notification{
		ID:            fmt.Sprintf("ntf-%d", time.Now().UnixNano()),
		AppointmentID: apptID,
		Type:          kind,
		Title:         title,
		Message:       message,
		CreatedAt:     time.Now().UTC(),
	}
	s.notifications = append(s.notifications, notif)

	// Reverte o estado em memória se a gravação falhar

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

// Retorna uma cópia das notificações no slice

func (s *AppointmentStore) listNotifications() []Notification {
	// Adquire apenas o cadeado de leitura
	s.mu.RLock()
	defer s.mu.RUnlock()

	// Cria um novo slice e copia os elementos para ele
	out := make([]Notification, len(s.notifications))
	copy(out, s.notifications)
	return out
}

type CreateAppointmentRequest struct {
	Title       string      `json:"title"`
	Origin      *Coordinate `json:"origin"`
	Destination *Coordinate `json:"destination"`
	EventTime   time.Time   `json:"event_time"`
	IsOutdoor   bool        `json:"is_outdoor"`
}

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
	if req.Origin == nil || !req.Origin.valid() || req.Destination == nil || !req.Destination.valid() {
		fail(w, 400, "invalid_coordinates", "Informe origin e destination válidos.")
		return
	}
	if req.EventTime.IsZero() || !req.EventTime.After(time.Now()) {
		fail(w, 400, "invalid_event_time", "O horário do compromisso deve estar no futuro.")
		return
	}

	created, err := a.appointments.addAppointment(Appointment{
		Title:       title,
		Origin:      *req.Origin,
		Destination: *req.Destination,
		EventTime:   req.EventTime.UTC(),
		IsOutdoor:   req.IsOutdoor,
	})
	if err != nil {
		fail(w, 500, "storage_unavailable", "Não foi possível salvar o compromisso.")
		return
	}

	respond(w, 201, created)
}

func (a *API) listAppointments(w http.ResponseWriter, r *http.Request) {
	respond(w, 200, map[string]any{
		"appointments": a.appointments.listAppointments(),
	})
}

func (a *API) listNotifications(w http.ResponseWriter, r *http.Request) {
	respond(w, 200, map[string]any{
		"notifications": a.appointments.listNotifications(),
	})
}

const (
	defaultCheckInterval = time.Minute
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

func (a *API) evaluateAppointment(ctx context.Context, appt Appointment, now time.Time) {
	var wg sync.WaitGroup

	if !appt.DepartureNotified {
		wg.Add(1)
		go func() {
			defer wg.Done()
			checkCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()

			route, err := a.route(checkCtx, []Coordinate{appt.Origin, appt.Destination})
			if err != nil {
				return
			}

			travelDuration := time.Duration(route.DurationS) * time.Second
			leaveBy := appt.EventTime.Add(-(travelDuration + departureBuffer))
			if !now.Before(leaveBy) {
				mins := max(1, int((travelDuration + departureBuffer).Minutes()))
				msg := fmt.Sprintf("Saia agora para %s: trajeto estimado de ~%d min (com margem de segurança).", appt.Title, mins)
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

			weather, err := a.weather(checkCtx, appt.Destination)
			if err != nil || !weather.Raining {
				return
			}

			msg := fmt.Sprintf("Previsão de chuva (%.1f mm) no destino de %s.", weather.PrecipitationMM, appt.Title)
			_, _ = a.appointments.recordNotification(appt.ID, "weather", "Alerta de chuva", msg)
		}()
	}

	wg.Wait()
}
