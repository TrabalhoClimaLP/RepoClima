import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { planJourney } from "./api";
import {
  DEFAULT_FILTERS,
  STATE_KEY,
  readAppState,
  writeAppState,
} from "./storage";

describe("avoidRain routing filter", () => {
  let store: Map<string, string>;

  beforeEach(() => {
    store = new Map();
    vi.stubGlobal("localStorage", {
      getItem: (key: string) => store.get(key) ?? null,
      setItem: (key: string, value: string) => store.set(key, value),
      removeItem: (key: string) => store.delete(key),
    });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("sends avoid_rain: true only when enabled", async () => {
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({
        route: {
          geometry: { type: "LineString", coordinates: [] },
          distance_m: 1000,
          duration_s: 120,
          steps: [],
        },
        weather: [],
        partial: false,
        generated_at: "2026-11-30T12:00:00Z",
      }),
    });
    vi.stubGlobal("fetch", fetchMock);

    const origin = { lat: -15.79, lon: -47.88 };
    const dest = { lat: -15.8, lon: -47.9 };

    await planJourney(origin, dest, undefined, false);
    const defaultBody = JSON.parse(fetchMock.mock.calls[0][1].body as string);
    expect(defaultBody.avoid_rain).toBeUndefined();

    await planJourney(origin, dest, undefined, true);
    const avoidBody = JSON.parse(fetchMock.mock.calls[1][1].body as string);
    expect(avoidBody.avoid_rain).toBe(true);
  });

  it("persists avoidRain preference in localStorage", () => {
    store.delete(STATE_KEY);
    expect(readAppState().filters.avoidRain).toBe(DEFAULT_FILTERS.avoidRain);

    const current = readAppState();
    writeAppState({
      ...current,
      filters: { ...current.filters, avoidRain: true },
    });
    expect(readAppState().filters.avoidRain).toBe(true);
  });
});