import { useEffect, useRef } from "react";
import type { Map as NavigationMap } from "mapbox-gl";
import type { RadarFrame } from "../types";
import {
  maskedStreak,
  radarAlpha,
  radarStrength,
  rainAppearance,
  radarTilePosition,
} from "../lib/radarMask";
import type { RadarPixels } from "../lib/radarMask";

interface Props {
  map: NavigationMap | null;
  host: string;
  frame: RadarFrame | null;
  enabled: boolean;
  // false para quadro histórico ou atrasado: a mancha fica, as gotas não.
  live: boolean;
}

// Screen-space particles, clipped by geographic radar pixels on every frame.
// unproject() follows pan, zoom, rotation and pitch, including free map browsing.
export function RainAtmosphere({ map, host, frame, enabled, live }: Props) {
  const canvas = useRef<HTMLCanvasElement>(null);
  useEffect(() => {
    const element = canvas.current;
    if (!enabled || !live || !map || !frame || !host || !element) return;
    const context = element.getContext("2d");
    if (!context) return;
    const controller = new AbortController();
    const tiles = new Map<string, RadarPixels | null>();
    const loading = new Set<string>();
    let animation = 0,
      last = 0,
      stopped = false,
      width = 0,
      height = 0;
    const zoom = () => Math.max(0, Math.min(7, Math.floor(map.getZoom() + 1)));
    const load = async (key: string) => {
      if (tiles.has(key) || loading.has(key) || loading.size >= 4) return;
      loading.add(key);
      try {
        const response = await fetch(
          `${host}${frame.path}/256/${key}/2/1_1.png`,
          { signal: controller.signal, mode: "cors", credentials: "omit" },
        );
        if (!response.ok) throw new Error("radar tile unavailable");
        const bitmap = await createImageBitmap(await response.blob());
        try {
          const buffer = document.createElement("canvas");
          buffer.width = bitmap.width;
          buffer.height = bitmap.height;
          const reader = buffer.getContext("2d", { willReadFrequently: true });
          if (!reader) throw new Error("canvas unavailable");
          reader.drawImage(bitmap, 0, 0);
          const data = reader.getImageData(0, 0, bitmap.width, bitmap.height);
          if (!stopped)
            tiles.set(key, {
              width: data.width,
              height: data.height,
              data: data.data,
            });
        } finally {
          bitmap.close();
        }
      } catch {
        if (!controller.signal.aborted) tiles.set(key, null);
      } finally {
        loading.delete(key);
      }
    };
    const read = (x: number, y: number) => {
      if (x < 0 || y < 0 || x >= width || y >= height) return null;
      const geographic = map.unproject([x, y]);
      const tile = radarTilePosition(geographic.lng, geographic.lat, zoom());
      if (!tile) return null;
      if (!tiles.has(tile.key)) void load(tile.key);
      return { pixels: tiles.get(tile.key), u: tile.u, v: tile.v };
    };
    const sample = (x: number, y: number) => {
      const point = read(x, y);
      return point ? radarAlpha(point.pixels, point.u, point.v) : 0;
    };
    const resize = () => {
      width = map.getContainer().clientWidth;
      height = map.getContainer().clientHeight;
      const ratio = Math.min(window.devicePixelRatio || 1, 2);
      element.width = Math.round(width * ratio);
      element.height = Math.round(height * ratio);
      context.setTransform(ratio, 0, 0, ratio, 0, 0);
    };
    const scan = () => {
      // Only visible tiles are requested. Cache keys include the selected frame
      // through this effect's lifetime, so switching timestamps cannot reuse rain.
      const keep = new Set<string>();
      for (let y = 20; y < height; y += 80)
        for (let x = 20; x < width; x += 80) {
          const p = map.unproject([x, y]);
          const tile = radarTilePosition(p.lng, p.lat, zoom());
          if (tile) {
            keep.add(tile.key);
            void load(tile.key);
          }
        }
      if (tiles.size > 48)
        for (const key of tiles.keys()) if (!keep.has(key)) tiles.delete(key);
    };
    const draw = (time: number) => {
      animation = requestAnimationFrame(draw);
      if (time - last < 32 || document.visibilityState !== "visible") return;
      last = time;
      context.clearRect(0, 0, width, height);
      const count = Math.min(
        160,
        Math.max(25, Math.round((width * height) / 9000)),
      );
      let drawn = 0;
      context.lineWidth = 0.9;
      context.lineCap = "round";
      for (let i = 0; i < count; i++) {
        const cycle = height + 45;
        const x =
          ((((i * 97.73 + width * 0.2 - time * 0.003) % (width + 60)) +
            width +
            60) %
            (width + 60)) -
          30;
        const y = ((i * 47.41 + time * (0.085 + (i % 5) * 0.006)) % cycle) - 20;
        const point = read(x, y);
        if (!point) continue;
        const strength = radarStrength(point.pixels, point.u, point.v);
        const appearance = rainAppearance(strength);
        if ((i * 0.61803398875) % 1 >= appearance.density) continue;
        context.lineWidth = appearance.width;
        const segments = maskedStreak(x, y, appearance.length, sample);
        for (const [x1, y1, x2, y2, alpha] of segments) {
          context.strokeStyle = `rgba(187,225,248,${appearance.opacity * alpha})`;
          context.beginPath();
          context.moveTo(x1, y1);
          context.lineTo(x2, y2);
          context.stroke();
          drawn++;
        }
      }
      element.dataset.active = drawn ? "true" : "false";
    };
    resize();
    scan();
    map.on("moveend", scan);
    map.on("resize", resize);
    animation = requestAnimationFrame(draw);
    return () => {
      stopped = true;
      controller.abort();
      cancelAnimationFrame(animation);
      map.off("moveend", scan);
      map.off("resize", resize);
      context.clearRect(0, 0, width, height);
      element.dataset.active = "false";
    };
  }, [map, host, frame?.path, enabled, live]);
  if (!enabled || !map || !frame) return null;
  return (
    <canvas
      ref={canvas}
      className="rain-atmosphere"
      data-renderer="radar-mask"
      data-active="false"
      aria-hidden="true"
    />
  );
}
