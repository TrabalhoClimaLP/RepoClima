import { describe, expect, it } from "vitest";
import {
  freshTrafficSample,
  routeStretchesAlong,
  routeTrafficDelay,
  routeTrafficFeatures,
  trafficAhead,
  trafficSummary,
} from "./traffic";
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

describe("traffic drawn on the route", () => {
  // Route east along one road for ~535 m, then south.
  const route = [
    [-47.88, -15.79],
    [-47.875, -15.79],
    [-47.875, -15.795],
  ];
  const along = (coordinates: number[][], severity = "heavy") =>
    ({
      ...sample,
      flow: {
        ...sample.flow!,
        severity,
        geometry: { type: "LineString", coordinates },
      },
    }) as TrafficSample;

  it("clips a TomTom segment that runs past the turn to the route", () => {
    const stretches = routeStretchesAlong(route, [
      [-47.882, -15.79],
      [-47.87, -15.79],
    ]);
    expect(stretches).toHaveLength(1);
    const first = stretches[0][0];
    const last = stretches[0].at(-1)!;
    expect(first[0]).toBeCloseTo(-47.88, 6);
    // Stops at the turn instead of following the segment 500 m further east.
    expect(last[0]).toBeCloseTo(-47.875, 4);
    expect(last[1]).toBeGreaterThan(-15.7903);
  });

  it("ignores a parallel road and a road that only crosses the route", () => {
    expect(
      routeStretchesAlong(route, [
        [-47.882, -15.789],
        [-47.87, -15.789],
      ]),
    ).toEqual([]);
    expect(
      routeStretchesAlong(route, [
        [-47.8775, -15.785],
        [-47.8775, -15.8],
      ]),
    ).toEqual([]);
  });

  it("colours only slow, heavy or closed traffic and keeps free flow blue", () => {
    const report = {
      provider: "TomTom",
      status: "available",
      fetched_at: new Date(now).toISOString(),
      samples: [
        along([
          [-47.882, -15.79],
          [-47.87, -15.79],
        ]),
        along(
          [
            [-47.875, -15.789],
            [-47.875, -15.8],
          ],
          "free",
        ),
      ],
    } as unknown as TrafficReport;
    const features = routeTrafficFeatures(report, route, now);
    expect(features).toHaveLength(1);
    expect(features[0].properties.severity).toBe("heavy");
    expect(routeTrafficFeatures(report, undefined, now)).toEqual([]);
  });
});

describe("arrival time with traffic", () => {
  // Straight route east of about 535 m.
  const route = [
    [-47.88, -15.79],
    [-47.875, -15.79],
  ];
  const segment = (
    speed: number,
    extra: Partial<NonNullable<TrafficSample["flow"]>> = {},
    distance_m = 0,
  ) =>
    ({
      ...sample,
      distance_m,
      flow: {
        ...sample.flow!,
        current_speed_kmh: speed,
        free_flow_speed_kmh: 60,
        geometry: { type: "LineString", coordinates: route },
        ...extra,
      },
    }) as TrafficSample;
  const reportOf = (...samples: TrafficSample[]) =>
    ({ ...report, samples }) as TrafficReport;

  it("adds the time lost on the measured stretches to the free-flow duration", () => {
    // ~535 m at 12 km/h instead of 60 km/h: 535 × (1/3.33 − 1/16.7) ≈ 128 s.
    const delay = routeTrafficDelay(reportOf(segment(12)), route, 0, now);
    expect(delay.measured).toBe(true);
    expect(delay.delayS).toBeGreaterThan(115);
    expect(delay.delayS).toBeLessThan(140);
    // Two points on the same TomTom segment count once.
    expect(
      routeTrafficDelay(reportOf(segment(12), segment(12)), route, 0, now)
        .delayS,
    ).toBe(delay.delayS);
  });

  it("adds nothing for free flow, a closed road or a stretch already driven", () => {
    expect(routeTrafficDelay(reportOf(segment(60)), route, 0, now).delayS).toBe(
      0,
    );
    const closed = routeTrafficDelay(
      reportOf(segment(0, { road_closure: true, severity: "closed" })),
      route,
      0,
      now,
    );
    expect(closed).toEqual({ delayS: 0, measured: true, closedAhead: true });
    expect(
      routeTrafficDelay(reportOf(segment(12)), route, 2000, now).delayS,
    ).toBe(0);
  });

  it("says when TomTom measured nothing", () => {
    const stale = segment(12, {
      queried_at: new Date(now - 600_000).toISOString(),
    });
    expect(routeTrafficDelay(reportOf(stale), route, 0, now)).toEqual({
      delayS: 0,
      measured: false,
      closedAhead: false,
    });
  });
});
