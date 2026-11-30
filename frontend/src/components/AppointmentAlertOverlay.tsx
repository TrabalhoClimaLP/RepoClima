import { useState } from "react";
import {
  AlarmClock,
  Clock,
  CloudRain,
  MapPin,
  Navigation,
  Trash2,
  X,
} from "lucide-react";
import type { Appointment, AppNotification } from "../types";

export type SnoozeMinutes = 1 | 2 | 5 | 10;

interface Props {
  notification: AppNotification | null;
  appointment?: Appointment;
  busy?: boolean;
  onRouteNow: (appointment: Appointment, notification: AppNotification) => void;
  onSnooze: (
    appointment: Appointment,
    notification: AppNotification,
    minutes: SnoozeMinutes,
  ) => void;
  onDismissAlertOnly: (notification: AppNotification) => void;
  onDismissAndDelete: (
    appointment: Appointment,
    notification: AppNotification,
  ) => void;
}

const SNOOZE_OPTIONS: SnoozeMinutes[] = [1, 2, 5, 10];

export function AppointmentAlertOverlay({
  notification,
  appointment,
  busy = false,
  onRouteNow,
  onSnooze,
  onDismissAlertOnly,
  onDismissAndDelete,
}: Props) {
  const [selectedMinutes, setSelectedMinutes] = useState<SnoozeMinutes>(5);
  const [showSnoozePicker, setShowSnoozePicker] = useState(false);

  if (!notification || !appointment) return null;

  const isDeparture = notification.type === "departure";
  const eventTimeLabel = new Date(appointment.event_time).toLocaleTimeString(
    "pt-BR",
    { hour: "2-digit", minute: "2-digit" },
  );

  return (
    <div
      className="appt-alert-backdrop"
      role="dialog"
      aria-modal="true"
      aria-labelledby="appt-alert-heading"
    >
      <div
        className={`appt-alert-dialog ${
          isDeparture ? "is-departure" : "is-rain"
        }`}
      >
        <div className="appt-alert-header">
          <div className="appt-alert-icon">
            {isDeparture ? <Clock size={22} /> : <CloudRain size={22} />}
          </div>
          <div className="appt-alert-heading-group">
            <span className="appt-alert-badge">
                {isDeparture ? "Hora de sair" : "Alerta de chuva"} - Compromisso às{" "}
                {eventTimeLabel}
            </span>
            <h2 id="appt-alert-heading">{appointment.title}</h2>
          </div>
        </div>

        <p className="appt-alert-body">{notification.message}</p>

        <div className="appt-alert-meta">
          <div className="appt-alert-meta-row">
            <Navigation size={14} />
            <span>
              <strong>Ponto de referência do alerta:</strong>{" "}
              {appointment.origin_label || "Local do agendamento"}
            </span>
          </div>
          <div className="appt-alert-meta-row">
            <MapPin size={14} />
            <span>
              <strong>Destino:</strong>{" "}
              {appointment.destination_label || appointment.destination_name}
            </span>
          </div>
        </div>

        <div className="appt-alert-actions">
          {/* Botão de traçar rota aparece apenas no alerta de hora de sair */}
          {isDeparture && (
            <button
              type="button"
              className="appt-alert-btn is-primary"
              disabled={busy}
              onClick={() => onRouteNow(appointment, notification)}
            >
              <Navigation size={16} />
              <span>Traçar rota da minha posição atual</span>
            </button>
          )}

          {/* Silenciar / Adiar temporariamente (ambos os tipos) */}
          {!showSnoozePicker ? (
            <button
              type="button"
              className="appt-alert-btn is-secondary"
              disabled={busy}
              onClick={() => setShowSnoozePicker(true)}
            >
              <AlarmClock size={16} />
              <span>
                {isDeparture
                  ? "Adiar alerta"
                  : "Silenciar alerta temporariamente"}
              </span>
            </button>
          ) : (
            <div className="appt-alert-snooze-box">
              <span className="appt-alert-snooze-label">
                Lembrar novamente em:
              </span>
              <div className="appt-alert-snooze-options">
                {SNOOZE_OPTIONS.map((min) => (
                  <button
                    key={min}
                    type="button"
                    disabled={busy}
                    className={`appt-snooze-chip ${
                      selectedMinutes === min ? "active" : ""
                    }`}
                    onClick={() => setSelectedMinutes(min)}
                  >
                    {min} min
                  </button>
                ))}
              </div>
              <button
                type="button"
                className="appt-alert-btn is-secondary"
                disabled={busy}
                onClick={() => {
                  setShowSnoozePicker(false);
                  onSnooze(appointment, notification, selectedMinutes);
                }}
              >
                <AlarmClock size={15} />
                <span>Confirmar ({selectedMinutes} min)</span>
              </button>
            </div>
          )}

          {/* Ação permanente diferenciada por tipo de alerta */}
          {isDeparture ? (
            <button
              type="button"
              className="appt-alert-btn is-danger"
              disabled={busy}
              onClick={() => {
                setShowSnoozePicker(false);
                onDismissAndDelete(appointment, notification);
              }}
            >
              <Trash2 size={16} />
              <span>Dispensar e excluir compromisso</span>
            </button>
          ) : (
            <button
              type="button"
              className="appt-alert-btn is-secondary"
              disabled={busy}
              onClick={() => {
                setShowSnoozePicker(false);
                onDismissAlertOnly(notification);
              }}
            >
              <X size={16} />
              <span>Dispensar alerta permanentemente</span>
            </button>
          )}
        </div>
      </div>
    </div>
  );
}
