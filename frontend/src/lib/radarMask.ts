// Read the same alpha mask as the visible RainViewer frame. No GPS or model
// weather participates in deciding whether a screen location receives drops.
export interface RadarPixels {
  width: number;
  height: number;
  data: Uint8ClampedArray;
}
export function radarTilePosition(lng: number, lat: number, zoom: number) {
  if (
    !Number.isFinite(lng) ||
    !Number.isFinite(lat) ||
    Math.abs(lat) > 85.05112878
  )
    return null;
  const n = 2 ** zoom;
  const x = (((((lng + 180) / 360) * n) % n) + n) % n;
  const y =
    ((1 - Math.asinh(Math.tan((lat * Math.PI) / 180)) / Math.PI) / 2) * n;
  if (y < 0 || y >= n) return null;
  return {
    key: `${zoom}/${Math.floor(x)}/${Math.floor(y)}`,
    u: x - Math.floor(x),
    v: y - Math.floor(y),
  };
}
export function radarAlpha(
  pixels: RadarPixels | null | undefined,
  u: number,
  v: number,
) {
  if (!pixels || u < 0 || v < 0 || u >= 1 || v >= 1) return 0;
  const x = Math.min(pixels.width - 1, Math.floor(u * pixels.width));
  const y = Math.min(pixels.height - 1, Math.floor(v * pixels.height));
  return pixels.data[(y * pixels.width + x) * 4 + 3] / 255;
}

export type ScreenAlpha = (x: number, y: number) => number;
// Split streaks into short sections so drops stop at the edge of a patch rather
// than drawing a complete line across a dry area, even under a tilted camera.
export function maskedStreak(
  x: number,
  y: number,
  length: number,
  sample: ScreenAlpha,
) {
  const segments: [number, number, number, number, number][] = [];
  for (let t = 0; t < length; t += 2) {
    const next = Math.min(length, t + 2);
    const x1 = x - t * 0.2,
      y1 = y + t;
    const x2 = x - next * 0.2,
      y2 = y + next;
    const alpha = Math.min(
      sample(x1, y1),
      sample(x2, y2),
      sample((x1 + x2) / 2, (y1 + y2) / 2),
    );
    if (alpha > 0.06) segments.push([x1, y1, x2, y2, alpha]);
  }
  return segments;
}

// RGB anchors from RainViewer's documented Universal Blue scale (scheme 2).
// This is a visual intensity, not an estimate of rainfall in mm/h.
const blueScale: [number, number, number, number][] = [
  [99, 97, 89, 0.005],
  [130, 123, 105, 0.01],
  [206, 192, 135, 0.025],
  [222, 208, 151, 0.04],
  [136, 221, 238, 0.07],
  [0, 163, 224, 0.13],
  [0, 119, 170, 0.22],
  [0, 85, 136, 0.34],
  [0, 71, 104, 0.43],
  [255, 238, 0, 0.52],
  [255, 170, 0, 0.66],
  [255, 68, 0, 0.8],
  [193, 0, 0, 0.9],
  [255, 170, 255, 0.97],
  [255, 255, 255, 1],
];
// A partir do bege claro (cerca de 10 dBZ), chuva fraca ou garoa: o mesmo
// limite que o servidor usa para dizer que chove (backend/weather_radar.go).
const RAIN_MIN_STRENGTH = 0.025;
export function radarColorStrength(
  r: number,
  g: number,
  b: number,
  alpha: number,
) {
  if (alpha < 16) return 0;
  let distance = Infinity,
    strength = 0;
  for (const [pr, pg, pb, intensity] of blueScale) {
    const d = (r - pr) ** 2 + (g - pg) ** 2 + (b - pb) ** 2;
    if (d < distance) {
      distance = d;
      strength = intensity;
    }
  }
  // Os cinzas no início da escala são eco fraco que não chega ao chão.
  if (strength < RAIN_MIN_STRENGTH) return 0;
  return (strength * alpha) / 255;
}
export function radarStrength(
  pixels: RadarPixels | null | undefined,
  u: number,
  v: number,
) {
  if (!pixels || u < 0 || v < 0 || u >= 1 || v >= 1) return 0;
  const index =
    (Math.min(pixels.height - 1, Math.floor(v * pixels.height)) * pixels.width +
      Math.min(pixels.width - 1, Math.floor(u * pixels.width))) *
    4;
  return radarColorStrength(
    pixels.data[index],
    pixels.data[index + 1],
    pixels.data[index + 2],
    pixels.data[index + 3],
  );
}
export function rainAppearance(strength: number) {
  const value = Math.max(0, Math.min(1, strength));
  return {
    density: value === 0 ? 0 : 0.035 + Math.pow(value, 0.85) * 0.8,
    length: 3 + value * 6,
    opacity: 0.07 + value * 0.22,
    width: 0.55 + value * 0.2,
  };
}
