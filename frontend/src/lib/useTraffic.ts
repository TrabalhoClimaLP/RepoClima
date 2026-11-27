import { useCallback, useEffect, useRef, useState } from "react";
import type {
  Journey,
  TrafficInput,
  TrafficReport,
  TrafficStatus,
} from "../types";
import { fetchRouteTraffic, fetchTrafficStatus } from "./api";

export function useTraffic(journey: Journey | null, initiallyVisible = true) {
  const [status, setStatus] = useState<TrafficStatus | null>(null);
  const [report, setReport] = useState<TrafficReport | null>(null);
  const [visible, setVisible] = useState(initiallyVisible);
  const [error, setError] = useState(false);
  const [busy, setBusy] = useState(false);
  const [epoch, setEpoch] = useState(() => Math.floor(Date.now() / 60_000));
  const latestJourney = useRef(journey);
  latestJourney.current = journey;
  const request = useRef<AbortController | null>(null);
  const generation = useRef(0);
  const refresh = useCallback(async () => {
    request.current?.abort();
    const controller = new AbortController();
    request.current = controller;
    const version = generation.current;
    setBusy(true);
    try {
      const config = await fetchTrafficStatus(controller.signal);
      if (controller.signal.aborted || version !== generation.current) return;
      setStatus(config);
      setError(false);
      setEpoch(Math.floor(Date.now() / 60_000));
      const current = latestJourney.current;
      if (config.configured && current) {
        if (
          current.traffic &&
          current.traffic.status !== "not_configured" &&
          Date.now() - Date.parse(current.traffic.fetched_at) < 55_000
        ) {
          setReport(current.traffic);
          return;
        }
        const source = current.traffic?.samples.length
          ? current.traffic.samples
          : current.weather;
        const count = Math.min(6, source.length);
        const points: TrafficInput[] = Array.from({ length: count }, (_, i) => {
          const point =
            source[
              Math.round((i * (source.length - 1)) / Math.max(1, count - 1))
            ];
          return {
            position: { lat: point.position.lat, lon: point.position.lon },
            distance_m: point.distance_m,
          };
        });
        if (points.length) {
          const result = await fetchRouteTraffic(points, controller.signal);
          if (!controller.signal.aborted && version === generation.current) {
            setReport(result);
            setError(result.status === "unavailable");
          }
        }
      }
    } catch {
      if (!controller.signal.aborted && version === generation.current)
        setError(true);
    } finally {
      if (!controller.signal.aborted && version === generation.current)
        setBusy(false);
    }
  }, []);
  useEffect(() => {
    generation.current++;
    request.current?.abort();
    setReport(journey?.traffic ?? null);
    setBusy(false);
    if (journey) void refresh();
  }, [journey, refresh]);
  useEffect(() => {
    void refresh();
    const interval = setInterval(() => {
      if (document.visibilityState === "visible" && navigator.onLine)
        void refresh();
    }, 60_000);
    return () => {
      request.current?.abort();
      clearInterval(interval);
    };
  }, [refresh]);
  // Reuse the traffic result already fetched in parallel by the route endpoint.
  // Do not repeat those paid requests just because the GPS position changed.
  useEffect(() => {
    if (journey?.traffic) setReport(journey.traffic);
  }, [journey]);
  return {
    status,
    report,
    visible,
    setVisible,
    error,
    setError,
    busy,
    refresh,
    epoch,
  };
}
