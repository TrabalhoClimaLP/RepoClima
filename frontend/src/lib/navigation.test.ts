import { describe, expect, it } from "vitest";
import {
  distance,
  indexRoute,
  instruction,
  nextManeuver,
  routeProgress,
  weatherAhead,
} from "./navigation";
import type { Journey, RoadRoute } from "../types";

const route: RoadRoute = {
  geometry: {
    type: "LineString",
    coordinates: [
      [0, 0],
      [0.01, 0],
      [0.01, 0.01],
    ],
  },
  distance_m: 2224,
  duration_s: 200,
  steps: [
    {
      position: { lat: 0, lon: 0 },
      type: "depart",
      modifier: "straight",
      road: "Primeira",
      along_m: 0,
      distance_m: 1112,
      duration_s: 100,
    },
    {
      position: { lat: 0, lon: 0.01 },
      type: "turn",
      modifier: "left",
      road: "Segunda",
      along_m: 1112,
      distance_m: 1112,
      duration_s: 100,
    },
    {
      position: { lat: 0.01, lon: 0.01 },
      type: "arrive",
      modifier: "",
      road: "",
      along_m: 2224,
      distance_m: 0,
      duration_s: 0,
    },
  ],
};
describe("GPS progress on actual geometry", () => {
  it("projects halfway along a segment rather than jumping to a vertex", () => {
    const progress = routeProgress(
      { lat: 0.0001, lon: 0.005 },
      route,
      indexRoute(route),
    );
    expect(progress.alongM).toBeCloseTo(556, -1);
    expect(progress.distanceM).toBeCloseTo(11.12, 1);
  });
  it("selects the next maneuver by accumulated road distance", () => {
    const index = indexRoute(route),
      total = index.at(-1)!;
    expect(nextManeuver(route, 500, total).step?.road).toBe("Segunda");
    expect(nextManeuver(route, 1300, total).step?.type).toBe("arrive");
    expect(instruction(route.steps[1])).toBe("Vire à esquerda");
  });
  it("identifies off-route positions in meters", () => {
    expect(
      routeProgress({ lat: -0.005, lon: 0.005 }, route, indexRoute(route))
        .distanceM,
    ).toBeGreaterThan(500);
  });
  it("does not mistake missing weather for clear weather or warn behind the driver", () => {
    const weather = {
      temperature_c: 20,
      code: 61,
      condition: "Chuva",
      precipitation_mm: 1,
      raining: true,
      interval_s: 900,
      visibility_m: null,
      visibility_at: null,
      is_day: true,
      at: new Date().toISOString(),
      source: "test",
    };
    const journey = {
      route,
      weather: [
        { position: { lat: 0, lon: 0 }, distance_m: 0, weather },
        { position: { lat: 0, lon: 0.01 }, distance_m: 1112, weather: null },
      ],
      partial: true,
      generated_at: "",
    } satisfies Journey;
    expect(weatherAhead(journey, 500)).toBeUndefined();
    expect(weatherAhead(journey, 0)?.distance_m).toBe(0);
  });
  it("handles longitude wrapping in geographic distance", () => {
    expect(
      distance({ lat: 0, lon: 179.99 }, { lat: 0, lon: -179.99 }),
    ).toBeLessThan(2300);
  });
});
