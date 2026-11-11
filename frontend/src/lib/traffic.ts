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
