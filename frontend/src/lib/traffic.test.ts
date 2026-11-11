import { describe, expect, it } from "vitest";
import { freshTrafficSample, trafficAhead, trafficSummary } from "./traffic";
import type { TrafficReport, TrafficSample } from "../types";

const now = Date.parse("2026-11-11T13:00:00Z");
const sample: TrafficSample = {
  position: { lat: -15.79, lon: -47.88 },
  distance_m: 1000,
  flow: {
    current_speed_kmh: 10,
    free_flow_speed_kmh: 60,
    current_travel_time_s: 120,
    free_flow_travel_time_s: 20,
    confidence: 0.9,
    road_closure: false,
    severity: "heavy",
    geometry: {
      type: "LineString",
      coordinates: [
        [-47.88, -15.79],
        [-47.881, -15.791],
      ],
    },
    queried_at: new Date(now).toISOString(),
  },
};
const report: TrafficReport = {
  provider: "TomTom",
  status: "available",
  samples: [sample],
  fetched_at: new Date(now).toISOString(),
};

describe("traffic quality and navigation warnings", () => {
  it("warns ahead and does not warn for a segment already passed", () => {
    expect(trafficAhead(report, 500, now)?.distance_m).toBe(1000);
    expect(trafficAhead(report, 1300, now)).toBeUndefined();
  });
  it("does not present missing or stale data as free flow", () => {
    expect(
      trafficSummary({ ...report, status: "unavailable", samples: [] }, now),
    ).toBe("Trânsito indisponível");
    expect(trafficSummary(report, now + 180_000)).toBe(
      "Sem dados recentes de trânsito",
    );
    expect(trafficAhead(report, 0, now + 180_000)).toBeUndefined();
    expect(freshTrafficSample({ ...sample, flow: null }, now)).toBe(false);
  });
  it("keeps low-confidence traffic out of navigation alerts", () => {
    expect(
      freshTrafficSample(
        { ...sample, flow: { ...sample.flow!, confidence: 0.1 } },
        now,
      ),
    ).toBe(false);
  });
  it("distinguishes closures from congestion", () => {
    expect(
      trafficSummary(
        {
          ...report,
          samples: [
            {
              ...sample,
              flow: { ...sample.flow!, road_closure: true, severity: "closed" },
            },
          ],
        },
        now,
      ),
    ).toBe("Bloqueio próximo ao trajeto");
  });
});
