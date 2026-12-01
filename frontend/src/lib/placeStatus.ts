import type { PlaceStatus } from "../types";

const labels: Record<PlaceStatus, string> = {
  ABERTO_24H: "Aberto 24 horas",
  VIÁVEL: "Aberto na chegada",
  FECHANDO_EM_BREVE: "Fecha logo após chegar",
  FECHADO: "Fechado na chegada",
  DESCONHECIDO: "Desconhecida",
};

const classes: Record<PlaceStatus, string> = {
  ABERTO_24H: "open",
  VIÁVEL: "open",
  FECHANDO_EM_BREVE: "soon",
  FECHADO: "closed",
  DESCONHECIDO: "unknown",
};

export const statusLabel = (s?: PlaceStatus | string) =>
  s && s in labels ? labels[s as PlaceStatus] : "Desconhecida";

export const statusClass = (s?: PlaceStatus | string) =>
  s && s in classes ? classes[s as PlaceStatus] : "unknown";