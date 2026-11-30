import type { PlaceStatus } from "../types";

const labels: Record<PlaceStatus, string> = {
  ABERTO_24H: "Aberto 24h",
  VIÁVEL: "Aberto",
  FECHANDO_EM_BREVE: "Fecha em breve",
  FECHADO: "Fechado",
  DESCONHECIDO: "Horário não informado",
};
const classes: Record<PlaceStatus, string> = {
  ABERTO_24H: "open",
  VIÁVEL: "open",
  FECHANDO_EM_BREVE: "soon",
  FECHADO: "closed",
  DESCONHECIDO: "unknown",
};

export const statusLabel = (s?: PlaceStatus) => (s ? (labels[s] ?? "") : "");
export const statusClass = (s?: PlaceStatus) =>
  s ? (classes[s] ?? "unknown") : "unknown";