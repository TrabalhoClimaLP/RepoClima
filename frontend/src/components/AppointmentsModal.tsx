import { useState } from "react";
import {
  Bell,
  CalendarClock,
  CheckCircle2,
  Clock,
  CloudRain,
  MapPin,
  Navigation2,
  Plus,
  RefreshCw,
  Search,
  Trash2,
} from "lucide-react";
import type {
  AppNotification,
  Appointment,
  Coordinate,
  CreateAppointmentInput,
  Place,
} from "../types";
import { searchPlaces } from "../lib/api";
import { Modal } from "./Modal";

function defaultDateTimeLocal() {
  const date = new Date(Date.now() + 45 * 60 * 1000);
  const offset = date.getTimezoneOffset();
  const local = new Date(date.getTime() - offset * 60 * 1000);
  return local.toISOString().slice(0, 16);
}

function formatDateTime(iso: string) {
  return new Date(iso).toLocaleString("pt-BR", {
    day: "2-digit",
    month: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export function AppointmentsModal({
  origin,
  hasGPS,
  initialDestination,
  appointments,
  notifications,
  busy,
  error,
  onClearError,
  onSchedule,
  onDelete,
  onRefresh,
  onNavigateTo,
  onClose,
}: {
  origin: Coordinate;
  hasGPS: boolean;
  initialDestination: Place | null;
  appointments: Appointment[];
  notifications: AppNotification[];
  busy: boolean;
  error: string;
  onClearError: () => void;
  onSchedule: (input: CreateAppointmentInput) => Promise<Appointment>;
  onDelete: (id: string) => Promise<void>;
  onRefresh: () => Promise<void>;
  onNavigateTo: (place: Place) => void;
  onClose: () => void;
}) {
  const [tab, setTab] = useState<"new" | "list">(
    notifications.length > 0 ? "list" : "new",
  );
  const [title, setTitle] = useState("");
  const [eventTime, setEventTime] = useState(defaultDateTimeLocal);
  const [isOutdoor, setIsOutdoor] = useState(false);
  const [selectedDest, setSelectedDest] = useState<Place | null>(
    initialDestination,
  );
  const [query, setQuery] = useState(initialDestination?.name ?? "");
  const [results, setResults] = useState<Place[]>([]);
  const [searching, setSearching] = useState(false);
  const [localError, setLocalError] = useState("");

  const handleSearch = async () => {
    const trimmed = query.trim();
    if (trimmed.length < 3) {
      setLocalError("Digite ao menos 3 caracteres para buscar o endereço.");
      return;
    }
    setLocalError("");
    setSearching(true);
    try {
      const places = await searchPlaces(trimmed, origin);
      setResults(places);
      if (places.length === 0) {
        setLocalError("Nenhum local encontrado para essa busca.");
      }
    } catch (e) {
      setLocalError((e as Error).message);
    } finally {
      setSearching(false);
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setLocalError("");
    onClearError();

    if (title.trim().length < 2) {
      setLocalError("Informe um título com pelo menos 2 caracteres.");
      return;
    }
    if (!selectedDest) {
      setLocalError("Busque e selecione um local de destino na lista.");
      return;
    }
    const parsed = new Date(eventTime);
    if (Number.isNaN(parsed.getTime()) || parsed.getTime() <= Date.now()) {
      setLocalError("Escolha uma data e horário no futuro.");
      return;
    }

    await onSchedule({
      title: title.trim(),
      origin,
      destination: selectedDest.position,
      event_time: parsed.toISOString(),
      is_outdoor: isOutdoor,
    });

    setTitle("");
    setTab("list");
  };

  return (
    <Modal title="Compromissos e Alertas" onClose={onClose} full>
      <div className="appt-tabs" role="tablist">
        <button
          role="tab"
          aria-selected={tab === "new"}
          className={tab === "new" ? "active" : ""}
          onClick={() => setTab("new")}
        >
          <Plus size={16} />
          Novo compromisso
        </button>
        <button
          role="tab"
          aria-selected={tab === "list"}
          className={tab === "list" ? "active" : ""}
          onClick={() => setTab("list")}
        >
          <Bell size={16} />
          Agenda ({appointments.length})
          {notifications.length > 0 && (
            <span className="appt-badge">{notifications.length}</span>
          )}
        </button>
      </div>

      {tab === "new" ? (
        <form className="appt-form" onSubmit={(e) => void handleSubmit(e)}>
          <div className="search-origin">
            <span className="origin-indicator" />
            <div>
              <strong>
                {hasGPS ? "Origem: sua posição atual (GPS)" : "Origem: centro do mapa"}
              </strong>
              <small>
                {origin.lat.toFixed(4)}, {origin.lon.toFixed(4)}
              </small>
            </div>
          </div>

          <label className="appt-field">
            <span>Título do compromisso</span>
            <input
              type="text"
              placeholder="Ex.: Aula na UnB, Futebol no Parque…"
              maxLength={120}
              value={title}
              onChange={(e) => setTitle(e.target.value)}
            />
          </label>

          <label className="appt-field">
            <span>Data e horário de chegada</span>
            <input
              type="datetime-local"
              value={eventTime}
              onChange={(e) => setEventTime(e.target.value)}
            />
          </label>

          <div className="appt-field">
            <span>Local de destino</span>
            <div className="search-form">
              <Search size={18} />
              <input
                type="text"
                placeholder="Buscar endereço ou ponto em Brasília…"
                value={query}
                onChange={(e) => {
                  setQuery(e.target.value);
                  setSelectedDest(null);
                }}
                onKeyDown={(e) => {
                  if (e.key === "Enter") {
                    e.preventDefault();
                    void handleSearch();
                  }
                }}
              />
              <button
                type="button"
                disabled={searching}
                onClick={() => void handleSearch()}
                aria-label="Buscar destino do compromisso"
              >
                <Search size={17} />
              </button>
            </div>
          </div>

          {selectedDest && (
            <div className="appt-selected-dest">
              <CheckCircle2 size={17} />
              <div>
                <strong>{selectedDest.name}</strong>
                <small>{selectedDest.address}</small>
              </div>
            </div>
          )}

          {results.length > 0 && !selectedDest && (
            <div className="appt-results">
              {results.map((place, idx) => (
                <button
                  type="button"
                  key={idx}
                  className="place-row"
                  onClick={() => {
                    setSelectedDest(place);
                    setQuery(place.name);
                    setResults([]);
                  }}
                >
                  <span className="place-icon">
                    <MapPin size={18} />
                  </span>
                  <span>
                    <strong>{place.name}</strong>
                    <small>{place.address}</small>
                  </span>
                </button>
              ))}
            </div>
          )}

          <label className="toggle-row">
            <span>
              <CloudRain size={20} /> Evento ao ar livre (alertar chuva)
            </span>
            <input
              type="checkbox"
              checked={isOutdoor}
              onChange={(e) => setIsOutdoor(e.target.checked)}
            />
            <span className="toggle-track" />
          </label>

          {(localError || error) && (
            <div className="inline-message" role="alert">
              {localError || error}
            </div>
          )}

          <button className="primary-button" type="submit" disabled={busy}>
            <CalendarClock size={20} />
            <span>{busy ? "Salvando…" : "Agendar monitoramento"}</span>
          </button>
        </form>
      ) : (
        <div className="appt-overview">
          <div className="section-heading">
            <span>ALERTAS PROATIVOS ({notifications.length})</span>
            <button
              className="icon-button"
              onClick={() => void onRefresh()}
              aria-label="Atualizar alertas e compromissos"
            >
              <RefreshCw size={15} />
            </button>
          </div>

          {notifications.length === 0 ? (
            <p className="search-helper">
              Nenhum alerta disparado ainda. O monitor verifica rota e chuva a
              cada minuto para compromissos nas próximas 3 horas.
            </p>
          ) : (
            <div className="appt-notif-list">
              {[...notifications].reverse().map((n) => (
                <div
                  key={n.id}
                  className={`appt-notif-card ${n.type === "weather" ? "is-weather" : "is-departure"}`}
                >
                  {n.type === "weather" ? (
                    <CloudRain size={20} />
                  ) : (
                    <Clock size={20} />
                  )}
                  <div>
                    <strong>{n.title}</strong>
                    <p>{n.message}</p>
                    <small>Emitido em {formatDateTime(n.created_at)}</small>
                  </div>
                </div>
              ))}
            </div>
          )}

          <div className="section-heading">
            <span>COMPROMISSOS MONITORADOS ({appointments.length})</span>
          </div>

          {appointments.length === 0 ? (
            <div className="empty-library">
              <CalendarClock size={36} strokeWidth={1.2} />
              <h3>Nenhum compromisso agendado</h3>
              <p>
                Cadastre um compromisso para receber alertas de hora de sair e
                chuva no destino.
              </p>
              <button
                className="primary-button"
                onClick={() => setTab("new")}
              >
                Agendar agora <Plus size={18} />
              </button>
            </div>
          ) : (
            <div className="appt-list">
              {appointments.map((appt) => (
                <div key={appt.id} className="appt-card">
                  <div className="appt-card-top">
                    <strong>{appt.title}</strong>
                    <span>{formatDateTime(appt.event_time)}</span>
                  </div>
                  <div className="appt-tags">
                    {appt.is_outdoor && (
                      <span className="appt-tag">
                        <CloudRain size={12} /> Ao ar livre
                      </span>
                    )}
                    {appt.departure_notified && (
                      <span className="appt-tag notified">Saída alertada</span>
                    )}
                    {appt.weather_notified && (
                      <span className="appt-tag notified">Chuva alertada</span>
                    )}
                  </div>
                  <div className="appt-card-actions">
                    <button
                        className="text-button"
                        onClick={() => {
                        onClose();
                        onNavigateTo({
                            name: appt.title,
                            address: `${appt.destination.lat.toFixed(4)}, ${appt.destination.lon.toFixed(4)}`,
                            position: appt.destination,
                        });
                        }}
                    >
                        <Navigation2 size={15} /> Traçar rota agora
                    </button>
                    <button
                        className="icon-button"
                        aria-label={`Excluir ${appt.title}`}
                        onClick={() => void onDelete(appt.id)}
                    >
                        <Trash2 size={16} />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      )}
    </Modal>
  );
}
