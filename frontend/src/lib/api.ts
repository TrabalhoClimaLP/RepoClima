import type {
  AppNotification,
  Appointment,
  Coordinate,
  CreateAppointmentInput,
  Journey,
  Place,
  Radar,
  WeatherData,
  TrafficReport,
  TrafficStatus,
  TrafficInput,
} from "../types";

export async function request<T>(
  path: string,
  init: RequestInit = {},
): Promise<T> {
  const timeout = AbortSignal.timeout(38_000);
  const signal = init.signal
    ? AbortSignal.any([init.signal, timeout])
    : timeout;
  let response: Response;
  try {
    response = await fetch(path, { ...init, signal });
  } catch (error) {
    if (init.signal?.aborted) throw error;
    throw new Error(
      navigator.onLine
        ? "A conexão demorou demais. Tente novamente."
        : "Você está sem conexão. Conecte-se para consultar o trajeto e o clima.",
    );
  }
  const body = await response.json();
  if (!response.ok)
    throw new Error(
      body.error?.message ?? "Não foi possível concluir a consulta.",
    );
  return body as T;
}
export const planJourney = (
  origin: Coordinate,
  destination: Coordinate,
  signal?: AbortSignal,
  avoidRain = false,
) =>
  request<Journey>("/api/route-weather", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    // GPSPosition contains metadata that is not part of the coordinate contract.
    body: JSON.stringify({
      origin: { lat: origin.lat, lon: origin.lon },
      destination: { lat: destination.lat, lon: destination.lon },
      ...(avoidRain ? { avoid_rain: true } : {}),
    }),
    signal,
  });
export const searchPlaces = (
  query: string,
  center: Coordinate,
  signal?: AbortSignal,
) =>
  request<Place[]>(
    `/api/places?${new URLSearchParams({ q: query, lat: String(center.lat), lon: String(center.lon) })}`,
    { signal },
  );
export const fetchWeather = (position: Coordinate, signal?: AbortSignal) =>
  request<WeatherData>(`/api/weather?lat=${position.lat}&lon=${position.lon}`, {
    signal,
  });
export const suggestPlaces = (
  query: string,
  center: Coordinate,
  signal?: AbortSignal,
  explicit = false,
  max?: number,
) =>
  request<Place[]>(
    `/api/places/suggest?${new URLSearchParams({ q: query, lat: String(center.lat), lon: String(center.lon), ...(explicit ? { mode: "search" } : {}), ...(max ? { max: String(max) } : {}) })}`,
    { signal },
  );
// How many pins the map asks for when showing search results.
export const MAP_RESULTS = 30;
export const fetchRadar = (signal?: AbortSignal) =>
  request<Radar>("/api/radar", { signal });

export const fetchTrafficStatus = (signal?: AbortSignal) =>
  request<TrafficStatus>("/api/traffic/status", { signal });
export const fetchRouteTraffic = (
  samples: TrafficInput[],
  signal?: AbortSignal,
) =>
  request<TrafficReport>("/api/traffic/route", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ samples }),
    signal,
  });

export const createAppointment = (
  input: CreateAppointmentInput,
  signal?: AbortSignal,
) =>
  request<Appointment>("/api/appointments", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      title: input.title,
      origin: { lat: input.origin.lat, lon: input.origin.lon },
      origin_label: input.origin_label,
      destination: { lat: input.destination.lat, lon: input.destination.lon },
      destination_label: input.destination_label,
      event_time: input.event_time,
      is_outdoor: input.is_outdoor,
    }),
    signal,
  });

export const fetchAppointments = async (signal?: AbortSignal) => {
  const data = await request<{ appointments: Appointment[] }>(
    "/api/appointments",
    { signal },
  );
  return data.appointments ?? [];
};

export async function deleteAppointment(
  id: string,
  signal?: AbortSignal,
): Promise<void> {
  const timeout = AbortSignal.timeout(38_000);
  const signalToUse = signal ? AbortSignal.any([signal, timeout]) : timeout;
  const response = await fetch(`/api/appointments/${encodeURIComponent(id)}`, {
    method: "DELETE",
    signal: signalToUse,
  });
  if (!response.ok && response.status !== 204) {
    const body = await response.json().catch(() => ({}));
    throw new Error(
      body.error?.message ?? "Não foi possível excluir o compromisso.",
    );
  }
}

export const fetchNotifications = async (signal?: AbortSignal) => {
  const data = await request<{ notifications: AppNotification[] }>(
    "/api/notifications",
    { signal },
  );
  return data.notifications ?? [];
};

export const snoozeAppointment = (
  id: string,
  minutes: 1 | 2 | 5 | 10,
  type: "departure" | "weather" = "departure",
  signal?: AbortSignal,
) =>
  request<Appointment>(
    `/api/appointments/${encodeURIComponent(id)}/snooze`,
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ minutes, type }),
      signal,
    },
  );

export async function dismissNotification(
  notifId: string,
  signal?: AbortSignal,
): Promise<void> {
  const timeout = AbortSignal.timeout(38_000);
  const signalToUse = signal ? AbortSignal.any([signal, timeout]) : timeout;
  const response = await fetch(
    `/api/notifications/${encodeURIComponent(notifId)}`,
    {
      method: "DELETE",
      signal: signalToUse,
    },
  );
  if (!response.ok && response.status !== 204) {
    const body = await response.json().catch(() => ({}));
    throw new Error(
      body.error?.message ?? "Não foi possível dispensar o alerta.",
    );
  }
}

export const updateAppointmentOrigin = (
  id: string,
  origin: Coordinate,
  originLabel = "Localização atual",
  signal?: AbortSignal,
) =>
  request<Appointment>(
    `/api/appointments/${encodeURIComponent(id)}/origin`,
    {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        origin: { lat: origin.lat, lon: origin.lon },
        origin_label: originLabel,
      }),
      signal,
    },
  );

export async function fetchNearbyPlaces(
  query: string,
  center: Coordinate,
  radiusM: number,
  signal?: AbortSignal,
): Promise<Place[]> {
  const params = new URLSearchParams({
    q: query,
    lat: String(center.lat),
    lon: String(center.lon),
    radius: String(radiusM),
  });
  const response = await fetch(`/api/places/nearby?${params.toString()}`, {
    signal,
  });
  const data = await response.json();
  if (!response.ok) {
    throw new Error(
      data?.error?.message ?? "Não foi possível buscar lugares próximos.",
    );
  }
  return data as Place[];
}
