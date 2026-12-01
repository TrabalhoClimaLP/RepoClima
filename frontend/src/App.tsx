import { useCallback, useEffect, useRef, useState } from "react";
import {
  ArrowDown,
  ArrowRight,
  ArrowUp,
  ArrowUpLeft,
  ArrowUpRight,
  Bell,
  Binoculars,
  Bookmark,
  CalendarClock,
  Check,
  TriangleAlert,
  ChevronRight,
  Clock3,
  CloudRain,
  CarFront,
  Compass,
  Crosshair,
  Eye,
  History,
  Layers,
  LocateFixed,
  Menu,
  MapPin,
  Navigation2,
  Radar as RadarIcon,
  RefreshCw,
  Route,
  Search,
  Signal,
  Volume2,
  VolumeX,
  WifiOff,
  X,
} from "lucide-react";
import type { GPSPosition, Journey, Place, Radar, Screen } from "./types";
import { fetchRadar, fetchWeather, planJourney } from "./lib/api";
import {
  bearing,
  distance,
  formatDistance,
  formatDuration,
  formatTime,
  getPosition,
  gpsError,
  indexRoute,
  instruction,
  nextManeuver,
  routeProgress,
  weatherAhead,
} from "./lib/navigation";
import {
  DEFAULT_FILTERS,
  readAppState,
  readPlaces,
  samePlace,
  writeAppState,
  writePlaces,
} from "./lib/storage";
import type { MapView } from "./lib/storage";
import { NavigationMap } from "./components/NavigationMap";
import type { MapHandle } from "./components/NavigationMap";
import { DestinationSearch } from "./components/DestinationSearch";
import { Modal } from "./components/Modal";
import { WeatherIcon } from "./components/WeatherIcon";
import type { WeatherData } from "./types";
import { accessToRoad } from "./lib/mapPresentation";
import { SheetHandle } from "./components/SheetHandle";
import { AppMenu } from "./components/AppMenu";

import { useRouteWeather } from "./lib/useRouteWeather";
import { hazard, radarFrameIsLive, rainState } from "./lib/rain";
import { useTraffic } from "./lib/useTraffic";
import {
  routeTrafficDelay,
  trafficAhead,
  trafficSummary,
} from "./lib/traffic";
import { TrafficPanel } from "./components/TrafficPanel";
import { DemoPanel } from "./components/DemoPanel";
import { demoActive, demoEnabled, useDemoOptions } from "./lib/demo";
import { MapLegend } from "./components/MapLegend";
import { useAppointments } from "./lib/useAppointments";
import { AppointmentsModal } from "./components/AppointmentsModal";
import {
  AppointmentAlertOverlay,
  type SnoozeMinutes,
} from "./components/AppointmentAlertOverlay";

function toGPS(value: GeolocationPosition): GPSPosition {
  return {
    lat: value.coords.latitude,
    lon: value.coords.longitude,
    accuracy: value.coords.accuracy,
    heading: value.coords.heading,
    speed: value.coords.speed,
    timestamp: value.timestamp,
  };
}

export default function App() {
  const [initialState] = useState(readAppState);
  const [screen, setScreen] = useState<Screen>("home");
  const [position, setPosition] = useState<GPSPosition | null>(null);
  const [destination, setDestination] = useState<Place | null>(null);
  const [journey, setJourney] = useState<Journey | null>(null);
  const traffic = useTraffic(journey, initialState.filters.trafficVisible);
  const routeWeather = useRouteWeather(journey);
  const [trafficOpen, setTrafficOpen] = useState(false);
  const [currentWeather, setCurrentWeather] = useState<WeatherData | null>(
    null,
  );
  const [weatherError, setWeatherError] = useState(false);
  const [weatherBusy, setWeatherBusy] = useState(false);
  const [weatherCheckedAt, setWeatherCheckedAt] = useState<number | null>(null);
  const [searchOpen, setSearchOpen] = useState(false);
  const [searchLocating, setSearchLocating] = useState(false);
  const [menuOpen, setMenuOpen] = useState(false);
  const [sheetCollapsed, setSheetCollapsed] = useState(false);
  const [library, setLibrary] = useState<"saved" | "recent" | null>(null);
  const [saved, setSaved] = useState(initialState.saved);
  const [recent, setRecent] = useState(initialState.recent);
  const [aboutOpen, setAboutOpen] = useState(false);
  const [demoOpen, setDemoOpen] = useState(false);
  useDemoOptions(); // re-renders the badge when a simulation changes
  const simulated = demoActive();
  const [radarOpen, setRadarOpen] = useState(false);
  const [legendOpen, setLegendOpen] = useState(false);
  const [radar, setRadar] = useState<Radar | null>(null);
  const [radarIndex, setRadarIndex] = useState(-1);
  // "Evitar chuva" always starts off; it is a choice for one trip, not a setting.
  const [avoidRain, setAvoidRain] = useState(false);
  const [radarVisible, setRadarVisible] = useState(
    initialState.filters.radarVisible,
  );
  const radarBeforeDriving = useRef(initialState.filters.radarVisible);
  const [mapView, setMapView] = useState<MapView>(initialState.map);
  const [viewCenter, setViewCenter] = useState(initialState.map);
  const [radarOpacity, setRadarOpacity] = useState(
    initialState.filters.radarOpacity,
  );
  const [radarError, setRadarError] = useState(false);
  const [radarBusy, setRadarBusy] = useState(false);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  // A toast is a confirmation (green) unless marked as a warning (yellow).
  const [toastState, setToastState] = useState({ text: "", warning: false });
  const toast = toastState.text;
  const setToast = (text: string, warning = false) =>
    setToastState({ text, warning });
  const [online, setOnline] = useState(navigator.onLine);
  const [picking, setPicking] = useState(false);
  // Search results the user chose to see as pins on the map.
  const [mapResults, setMapResults] = useState<{
    places: Place[];
    query: string;
  } | null>(null);
  const [progressM, setProgressM] = useState(0);
  const [gpsProblem, setGPSProblem] = useState("");
  const [trackingEpoch, setTrackingEpoch] = useState(0);
  const [rerouting, setRerouting] = useState(false);
  const [voice, setVoice] = useState(false);
  const [mapReady, setMapReady] = useState(false);
  const [appointmentsOpen, setAppointmentsOpen] = useState(false);
  const [dismissedNotifIds, setDismissedNotifIds] = useState<string[]>([]);
  const appointmentsState = useAppointments((alert) => {
    // Caso o usuário já tenha dispensado este alerta antes, permite reexibir se voltar a disparar
    setDismissedNotifIds((prev) => prev.filter((id) => id !== alert.id));
  });

  const activeAlertNotification =
    appointmentsState.notifications.find(
      (n) =>
        !dismissedNotifIds.includes(n.id) &&
        appointmentsState.appointments.some((a) => a.id === n.appointment_id),
    ) ?? null;

  const activeAlertAppointment = activeAlertNotification
    ? appointmentsState.appointments.find(
        (a) => a.id === activeAlertNotification.appointment_id,
      )
    : undefined;

  const map = useRef<MapHandle>(null);
  const app = useRef<HTMLDivElement>(null);
  const sheet = useRef<HTMLElement>(null);
  const planController = useRef<AbortController | null>(null);
  const rerouteController = useRef<AbortController | null>(null);
  const spoken = useRef("");
  const state = useRef({
    screen,
    journey,
    destination,
    progressM,
    voice,
    avoidRain,
  });
  state.current = {
    screen,
    journey,
    destination,
    progressM,
    voice,
    avoidRain,
  };
  const frame =
    radar?.radar.past[
      radarIndex < 0 ? radar.radar.past.length - 1 : radarIndex
    ] ?? null;
  const driving = screen === "driving";
  useEffect(() => {
    writeAppState({
      version: 1,
      saved,
      recent,
      map: mapView,
      filters: {
        radarVisible:
          screen === "driving" || screen === "arrived"
            ? radarBeforeDriving.current
            : radarVisible,
        radarOpacity,
        trafficVisible: traffic.visible,
        avoidRain,
      },
    });
  }, [
    saved,
    recent,
    mapView,
    radarVisible,
    radarOpacity,
    traffic.visible,
    avoidRain,
    screen,
  ]);
  useEffect(() => setSheetCollapsed(false), [screen, destination]);
  useEffect(() => {
    if (
      driving ||
      picking ||
      searchOpen ||
      menuOpen ||
      radarOpen ||
      trafficOpen
    ) {
      setLegendOpen(false);
    }
  }, [driving, picking, searchOpen, menuOpen, radarOpen, trafficOpen]);
  useEffect(() => {
    setSearchLocating(searchOpen);
    if (!searchOpen) return;
    let active = true;
    // Bias suggestions automatically; routing still requests its own precise fix.
    void getPosition({
      enableHighAccuracy: true,
      maximumAge: 15_000,
      timeout: 10_000,
    })
      .then((value) => {
        if (active) setPosition(toGPS(value));
      })
      .catch(() => {
        /* Searching remains available around the visible map. */
      })
      .finally(() => {
        if (active) setSearchLocating(false);
      });
    return () => {
      active = false;
    };
  }, [searchOpen]);
  const totalM = journey ? (indexRoute(journey.route).at(-1) ?? 0) : 0;
  const ratio = Math.min(1, progressM / (totalM || 1));
  // OSRM gives a free-flow duration; TomTom's measured slowdowns are added.
  const routeDelay = routeTrafficDelay(
    traffic.report,
    journey?.route.geometry.coordinates,
  );
  const tripS = (journey?.route.duration_s ?? 0) + routeDelay.delayS;
  const remainingS =
    (journey?.route.duration_s ?? 0) * (1 - ratio) +
    routeTrafficDelay(
      traffic.report,
      journey?.route.geometry.coordinates,
      progressM,
    ).delayS;
  const remainingM = (journey?.route.distance_m ?? 0) * (1 - ratio);
  const congestion = trafficAhead(traffic.report, progressM);
  const roadAccess = accessToRoad(journey, position);
  const next = journey ? nextManeuver(journey.route, progressM, totalM) : null;
  const ahead = journey
    ? weatherAhead(
        { ...journey, weather: routeWeather.points },
        (progressM * journey.route.distance_m) / (totalM || 1),
      )
    : undefined;
  const routeIsSaved = destination
    ? saved.some((p) => samePlace(p, destination))
    : false;
  const aheadHazard = hazard(ahead?.weather);
  const wetSamples = routeWeather.points.filter(
    (s) => rainState(s.weather) === "rain",
  );
  const weatherUnknown = routeWeather.points.some(
    (s) => rainState(s.weather) === "unknown",
  );
  const radarLive = radarFrameIsLive(radar, radarIndex);

  useEffect(() => {
    const update = () => setOnline(navigator.onLine);
    window.addEventListener("online", update);
    window.addEventListener("offline", update);
    return () => {
      window.removeEventListener("online", update);
      window.removeEventListener("offline", update);
    };
  }, []);
  useEffect(() => {
    if (!toast) return;
    const timeout = setTimeout(() => setToast(""), 4500);
    return () => clearTimeout(timeout);
  }, [toast]);
  useEffect(
    () => () => {
      planController.current?.abort();
      rerouteController.current?.abort();
      window.speechSynthesis?.cancel();
    },
    [],
  );
  useEffect(() => {
    if (!sheet.current) return;
    const observer = new ResizeObserver((entries) =>
      app.current?.style.setProperty(
        "--sheet-height",
        `${entries[0].target.getBoundingClientRect().height}px`,
      ),
    );
    observer.observe(sheet.current);
    return () => observer.disconnect();
  }, [screen, journey]);

  const refreshRadar = useCallback(async (signal?: AbortSignal) => {
    setRadarBusy(true);
    try {
      const data = await fetchRadar(signal);
      if (!signal?.aborted) {
        setRadar(data);
        setRadarIndex(-1);
        setRadarError(false);
      }
    } catch {
      if (!signal?.aborted) setRadarError(true);
    } finally {
      if (!signal?.aborted) setRadarBusy(false);
    }
  }, []);
  useEffect(() => {
    const controller = new AbortController();
    void refreshRadar(controller.signal);
    const interval = setInterval(() => {
      if (document.visibilityState === "visible" && navigator.onLine)
        void refreshRadar(controller.signal);
    }, 180_000);
    return () => {
      controller.abort();
      clearInterval(interval);
    };
  }, [refreshRadar]);
  const refreshWeather = useCallback(
    async (point = viewCenter, signal?: AbortSignal) => {
      setWeatherBusy(true);
      try {
        const value = await fetchWeather(point, signal);
        if (!signal?.aborted) {
          setCurrentWeather(value);
          setWeatherCheckedAt(Date.now());
          setWeatherError(false);
        }
      } catch {
        if (!signal?.aborted) setWeatherError(true);
      } finally {
        if (!signal?.aborted) setWeatherBusy(false);
      }
    },
    [viewCenter],
  );
  useEffect(() => {
    const controller = new AbortController();
    const debounce = setTimeout(
      () => void refreshWeather(viewCenter, controller.signal),
      500,
    );
    return () => {
      clearTimeout(debounce);
      controller.abort();
    };
  }, [viewCenter, refreshWeather]);

  const locate = async () => {
    setError("");
    setBusy("Encontrando sua localização…");
    try {
      const p = toGPS(await getPosition());
      setPosition(p);
      setGPSProblem("");
      setTimeout(() => map.current?.recenter(), 50);
      return p;
    } catch (e) {
      setError(gpsError(e as GeolocationPositionError));
      return null;
    } finally {
      setBusy("");
    }
  };
  const chooseDestination = async (place: Place) => {
    setSearchOpen(false);
    setMapResults(null);
    setLibrary(null);
    setPicking(false);
    setDestination(place);
    setError("");
    setJourney(null);
    setScreen("home");
    setProgressM(0);
    setGPSProblem("");
    planController.current?.abort();
    const request = new AbortController();
    planController.current = request;
    setBusy("Encontrando seu GPS…");
    try {
      const p = toGPS(await getPosition());
      if (request.signal.aborted) return;
      if (p.accuracy > 150)
        throw new Error(
          "O GPS está pouco preciso. Vá para uma área aberta e tente novamente.",
        );
      setPosition(p);
      setBusy(
        avoidRain
          ? "Buscando rota sem chuva e checando vias…"
          : "Traçando sua rota e consultando o clima…",
      );
      const result = await planJourney(
        p,
        place.position,
        request.signal,
        avoidRain,
      );
      if (request.signal.aborted) return;
      setJourney(result);
      setProgressM(0);
      setScreen("preview");
      const items = [
        place,
        ...readPlaces("recent").filter((p) => !samePlace(p, place)),
      ].slice(0, 20);
      setRecent(items);
      writePlaces("recent", items);
    } catch (e) {
      if (!request.signal.aborted)
        setError(gpsError(e as GeolocationPositionError));
    } finally {
      if (!request.signal.aborted) setBusy("");
    }
  };
  const startNavigation = async () => {
    if (!journey || !destination) return;
    setError("");
    setBusy("Conectando à navegação…");
    const request = new AbortController();
    planController.current?.abort();
    planController.current = request;
    try {
      const p = toGPS(await getPosition());
      if (request.signal.aborted) return;
      if (p.accuracy > 100)
        throw new Error(
          "O GPS está pouco preciso. Vá para uma área aberta e tente iniciar novamente.",
        );
      setPosition(p);
      setGPSProblem("");
      if (
        distance(
          p,
          journey.route.origin_access?.requested ?? {
            lat: journey.route.geometry.coordinates[0][1],
            lon: journey.route.geometry.coordinates[0][0],
          },
        ) > 100
      ) {
        const result = await planJourney(
          p,
          destination.position,
          request.signal,
          avoidRain,
        );
        if (request.signal.aborted) return;
        setJourney(result);
      }
      setProgressM(0);
      spoken.current = "";
      radarBeforeDriving.current = radarVisible;
      setRadarVisible(false);
      setScreen("driving");
    } catch (e) {
      if (!request.signal.aborted)
        setError(gpsError(e as GeolocationPositionError));
    } finally {
      if (!request.signal.aborted) setBusy("");
    }
  };
  const stopNavigation = () => {
    setRadarVisible(radarBeforeDriving.current);
    rerouteController.current?.abort();
    planController.current?.abort();
    setBusy("");
    setRerouting(false);
    setScreen("preview");
    setGPSProblem("");
    setProgressM(0);
    window.speechSynthesis?.cancel();
  };
  const closeJourney = () => {
    if (screen === "driving" || screen === "arrived")
      setRadarVisible(radarBeforeDriving.current);
    planController.current?.abort();
    rerouteController.current?.abort();
    setBusy("");
    setError("");
    setGPSProblem("");
    setScreen("home");
    setJourney(null);
    setDestination(null);
    setProgressM(0);
    window.speechSynthesis?.cancel();
  };
  const saveDestination = () => {
    if (!destination) return;
    const values = routeIsSaved
      ? saved.filter((p) => !samePlace(p, destination))
      : [destination, ...saved];
    setSaved(values);
    writePlaces("saved", values);
    setToast(
      routeIsSaved
        ? "Destino removido dos salvos."
        : "Destino salvo para o próximo caminho.",
    );
  };
  const clearHistory = () => {
    setRecent([]);
    writePlaces("recent", []);
    setToast("Histórico de destinos limpo.");
  };
  const resetFilters = () => {
    radarBeforeDriving.current = DEFAULT_FILTERS.radarVisible;
    setRadarVisible(
      screen === "driving" || screen === "arrived"
        ? false
        : DEFAULT_FILTERS.radarVisible,
    );
    setRadarOpacity(DEFAULT_FILTERS.radarOpacity);
    setRadarIndex(-1);
    traffic.setVisible(DEFAULT_FILTERS.trafficVisible);
    setAvoidRain(DEFAULT_FILTERS.avoidRain);
    setToast("Filtros de chuva e trânsito restaurados.");
  };
  const toggleAvoidRain = async () => {
    const next = !avoidRain;
    setAvoidRain(next);
    if (screen !== "preview" || !destination || !journey) return;
    const originPoint =
      position ??
      journey.route.origin_access?.requested ?? {
        lat: journey.route.geometry.coordinates[0][1],
        lon: journey.route.geometry.coordinates[0][0],
      };
    setError("");
    planController.current?.abort();
    const request = new AbortController();
    planController.current = request;
    setBusy(
      next
        ? "Buscando rota alternativa sem chuva…"
        : "Recalculando rota mais rápida…",
    );
    try {
      const result = await planJourney(
        originPoint,
        destination.position,
        request.signal,
        next,
      );
      if (request.signal.aborted) return;
      setJourney(result);
      setProgressM(0);
      if (next) {
        setToast(
          result.route_selection?.avoided_rain
            ? "Rota alternativa aplicada para evitar chuva."
            : result.route_selection?.rain_points === 0
              ? "Rota livre de chuva selecionada."
              : "Sem alternativa seca disponível; mantendo menor exposição à chuva.",
          !result.route_selection?.avoided_rain &&
            (result.route_selection?.rain_points ?? 0) > 0,
        );
      }
    } catch (e) {
      if (!request.signal.aborted) {
        setAvoidRain(!next);
        setError((e as Error).message);
      }
    } finally {
      if (!request.signal.aborted) setBusy("");
    }
  };

  // Real GPS only: no timer, demo marker or simulated movement advances a route.
  useEffect(() => {
    if (screen !== "driving") return;
    let active = true,
      previous: GPSPosition | null = null,
      previousProgress: number | undefined;
    let joinedRoad = false;
    let offRoute = 0,
      lastReroute = 0,
      calculating = false;
    let lastFix = Date.now();
    const stale = setInterval(() => {
      if (Date.now() - lastFix > 20_000)
        setGPSProblem("Sinal de GPS perdido. Reconecte para continuar.");
    }, 5000);
    const watch = navigator.geolocation.watchPosition(
      async (value) => {
        if (!active) return;
        lastFix = Date.now();
        const p = toGPS(value);
        if (previous && p.timestamp <= previous.timestamp) return;
        if (p.heading === null && previous && distance(previous, p) > 3)
          p.heading = bearing(previous, p);
        previous = p;
        setPosition(p);
        if (p.accuracy > 60) {
          setGPSProblem("GPS pouco preciso. Aguardando um sinal melhor.");
          return;
        }
        setGPSProblem("");
        const { journey: current, destination: end } = state.current;
        if (!current || !end) return;
        const index = indexRoute(current.route);
        let progress = routeProgress(p, current.route, index, previousProgress);
        if (progress.distanceM > 150 && previousProgress !== undefined)
          progress = routeProgress(p, current.route, index);
        if (progress.distanceM < Math.max(35, p.accuracy)) joinedRoad = true;
        if (!joinedRoad && accessToRoad(current, p)) {
          setProgressM(0);
          offRoute = 0;
          return;
        }
        previousProgress = progress.alongM;
        setProgressM(progress.alongM);
        const total = index.at(-1) ?? 0;
        const roadEnd = current.route.geometry.coordinates.at(-1)!;
        if (
          distance(p, { lat: roadEnd[1], lon: roadEnd[0] }) < 35 &&
          total - progress.alongM < 100
        ) {
          setScreen("arrived");
          setToast("Você chegou. Bom ter ido com você!");
          return;
        }
        if (progress.distanceM > Math.max(65, p.accuracy * 2)) offRoute++;
        else offRoute = 0;
        if (
          offRoute >= 2 &&
          Date.now() - lastReroute > 30_000 &&
          !calculating
        ) {
          calculating = true;
          lastReroute = Date.now();
          setRerouting(true);
          const controller = new AbortController();
          rerouteController.current = controller;
          try {
            const result = await planJourney(
              p,
              end.position,
              controller.signal,
              state.current.avoidRain,
            );
            if (active && !controller.signal.aborted) {
              setJourney(result);
              setProgressM(0);
              previousProgress = undefined;
              offRoute = 0;
              spoken.current = "";
            }
          } catch (e) {
            if (active && !controller.signal.aborted)
              setToast((e as Error).message);
          } finally {
            calculating = false;
            if (active) setRerouting(false);
          }
        }
      },
      (e) => {
        if (active) setGPSProblem(gpsError(e));
      },
      { enableHighAccuracy: true, maximumAge: 0, timeout: 15_000 },
    );
    // A wake lock is best effort; GPS tracking still requires the app in foreground.
    let wakeLock: WakeLockSentinel | undefined;
    const acquireWakeLock = async () => {
      try {
        if ("wakeLock" in navigator)
          wakeLock = await navigator.wakeLock.request("screen");
        if (!active) void wakeLock?.release();
      } catch {
        /* Unsupported or denied. */
      }
    };
    const onVisible = () => {
      if (document.visibilityState === "visible") void acquireWakeLock();
    };
    void acquireWakeLock();
    document.addEventListener("visibilitychange", onVisible);
    return () => {
      active = false;
      navigator.geolocation.clearWatch(watch);
      clearInterval(stale);
      rerouteController.current?.abort();
      void wakeLock?.release();
      document.removeEventListener("visibilitychange", onVisible);
    };
  }, [screen, trackingEpoch]);
  useEffect(() => {
    if (
      !driving ||
      !voice ||
      !next?.step ||
      roadAccess ||
      !("speechSynthesis" in window) ||
      gpsProblem ||
      rerouting
    )
      return;
    const step = next.step;
    const key = `${step.along_m}-${next.distanceM < 70 ? "now" : "ahead"}`;
    if (key === spoken.current || next.distanceM > 650) return;
    spoken.current = key;
    const text = `${next.distanceM > 70 ? `Em ${formatDistance(next.distanceM)}, ` : ""}${instruction(step)}${step.road ? `, ${step.road}` : ""}`;
    window.speechSynthesis.cancel();
    const speech = new SpeechSynthesisUtterance(text);
    speech.lang = "pt-BR";
    window.speechSynthesis.speak(speech);
  }, [driving, voice, next, gpsProblem, rerouting, roadAccess]);

  const turnIcon = next?.step?.modifier.includes("left") ? (
    <ArrowUpLeft size={38} />
  ) : next?.step?.modifier.includes("right") ? (
    <ArrowUpRight size={38} />
  ) : next?.step?.modifier === "uturn" ? (
    <ArrowDown size={38} />
  ) : (
    <ArrowUp size={38} />
  );
  // Chuva conhecida aparece mesmo com pontos sem dados; "sem chuva" exige
  // que todos os pontos sejam conhecidos.
  const weatherHeading = wetSamples.length
    ? weatherUnknown
      ? "Chuva em trechos · alguns pontos sem dados"
      : "Chuva em trechos do caminho"
    : weatherUnknown
      ? "Clima parcialmente disponível"
      : "Sem chuva nos pontos consultados";

  return (
    <div className="workspace">
      <div
        ref={app}
        className={`app ${driving ? "is-driving" : ""} ${screen === "preview" ? "is-preview" : ""} ${sheetCollapsed ? "is-sheet-collapsed" : ""} ${picking ? "is-picking" : ""}`}
      >
        <NavigationMap
          ref={map}
          position={position}
          journey={journey}
          weatherPoints={routeWeather.points}
          initialView={initialState.map}
          onViewChange={(center) => {
            setMapView(center);
            setViewCenter((previous) =>
              distance(previous, center) > 400 ? center : previous,
            );
          }}
          destination={destination}
          screen={screen}
          radarHost={radar?.host ?? ""}
          radarFrame={frame}
          radarVisible={radarVisible}
          radarLive={radarLive}
          radarOpacity={radarOpacity}
          trafficConfigured={traffic.status?.configured ?? false}
          trafficVisible={traffic.visible}
          trafficEpoch={traffic.epoch}
          trafficReport={traffic.report}
          onTrafficError={() => traffic.setError(true)}
          picking={picking}
          onChoosePoint={(place) => void chooseDestination(place)}
          placeResults={picking ? [] : (mapResults?.places ?? [])}
          onMapReady={() => setMapReady(true)}
          onError={setError}
          onRadarError={() => setRadarError(true)}
        />
        <div className="map-vignette" />
        <header className="topbar" hidden={driving}>
          <button
            className="wordmark"
            onClick={() => setAboutOpen(true)}
            aria-label="Sobre o Paondi?"
          >
            <span className="brand-mark small">
              <Binoculars size={18} strokeWidth={2.2} />
            </span>
            <b>Paondi?</b>
          </button>
          <div style={{ display: "flex", gap: 8 }}>
            <button
              className="avatar-button"
              onClick={() => setAppointmentsOpen(true)}
              aria-label="Compromissos e alertas"
            >
              {appointmentsState.notifications.length > 0 ? (
                <Bell size={20} color="var(--blue)" />
              ) : (
                <CalendarClock size={20} />
              )}
            </button>
            <button
              className="avatar-button"
              onClick={() => setMenuOpen(true)}
              aria-label="Abrir menu"
              aria-expanded={menuOpen}
            >
              <Menu size={22} />
            </button>
          </div>
        </header>
        {!online && (
          <div className="offline-banner" role="status">
            <WifiOff size={15} /> Sem conexão. Radar e rota podem estar
            desatualizados.
          </div>
        )}
        {!driving && !picking && (
          <div className="top-weather">
            <span className="weather-icon">
              <WeatherIcon
                code={currentWeather?.code}
                raining={rainState(currentWeather) === "rain"}
                isDay={currentWeather?.is_day}
                size={28}
              />
            </span>
            <div>
              <strong>
                {currentWeather
                  ? `${Math.round(currentWeather.temperature_c)}°`
                  : weatherError
                    ? "Clima indisponível"
                    : "Consultando…"}
              </strong>
              <small>
                {currentWeather
                  ? `${currentWeather.condition} · consultado ${formatTime(weatherCheckedAt ?? currentWeather.at)}`
                  : "Condições atuais"}
              </small>
            </div>
            <button
              className="icon-button"
              onClick={() => void refreshWeather()}
              disabled={weatherBusy}
              aria-label="Atualizar clima"
            >
              <RefreshCw size={16} className={weatherBusy ? "spinning" : ""} />
            </button>
          </div>
        )}
        {driving && (
          <div className="turn-card" aria-live="polite">
            <div className="turn-arrow">{turnIcon}</div>
            <div>
              <strong>
                {rerouting
                  ? "Recalculando…"
                  : gpsProblem
                    ? "Confira o GPS"
                    : formatDistance(
                        roadAccess?.remaining_m ?? next?.distanceM ?? 0,
                      )}
              </strong>
              <h2>
                {rerouting
                  ? "Encontrando um novo caminho"
                  : gpsProblem
                    ? "Navegação aguardando sinal"
                    : roadAccess
                      ? "Siga até a via mais próxima"
                      : instruction(next?.step)}
              </h2>
              <p>{roadAccess?.name || next?.step?.road || destination?.name}</p>
            </div>
            <button
              className="icon-button"
              onClick={() => {
                setVoice((v) => !v);
                if (voice) window.speechSynthesis?.cancel();
              }}
              aria-label={
                voice
                  ? "Desativar instruções por voz"
                  : "Ativar instruções por voz"
              }
            >
              {voice ? <Volume2 size={20} /> : <VolumeX size={20} />}
            </button>
          </div>
        )}
        <div className="map-actions">
          <button
            className={`map-action ${traffic.status?.configured && traffic.visible ? "selected" : ""}`}
            onClick={() => setTrafficOpen(true)}
            aria-label="Trânsito ao vivo"
          >
            <CarFront size={21} />
          </button>
          <button
            className={`map-action ${radarVisible ? "selected" : ""}`}
            onClick={() => setRadarOpen(true)}
            aria-label="Configurar radar de chuva"
          >
            <Layers size={21} />
          </button>
          <button
            className="map-action"
            onClick={() => (position ? map.current?.recenter() : void locate())}
            aria-label="Minha localização"
          >
            <Crosshair size={23} />
          </button>
          {journey && (
            <button
              className="map-action"
              onClick={() => map.current?.overview()}
              aria-label="Ver rota inteira"
            >
              <Route size={21} />
            </button>
          )}
        </div>
        {!picking && (
          <MapLegend
            open={legendOpen}
            onToggleOpen={() => setLegendOpen((open) => !open)}
            radarFrame={frame}
            radarVisible={radarVisible}
            radarLive={radarLive}
            radarError={radarError}
            onToggleRadar={(visible) => {
              radarBeforeDriving.current = visible;
              setRadarVisible(visible);
            }}
            onOpenRadar={() => setRadarOpen(true)}
            trafficConfigured={traffic.status?.configured ?? false}
            trafficVisible={traffic.visible}
            trafficError={traffic.error}
            onToggleTraffic={traffic.setVisible}
            onOpenTraffic={() => setTrafficOpen(true)}
            hasRoute={!!journey}
          />
        )}
        {!driving && !legendOpen && (
          <div className="location-caption">
            <LocateFixed size={12} />
            {position
              ? "Sua posição pelo GPS"
              : "Explore o mapa · GPS desativado"}
          </div>
        )}
        {mapResults && screen === "home" && !picking && (
          <div className="map-results-panel" role="status">
            <div className="map-results-copy">
              <strong>
                {mapResults.places.length === 1
                  ? `Exibindo 1 resultado para “${mapResults.query}”.`
                  : `Exibindo ${mapResults.places.length} resultados para “${mapResults.query}”.`}
              </strong>
              <span>Toque em um pino para traçar sua rota.</span>
            </div>
            <button
              type="button"
              className="map-results-clear"
              onClick={() => setMapResults(null)}
            >
              Limpar resultados da tela
            </button>
          </div>
        )}
        {picking && (
          <div className="pick-banner">
            <MapPin size={19} />
            <span>Toque no mapa para escolher o destino</span>
            <button
              className="icon-button"
              onClick={() => setPicking(false)}
              aria-label="Cancelar escolha no mapa"
            >
              <X size={19} />
            </button>
          </div>
        )}
        {error && (
          <div className="error-banner" role="alert">
            <span>{error}</span>
            <button
              className="icon-button"
              onClick={() => setError("")}
              aria-label="Fechar erro"
            >
              <X size={18} />
            </button>
            {destination && !journey && (
              <button
                className="text-button"
                onClick={() => void chooseDestination(destination)}
              >
                Tentar novamente <RefreshCw size={15} />
              </button>
            )}
          </div>
        )}
        {gpsProblem && driving && (
          <button
            className="gps-warning"
            onClick={() => {
              setTrackingEpoch((n) => n + 1);
              setGPSProblem("Reconectando ao GPS…");
            }}
          >
            <Signal size={18} />
            <span>
              {gpsProblem}
              <strong>Toque para reconectar</strong>
            </span>
            <RefreshCw size={17} />
          </button>
        )}
        {screen === "home" && (
          <section
            ref={sheet}
            className={`bottom-sheet home-sheet ${sheetCollapsed ? "is-collapsed" : ""}`}
          >
            <SheetHandle
              collapsed={sheetCollapsed}
              onChange={setSheetCollapsed}
              controls="home-sheet-details"
              label="painel inicial"
            />
            <button
              className="destination-button"
              onClick={() => setSearchOpen(true)}
            >
              <Search size={22} />
              <span>Para onde vamos?</span>
              <span className="search-key">
                <ArrowRight size={20} />
              </span>
            </button>
            <div id="home-sheet-details" hidden={sheetCollapsed}>
              <div className="quick-actions">
                <button onClick={() => setLibrary("saved")}>
                  <Bookmark size={18} />
                  <span>Meus lugares</span>
                </button>
                <button onClick={() => setLibrary("recent")}>
                  <History size={18} />
                  <span>Recentes</span>
                </button>
                <button onClick={() => void locate()}>
                  <LocateFixed size={18} />
                  <span>{position ? "GPS conectado" : "Ativar GPS"}</span>
                </button>
              </div>
              <button
                type="button"
                className={`home-avoid-rain ${avoidRain ? "active" : ""}`}
                aria-pressed={avoidRain}
                onClick={() => setAvoidRain((v) => !v)}
              >
                <CloudRain size={15} />
                <span>Evitar chuva ao traçar rotas</span>
                <span className="toggle-pill" aria-hidden="true" />
              </button>
            </div>
          </section>
        )}
        {screen === "preview" && journey && destination && (
          <section
            ref={sheet}
            className={`bottom-sheet route-sheet ${sheetCollapsed ? "is-collapsed" : ""}`}
          >
            <SheetHandle
              collapsed={sheetCollapsed}
              onChange={setSheetCollapsed}
              controls="route-sheet-details"
              label="painel do destino"
            />
            <div className="destination-heading">
              <span className="destination-pin">
                <MapPin size={21} />
              </span>
              <div>
                <span className="eyebrow">SEU PRÓXIMO DESTINO</span>
                <h2>{destination.name}</h2>
              </div>
              <button
                className={`icon-button ${routeIsSaved ? "is-saved" : ""}`}
                onClick={saveDestination}
                aria-label={
                  routeIsSaved ? "Remover destino dos salvos" : "Salvar destino"
                }
              >
                <Bookmark
                  size={21}
                  fill={routeIsSaved ? "currentColor" : "none"}
                />
              </button>
              <button
                className="icon-button"
                onClick={closeJourney}
                aria-label="Fechar trajeto"
              >
                <X size={21} />
              </button>
            </div>
            {roadAccess && (
              <p className="road-access-note">
                Início na via mais próxima ·{" "}
                {formatDistance(roadAccess.remaining_m)} da sua posição
              </p>
            )}
            <div className="trip-stats">
              <strong>{formatDuration(tripS)}</strong>
              <span>{formatDistance(journey.route.distance_m)}</span>
              <span>
                Chegada {formatTime(Date.now() + tripS * 1000)}
              </span>
              {routeDelay.delayS >= 60 && (
                <span className="trip-traffic-delay">
                  +{formatDuration(routeDelay.delayS)} de trânsito
                </span>
              )}
            </div>
            {destination.status === "FECHADO" && (
              <div className="route-closure-note" role="status">
                <Clock3 size={16} />
                <span>
                  Este local estará <strong>fechado</strong> no horário previsto
                  de chegada (
                  {formatTime(Date.now() + journey.route.duration_s * 1000)}).
                </span>
              </div>
            )}
            {destination.status === "FECHANDO_EM_BREVE" && (
              <div className="route-closure-note" role="status">
                <Clock3 size={16} />
                <span>
                  Atenção: o estabelecimento fecha pouco depois da sua chegada
                  prevista (
                  {formatTime(Date.now() + journey.route.duration_s * 1000)}).
                </span>
              </div>
            )}
            <div id="route-sheet-details" hidden={sheetCollapsed}>
              <button
                type="button"
                className={`avoid-rain-toggle ${avoidRain ? "active" : ""}`}
                aria-pressed={avoidRain}
                disabled={!!busy}
                onClick={() => void toggleAvoidRain()}
              >
                <CloudRain size={17} />
                <span>
                  <strong>Evitar chuva</strong>
                  <small>
                    {avoidRain
                      ? journey.route_selection?.avoided_rain
                        ? "Rota alternativa aplicada para desviar da chuva"
                        : journey.route_selection &&
                            journey.route_selection.rain_points > 0
                          ? "Menor exposição à chuva disponível"
                          : "Priorizando trajetos sem chuva"
                      : "Buscar rotas alternativas para fugir da chuva"}
                  </small>
                </span>
                <span className="toggle-pill" aria-hidden="true" />
              </button>
              {journey.route_selection?.avoided_closure && (
                <div className="route-closure-note" role="status">
                  <CarFront size={16} />
                  <span>
                    Via fechada detectada na rota principal — desvio aplicado
                    via TomTom.
                  </span>
                </div>
              )}
              {traffic.status?.configured && (
                <button
                  className="route-traffic-note"
                  onClick={() => setTrafficOpen(true)}
                >
                  <CarFront size={17} />
                  <span>
                    {traffic.error
                      ? "Trânsito indisponível"
                      : trafficSummary(traffic.report)}
                  </span>
                  <ChevronRight size={15} />
                </button>
              )}
              <div
                className={`route-weather-note ${wetSamples.length ? "rainy" : ""}`}
              >
                <CloudRain size={18} />
                <span>{weatherHeading}</span>
              </div>
              <div className="weather-timeline">
                {routeWeather.points.map((sample, i) => (
                  <div key={i}>
                    <small>
                      {i === 0
                        ? "Saída"
                        : i === routeWeather.points.length - 1
                          ? "Destino"
                          : formatDistance(sample.distance_m)}
                    </small>
                    <WeatherIcon
                      code={sample.weather?.code}
                      raining={rainState(sample.weather) === "rain"}
                      isDay={sample.weather?.is_day}
                    />
                    <strong>
                      {sample.weather
                        ? `${Math.round(sample.weather.temperature_c)}°`
                        : "—"}
                    </strong>
                    <span>
                      {sample.weather
                        ? `${sample.weather.precipitation_mm.toLocaleString("pt-BR")} mm`
                        : "Sem dados"}
                    </span>
                    <span className="sample-visibility">
                      <Eye size={11} />{" "}
                      {sample.weather?.visibility_m != null
                        ? formatDistance(sample.weather.visibility_m)
                        : "—"}
                    </span>
                  </div>
                ))}
              </div>
              <div className="route-weather-update">
                <span>
                  {routeWeather.points.length} pontos ·{" "}
                  {routeWeather.error
                    ? "Atualização parcial"
                    : routeWeather.updatedAt
                      ? `Consultado ${formatTime(routeWeather.updatedAt)}`
                      : "Consultando"}
                </span>
                <button
                  className="icon-button"
                  aria-label="Atualizar clima do trajeto"
                  disabled={routeWeather.busy}
                  onClick={() => void routeWeather.refresh()}
                >
                  <RefreshCw
                    size={14}
                    className={routeWeather.busy ? "spinning" : ""}
                  />
                </button>
              </div>
            </div>
            <button
              className="primary-button"
              onClick={() => void startNavigation()}
              disabled={!!busy || !mapReady}
            >
              <Navigation2 size={20} fill="currentColor" />
              <span>Iniciar trajeto</span>
              <ArrowRight size={20} />
            </button>
            <p className="route-footnote">
              {routeDelay.measured
                ? "Inclui o trânsito nos trechos consultados"
                : "Sem trânsito ao vivo"}{" "}
              · Clima atual, não na chegada
            </p>
          </section>
        )}
        {driving && journey && (
          <section ref={sheet} className="bottom-sheet driving-sheet">
            <div className={`ahead-weather ${ahead ? "has-rain" : ""}`}>
              <WeatherIcon
                code={ahead?.weather?.code ?? currentWeather?.code}
                raining={rainState(ahead?.weather ?? currentWeather) === "rain"}
                size={24}
              />
              <div>
                <strong>
                  {aheadHazard === "low_visibility"
                    ? "Visibilidade reduzida à frente"
                    : aheadHazard === "storm"
                      ? "Tempestade no caminho"
                      : aheadHazard === "rain"
                        ? "Chuva no caminho"
                        : weatherUnknown
                          ? "Clima parcialmente disponível"
                          : "Clima acompanhando seu trajeto"}
                </strong>
                <span>
                  {ahead
                    ? `${formatDistance(Math.max(0, ahead.distance_m - progressM))} à frente${ahead.weather?.raining && ahead.weather.precipitation_mm > 0 ? ` · ${ahead.weather.precipitation_mm.toLocaleString("pt-BR")} mm no intervalo` : ""}`
                    : "Radar no mapa · condições atuais do modelo"}
                </span>
              </div>
              <ChevronRight size={17} />
            </div>
            {traffic.status?.configured && (
              <button
                className={`driving-traffic ${congestion ? "congested" : ""}`}
                onClick={() => setTrafficOpen(true)}
              >
                <CarFront size={18} />
                <span>
                  {traffic.error
                    ? "Trânsito indisponível"
                    : congestion
                      ? `${congestion.flow?.road_closure ? "Via fechada" : "Lentidão próxima"} · ${formatDistance(Math.max(0, congestion.distance_m - progressM))} à frente`
                      : trafficSummary(traffic.report)}
                </span>
                <ChevronRight size={15} />
              </button>
            )}
            <div className="driving-stats">
              <div>
                <strong>{formatDuration(remainingS)}</strong>
                <p>
                  {formatDistance(remainingM)}
                  <span>·</span>Chegada{" "}
                  {formatTime(Date.now() + remainingS * 1000)}
                </p>
              </div>
              <button className="stop-button" onClick={stopNavigation}>
                Encerrar <X size={17} />
              </button>
            </div>
            <div className="progress-track">
              <span style={{ width: `${ratio * 100}%` }} />
            </div>
            <div className="driving-footer">
              <span>
                <span className={`status-dot ${gpsProblem ? "muted" : ""}`} />
                {gpsProblem ? "GPS aguardando sinal" : "GPS ativo"}
              </span>
              <span>
                <MapPin size={13} />
                {destination?.name}
              </span>
            </div>
          </section>
        )}
        {screen === "arrived" && (
          <section ref={sheet} className="bottom-sheet arrived-sheet">
            <span className="arrived-check">
              <Check size={34} />
            </span>
            <span className="eyebrow">MAIS UM CAMINHO COM VOCÊ</span>
            <h2>Você chegou!</h2>
            <p>{destination?.name}</p>
            <button className="primary-button" onClick={closeJourney}>
              Escolher um novo destino <ArrowRight size={20} />
            </button>
          </section>
        )}
        {!driving && (
          <nav className="bottom-nav" aria-label="Menu principal">
            <button
              className={!radarOpen && !library ? "active" : ""}
              onClick={() => {
                setRadarOpen(false);
                setLibrary(null);
              }}
            >
              <Navigation2 size={21} />
              <span>Navegar</span>
            </button>
            <button
              className={radarOpen ? "active" : ""}
              onClick={() => setRadarOpen(true)}
            >
              <RadarIcon size={22} />
              <span>Radar</span>
            </button>
            <button
              className={library === "saved" ? "active" : ""}
              onClick={() => setLibrary("saved")}
            >
              <Bookmark size={21} />
              <span>Salvos</span>
            </button>
          </nav>
        )}
        <div className="provider-credit">
          <a
            href="https://www.rainviewer.com/"
            target="_blank"
            rel="noreferrer"
          >
            RainViewer
          </a>
          <span>·</span>
          <a href="https://open-meteo.com/" target="_blank" rel="noreferrer">
            Open-Meteo
          </a>
          <span>·</span>
          <a href="https://api.met.no/" target="_blank" rel="noreferrer">
            MET Norway
          </a>
          {traffic.status?.configured && (
            <>
              <span>·</span>
              <a
                href="https://www.tomtom.com/"
                target="_blank"
                rel="noreferrer"
              >
                © TomTom
              </a>
            </>
          )}
        </div>
        {busy && (
          <div className="busy-overlay" role="status">
            <div>
              <span className="spinner" />
              <strong>{busy}</strong>
              <button
                className="text-button"
                onClick={() => {
                  planController.current?.abort();
                  setBusy("");
                }}
              >
                Cancelar
              </button>
            </div>
          </div>
        )}
        {toast && (
          <div
            className={`toast ${toastState.warning ? "is-warning" : ""}`}
            role="status"
          >
            {toastState.warning ? (
              <TriangleAlert size={17} />
            ) : (
              <Check size={17} />
            )}
            {toast}
          </div>
        )}
        {menuOpen && (
          <AppMenu
            onClose={() => setMenuOpen(false)}
            onSearch={() => setSearchOpen(true)}
            onSaved={() => setLibrary("saved")}
            onRecent={() => setLibrary("recent")}
            onRadar={() => setRadarOpen(true)}
            onTraffic={() => setTrafficOpen(true)}
            onAbout={() => setAboutOpen(true)}
            onClearHistory={clearHistory}
            onResetFilters={resetFilters}
            onAppointments={() => setAppointmentsOpen(true)}
            onDemo={demoEnabled() ? () => setDemoOpen(true) : undefined}
            alertCount={appointmentsState.notifications.length}
            recentCount={recent.length}
          />
        )}
        {searchOpen && (
          <DestinationSearch
            center={position ?? viewCenter}
            located={!!position}
            locating={searchLocating}
            onChoose={(place) => void chooseDestination(place)}
            onClose={() => setSearchOpen(false)}
            onPickMap={() => {
              setSearchOpen(false);
              setPicking(true);
            }}
            onShowOnMap={(places, query) => {
              setSearchOpen(false);
              setMapResults({ places, query });
            }}
          />
        )}

        {library && (
          <Modal
            title={library === "saved" ? "Meus lugares" : "Destinos recentes"}
            onClose={() => setLibrary(null)}
            full
          >
            <p className="library-subtitle">
              {library === "saved"
                ? "Seus lugares, sempre por perto."
                : "Todo caminho deixa uma lembrança."}
            </p>
            {library === "recent" && recent.length > 0 && (
              <button
                className="text-button clear-history"
                onClick={clearHistory}
              >
                Limpar histórico
              </button>
            )}
            {(library === "saved" ? saved : recent).length ? (
              <div className="place-list">
                {(library === "saved" ? saved : recent).map((place, i) => (
                  <div className="library-row" key={i}>
                    <button
                      className="place-row"
                      onClick={() => void chooseDestination(place)}
                    >
                      <span className="place-icon">
                        {library === "saved" ? (
                          <Bookmark size={20} />
                        ) : (
                          <History size={20} />
                        )}
                      </span>
                      <span>
                        <strong>{place.name}</strong>
                        <small>{place.address}</small>
                      </span>
                      <ChevronRight size={18} />
                    </button>
                    {library === "saved" && (
                      <button
                        className="icon-button"
                        aria-label={`Remover ${place.name} dos salvos`}
                        onClick={() => {
                          const items = saved.filter(
                            (p) => !samePlace(p, place),
                          );
                          setSaved(items);
                          writePlaces("saved", items);
                        }}
                      >
                        <X size={17} />
                      </button>
                    )}
                  </div>
                ))}
              </div>
            ) : (
              <div className="empty-library">
                <Bookmark size={38} strokeWidth={1.2} />
                <h3>
                  {library === "saved"
                    ? "Seus favoritos moram aqui."
                    : "Seu próximo caminho começa agora."}
                </h3>
                <p>
                  {library === "saved"
                    ? "Busque um destino e toque no marcador para salvar antes de iniciar o trajeto."
                    : "Os destinos que você consultar aparecerão aqui."}
                </p>
                <button
                  className="primary-button"
                  onClick={() => {
                    setLibrary(null);
                    setSearchOpen(true);
                  }}
                >
                  Buscar um destino <ArrowRight size={19} />
                </button>
              </div>
            )}
          </Modal>
        )}
        {trafficOpen && (
          <TrafficPanel
            report={traffic.report}
            configured={traffic.status?.configured ?? false}
            visible={traffic.visible}
            error={traffic.error}
            busy={traffic.busy}
            onVisible={traffic.setVisible}
            onRefresh={() => void traffic.refresh()}
            onClose={() => setTrafficOpen(false)}
          />
        )}
        {radarOpen && (
          <Modal title="O tempo no caminho" onClose={() => setRadarOpen(false)}>
            <div className="radar-detail-heading">
              <span className="radar-orbit">
                <RadarIcon size={37} strokeWidth={1.2} />
              </span>
              <div>
                <span className="eyebrow">RADAR DE CHUVA</span>
                <h3>
                  {radarError
                    ? "Radar indisponível"
                    : frame
                      ? formatTime(frame.time * 1000)
                      : "Conectando…"}
                </h3>
                <p>
                  {radarError
                    ? "Tente atualizar em instantes."
                    : frame && Date.now() / 1000 - frame.time > 1800
                      ? "Quadro atrasado · confira o horário"
                      : "Último quadro disponível"}
                </p>
              </div>
              <button
                className="icon-button"
                aria-label="Atualizar radar"
                disabled={radarBusy}
                onClick={() => void refreshRadar()}
              >
                <RefreshCw size={21} className={radarBusy ? "spinning" : ""} />
              </button>
            </div>
            <label className="toggle-row">
              <span>
                <CloudRain size={20} /> Mostrar chuva no mapa
              </span>
              <input
                type="checkbox"
                checked={radarVisible}
                onChange={(e) => {
                  radarBeforeDriving.current = e.target.checked;
                  setRadarVisible(e.target.checked);
                }}
              />
              <span className="toggle-track" />
            </label>
            <label className="range-label" htmlFor="radar-opacity">
              <span>Transparência da camada</span>
              <strong>{Math.round(radarOpacity * 100)}%</strong>
            </label>
            <input
              id="radar-opacity"
              className="range"
              type="range"
              min=".15"
              max=".9"
              step=".05"
              value={radarOpacity}
              onChange={(e) => setRadarOpacity(Number(e.target.value))}
            />
            {radar && (
              <>
                <label className="range-label" htmlFor="radar-time">
                  <span>Histórico do radar</span>
                  <strong>{frame ? formatTime(frame.time * 1000) : "—"}</strong>
                </label>
                <input
                  id="radar-time"
                  className="range"
                  type="range"
                  min="0"
                  max={radar.radar.past.length - 1}
                  step="1"
                  value={
                    radarIndex < 0 ? radar.radar.past.length - 1 : radarIndex
                  }
                  onChange={(e) => {
                    setRadarIndex(Number(e.target.value));
                    setRadarError(false);
                  }}
                />
                <div className="radar-time-labels">
                  <span>{formatTime(radar.radar.past[0].time * 1000)}</span>
                  <span>Mais recente</span>
                </div>
              </>
            )}
            <div className="rain-scale">
              <span>Chuva fraca</span>
              <i />
              <span>Forte</span>
            </div>
            <p className="radar-detail-note">
              Dados observados, atualizados periodicamente. O horário é o do
              quadro, e a cobertura varia por região. Sem manchas no mapa não
              garante ausência de chuva.
            </p>
            <a
              className="radar-source"
              href="https://www.rainviewer.com/"
              target="_blank"
              rel="noreferrer"
            >
              Dados meteorológicos por RainViewer ↗
            </a>
          </Modal>
        )}
        {demoOpen && <DemoPanel onClose={() => setDemoOpen(false)} />}
        {simulated && (
          <button
            type="button"
            className="demo-badge"
            onClick={() => setDemoOpen(true)}
          >
            Demonstração
          </button>
        )}
        {aboutOpen && (
          <Modal title="Prazer, Paondi?" onClose={() => setAboutOpen(false)}>
            <div className="about-hero">
              <span className="brand-mark">
                <Binoculars size={34} strokeWidth={2} />
              </span>
              <h3>
                Seu copiloto.
                <br />
                Em qualquer tempo.
              </h3>
              <p>GPS, rotas e chuva no mesmo caminho.</p>
            </div>
            <div className="about-row">
              <Compass size={21} />
              <p>
                <strong>Navegação que acompanha você</strong>Escolha um destino
                e inicie o trajeto. O GPS atualiza sua posição, as manobras e o
                caminho se você sair da rota.
              </p>
            </div>
            <div className="about-row">
              <CloudRain size={21} />
              <p>
                <strong>Clima e radar são dados diferentes</strong>O radar
                RainViewer mostra chuva observada. Temperatura, precipitação e
                visibilidade nos pontos do trajeto são condições atuais do
                modelo Open-Meteo, sem previsão na chegada. A chuva e a sua
                intensidade vêm do radar no ponto, a mesma imagem do mapa; sem
                radar, vale o Open-Meteo. O MET Norway só entra quando o
                Open-Meteo não responde.
              </p>
            </div>
            <div className="about-row">
              <LocateFixed size={21} />
              <p>
                <strong>Localização durante o trajeto</strong>Mantenha o app
                aberto e permita o GPS. No celular, use HTTPS. O tempo estimado
                OSRM não inclui congestionamento ao vivo.
              </p>
            </div>
            <div className="about-row">
              <Bookmark size={21} />
              <p>
                <strong>Seus lugares ficam neste dispositivo</strong>Salvos e
                recentes são armazenados somente no navegador. Suas coordenadas
                são enviadas aos provedores para calcular a rota e consultar o
                clima.
              </p>
            </div>
            <button
              className="primary-button"
              onClick={() => setAboutOpen(false)}
            >
              Vamos nessa <ArrowRight size={19} />
            </button>
          </Modal>
        )}
        {appointmentsOpen && (
          <AppointmentsModal
            origin={position ?? viewCenter}
            hasGPS={!!position}
            initialDestination={destination}
            appointments={appointmentsState.appointments}
            notifications={appointmentsState.notifications}
            busy={appointmentsState.busy}
            error={appointmentsState.error}
            onClearError={() => appointmentsState.setError("")}
            onSchedule={async (input) => {
              const created = await appointmentsState.schedule(input);
              setToast("Compromisso agendado para monitoramento.");
              return created;
            }}
            onDelete={async (id) => {
              await appointmentsState.remove(id);
              setToast("Compromisso excluído.");
            }}
            onUpdateOrigin={async (id, coords, label) => {
              const updated = await appointmentsState.updateOrigin(
                id,
                coords,
                label,
              );
              setToast("Ponto de saída atualizado.");
              return updated;
            }}
            onRefresh={() => appointmentsState.refresh()}
            onNavigateTo={(place) => void chooseDestination(place)}
            onClose={() => setAppointmentsOpen(false)}
          />
        )}

        <AppointmentAlertOverlay
          notification={activeAlertNotification}
          appointment={activeAlertAppointment}
          busy={appointmentsState.busy}
          onRouteNow={(appt, notif) => {
            setDismissedNotifIds((prev) => [...prev, notif.id]);
            const label =
              appt.destination_label || appt.destination_name || appt.title;
            void chooseDestination({
              name: label,
              address: label,
              position: appt.destination,
            });
          }}
          onSnooze={async (appt, notif, minutes: SnoozeMinutes) => {
            try {
              await appointmentsState.snooze(appt.id, minutes, notif.type);
              setDismissedNotifIds((prev) =>
                prev.filter((id) => id !== notif.id),
              );
              setToast(`Alerta silenciado por ${minutes} min.`);
            } catch (e) {
              setToast((e as Error).message);
            }
          }}
          onDismissAlertOnly={async (notif) => {
            try {
              setDismissedNotifIds((prev) => [...prev, notif.id]);
              await appointmentsState.dismissAlert(notif.id);
              setToast("Alerta de chuva dispensado. Compromisso mantido.");
            } catch (e) {
              setToast((e as Error).message);
            }
          }}
          onDismissAndDelete={async (appt, notif) => {
            setDismissedNotifIds((prev) => [...prev, notif.id]);
            await appointmentsState.remove(appt.id);
            setToast("Compromisso dispensado e excluído.");
          }}
        />
      </div>
    </div>
  );
}