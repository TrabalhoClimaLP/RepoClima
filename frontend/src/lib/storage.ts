import type { Coordinate, Place } from "../types";

export const STATE_KEY = "paondi_state_v1";
export interface MapView extends Coordinate {
  zoom: number;
  bearing: number;
  pitch: number;
}
export interface AppState {
  version: 1;
  saved: Place[];
  recent: Place[];
  filters: {
    radarVisible: boolean;
    radarOpacity: number;
    trafficVisible: boolean;
    avoidRain: boolean;
  };
  map: MapView;
}
export const DEFAULT_FILTERS = {
  radarVisible: true,
  radarOpacity: 0.64,
  trafficVisible: true,
  avoidRain: false,
};
const DEFAULT_MAP: MapView = {
  lat: -15.791,
  lon: -47.885,
  zoom: 12.5,
  bearing: 0,
  pitch: 0,
};
const record = (value: unknown): Record<string, unknown> =>
  value !== null && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};
const bounded = (value: unknown, min: number, max: number, fallback: number) =>
  typeof value === "number" &&
  Number.isFinite(value) &&
  value >= min &&
  value <= max
    ? value
    : fallback;

export const samePlace = (a: Place, b: Place) =>
  Math.abs(a.position.lat - b.position.lat) < 0.0001 &&
  Math.abs(a.position.lon - b.position.lon) < 0.0001;

function places(value: unknown): Place[] {
  if (!Array.isArray(value)) return [];
  const result: Place[] = [];
  for (const item of value) {
    const p = record(item),
      position = record(p.position);
    if (
      typeof p.name !== "string" ||
      !p.name.trim() ||
      p.name.length > 500 ||
      typeof p.address !== "string" ||
      p.address.length > 2000 ||
      bounded(position.lat, -85, 85, NaN) !== position.lat ||
      bounded(position.lon, -180, 180, NaN) !== position.lon
    )
      continue;
    const place = {
      name: p.name,
      address: p.address,
      position: { lat: position.lat as number, lon: position.lon as number },
    };
    if (!result.some((existing) => samePlace(existing, place)))
      result.push(place);
    if (result.length === 30) break;
  }
  return result;
}

function normalize(value: unknown): AppState {
  const state = record(value);
  const filters = record(state.filters),
    map = record(state.map);
  return {
    version: 1,
    saved: places(state.saved),
    recent: places(state.recent),
    filters: {
      radarVisible:
        typeof filters.radarVisible === "boolean"
          ? filters.radarVisible
          : DEFAULT_FILTERS.radarVisible,
      radarOpacity: bounded(
        filters.radarOpacity,
        0,
        1,
        DEFAULT_FILTERS.radarOpacity,
      ),
      trafficVisible:
        typeof filters.trafficVisible === "boolean"
          ? filters.trafficVisible
          : DEFAULT_FILTERS.trafficVisible,
      avoidRain:
        typeof filters.avoidRain === "boolean"
          ? filters.avoidRain
          : DEFAULT_FILTERS.avoidRain,
    },
    map: {
      lat: bounded(map.lat, -85, 85, DEFAULT_MAP.lat),
      lon: bounded(map.lon, -180, 180, DEFAULT_MAP.lon),
      zoom: bounded(map.zoom, 0, 19, DEFAULT_MAP.zoom),
      bearing: bounded(map.bearing, -360, 360, DEFAULT_MAP.bearing),
      pitch: bounded(map.pitch, 0, 75, DEFAULT_MAP.pitch),
    },
  };
}

export function readAppState(): AppState {
  try {
    const raw = localStorage.getItem(STATE_KEY);
    if (raw !== null) {
      const value: unknown = JSON.parse(raw);
      return normalize(record(value).version === 1 ? value : {});
    }
    // Import older places without resurrecting history after it is cleared.
    const legacy = (key: string): unknown => {
      try {
        return JSON.parse(localStorage.getItem(key) ?? "[]");
      } catch {
        return [];
      }
    };
    return normalize({
      saved: legacy("repoclima:saved"),
      recent: legacy("repoclima:recent"),
    });
  } catch {
    return normalize({});
  }
}

export function writeAppState(state: AppState): void {
  try {
    localStorage.setItem(STATE_KEY, JSON.stringify(normalize(state)));
    localStorage.removeItem("repoclima:saved");
    localStorage.removeItem("repoclima:recent");
  } catch {
    /* The session remains usable when storage is unavailable or full. */
  }
}
export function readPlaces(key: "saved" | "recent"): Place[] {
  return readAppState()[key];
}
export function writePlaces(key: "saved" | "recent", values: Place[]): void {
  writeAppState({ ...readAppState(), [key]: values });
}
