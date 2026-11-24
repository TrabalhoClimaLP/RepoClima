import type { Coordinate, Journey, Maneuver, RoadRoute } from "../types";

const R = 6_371_008.8;
const rad = (v: number) => (v * Math.PI) / 180;
const wrap = (v: number) => ((v + 540) % 360) - 180;
export function distance(a: Coordinate, b: Coordinate) {
  const h =
    Math.sin(rad(b.lat - a.lat) / 2) ** 2 +
    Math.cos(rad(a.lat)) *
      Math.cos(rad(b.lat)) *
      Math.sin(rad(wrap(b.lon - a.lon)) / 2) ** 2;
  return 2 * R * Math.asin(Math.sqrt(Math.min(1, h)));
}
export function bearing(a: Coordinate, b: Coordinate) {
  const l = rad(wrap(b.lon - a.lon));
  return (
    ((Math.atan2(
      Math.sin(l) * Math.cos(rad(b.lat)),
      Math.cos(rad(a.lat)) * Math.sin(rad(b.lat)) -
        Math.sin(rad(a.lat)) * Math.cos(rad(b.lat)) * Math.cos(l),
    ) *
      180) /
      Math.PI +
      360) %
    360
  );
}
const coordinate = ([lon, lat]: number[]): Coordinate => ({ lat, lon });
export function indexRoute(route: RoadRoute) {
  const cumulative = [0];
  route.geometry.coordinates
    .slice(1)
    .forEach((point, i) =>
      cumulative.push(
        cumulative[i] +
          distance(
            coordinate(route.geometry.coordinates[i]),
            coordinate(point),
          ),
      ),
    );
  return cumulative;
}
// Project GPS to road segments, not just vertices. A bounded window around the
// prior position prevents jumps to nearby parallel roads on loops/interchanges.
export function routeProgress(
  position: Coordinate,
  route: RoadRoute,
  cumulative: number[],
  previousM?: number,
) {
  const points = route.geometry.coordinates;
  const scale = Math.cos(rad(position.lat));
  let best = {
    distanceM: Infinity,
    alongM: 0,
    position: coordinate(points[0]),
    bearing: 0,
  };
  for (let i = 1; i < points.length; i++) {
    if (
      previousM !== undefined &&
      (cumulative[i] < previousM - 150 || cumulative[i - 1] > previousM + 2500)
    )
      continue;
    const a = coordinate(points[i - 1]),
      b = coordinate(points[i]);
    const ax = rad(wrap(a.lon - position.lon)) * R * scale,
      ay = rad(a.lat - position.lat) * R;
    const bx = rad(wrap(b.lon - position.lon)) * R * scale,
      by = rad(b.lat - position.lat) * R;
    const dx = bx - ax,
      dy = by - ay;
    const t = Math.max(
      0,
      Math.min(1, -(ax * dx + ay * dy) / (dx * dx + dy * dy || 1)),
    );
    const d = Math.hypot(ax + t * dx, ay + t * dy);
    if (d < best.distanceM)
      best = {
        distanceM: d,
        alongM: cumulative[i - 1] + t * (cumulative[i] - cumulative[i - 1]),
        position: {
          lat: a.lat + t * (b.lat - a.lat),
          lon: a.lon + t * wrap(b.lon - a.lon),
        },
        bearing: bearing(a, b),
      };
  }
  return best;
}
export function nextManeuver(
  route: RoadRoute,
  progressM: number,
  geometricTotal: number,
) {
  const roadProgress =
    geometricTotal > 0 ? (progressM / geometricTotal) * route.distance_m : 0;
  const step = route.steps.find(
    (s) => s.type !== "depart" && s.along_m >= roadProgress - 12,
  );
  return {
    step: step ?? route.steps.at(-1),
    distanceM: Math.max(0, (step?.along_m ?? route.distance_m) - roadProgress),
  };
}
export function instruction(step?: Maneuver) {
  if (!step) return "Siga pelo trajeto";
  if (step.type === "arrive") return "Você chegará ao destino";
  if (step.type === "roundabout" || step.type === "rotary")
    return `Na rotatória, pegue a ${step.exit ?? 1}ª saída`;
  if (step.type === "depart") return "Siga pela via indicada";
  if (step.type === "merge") return "Entre na via";
  if (step.type === "on ramp") return "Acesse a alça";
  if (step.type === "off ramp") return "Pegue a saída";
  switch (step.modifier) {
    case "left":
      return "Vire à esquerda";
    case "right":
      return "Vire à direita";
    case "slight left":
      return "Mantenha-se à esquerda";
    case "slight right":
      return "Mantenha-se à direita";
    case "sharp left":
      return "Vire acentuadamente à esquerda";
    case "sharp right":
      return "Vire acentuadamente à direita";
    case "uturn":
      return "Faça o retorno";
    default:
      return "Siga em frente";
  }
}
export function weatherAhead(journey: Journey, progressM: number) {
  return journey.weather.find(
    (sample) =>
      sample.distance_m >= progressM - 100 &&
      sample.weather &&
      (sample.weather.precipitation_mm > 0 ||
        sample.weather.code >= 95 ||
        (sample.weather.visibility_m !== null &&
          sample.weather.visibility_m < 1000)),
  );
}
export function formatDistance(m: number) {
  return m < 1000
    ? `${Math.max(0, Math.round(m / 10) * 10)} m`
    : `${(m / 1000).toLocaleString("pt-BR", { maximumFractionDigits: 1 })} km`;
}
export function formatDuration(seconds: number) {
  const minutes = Math.max(1, Math.ceil(seconds / 60));
  return minutes < 60
    ? `${minutes} min`
    : `${Math.floor(minutes / 60)} h${minutes % 60 ? ` ${minutes % 60} min` : ""}`;
}
export function formatTime(date: Date | string | number) {
  return new Date(date).toLocaleTimeString("pt-BR", {
    hour: "2-digit",
    minute: "2-digit",
  });
}
export function gpsError(error: GeolocationPositionError | Error) {
  if ("code" in error) {
    if (error.code === 1)
      return "Permita a localização nas configurações do navegador para iniciar o trajeto.";
    if (error.code === 2)
      return "Não foi possível encontrar o GPS. Ative a localização do dispositivo e tente novamente.";
    if (error.code === 3)
      return "O GPS demorou para responder. Vá para uma área aberta e tente novamente.";
  }
  return error.message;
}
export function getPosition(
  options: PositionOptions = {},
): Promise<GeolocationPosition> {
  if (!window.isSecureContext)
    return Promise.reject(
      new Error("Para usar o GPS no celular, abra o app por HTTPS."),
    );
  if (!navigator.geolocation)
    return Promise.reject(
      new Error("Este navegador não oferece localização por GPS."),
    );
  return new Promise((resolve, reject) =>
    navigator.geolocation.getCurrentPosition(resolve, reject, {
      enableHighAccuracy: true,
      timeout: 15_000,
      maximumAge: 5_000,
      ...options,
    }),
  );
}
