import { useEffect, useState } from "react";
import {
  Bell,
  CalendarClock,
  CloudRain,
  LocateFixed,
  MapPin,
  Navigation,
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
  LeadMinutes,
} from "../types";
import { searchPlaces } from "../lib/api";
import { getPosition } from "../lib/navigation";
import { Modal } from "./Modal";

interface Props {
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
  onUpdateOrigin: (
    id: string,
    origin: Coordinate,
    originLabel?: string,
  ) => Promise<Appointment>;
  onRefresh: () => void;
  onNavigateTo: (place: Place) => void;
  onClose: () => void;
}

function defaultDateTimeLocal(): string {
  const d = new Date(Date.now() + 45 * 60_000);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(
    d.getHours(),
  )}:${pad(d.getMinutes())}`;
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
  onUpdateOrigin,
  onRefresh,
  onNavigateTo,
  onClose,
}: Props) {
  const [tab, setTab] = useState<"new" | "list">("new");
  const [title, setTitle] = useState("");
  const [eventTime, setEventTime] = useState(defaultDateTimeLocal);
  const LEAD_OPTIONS: { label: string; value: LeadMinutes }[] = [
  { label: "Sem antecedência", value: 0 },
  { label: "5 min", value: 5 },
  { label: "10 min", value: 10 },
  { label: "15 min", value: 15 },
  { label: "30 min", value: 30 },
  { label: "60 min", value: 60 },
];
  const [isOutdoor, setIsOutdoor] = useState(true);
  const [leadMinutes, setLeadMinutes] = useState<LeadMinutes>(10);
  const [selectedPlace, setSelectedPlace] = useState<Place | null>(
    initialDestination,
  );
  const [query, setQuery] = useState(initialDestination?.name ?? "");
  const [suggestions, setSuggestions] = useState<Place[]>([]);
  const [searching, setSearching] = useState(false);
  const [updatingId, setUpdatingId] = useState<string | null>(null);
  const [localFeedback, setLocalFeedback] = useState("");

  const [resolvedOrigin, setResolvedOrigin] = useState<Coordinate>(origin);
  const [gpsResolved, setGpsResolved] = useState<boolean>(hasGPS);
  const [locatingOrigin, setLocatingOrigin] = useState<boolean>(false);

  // Solicita o GPS automaticamente ao abrir o modal caso ainda não esteja conectado
  useEffect(() => {
    if (hasGPS) {
      setResolvedOrigin(origin);
      setGpsResolved(true);
      return;
    }

    let active = true;
    setLocatingOrigin(true);
    void getPosition({
      enableHighAccuracy: true,
      maximumAge: 15_000,
      timeout: 10_000,
    })
      .then((pos) => {
        if (!active) return;
        setResolvedOrigin({
          lat: pos.coords.latitude,
          lon: pos.coords.longitude,
        });
        setGpsResolved(true);
      })
      .catch(() => {
        // Mantém o centro do mapa (origin) como fallback se o usuário recusar
      })
      .finally(() => {
        if (active) setLocatingOrigin(false);
      });

    return () => {
      active = false;
    };
  }, [hasGPS, origin]);

  useEffect(() => {
    if (selectedPlace && query.trim() === selectedPlace.name) {
      setSuggestions([]);
      return;
    }
    const term = query.trim();
    if (term.length < 2) {
      setSuggestions([]);
      return;
    }

    const controller = new AbortController();
    const timer = setTimeout(async () => {
      setSearching(true);
      try {
        const results = await searchPlaces(term, origin, controller.signal);
        if (!controller.signal.aborted) {
          setSuggestions(results.slice(0, 5));
        }
      } catch {
        if (!controller.signal.aborted) {
          setSuggestions([]);
        }
      } finally {
        if (!controller.signal.aborted) {
          setSearching(false);
        }
      }
    }, 300);

    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  }, [query, origin, selectedPlace]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    onClearError();
    setLocalFeedback("");
    if (!selectedPlace) return;

    const parsedDate = new Date(eventTime);
    if (Number.isNaN(parsedDate.getTime())) return;

    let finalOrigin = resolvedOrigin;
    let finalLabel = gpsResolved
      ? "Localização atual (GPS)"
      : "Ponto no mapa (GPS indisponível)";

    setLocatingOrigin(true);
    try {
      const pos = await getPosition({
        enableHighAccuracy: true,
        maximumAge: 10_000,
        timeout: 8_000,
      });
      finalOrigin = {
        lat: pos.coords.latitude,
        lon: pos.coords.longitude,
      };
      finalLabel = "Localização atual (GPS)";
      setResolvedOrigin(finalOrigin);
      setGpsResolved(true);
    } catch {
      // Usa resolvedOrigin (GPS obtido ao abrir o modal ou centro do mapa como fallback)
    } finally {
      setLocatingOrigin(false);
    }

    await onSchedule({
      title: title.trim(),
      origin: finalOrigin,
      origin_label: finalLabel,
      destination: selectedPlace.position,
      destination_label: selectedPlace.name,
      event_time: parsedDate.toISOString(),
      is_outdoor: isOutdoor,
      lead_minutes: leadMinutes,
    });

    setTitle("");
    setLeadMinutes(10);
    setTab("list");
  };

  const handleRefreshOrigin = async (apptId: string) => {
    onClearError();
    setLocalFeedback("");
    setUpdatingId(apptId);
    try {
      let currentCoords: Coordinate = origin;
      let label = hasGPS ? "Localização atual (GPS)" : "Ponto atual do mapa";
      try {
        const pos = await getPosition({
          enableHighAccuracy: true,
          maximumAge: 10_000,
          timeout: 8_000,
        });
        currentCoords = {
          lat: pos.coords.latitude,
          lon: pos.coords.longitude,
        };
        label = "Localização atual (GPS)";
      } catch {
        // Faz fallback para a última posição conhecida / centro do mapa
      }

      await onUpdateOrigin(apptId, currentCoords, label);
      setLocalFeedback(
        "Ponto de saída atualizado! O tempo de trajeto e o horário de saída serão recalculados.",
      );
    } finally {
      setUpdatingId(null);
    }
  };

  return (
    <Modal title="Compromissos e Alertas" onClose={onClose} full>
      <div className="appt-tabs">
        <button
          type="button"
          className={tab === "new" ? "active" : ""}
          onClick={() => {
            onClearError();
            setLocalFeedback("");
            setTab("new");
          }}
        >
          <Plus size={16} />
          <span>Novo compromisso</span>
        </button>
        <button
          type="button"
          className={tab === "list" ? "active" : ""}
          onClick={() => {
            onClearError();
            setLocalFeedback("");
            setTab("list");
            onRefresh();
          }}
        >
          <CalendarClock size={16} />
          <span>Agenda ({appointments.length})</span>
        </button>
      </div>

      {error && (
        <div className="error-banner" role="alert">
          <span>{error}</span>
        </div>
      )}

      {localFeedback && (
        <div className="appt-origin-note" role="status">
          <LocateFixed size={15} />
          <span>{localFeedback}</span>
        </div>
      )}

      {tab === "new" ? (
        <form className="appt-form" onSubmit={(e) => void handleSubmit(e)}>
          <label className="appt-field">
            <span>Título do compromisso</span>
            <input
              type="text"
              placeholder="Ex.: Aula na UnB, Consulta médica..."
              value={title}
              minLength={2}
              maxLength={120}
              required
              onChange={(e) => setTitle(e.target.value)}
            />
          </label>

          <div className="appt-field">
            <span>Destino no Distrito Federal</span>
            <div className="appt-search-box">
              <Search size={17} />
              <input
                type="text"
                placeholder="Buscar endereço ou local..."
                value={query}
                onChange={(e) => {
                  setQuery(e.target.value);
                  if (selectedPlace && e.target.value !== selectedPlace.name) {
                    setSelectedPlace(null);
                  }
                }}
              />
            </div>

            {searching && (
              <small className="appt-hint">Buscando locais...</small>
            )}

            {suggestions.length > 0 && (
              <div className="appt-suggestions">
                {suggestions.map((place, idx) => (
                  <button
                    type="button"
                    key={`${place.name}-${idx}`}
                    className="appt-suggestion-item"
                    onClick={() => {
                      setSelectedPlace(place);
                      setQuery(place.name);
                      setSuggestions([]);
                    }}
                  >
                    <MapPin size={15} />
                    <div>
                      <strong>{place.name}</strong>
                      <small>{place.address}</small>
                    </div>
                  </button>
                ))}
              </div>
            )}

            {selectedPlace && (
              <small className="appt-selected-badge">
                Destino selecionado: {selectedPlace.name}
              </small>
            )}
          </div>

          <label className="appt-field">
            <span>Data e horário</span>
            <input
              type="datetime-local"
              value={eventTime}
              required
              onChange={(e) => setEventTime(e.target.value)}
            />
          </label>

          <div className="appt-field">
            <span>Antecedência do alerta de saída</span>
            <div
              className="appt-lead-options"
              role="group"
              aria-label="Antecedência do alerta de saída"
            >
              {LEAD_OPTIONS.map((opt) => (
                <button
                  key={opt.value}
                  type="button"
                  className={`appt-snooze-chip ${
                    leadMinutes === opt.value ? "active" : ""
                  }`}
                  onClick={() => setLeadMinutes(opt.value)}
                >
                  {opt.label}
                </button>
              ))}
            </div>
          </div>

          <label className="toggle-row">
            <span>
              <CloudRain size={19} /> Evento ao ar livre (alertar chuva)
            </span>
            <input
              type="checkbox"
              checked={isOutdoor}
              onChange={(e) => setIsOutdoor(e.target.checked)}
            />
            <span className="toggle-track" />
          </label>

          <p className="appt-origin-note">
            <LocateFixed size={15} />
            <span>
              {locatingOrigin ? (
                <>Obtendo sua <strong>localização GPS atual</strong>...</>
              ) : gpsResolved ? (
                <>
                  O alerta de saída será calculado a partir da sua{" "}
                  <strong>localização GPS atual</strong>. Se mudar de lugar antes
                  do evento, atualize o ponto de saída na aba{" "}
                  <strong>Agenda</strong>.
                </>
              ) : (
                <>
                  GPS indisponível — usando o <strong>ponto atual do mapa</strong>{" "}
                  como referência inicial (ou permita o GPS ao salvar).
                </>
              )}
            </span>
          </p>

          <button
            type="submit"
            className="primary-button"
            disabled={
              busy || locatingOrigin || !selectedPlace || title.trim().length < 2
            }
          >
            <Bell size={18} />
            <span>
              {locatingOrigin
                ? "Obtendo localização..."
                : busy
                  ? "Salvando..."
                  : "Agendar monitoramento"}
            </span>
          </button>
        </form>
      ) : (
        <div className="appt-list">
          {notifications.length > 0 && (
            <div className="appt-alerts-section">
              <div className="appt-section-header">
                <h4>Alertas ativos ({notifications.length})</h4>
                <button
                  type="button"
                  className="icon-button"
                  onClick={onRefresh}
                  aria-label="Atualizar alertas"
                >
                  <RefreshCw size={15} />
                </button>
              </div>
              {notifications.map((n) => (
                <div
                  key={n.id}
                  className={`appt-alert-card ${
                    n.type === "weather" ? "is-weather" : "is-departure"
                  }`}
                >
                  <strong>{n.title}</strong>
                  <p>{n.message}</p>
                </div>
              ))}
            </div>
          )}

          {appointments.length === 0 ? (
            <div className="empty-library">
              <CalendarClock size={36} strokeWidth={1.3} />
              <h3>Nenhum compromisso agendado</h3>
              <p>
                Cadastre um compromisso para receber alertas de hora de sair e
                previsão de chuva no destino.
              </p>
            </div>
          ) : (
            appointments.map((appt) => {
              const dt = new Date(appt.event_time);
              const destLabel =
                appt.destination_label ||
                appt.destination_name ||
                "Destino do compromisso";
              const isUpdatingThis = updatingId === appt.id;

              return (
                <div key={appt.id} className="appt-card">
                  <div className="appt-card-top">
                    <div>
                      <strong>{appt.title}</strong>
                      <small style={{ display: "block", marginTop: 3 }}>
                        {dt.toLocaleDateString("pt-BR", {
                          day: "2-digit",
                          month: "2-digit",
                        })}{" "}
                        às{" "}
                        {dt.toLocaleTimeString("pt-BR", {
                          hour: "2-digit",
                          minute: "2-digit",
                        })}
                      </small>
                    </div>
                    <div className="appt-badges">
                      {appt.is_outdoor && (
                        <span className="appt-pill">Ar livre</span>
                      )}
                      {appt.departure_notified && (
                        <span className="appt-pill done">Saída alertada</span>
                      )}
                      {appt.weather_notified && (
                        <span className="appt-pill done">Chuva alertada</span>
                      )}
                    </div>
                  </div>

                  <div className="appt-card-origin">
                    <small>
                      <LocateFixed size={12} /> Saída considerada:{" "}
                      <strong>
                        {appt.origin_label || "Local do agendamento"}
                      </strong>
                    </small>
                    <small>
                      <small>
                        <Bell size={12} /> Alerta de saída:{" "}
                        <strong>
                          {appt.lead_minutes > 0
                            ? `${appt.lead_minutes} min antes do trajeto`
                            : "Sem antecedência extra"}
                        </strong>
                      </small>
                      <MapPin size={12} /> Destino: <strong>{destLabel}</strong>
                    </small>
                  </div>

                  <div className="appt-card-actions">
                    <button
                      type="button"
                      className="text-button"
                      onClick={() => {
                        onClose();
                        onNavigateTo({
                          name: destLabel,
                          address: destLabel,
                          position: appt.destination,
                        });
                      }}
                    >
                      <Navigation size={15} />
                      <span>Traçar rota</span>
                    </button>

                    <button
                      type="button"
                      className="text-button"
                      disabled={busy || isUpdatingThis}
                      onClick={() => void handleRefreshOrigin(appt.id)}
                    >
                      <LocateFixed size={15} />
                      <span>
                        {isUpdatingThis ? "Atualizando..." : "Atualizar saída"}
                      </span>
                    </button>

                    <button
                      type="button"
                      className="icon-button"
                      aria-label={`Excluir ${appt.title}`}
                      onClick={() => void onDelete(appt.id)}
                    >
                      <Trash2 size={16} />
                    </button>
                  </div>
                </div>
              );
            })
          )}
        </div>
      )}
    </Modal>
  );
}
