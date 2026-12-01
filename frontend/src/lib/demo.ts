import { useSyncExternalStore } from "react";
import type { Feature, Point } from "geojson";
import type {
  Journey,
  Place,
  PlaceStatus,
  TrafficReport,
  TrafficSample,
  WeatherData,
  WeatherSample,
} from "../types";

// Demonstration mode: changes server answers before the screen shows them, so
// real situations (rain on part of the route, a storm, a closed road, closed
// shops, a moving car) can be shown on demand for the project video and manual
// tests. Hidden unless the app is opened with ?demo=1.
export type DemoWeather =
  | "real"
  | "rain"
  | "rain-middle"
  | "rain-destination"
  | "storm"
  | "disagree"
  | "unknown"
  | "dry";
export type DemoPlaces = "real" | "open" | "closing" | "closed" | "mixed";
export type DemoTraffic =
  "real" | "slow" | "heavy" | "closed" | "rush" | "eixao";
export interface DemoOptions {
  weather: DemoWeather;
  places: DemoPlaces;
  traffic: DemoTraffic;
  drive: boolean;
}

const KEY = "paondi_demo_v1";
export const DEMO_OFF: DemoOptions = {
  weather: "real",
  places: "real",
  traffic: "real",
  drive: false,
};

// Ready-made situations for the video: one tap sets weather, traffic and places.
export const DEMO_PRESETS: { label: string; options: Partial<DemoOptions> }[] =
  [
    {
      label: "Tempestade no caminho",
      options: { weather: "storm", traffic: "heavy" },
    },
    {
      label: "Rush com chuva no destino",
      options: { weather: "rain-destination", traffic: "rush" },
    },
    {
      label: "Eixão fechado no domingo",
      options: { weather: "dry", traffic: "eixao" },
    },
    { label: "Busca à noite", options: { places: "mixed" } },
  ];

let enabled = false;
let options: DemoOptions = { ...DEMO_OFF };
const listeners = new Set<() => void>();

function load() {
  try {
    const flag = new URLSearchParams(window.location.search).get("demo");
    if (flag === "0") localStorage.removeItem(KEY);
    else if (flag !== null && !localStorage.getItem(KEY))
      localStorage.setItem(KEY, JSON.stringify(DEMO_OFF));
    const saved = localStorage.getItem(KEY);
    enabled = saved !== null;
    if (saved) options = { ...DEMO_OFF, ...JSON.parse(saved) };
  } catch {
    enabled = false;
  }
}
if (typeof window !== "undefined") load();

export const demoEnabled = () => enabled;
// For tests: turns the mode on or off without the ?demo=1 address.
export function setDemoEnabled(on: boolean) {
  enabled = on;
}
export const demoOptions = () => options;
export const demoActive = () =>
  enabled &&
  (options.weather !== "real" ||
    options.places !== "real" ||
    options.traffic !== "real" ||
    options.drive);
export function setDemoOptions(next: Partial<DemoOptions>) {
  options = { ...options, ...next };
  try {
    localStorage.setItem(KEY, JSON.stringify(options));
  } catch {
    /* Private mode: options last for this visit only. */
  }
  listeners.forEach((listener) => listener());
}
export function subscribeDemo(listener: () => void) {
  listeners.add(listener);
  return () => void listeners.delete(listener);
}
export const useDemoOptions = () =>
  useSyncExternalStore(subscribeDemo, demoOptions);

// ---------- Weather: which stretches of the route (0 = start, 1 = end) ----------

type Sky = "rain" | "storm";
function skyAt(fraction: number): Sky | null {
  switch (options.weather) {
    case "rain":
      return "rain";
    case "rain-middle":
      return fraction >= 0.35 && fraction <= 0.65 ? "rain" : null;
    case "rain-destination":
      return fraction >= 0.7 ? "rain" : null;
    case "storm":
      if (fraction >= 0.35 && fraction <= 0.65) return "storm";
      return fraction >= 0.2 && fraction <= 0.8 ? "rain" : null;
    default:
      return null;
  }
}

function demoWeather(real: WeatherData, fraction: number): WeatherData | null {
  const base = {
    ...real,
    at: new Date().toISOString(),
    // As on the server: the forecast and the radar decide the rain together.
    rain_sources: ["Open-Meteo", "RainViewer"],
  };
  if (options.weather === "unknown") return null;
  if (options.weather === "disagree")
    // Open-Meteo forecasts rain but the radar shows none: the radar wins.
    return {
      ...base,
      code: 3,
      condition: "Nublado",
      precipitation_mm: 0,
      raining: false,
      rain_consensus: "disagree",
    };
  const sky = skyAt(fraction);
  if (sky === "storm")
    return {
      ...base,
      // Red on the radar: the server calls it a storm (code 95).
      code: 95,
      condition: "Tempestade",
      precipitation_mm: 9,
      raining: true,
      visibility_m: 1500,
      rain_consensus: "agree",
    };
  if (sky === "rain")
    return {
      ...base,
      code: 63,
      condition: "Chuva",
      precipitation_mm: 2.5,
      raining: true,
      rain_consensus: "agree",
    };
  return {
    ...base,
    code: 1,
    condition: "Entre nuvens",
    precipitation_mm: 0,
    raining: false,
    rain_consensus: "agree",
  };
}
function weatherSamples(samples: WeatherSample[]): WeatherSample[] {
  const total = Math.max(1, ...samples.map((s) => s.distance_m));
  return samples.map((sample) => {
    if (!sample.weather) return sample;
    const weather = demoWeather(sample.weather, sample.distance_m / total);
    return weather
      ? { ...sample, weather }
      : { ...sample, weather: null, error: "unavailable" };
  });
}

// ---------- Places ----------

const mixed: PlaceStatus[] = ["VIÁVEL", "FECHANDO_EM_BREVE", "FECHADO"];
const placeStatus = (i: number): PlaceStatus =>
  options.places === "open"
    ? "VIÁVEL"
    : options.places === "closing"
      ? "FECHANDO_EM_BREVE"
      : options.places === "closed"
        ? "FECHADO"
        : mixed[i % mixed.length];
const demoPlaces = (places: Place[]) =>
  places.map((place, i) => ({
    ...place,
    duration_s: place.duration_s ?? 240 + i * 90,
    status: placeStatus(i),
  }));

// ---------- Route geometry helpers ----------

function cumulative(route: number[][]) {
  const along = [0];
  const rad = Math.PI / 180;
  for (let i = 1; i < route.length; i++) {
    const x =
      (route[i][0] - route[i - 1][0]) *
      rad *
      Math.cos(((route[i][1] + route[i - 1][1]) / 2) * rad);
    const y = (route[i][1] - route[i - 1][1]) * rad;
    along.push(along[i - 1] + Math.hypot(x, y) * 6_371_008.8);
  }
  return along;
}
// The part of the route between two fractions of its length.
function stretch(route: number[][], from: number, to: number) {
  const along = cumulative(route);
  const total = along[along.length - 1];
  let a = along.findIndex((d) => d >= total * from);
  let b = along.findIndex((d) => d >= total * to);
  if (a < 0) a = 0;
  if (b < 0) b = route.length - 1;
  if (b <= a) b = Math.min(route.length - 1, a + 1);
  return {
    coordinates: route.slice(a, b + 1) as [number, number][],
    startM: along[a],
  };
}

// ---------- Traffic: stretches of the route, drawn on the route itself ----------

type Severity = "slow" | "heavy" | "closed";
const trafficStretches = (): [number, number, Severity][] => {
  switch (options.traffic) {
    case "slow":
      return [[0.4, 0.6, "slow"]];
    case "heavy":
      return [[0.4, 0.6, "heavy"]];
    case "closed":
      return [[0.45, 0.55, "closed"]];
    case "rush":
      return [
        [0.15, 0.3, "slow"],
        [0.45, 0.6, "heavy"],
        [0.75, 0.85, "closed"],
      ];
    default:
      return [];
  }
};
const speed: Record<Severity, number> = { slow: 30, heavy: 12, closed: 0 };

export function demoTraffic(
  route: number[][],
  stretches = trafficStretches(),
): TrafficReport {
  const now = new Date().toISOString();
  const samples: TrafficSample[] = stretches.map(([from, to, severity]) => {
    const { coordinates, startM } = stretch(route, from, to);
    return {
      position: { lat: coordinates[0][1], lon: coordinates[0][0] },
      distance_m: Math.round(startM),
      flow: {
        current_speed_kmh: speed[severity],
        free_flow_speed_kmh: 60,
        current_travel_time_s: severity === "closed" ? 0 : 300,
        free_flow_travel_time_s: 60,
        confidence: 0.95,
        road_closure: severity === "closed",
        severity,
        geometry: { type: "LineString", coordinates },
        queried_at: now,
      },
    };
  });
  return {
    provider: "TomTom",
    status: "available",
    samples,
    fetched_at: now,
  };
}

// ---------- Simulated radar: rain patches around the rainy stretches ----------

// Points for a heatmap that looks like a radar echo: stronger where the
// scenario puts a storm. Empty for dry, disagreeing or unknown weather.
export function demoRadar(route: number[][] | null) {
  const features: Feature<Point>[] = [];
  if (!route || route.length < 2) return features;
  const along = cumulative(route);
  const total = along[along.length - 1];
  const metresToLat = 1 / 111_195;
  for (let d = 0, i = 0; d <= total; d += 160) {
    while (i < route.length - 2 && along[i + 1] < d) i++;
    const sky = skyAt(d / total);
    if (!sky) continue;
    const f = (d - along[i]) / Math.max(1, along[i + 1] - along[i]);
    const lon = route[i][0] + (route[i + 1][0] - route[i][0]) * f;
    const lat = route[i][1] + (route[i + 1][1] - route[i][1]) * f;
    const metresToLon = metresToLat / Math.cos((lat * Math.PI) / 180);
    // A cross of points around the route makes a patch, not a thin line.
    for (const [dx, dy] of [
      [0, 0],
      [350, 0],
      [-350, 0],
      [0, 350],
      [0, -350],
    ])
      features.push({
        type: "Feature",
        properties: { weight: sky === "storm" ? 0.9 : 0.45 },
        geometry: {
          type: "Point",
          coordinates: [lon + dx * metresToLon, lat + dy * metresToLat],
        },
      });
  }
  return features;
}
// The simulated radar replaces the real one whenever the weather is simulated.
export const demoRadarActive = () => enabled && options.weather !== "real";

// ---------- Eixão closed: the server detours for real (simulate_closure) ----------

// Asks the server to treat routes on the Eixo Rodoviário as closed, so the real
// detour logic chooses the route. Applied by request() in api.ts.
export function demoRequest(path: string, init: RequestInit): RequestInit {
  if (
    !enabled ||
    options.traffic !== "eixao" ||
    !path.startsWith("/api/route-weather") ||
    typeof init.body !== "string"
  )
    return init;
  return {
    ...init,
    body: JSON.stringify({
      ...JSON.parse(init.body),
      simulate_closure: "eixao",
    }),
  };
}

// The Eixão stretch of a route, from the names of its steps; none when the
// route does not use it (the server found a detour). As on the server, a few
// metres where the origin snaps onto the Eixão do not count.
const EIXAO_MIN_METRES = 200;
function eixaoTraffic(journey: Journey): TrafficReport | undefined {
  const route = journey.route.geometry.coordinates;
  const steps = journey.route.steps.filter((s) =>
    s.road.toLowerCase().includes("eixo rodoviário"),
  );
  const metres = steps.reduce((sum, s) => sum + s.distance_m, 0);
  if (metres <= EIXAO_MIN_METRES) return journey.traffic;
  const total = cumulative(route).at(-1) || 1;
  const from = Math.min(...steps.map((s) => s.along_m)) / total;
  const to = Math.max(...steps.map((s) => s.along_m + s.distance_m)) / total;
  return demoTraffic(route, [[from, Math.min(1, to), "closed"]]);
}

// ---------- Applied to every server answer by request() in api.ts ----------

let lastRoute: number[][] | null = null;
let routeVersion = 0;
const routeListeners = new Set<() => void>();
export const demoRoute = () => lastRoute;
export const demoRouteVersion = () => routeVersion;
export function subscribeDemoRoute(listener: () => void) {
  routeListeners.add(listener);
  return () => void routeListeners.delete(listener);
}

export function applyDemo(path: string, body: unknown): unknown {
  if (!enabled || !body || typeof body !== "object") return body;
  if (path.startsWith("/api/route-weather")) {
    const journey = body as Journey;
    lastRoute = journey.route?.geometry?.coordinates ?? lastRoute;
    routeVersion++;
    routeListeners.forEach((listener) => listener());
    return {
      ...journey,
      weather:
        options.weather === "real"
          ? journey.weather
          : weatherSamples(journey.weather),
      traffic:
        options.traffic === "real" || !lastRoute
          ? journey.traffic
          : options.traffic === "eixao"
            ? eixaoTraffic(journey)
            : demoTraffic(lastRoute),
    };
  }
  if (path.startsWith("/api/weather/route") && options.weather !== "real") {
    const update = body as { weather: WeatherSample[] };
    return { ...update, weather: weatherSamples(update.weather) };
  }
  if (
    path.startsWith("/api/weather?") &&
    options.weather !== "real" &&
    options.weather !== "unknown"
  )
    // The current weather is the weather where the route starts.
    return demoWeather(body as WeatherData, 0);
  if (
    path.startsWith("/api/traffic/route") &&
    options.traffic !== "real" &&
    options.traffic !== "eixao" &&
    lastRoute
  )
    return demoTraffic(lastRoute);
  if (
    (path.startsWith("/api/places?") ||
      path.startsWith("/api/places/suggest")) &&
    options.places !== "real" &&
    Array.isArray(body)
  )
    return demoPlaces(body as Place[]);
  return body;
}
