import { describe, expect, it } from "vitest";
import { chaseCameraLayout, navigationHeading } from "./mapPresentation";
import type { GPSPosition, Journey, WeatherData } from "../types";

const now = Date.parse("2026-11-11T13:00:00Z");
const wet: WeatherData = {
  temperature_c: 20,
  code: 61,
  condition: "Chuva",
  precipitation_mm: 1,
  raining: true,
  interval_s: 900,
  visibility_m: 8000,
  visibility_at: null,
  is_day: true,
  at: new Date(now).toISOString(),
  source: "test",
};
const position: GPSPosition = {
  lat: 0,
  lon: 0.005,
  accuracy: 5,
  heading: null,
  speed: null,
  timestamp: now,
};
const journey: Journey = {
  route: {
    geometry: {
      type: "LineString",
      coordinates: [
        [0, 0],
        [0.01, 0],
      ],
    },
    distance_m: 1112,
    duration_s: 100,
    steps: [],
  },
  weather: [{ position: { lat: 0, lon: 0 }, distance_m: 0, weather: wet }],
  partial: false,
  generated_at: new Date(now).toISOString(),
};

describe("third-person navigation camera", () => {
  it("anchors the vehicle low in the visible map on both small and large screens", () => {
    for (const height of [640, 844, 1000]) {
      const camera = chaseCameraLayout(height, 230);
      const y = height / 2 + camera.offset[1];
      expect(camera.pitch).toBeGreaterThan(50);
      expect(y).toBeLessThan(height - 230 - 30);
      expect(y).toBeGreaterThan(145 + (height - 230 - 30 - 145) * 0.6);
    }
  });
  it("looks along the actual road when GPS heading is unavailable", () => {
    expect(navigationHeading(position, journey, 0)).toBeCloseTo(90);
  });
  it("does not spin across north or use a NaN GPS heading", () => {
    expect(navigationHeading({ ...position, heading: 2 }, null, 358)).toBe(362);
    expect(navigationHeading({ ...position, heading: NaN }, null, 45)).toBe(45);
  });
});

it("keeps an off-road origin in access mode until the driver reaches the road", async () => {
  const { accessToRoad } = await import("./mapPresentation");
  const start = { ...position, lat: 0.005, lon: 0 };
  const offRoad = {
    ...journey,
    route: {
      ...journey.route,
      origin_access: {
        requested: { lat: 0.005, lon: 0 },
        road_position: { lat: 0, lon: 0 },
        distance_m: 556,
        name: "Via próxima",
      },
    },
  };
  expect(accessToRoad(offRoad, start)?.remaining_m).toBeGreaterThan(500);
  expect(accessToRoad(offRoad, { ...position, lat: 0, lon: 0 })).toBeNull();
  expect(accessToRoad(offRoad, { ...position, lat: 0, lon: 0.005 })).toBeNull();
});
