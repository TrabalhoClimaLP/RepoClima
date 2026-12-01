import type { Coordinate, Place, PlaceStatus } from "../types";
import { distance } from "./navigation";

const labels: Record<PlaceStatus, string> = {
  ABERTO_24H: "Aberto 24 horas",
  VIÁVEL: "Aberto na chegada",
  FECHANDO_EM_BREVE: "Fecha logo após chegar",
  FECHADO: "Fechado na chegada",
  DESCONHECIDO: "Horário não informado",
};

const classes: Record<PlaceStatus, string> = {
  ABERTO_24H: "open",
  VIÁVEL: "open",
  FECHANDO_EM_BREVE: "soon",
  FECHADO: "closed",
  DESCONHECIDO: "unknown",
};

export const statusLabel = (s?: PlaceStatus | string) =>
  s && s in labels ? labels[s as PlaceStatus] : "Horário não informado";

// The server only sends a status for establishments ("DESCONHECIDO" when their
// hours are unknown); addresses, streets and regions come without one.
export const hasStatus = (s?: PlaceStatus | string) => !!s && s in labels;

export const statusClass = (s?: PlaceStatus | string) =>
  s && s in classes ? classes[s as PlaceStatus] : "unknown";

// Same ranking as the server (place_suggestions.go, sortPlacesByAvailability),
// the rule proposed by Davi: a place with unknown hours is listed first only
// when it is closer (straight line) than the nearest place known to be open.
//  0. unknown hours, closer than the nearest open place
//  1. open on arrival or 24h
//  2. closing soon after arrival
//  3. unknown hours, farther away
//  4. closed on arrival
// Inside each group the nearest comes first, as the list shows the distance;
// the drive time only breaks ties.
const isOpen = (p: Place) => p.status === "ABERTO_24H" || p.status === "VIÁVEL";
function group(p: Place, origin: Coordinate, nearestOpenM: number) {
  if (isOpen(p)) return 1;
  if (p.status === "FECHANDO_EM_BREVE") return 2;
  if (p.status === "FECHADO") return 4;
  return distance(origin, p.position) < nearestOpenM ? 0 : 3;
}
export function sortPlaces(places: Place[], origin: Coordinate): Place[] {
  const nearestOpenM = Math.min(
    ...places.filter(isOpen).map((p) => distance(origin, p.position)),
  );
  return [...places].sort((a, b) => {
    const ga = group(a, origin, nearestOpenM),
      gb = group(b, origin, nearestOpenM);
    if (ga !== gb) return ga - gb;
    const byDistance =
      distance(origin, a.position) - distance(origin, b.position);
    if (byDistance) return byDistance;
    return (a.duration_s ?? 0) - (b.duration_s ?? 0);
  });
}
