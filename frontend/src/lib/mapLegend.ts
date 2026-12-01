import { formatTime } from "./navigation";
import { trafficColors, trafficLabels } from "./traffic";
import type { RadarFrame } from "../types";

export type TrafficLevel = keyof typeof trafficColors;

export interface TrafficLegendItem {
  level: TrafficLevel;
  label: string;
  color: string;
}

export interface RainLegendItem {
  id: "weak_echo" | "drizzle" | "light" | "moderate" | "heavy" | "intense";
  label: string;
  detail: string;
  rgb: [number, number, number];
  overlayColor: string;
  borderColor: string;
  activeRain: boolean;
}

export const TRAFFIC_LEGEND_ITEMS: TrafficLegendItem[] = (
  ["free", "slow", "heavy", "closed"] as const
).map((level) => ({
  level,
  label: trafficLabels[level],
  color: trafficColors[level],
}));

// Cores alinhadas à escala Universal Blue (scheme 2) de radarMask.ts.
// Os cinzas (< 10 dBZ) são eco fraco que não chega ao chão; a partir do bege
// claro já é garoa, que gera gotas e conta como chuva no servidor.
export const RAIN_LEGEND_ITEMS: RainLegendItem[] = [
  {
    id: "weak_echo",
    label: "Eco fraco",
    detail: "< 10 dBZ · sem chuva",
    rgb: [130, 123, 105],
    overlayColor: "rgba(130, 123, 105, 0.36)",
    borderColor: "rgba(160, 150, 125, 0.65)",
    activeRain: false,
  },
  {
    id: "drizzle",
    label: "Garoa",
    detail: "Chuva fraca",
    rgb: [206, 192, 135],
    overlayColor: "rgba(206, 192, 135, 0.4)",
    borderColor: "rgba(222, 208, 151, 0.75)",
    activeRain: true,
  },
  {
    id: "light",
    label: "Fraca",
    detail: "Chuva leve",
    rgb: [136, 221, 238],
    overlayColor: "rgba(136, 221, 238, 0.44)",
    borderColor: "rgba(136, 221, 238, 0.82)",
    activeRain: true,
  },
  {
    id: "moderate",
    label: "Moderada",
    detail: "Chuva contínua",
    rgb: [0, 119, 170],
    overlayColor: "rgba(0, 119, 170, 0.58)",
    borderColor: "rgba(99, 201, 250, 0.8)",
    activeRain: true,
  },
  {
    id: "heavy",
    label: "Forte",
    detail: "Pancada forte",
    rgb: [255, 170, 0],
    overlayColor: "rgba(255, 170, 0, 0.56)",
    borderColor: "rgba(255, 204, 102, 0.85)",
    activeRain: true,
  },
  {
    id: "intense",
    label: "Intensa",
    detail: "Núcleo severo",
    rgb: [255, 68, 0],
    overlayColor: "rgba(255, 68, 0, 0.6)",
    borderColor: "rgba(255, 126, 95, 0.88)",
    activeRain: true,
  },
];

export interface LegendStatusInput {
  radarFrame: RadarFrame | null;
  radarVisible: boolean;
  radarLive: boolean;
  radarError: boolean;
  trafficConfigured: boolean;
  trafficVisible: boolean;
  trafficError: boolean;
}

export interface LegendSummary {
  radarText: string;
  radarMuted: boolean;
  trafficText: string;
  trafficActive: boolean;
  trafficMuted: boolean;
}

export function legendSummary(input: LegendStatusInput): LegendSummary {
  let radarText: string;
  let radarMuted = false;

  if (input.radarError) {
    radarText = "Radar indisponível";
    radarMuted = true;
  } else if (!input.radarVisible) {
    radarText = "Chuva oculta";
    radarMuted = true;
  } else if (input.radarFrame) {
    const time = formatTime(input.radarFrame.time * 1000);
    radarText = input.radarLive ? `Chuva · ${time}` : `Histórico · ${time}`;
    radarMuted = !input.radarLive;
  } else {
    radarText = "Conectando radar";
    radarMuted = true;
  }

  let trafficText: string;
  let trafficActive = false;
  let trafficMuted = false;

  if (!input.trafficConfigured) {
    trafficText = "Trânsito off";
    trafficMuted = true;
  } else if (input.trafficError) {
    trafficText = "Trânsito indisp.";
    trafficMuted = true;
  } else if (!input.trafficVisible) {
    trafficText = "Trânsito oculto";
    trafficMuted = true;
  } else {
    trafficText = "Trânsito";
    trafficActive = true;
  }

  return {
    radarText,
    radarMuted,
    trafficText,
    trafficActive,
    trafficMuted,
  };
}