import { afterEach, beforeEach, expect, it, vi } from "vitest";
import {
  DEFAULT_FILTERS,
  readAppState,
  readPlaces,
  STATE_KEY,
  writeAppState,
  writePlaces,
} from "./storage";

const destination = {
  name: "Parque",
  address: "Brasília",
  position: { lat: -15.8, lon: -47.9 },
};
let data: Map<string, string>;
beforeEach(() => {
  data = new Map();
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => data.get(key) ?? null,
    setItem: (key: string, value: string) => data.set(key, value),
    removeItem: (key: string) => data.delete(key),
  });
});
afterEach(() => vi.unstubAllGlobals());

it("migrates old places and does not resurrect cleared history", () => {
  data.set("repoclima:saved", JSON.stringify([destination]));
  data.set("repoclima:recent", JSON.stringify([destination]));
  expect(readPlaces("saved")).toEqual([destination]);
  writePlaces("recent", []);
  expect(readPlaces("recent")).toEqual([]);
  expect(readPlaces("saved")).toEqual([destination]);
  expect(data.has("repoclima:recent")).toBe(false);
});
it("restores layers and camera while keeping GPS metadata out of persisted places", () => {
  const state = readAppState();
  state.filters = {
    radarVisible: false,
    radarOpacity: 0.35,
    trafficVisible: false,
    avoidRain: true,
  };
  state.map = { lat: -16, lon: -48, zoom: 16, bearing: 130, pitch: 40 };
  state.saved = [
    {
      ...destination,
      position: { ...destination.position, accuracy: 3, timestamp: 123 },
    } as typeof destination,
  ];
  writeAppState(state);
  expect(readAppState()).toEqual({ ...state, saved: [destination] });
  expect(data.get(STATE_KEY)).not.toContain("timestamp");
});
it("rejects malformed records, invalid coordinates and duplicate places", () => {
  data.set(
    STATE_KEY,
    JSON.stringify({
      version: 1,
      saved: [
        null,
        {},
        destination,
        destination,
        { ...destination, position: { lat: 91, lon: 0 } },
      ],
      recent: "wrong",
      filters: { radarVisible: "false", radarOpacity: 8 },
      map: { lat: "-15", lon: -500, zoom: -1, pitch: 100, bearing: 900 },
    }),
  );
  const state = readAppState();
  expect(state.saved).toEqual([destination]);
  expect(state.recent).toEqual([]);
  expect(state.filters).toEqual(DEFAULT_FILTERS);
  expect(state.map).toEqual({
    lat: -15.791,
    lon: -47.885,
    zoom: 12.5,
    pitch: 0,
    bearing: 0,
  });
});
it.each(["{broken", "null", "[]", '{"version":2,"saved":[]}', '"text"'])(
  "recovers from corrupt or incompatible state: %s",
  (raw) => {
    data.set(STATE_KEY, raw);
    expect(readAppState().filters).toEqual(DEFAULT_FILTERS);
    expect(readPlaces("recent")).toEqual([]);
  },
);
it("preserves map and filters when a place list changes", () => {
  const state = readAppState();
  state.filters.radarVisible = false;
  state.map.zoom = 17;
  writeAppState(state);
  writePlaces("saved", [destination]);
  expect(readAppState()).toEqual({ ...state, saved: [destination] });
});
it("works without persistent storage", () => {
  vi.stubGlobal("localStorage", {
    getItem: () => {
      throw new Error("denied");
    },
    setItem: () => {
      throw new Error("full");
    },
  });
  expect(readPlaces("recent")).toEqual([]);
  expect(() => writePlaces("saved", [destination])).not.toThrow();
});