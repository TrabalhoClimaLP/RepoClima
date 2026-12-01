// Contrato de chuva (issue #25). Este é o único lugar do frontend que decide se
// um dado representa chuva agora. O backend calcula `raining` a partir da
// precipitação medida; aqui só entram ausência e idade do dado.
import type { Radar, WeatherData } from "../types";

// Um dado mais velho que isto não descreve o momento atual.
export const MAX_DATA_AGE_MS = 30 * 60_000;

export type RainState = "rain" | "dry" | "unknown";
export type Hazard = "storm" | "rain" | "low_visibility";

// Dado ausente, sem horário ou antigo é "unknown": nunca chuva e nunca tempo seco.
export function rainState(
  weather: WeatherData | null | undefined,
  now = Date.now(),
): RainState {
  if (!weather) return "unknown";
  const at = Date.parse(weather.at);
  if (!Number.isFinite(at) || now - at > MAX_DATA_AGE_MS) return "unknown";
  return weather.raining ? "rain" : "dry";
}

// Aviso para o motorista. Tempestade (trovoada prevista ou radar vermelho) e
// visibilidade baixa são avisos próprios e
// não são apresentados como chuva.
export function hazard(
  weather: WeatherData | null | undefined,
  now = Date.now(),
): Hazard | null {
  if (!weather || rainState(weather, now) === "unknown") return null;
  if (weather.code >= 95) return "storm";
  if (weather.raining) return "rain";
  if (weather.visibility_m !== null && weather.visibility_m < 1000)
    return "low_visibility";
  return null;
}

// As gotas animadas dizem "está chovendo agora": só valem para o quadro mais
// recente do radar, e enquanto ele for recente. Quadros do histórico continuam
// visíveis como manchas, com o horário do quadro.
export function radarFrameIsLive(
  radar: Radar | null,
  index: number,
  now = Date.now(),
) {
  if (!radar?.radar.past.length) return false;
  const last = radar.radar.past.length - 1;
  if (index >= 0 && index !== last) return false;
  const age = now - radar.radar.past[last].time * 1000;
  return age <= MAX_DATA_AGE_MS;
}
