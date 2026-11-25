import { describe, expect, it } from "vitest";
import { hazard, MAX_DATA_AGE_MS, radarFrameIsLive, rainState } from "./rain";
import type { Radar, WeatherData } from "../types";

const now = Date.parse("2026-11-24T12:00:00Z");
const weather = (patch: Partial<WeatherData> = {}): WeatherData => ({
  temperature_c: 22,
  code: 3,
  condition: "Nublado",
  precipitation_mm: 0,
  raining: false,
  interval_s: 900,
  visibility_m: 12000,
  visibility_at: null,
  is_day: true,
  at: new Date(now - 5 * 60_000).toISOString(),
  source: "test",
  ...patch,
});

describe("rain contract", () => {
  it("follows the backend raining flag, not the WMO code", () => {
    expect(rainState(weather({ code: 61 }), now)).toBe("dry");
    expect(rainState(weather({ code: 95 }), now)).toBe("dry");
    expect(
      rainState(weather({ raining: true, precipitation_mm: 0.4 }), now),
    ).toBe("rain");
  });
  it("treats missing, undated and old data as unknown, never rain or dry", () => {
    expect(rainState(null, now)).toBe("unknown");
    expect(rainState(weather({ raining: true, at: "" }), now)).toBe("unknown");
    const old = new Date(now - MAX_DATA_AGE_MS - 1000).toISOString();
    expect(rainState(weather({ raining: true, at: old }), now)).toBe("unknown");
    expect(rainState(weather({ at: old }), now)).toBe("unknown");
    expect(hazard(weather({ raining: true, at: old }), now)).toBeNull();
  });
  it("keeps storm and low visibility apart from rain", () => {
    expect(hazard(weather({ raining: true }), now)).toBe("rain");
    expect(hazard(weather({ code: 95 }), now)).toBe("storm");
    expect(hazard(weather({ visibility_m: 400 }), now)).toBe("low_visibility");
    expect(hazard(weather(), now)).toBeNull();
    expect(hazard(null, now)).toBeNull();
  });
  it("animates rain only for a recent latest radar frame", () => {
    const radar = (ageS: number): Radar => ({
      host: "https://tilecache.rainviewer.com",
      generated: 0,
      radar: {
        past: [
          { time: now / 1000 - ageS - 600, path: "/v2/radar/a" },
          { time: now / 1000 - ageS, path: "/v2/radar/b" },
        ],
      },
    });
    expect(radarFrameIsLive(radar(300), -1, now)).toBe(true);
    expect(radarFrameIsLive(radar(300), 1, now)).toBe(true);
    expect(radarFrameIsLive(radar(300), 0, now)).toBe(false);
    expect(radarFrameIsLive(radar(3600), -1, now)).toBe(false);
    expect(radarFrameIsLive(null, -1, now)).toBe(false);
  });
});
