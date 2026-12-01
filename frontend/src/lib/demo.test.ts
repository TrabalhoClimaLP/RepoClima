import { afterEach, describe, expect, it } from "vitest";
import {
  applyDemo,
  DEMO_OFF,
  demoRequest,
  demoRadar,
  setDemoEnabled,
  setDemoOptions,
} from "./demo";
import type { Journey, Place, WeatherData } from "../types";

const weather: WeatherData = {
  temperature_c: 25,
  code: 1,
  condition: "Entre nuvens",
  precipitation_mm: 0,
  raining: false,
  interval_s: 900,
  visibility_m: 10000,
  visibility_at: null,
  is_day: true,
  at: "2026-12-01T12:00:00Z",
  source: "Open-Meteo",
};
// A straight route of 11 points, about 1 km; weather samples every 100 m.
const route = Array.from({ length: 11 }, (_, i) => [
  -47.88 + i * 0.001,
  -15.79,
]);
const journey = {
  route: { geometry: { type: "LineString", coordinates: route } },
  weather: route.map((p, i) => ({
    position: { lat: p[1], lon: p[0] },
    distance_m: i * 100,
    weather,
  })),
  partial: false,
  generated_at: "2026-12-01T12:00:00Z",
} as unknown as Journey;
const places: Place[] = ["A", "B", "C"].map((name) => ({
  name,
  address: "",
  position: { lat: -15.79, lon: -47.88 },
}));
const plan = () => applyDemo("/api/route-weather", journey) as Journey;
const raining = (j: Journey) => j.weather.map((s) => !!s.weather?.raining);

describe("demonstration mode", () => {
  afterEach(() => {
    setDemoOptions(DEMO_OFF);
    setDemoEnabled(false);
  });

  it("leaves every answer untouched unless opened with ?demo=1", () => {
    setDemoOptions({ weather: "rain", places: "closed", traffic: "closed" });
    expect(applyDemo("/api/route-weather", journey)).toBe(journey);
    expect(applyDemo("/api/places/suggest?q=x", places)).toBe(places);
  });

  it("puts rain on the whole route, only the middle or only the destination", () => {
    setDemoEnabled(true);
    setDemoOptions({ weather: "rain" });
    expect(raining(plan()).every(Boolean)).toBe(true);
    const sample = plan().weather[0].weather!;
    expect(sample.rain_consensus).toBe("agree");
    expect(Date.now() - Date.parse(sample.at)).toBeLessThan(60_000);

    setDemoOptions({ weather: "rain-middle" });
    expect(raining(plan())).toEqual([
      false,
      false,
      false,
      false,
      true,
      true,
      true,
      false,
      false,
      false,
      false,
    ]);
    setDemoOptions({ weather: "rain-destination" });
    expect(raining(plan()).slice(-3)).toEqual([true, true, true]);
    expect(raining(plan())[0]).toBe(false);
    // The current weather is where the route starts: dry here.
    const current = applyDemo("/api/weather?lat=1&lon=1", weather);
    expect((current as WeatherData).raining).toBe(false);
  });

  it("puts a thunderstorm in the middle with rain around it", () => {
    setDemoEnabled(true);
    setDemoOptions({ weather: "storm" });
    const conditions = plan().weather.map((s) => s.weather!.condition);
    expect(conditions[5]).toBe("Tempestade");
    expect(plan().weather[5].weather!.code).toBeGreaterThanOrEqual(95);
    expect(conditions[2]).toBe("Chuva");
    expect(conditions[0]).toBe("Entre nuvens");
  });

  it("shows disagreeing sources without claiming rain, and missing data", () => {
    setDemoEnabled(true);
    setDemoOptions({ weather: "disagree" });
    const sample = plan().weather[3].weather!;
    expect(sample.raining).toBe(false);
    expect(sample.rain_consensus).toBe("disagree");
    expect(sample.precipitation_mm).toBe(0);
    expect(sample.rain_sources).toEqual(["Open-Meteo", "RainViewer"]);
    setDemoOptions({ weather: "unknown" });
    expect(plan().weather.every((s) => s.weather === null)).toBe(true);
  });

  it("sets the opening status of every place found", () => {
    setDemoEnabled(true);
    const statuses = () =>
      (applyDemo("/api/places?q=x", places) as Place[]).map((p) => p.status);
    setDemoOptions({ places: "open" });
    expect(statuses()).toEqual(["VIÁVEL", "VIÁVEL", "VIÁVEL"]);
    setDemoOptions({ places: "closing" });
    expect(statuses()[0]).toBe("FECHANDO_EM_BREVE");
    setDemoOptions({ places: "closed" });
    expect(statuses()).toEqual(["FECHADO", "FECHADO", "FECHADO"]);
    setDemoOptions({ places: "mixed" });
    expect(statuses()).toEqual(["VIÁVEL", "FECHANDO_EM_BREVE", "FECHADO"]);
  });

  it("puts traffic on stretches of the route, several at rush hour", () => {
    setDemoEnabled(true);
    setDemoOptions({ traffic: "closed" });
    const closed = plan().traffic!.samples[0].flow!;
    expect(closed.road_closure).toBe(true);
    expect(route).toEqual(expect.arrayContaining(closed.geometry.coordinates));
    setDemoOptions({ traffic: "rush" });
    const rush = plan().traffic!.samples;
    expect(rush.map((s) => s.flow!.severity)).toEqual([
      "slow",
      "heavy",
      "closed",
    ]);
    expect(rush[1].distance_m).toBeGreaterThan(rush[0].distance_m);
  });

  it("draws a radar patch only where it rains, stronger in a storm", () => {
    setDemoEnabled(true);
    setDemoOptions({ weather: "dry" });
    expect(demoRadar(route)).toEqual([]);
    setDemoOptions({ weather: "storm" });
    const weights = demoRadar(route).map((f) => f.properties!.weight);
    expect(weights).toContain(0.9);
    expect(weights).toContain(0.45);
  });

  it("asks the server for the real Eixão detour and draws it when there is none", () => {
    setDemoEnabled(true);
    setDemoOptions({ traffic: "eixao" });
    const init = demoRequest("/api/route-weather", {
      method: "POST",
      body: JSON.stringify({ origin: { lat: 1, lon: 2 } }),
    });
    expect(JSON.parse(init.body as string)).toEqual({
      origin: { lat: 1, lon: 2 },
      simulate_closure: "eixao",
    });
    expect(demoRequest("/api/places?q=x", {})).toEqual({});

    const step = (road: string, along_m: number, distance_m: number) => ({
      position: { lat: -15.79, lon: -47.88 },
      type: "turn",
      modifier: "",
      road,
      along_m,
      distance_m,
      duration_s: 60,
    });
    const onEixao = {
      ...journey,
      route: {
        ...journey.route,
        steps: [
          step("SQN 111", 0, 300),
          step("Eixo Rodoviário Norte", 300, 400),
          step("W3 Norte", 700, 300),
        ],
      },
    } as unknown as Journey;
    const closed = (applyDemo("/api/route-weather", onEixao) as Journey)
      .traffic!.samples[0];
    expect(closed.flow!.road_closure).toBe(true);
    expect(closed.distance_m).toBeGreaterThanOrEqual(250);
    expect(closed.distance_m).toBeLessThanOrEqual(350);

    // The server found a detour: the route no longer uses the Eixão.
    const detour = {
      ...onEixao,
      route: { ...onEixao.route, steps: [step("W3 Norte", 0, 1000)] },
    } as unknown as Journey;
    expect((applyDemo("/api/route-weather", detour) as Journey).traffic).toBe(
      undefined,
    );
    // Starting right by the Eixão: a few metres on it are not the closure.
    const snapped = {
      ...onEixao,
      route: {
        ...onEixao.route,
        steps: [
          step("Eixo Rodoviário Norte", 0, 80),
          step("W3 Norte", 80, 900),
        ],
      },
    } as unknown as Journey;
    expect((applyDemo("/api/route-weather", snapped) as Journey).traffic).toBe(
      undefined,
    );
  });
});
