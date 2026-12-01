import type { TrafficReport, TrafficSample } from "../types";

export const trafficColors = {
  free: "#58be82",
  slow: "#e6b455",
  heavy: "#ef795e",
  closed: "#ef4c68",
};
export const trafficLabels = {
  free: "Fluxo livre",
  slow: "Lentidão",
  heavy: "Trânsito intenso",
  closed: "Via fechada",
};

export function freshTrafficSample(sample: TrafficSample, now = Date.now()) {
  return (
    !!sample.flow &&
    sample.flow.confidence >= 0.3 &&
    Number.isFinite(Date.parse(sample.flow.queried_at)) &&
    now - Date.parse(sample.flow.queried_at) <= 120_000
  );
}
export function trafficAhead(
  report: TrafficReport | null,
  progress: number,
  now = Date.now(),
) {
  return report?.samples.find(
    (s) =>
      s.distance_m >= progress - 100 &&
      freshTrafficSample(s, now) &&
      s.flow?.severity !== "free",
  );
}
export function trafficSummary(report: TrafficReport | null, now = Date.now()) {
  if (!report) return "Consultando trânsito…";
  if (report.status === "not_configured" || report.status === "unavailable")
    return "Trânsito indisponível";
  const known = report.samples.filter((s) => freshTrafficSample(s, now));
  if (!known.length) return "Sem dados recentes de trânsito";
  if (known.some((s) => s.flow?.road_closure))
    return "Bloqueio próximo ao trajeto";
  if (known.some((s) => s.flow?.severity === "heavy"))
    return "Trânsito intenso em trechos consultados";
  if (known.some((s) => s.flow?.severity === "slow"))
    return "Lentidão em trechos consultados";
  return "Fluxo livre nos trechos consultados";
}

type LonLat = [number, number] | number[];
const EARTH_M = 6_371_008.8;

// Metres east/north of `origin`, accurate enough over the few kilometres of a
// traffic segment.
function toMetres(point: LonLat, origin: LonLat) {
  const rad = Math.PI / 180;
  return [
    (point[0] - origin[0]) * rad * EARTH_M * Math.cos(origin[1] * rad),
    (point[1] - origin[1]) * rad * EARTH_M,
  ];
}
function distanceToLine(point: LonLat, line: LonLat[]) {
  let best = Infinity;
  for (let i = 1; i < line.length; i++) {
    const [ax, ay] = toMetres(line[i - 1], point);
    const [bx, by] = toMetres(line[i], point);
    const dx = bx - ax,
      dy = by - ay;
    const t =
      dx || dy
        ? Math.max(0, Math.min(1, -(ax * dx + ay * dy) / (dx * dx + dy * dy)))
        : 0;
    best = Math.min(best, Math.hypot(ax + t * dx, ay + t * dy));
  }
  return best;
}

// TomTom reports traffic for a whole road segment, which often runs past the
// turn where the route leaves it. Keep only the stretches of the route itself
// that lie on the segment, so the colour follows the route line exactly.
// TomTom and OpenStreetMap draw roads a few metres apart, and the two
// carriageways of a road like the Eixão are 20-30 m apart, hence 25 m; a road
// that only crosses the route stays within that for about 50 m, hence 60 m.
export function routeStretchesAlong(
  route: LonLat[],
  segment: LonLat[],
  toleranceM = 25,
  stepM = 8,
  minLengthM = 60,
): number[][][] {
  if (route.length < 2 || segment.length < 2) return [];
  const stretches: number[][][] = [];
  let current: number[][] = [];
  let currentM = 0;
  const close = () => {
    if (current.length >= 2 && currentM >= minLengthM) stretches.push(current);
    current = [];
    currentM = 0;
  };
  const visit = (point: number[], stepFromPrevious: number) => {
    if (distanceToLine(point, segment) <= toleranceM) {
      if (current.length) currentM += stepFromPrevious;
      current.push(point);
    } else close();
  };
  visit([route[0][0], route[0][1]], 0);
  for (let i = 1; i < route.length; i++) {
    const a = route[i - 1],
      b = route[i];
    const [ex, ey] = toMetres(b, a);
    const length = Math.hypot(ex, ey);
    // Long straight edges have no vertices in between: sample them densely so a
    // segment that covers only their middle is still found.
    const steps = Math.max(1, Math.ceil(length / stepM));
    for (let s = 1; s <= steps; s++) {
      const f = s / steps;
      visit(
        [a[0] + (b[0] - a[0]) * f, a[1] + (b[1] - a[1]) * f],
        length / steps,
      );
    }
  }
  close();
  return stretches;
}

// Traffic drawn on the route, like a navigation app: the route stays blue where
// traffic is free and turns yellow, orange or red only where it is slow, heavy
// or closed, clipped to the route itself.
export function routeTrafficFeatures(
  report: TrafficReport | null,
  route: LonLat[] | undefined,
  now = Date.now(),
) {
  if (!report || !route || route.length < 2) return [];
  return report.samples
    .filter((s) => freshTrafficSample(s, now) && s.flow!.severity !== "free")
    .flatMap((s) =>
      routeStretchesAlong(route, s.flow!.geometry.coordinates).map(
        (coordinates) => ({
          type: "Feature" as const,
          properties: { severity: s.flow!.severity },
          geometry: { type: "LineString" as const, coordinates },
        }),
      ),
    );
}

function lineLengthM(line: LonLat[]) {
  let total = 0;
  for (let i = 1; i < line.length; i++) {
    const [x, y] = toMetres(line[i], line[i - 1]);
    total += Math.hypot(x, y);
  }
  return total;
}

export interface TrafficDelay {
  delayS: number; // extra time over free flow on the stretches TomTom measured
  measured: boolean; // TomTom answered for at least one point of the route
  closedAhead: boolean; // a closed stretch has no speed: warned, not timed
}

// Delay caused by traffic, added to OSRM's free-flow duration. For each fresh
// TomTom segment, only the metres that lie on the route count:
// metres × (1 / current speed − 1 / free-flow speed). `fromM` skips the
// stretches already driven past during navigation.
export function routeTrafficDelay(
  report: TrafficReport | null,
  route: LonLat[] | undefined,
  fromM = 0,
  now = Date.now(),
): TrafficDelay {
  const result = { delayS: 0, measured: false, closedAhead: false };
  if (!report || !route || route.length < 2) return result;
  const seen = new Set<string>();
  for (const sample of report.samples) {
    if (!freshTrafficSample(sample, now)) continue;
    result.measured = true;
    const flow = sample.flow!;
    const key = JSON.stringify([
      flow.geometry.coordinates[0],
      flow.geometry.coordinates.at(-1),
    ]);
    if (seen.has(key)) continue; // two points on one TomTom segment
    seen.add(key);
    const metres = routeStretchesAlong(route, flow.geometry.coordinates).reduce(
      (sum, stretch) => sum + lineLengthM(stretch),
      0,
    );
    if (!metres || sample.distance_m + metres < fromM) continue;
    if (
      flow.road_closure ||
      flow.severity === "closed" ||
      flow.current_speed_kmh <= 0
    ) {
      result.closedAhead = true;
      continue;
    }
    const current = flow.current_speed_kmh / 3.6;
    const free = Math.max(current, flow.free_flow_speed_kmh / 3.6);
    result.delayS += metres * (1 / current - 1 / free);
  }
  result.delayS = Math.round(result.delayS);
  return result;
}
