import { useCallback, useEffect, useRef, useState } from "react";
import type {
  AppNotification,
  Appointment,
  Coordinate,
  CreateAppointmentInput,
} from "../types";
import type { SnoozeMinutes } from "../components/AppointmentAlertOverlay";
import {
  createAppointment,
  fetchAppointments,
  fetchNotifications,
  deleteAppointment,
  dismissNotification,
  snoozeAppointment,
  updateAppointmentOrigin,
} from "./api";

export function useAppointments(onNewAlert?: (alert: AppNotification) => void) {
  const [appointments, setAppointments] = useState<Appointment[]>([]);
  const [notifications, setNotifications] = useState<AppNotification[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const seenIds = useRef<Set<string> | null>(null);
  const alertCallback = useRef(onNewAlert);
  alertCallback.current = onNewAlert;

  const refresh = useCallback(async (signal?: AbortSignal) => {
    try {
      const [appts, notifs] = await Promise.all([
        fetchAppointments(signal),
        fetchNotifications(signal),
      ]);
      if (signal?.aborted) return;

      setAppointments(appts);
      setNotifications(notifs);
      setError("");

      if (seenIds.current === null) {
        seenIds.current = new Set(notifs.map((n) => n.id));
        return;
      }

      for (const item of notifs) {
        if (!seenIds.current.has(item.id)) {
          seenIds.current.add(item.id);
          alertCallback.current?.(item);
          if (
            "Notification" in window &&
            window.Notification.permission === "granted"
          ) {
            new window.Notification(item.title, {
              body: item.message,
              icon: "/icon-192.png",
            });
          }
        }
      }
    } catch (e) {
      if (!signal?.aborted) {
        setError((e as Error).message);
      }
    }
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    void refresh(controller.signal);

    const interval = setInterval(() => {
      if (document.visibilityState === "visible" && navigator.onLine) {
        void refresh(controller.signal);
      }
    }, 10_000);

    return () => {
      controller.abort();
      clearInterval(interval);
    };
  }, [refresh]);

  const schedule = useCallback(
    async (input: CreateAppointmentInput) => {
      setBusy(true);
      setError("");
      try {
        if (
          "Notification" in window &&
          window.Notification.permission === "default"
        ) {
          void window.Notification.requestPermission();
        }
        const created = await createAppointment(input);
        setAppointments((prev) => [created, ...prev]);
        return created;
      } catch (e) {
        const msg = (e as Error).message;
        setError(msg);
        throw e;
      } finally {
        setBusy(false);
      }
    },
    [],
  );

  const snooze = useCallback(
    async (
      id: string,
      minutes: SnoozeMinutes,
      type: "departure" | "weather" = "departure",
    ) => {
      setBusy(true);
      setError("");
      try {
        const updated = await snoozeAppointment(id, minutes, type);
        setAppointments((prev) =>
          prev.map((item) => (item.id === id ? updated : item)),
        );
        setNotifications((prev) =>
          prev.filter(
            (item) => !(item.appointment_id === id && item.type === type),
          ),
        );
        return updated;
      } catch (e) {
        const msg = (e as Error).message;
        setError(msg);
        throw e;
      } finally {
        setBusy(false);
      }
    },
    [],
  );

  const dismissAlert = useCallback(async (notifId: string) => {
    setBusy(true);
    setError("");
    try {
      await dismissNotification(notifId);
      setNotifications((prev) => prev.filter((item) => item.id !== notifId));
    } catch (e) {
      const msg = (e as Error).message;
      setError(msg);
      throw e;
    } finally {
      setBusy(false);
    }
  }, []);

  const updateOrigin = useCallback(
    async (
      id: string,
      origin: Coordinate,
      originLabel = "Localização atual",
    ) => {
      setBusy(true);
      setError("");
      try {
        const updated = await updateAppointmentOrigin(id, origin, originLabel);
        setAppointments((prev) =>
          prev.map((item) => (item.id === id ? updated : item)),
        );
        return updated;
      } catch (e) {
        const msg = (e as Error).message;
        setError(msg);
        throw e;
      } finally {
        setBusy(false);
      }
    },
    [],
  );

  const remove = useCallback(async (id: string) => {
    setError("");
    try {
      await deleteAppointment(id);
      setAppointments((prev) => prev.filter((item) => item.id !== id));
      setNotifications((prev) =>
        prev.filter((item) => item.appointment_id !== id),
      );
      seenIds.current?.clear();
    } catch (e) {
      const msg = (e as Error).message;
      setError(msg);
      throw e;
    }
  }, []);

  return {
    appointments,
    notifications,
    busy,
    error,
    dismissAlert,
    setError,
    refresh,
    schedule,
    snooze,
    updateOrigin,
    remove,
  };
}
