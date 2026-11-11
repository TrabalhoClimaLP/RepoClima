import { useCallback, useEffect, useRef, useState } from "react";
import type { Journey, WeatherSample } from "../types";
import { request } from "./api";

interface WeatherUpdate {
  weather: WeatherSample[];
  partial: boolean;
  fetched_at: string;
}
export function useRouteWeather(journey: Journey | null) {
  const [points, setPoints] = useState<WeatherSample[]>([]);
  const [updatedAt, setUpdatedAt] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(false);
  const latest = useRef(journey);
  latest.current = journey;
  const controller = useRef<AbortController | null>(null);
  const generation = useRef(0);
  const refresh = useCallback(async () => {
    const current = latest.current;
    if (!current) return;
    controller.current?.abort();
    const pending = new AbortController();
    controller.current = pending;
    const version = generation.current;
    setBusy(true);
    setError(false);
    try {
      const source = current.weather;
      const next: WeatherSample[] = [];
      // Keep refresh payloads bounded, even on long cross-country journeys.
      for (let i = 0; i < source.length; i += 80) {
        const result = await request<WeatherUpdate>("/api/weather/route", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            samples: source
              .slice(i, i + 80)
              .map((p) => ({ position: p.position, distance_m: p.distance_m })),
          }),
          signal: pending.signal,
        });
        if (pending.signal.aborted || version !== generation.current) return;
        next.push(...result.weather);
      }
      if (!pending.signal.aborted && version === generation.current) {
        setPoints(next);
        setUpdatedAt(new Date().toISOString());
        setError(next.some((p) => !p.weather));
      }
    } catch {
      if (!pending.signal.aborted && version === generation.current)
        setError(true);
    } finally {
      if (!pending.signal.aborted && version === generation.current)
        setBusy(false);
    }
  }, []);
  useEffect(() => {
    generation.current++;
    controller.current?.abort();
    setPoints(journey?.weather ?? []);
    setUpdatedAt(journey?.generated_at ?? null);
    setBusy(false);
    setError(false);
    const interval = setInterval(() => {
      if (document.visibilityState === "visible" && navigator.onLine)
        void refresh();
    }, 60000);
    const visible = () => {
      if (journey && document.visibilityState === "visible") void refresh();
    };
    document.addEventListener("visibilitychange", visible);
    return () => {
      clearInterval(interval);
      controller.current?.abort();
      document.removeEventListener("visibilitychange", visible);
    };
  }, [journey, refresh]);
  return {
    points,
    updatedAt,
    busy,
    error,
    refresh,
    partial: points.some((p) => !p.weather),
  };
}
