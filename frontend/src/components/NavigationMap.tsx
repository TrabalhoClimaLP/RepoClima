import {
  forwardRef,
  useEffect,
  useImperativeHandle,
  useRef,
  useState,
} from "react";
import type mapboxgl from "mapbox-gl";
import type {
  Coordinate,
  GPSPosition,
  Journey,
  Place,
  RadarFrame,
  Screen,
  TrafficReport,
  WeatherSample,
} from "../types";
import {
  accessToRoad,
  chaseCameraLayout,
  navigationHeading,
} from "../lib/mapPresentation";
import { distance, formatDistance, formatDuration, formatTime } from "../lib/navigation";
import { RainAtmosphere } from "./RainAtmosphere";
import { rainState } from "../lib/rain";
import { freshTrafficSample } from "../lib/traffic";
import type { MapView } from "../lib/storage";
import "mapbox-gl/dist/mapbox-gl.css";
import "maplibre-gl/dist/maplibre-gl.css";
import { statusClass, statusLabel } from "../lib/placeStatus";

export interface MapHandle {
  overview: () => void;
  recenter: () => void;
}
interface Props {
  position: GPSPosition | null;
  journey: Journey | null;
  weatherPoints: WeatherSample[];
  initialView: MapView;
  onViewChange: (view: MapView) => void;
  destination: Place | null;
  screen: Screen;
  radarHost: string;
  radarFrame: RadarFrame | null;
  radarVisible: boolean;
  radarLive: boolean;
  radarOpacity: number;
  trafficConfigured: boolean;
  trafficVisible: boolean;
  trafficEpoch: number;
  trafficReport: TrafficReport | null;
  onTrafficError: () => void;
  onChoosePoint: (place: Place) => void;
  // Search results shown as pins on the home map; tapping one chooses it.
  placeResults: Place[];
  picking: boolean;
  onMapReady: () => void;
  onError: (message: string) => void;
  onRadarError: () => void;
  quickPlaces?: Place[];
  quickCenter?: Coordinate | null;
  quickRadiusM?: number;
  onSelectQuickPlace?: (place: Place) => void;
}
const empty = { type: "FeatureCollection" as const, features: [] };
function radiusCircleGeoJSON(center: Coordinate, radiusM: number, steps = 48) {
  const latRad = (center.lat * Math.PI) / 180;
  const degLat = radiusM / 111320;
  const degLon = radiusM / (111320 * Math.max(0.2, Math.cos(latRad)));
  const ring: number[][] = [];
  for (let i = 0; i <= steps; i++) {
    const angle = (i / steps) * 2 * Math.PI;
    ring.push([
      center.lon + degLon * Math.cos(angle),
      center.lat + degLat * Math.sin(angle),
    ]);
  }
  return {
    type: "FeatureCollection" as const,
    features: [
      {
        type: "Feature" as const,
        properties: {},
        geometry: { type: "Polygon" as const, coordinates: [ring] },
      },
    ],
  };
}
const carMarkup = `<div class="vehicle-ground"></div><div class="vehicle-model"><svg viewBox="0 0 64 92" fill="none" aria-hidden="true"><path d="M10 32 17 10Q19 5 25 5h14q6 0 8 5l7 22 3 41q0 8-7 10H14Q7 81 7 73Z" fill="#0c1a25" stroke="#a2dfff" stroke-width="2"/><path d="m15 33 6-20h22l6 20 3 34H12Z" fill="#46b9f3"/><path d="m20 24 4-10h16l4 10-4 5H24Z" fill="#163a50"/><path d="m20 30 4 4h16l4-4 3 25H17Z" fill="#8bd8ff"/><path d="m17 58 7-7h16l7 7 1 9H16Z" fill="#173d55"/><path d="M12 69h40v9H12Z" fill="#228bbf"/><path d="M13 72h10m18 0h10" stroke="#ff7877" stroke-width="4" stroke-linecap="round"/><path d="M26 76h12" stroke="#daedfa" stroke-width="3"/><path d="M8 36H4m52 0h4" stroke="#a2dfff" stroke-width="4" stroke-linecap="round"/><path d="M14 81h36" stroke="#152c3c" stroke-width="4" stroke-linecap="round"/></svg></div>`;
const pinMarkup = `<svg viewBox="0 0 28 40" aria-hidden="true"><path d="M14 1C7 1 1.5 6.4 1.5 13.3 1.5 22.6 14 39 14 39s12.5-16.4 12.5-25.7C26.5 6.4 21 1 14 1Z" fill="#ea4335" stroke="#a52714" stroke-width="1.5"/><circle cx="14" cy="13.5" r="4.8" fill="#7b1c10"/></svg>`;
const rainMarkup = `<svg viewBox="0 0 40 38" fill="none" aria-hidden="true"><path d="M9 25a8 8 0 0 1 0-16 11 11 0 0 1 20-1 8.5 8.5 0 0 1 1 17" fill="#294d65" stroke="#c4e9ff" stroke-width="1.8" stroke-linecap="round"/><g class="cloud-rain-drops" stroke="#74d0ff" stroke-width="2" stroke-linecap="round"><path d="m13 24-2 6m10-6-2 6m10-6-2 6"/></g></svg>`;

// Only the common Mapbox/MapLibre API is used below, keeping the no-key fallback
// equivalent. When a token exists, Mapbox GL JS is the renderer and map provider.
export const NavigationMap = forwardRef<MapHandle, Props>(
  function NavigationMap(props, ref) {
    const container = useRef<HTMLDivElement>(null);
    const map = useRef<mapboxgl.Map | null>(null);
    const marker = useRef<mapboxgl.Marker | null>(null);
    const weatherPopup = useRef<mapboxgl.Popup | null>(null);
    const weatherMarkers = useRef<mapboxgl.Marker[]>([]);
    const placeMarkers = useRef<mapboxgl.Marker[]>([]);
    const quickMarkers = useRef<mapboxgl.Marker[]>([]);
    const quickPopups = useRef<mapboxgl.Popup[]>([]);
    const heading = useRef(0);
    const engine = useRef<typeof mapboxgl | null>(null);
    const latest = useRef(props);
    latest.current = props;
    const follow = useRef(true);
    const [ready, setReady] = useState(false);
    const [fatal, setFatal] = useState(false);
    const [retry, setRetry] = useState(0);
    const [following, setFollowing] = useState(true);
    const [reducedMotion, setReducedMotion] = useState(
      () => window.matchMedia("(prefers-reduced-motion: reduce)").matches,
    );
    const moveToPerson = (duration: number, fly = false) => {
      const { position: p, screen, journey } = latest.current;
      const m = map.current;
      if (!m || !p) return;
      heading.current = navigationHeading(p, journey, heading.current);
      const host = container.current?.parentElement;
      const height = container.current?.clientHeight ?? 844;
      // Read the new dashboard directly during a screen transition. Its CSS
      // variable is updated later by ResizeObserver and can still hold the
      // much taller route-preview height when navigation first starts.
      const dashboard =
        host?.querySelector(".driving-sheet")?.getBoundingClientRect().height ??
        230;
      const options: Parameters<mapboxgl.Map["flyTo"]>[0] = {
        center: [p.lon, p.lat],
        ...(screen === "driving"
          ? chaseCameraLayout(height, dashboard)
          : { zoom: 14, pitch: 0, offset: [0, 0] as [number, number] }),
        bearing: screen === "driving" ? heading.current : 0,
        padding: { top: 0, bottom: 0, left: 0, right: 0 },
        retainPadding: false,
        duration: reducedMotion ? 0 : duration,
      };
      if (fly) m.flyTo(options);
      else m.easeTo(options);
    };

    const overview = () => {
      const journey = latest.current.journey,
        m = map.current;
      if (!m || !journey) return;
      follow.current = false;
      setFollowing(false);
      const coordinates = journey.route.geometry.coordinates;
      const bounds = coordinates.reduce(
        (b, p) => [
          Math.min(b[0], p[0]),
          Math.min(b[1], p[1]),
          Math.max(b[2], p[0]),
          Math.max(b[3], p[1]),
        ],
        [Infinity, Infinity, -Infinity, -Infinity],
      );
      const height = container.current?.clientHeight ?? 800;
      const bottom = Math.min(height * 0.47, 355);
      m.fitBounds(
        [
          [bounds[0], bounds[1]],
          [bounds[2], bounds[3]],
        ],
        {
          padding: { top: 150, bottom, left: 55, right: 55 },
          retainPadding: false,
          pitch: 0,
          bearing: 0,
          duration: 950,
          maxZoom: 15,
        },
      );
    };
    const recenter = () => {
      follow.current = true;
      setFollowing(true);
      moveToPerson(950, true);
    };
    useImperativeHandle(ref, () => ({ overview, recenter }));

    useEffect(() => {
      const media = window.matchMedia("(prefers-reduced-motion: reduce)");
      const update = () => setReducedMotion(media.matches);
      media.addEventListener("change", update);
      return () => media.removeEventListener("change", update);
    }, []);

    useEffect(() => {
      let disposed = false;
      setFatal(false);
      setReady(false);
      const init = async () => {
        try {
          const token = import.meta.env.VITE_MAPBOX_TOKEN?.trim();
          let library: typeof mapboxgl;
          let style: string | mapboxgl.StyleSpecification;
          if (token) {
            library = (await import("mapbox-gl")).default;
            library.accessToken = token;
            style = "mapbox://styles/mapbox/dark-v11";
          } else {
            library = (await import(
              "maplibre-gl"
            )) as unknown as typeof mapboxgl;
            const response = await fetch(
              "https://tiles.openfreemap.org/styles/liberty",
              { signal: AbortSignal.timeout(15_000) },
            );
            if (!response.ok) throw new Error("Mapa indisponível");
            style = (await response.json()) as mapboxgl.StyleSpecification;
            style.layers = style.layers
              .filter((l) => l.type !== "raster")
              .map((layer) => {
                const paint = { ...layer.paint } as Record<string, unknown>;
                if (layer.type === "background")
                  paint["background-color"] = "#182229";
                if (layer.type === "fill")
                  paint["fill-color"] = /water/.test(layer.id)
                    ? "#143442"
                    : /park|landcover|landuse/.test(layer.id)
                      ? "#1a2b27"
                      : /building/.test(layer.id)
                        ? "#243039"
                        : "#1c282e";
                if (layer.type === "line")
                  paint["line-color"] = /water/.test(layer.id)
                    ? "#194456"
                    : /major|motorway|trunk/.test(layer.id)
                      ? "#45535e"
                      : "#303e48";
                if (
                  layer.type === "symbol" &&
                  "text-field" in (layer.layout ?? {})
                ) {
                  paint["text-color"] = "#a4b3bd";
                  paint["text-halo-color"] = "#1b252c";
                }
                return { ...layer, paint } as typeof layer;
              });
          }
          if (disposed || !container.current) return;
          engine.current = library;
          const view = latest.current.initialView;
          const m = new library.Map({
            container: container.current,
            style,
            center: [view.lon, view.lat],
            zoom: view.zoom,
            pitch: view.pitch,
            bearing: view.bearing,
            dragRotate: true,
            pitchWithRotate: true,
            touchZoomRotate: true,
            touchPitch: true,
            attributionControl: false,
            maxZoom: 19,
            maxPitch: 75,
            fadeDuration: 200,
          });
          map.current = m;
          m.touchZoomRotate.enableRotation();
          const publishView = () => {
            const center = m.getCenter();
            latest.current.onViewChange({
              lat: center.lat,
              lon: center.lng,
              zoom: m.getZoom(),
              bearing: m.getBearing(),
              pitch: m.getPitch(),
            });
          };
          m.on("resize", () => {
            if (follow.current && latest.current.screen === "driving")
              moveToPerson(0);
          });
          m.addControl(
            new library.AttributionControl({ compact: true }),
            "bottom-right",
          );
          m.on("moveend", publishView);
          m.on("dragstart", () => {
            follow.current = false;
            setFollowing(false);
          });
          m.on("rotatestart", (e) => {
            if (e.originalEvent) {
              follow.current = false;
              setFollowing(false);
            }
          });
          const pauseFollow = (e: object) => {
            if ("originalEvent" in e && e.originalEvent) {
              follow.current = false;
              setFollowing(false);
            }
          };
          m.on("pitchstart", pauseFollow);
          m.on("zoomstart", pauseFollow);
          m.on("click", (e) => {
            if (!latest.current.picking) return;
            latest.current.onChoosePoint({
              name: "Destino no mapa",
              address: `${e.lngLat.lat.toFixed(5)}, ${e.lngLat.lng.toFixed(5)}`,
              position: { lat: e.lngLat.lat, lon: e.lngLat.lng },
            });
          });
          m.on("error", (e) => {
            if (
              (e as unknown as { sourceId?: string }).sourceId === "tomtom-flow"
            ) {
              latest.current.onTrafficError();
              return;
            }
            if (
              (e as unknown as { sourceId?: string }).sourceId === "rainviewer"
            )
              latest.current.onRadarError();
            else if (
              !m.isStyleLoaded() &&
              /401|403|token|Unauthorized/i.test(e.error?.message ?? "")
            ) {
              setFatal(true);
              latest.current.onError(
                "Não foi possível carregar o mapa. Verifique a conexão e tente novamente.",
              );
            }
          });
          m.on("load", () => {
            if (disposed) return;
            if (typeof m.setRain === "function") m.setRain(null);
            if (typeof m.setFog === "function")
              m.setFog({
                color: "#172b3a",
                "high-color": "#101e2c",
                "space-color": "#0c1722",
                "horizon-blend": 0.12,
                range: [0.8, 8],
              });
            m.addSource("road-access", { type: "geojson", data: empty });
            m.addLayer({
              id: "road-access-line",
              type: "line",
              source: "road-access",
              paint: {
                "line-color": "#a3d2e5",
                "line-width": 3,
                "line-dasharray": [2, 2],
                "line-opacity": 0.8,
              },
            });
            m.addSource("route", { type: "geojson", data: empty });
            m.addLayer({
              id: "route-casing",
              type: "line",
              source: "route",
              layout: { "line-cap": "round", "line-join": "round" },
              paint: {
                "line-color": "#103748",
                "line-width": 12,
                "line-opacity": 0.95,
              },
            });
            m.addLayer({
              id: "route-line",
              type: "line",
              source: "route",
              layout: { "line-cap": "round", "line-join": "round" },
              paint: { "line-color": "#56c9ff", "line-width": 6 },
            });
            m.addSource("weather-points", { type: "geojson", data: empty });
            m.addSource("traffic-segments", { type: "geojson", data: empty });
            m.addLayer({
              id: "traffic-segments-line",
              type: "line",
              source: "traffic-segments",
              layout: { "line-cap": "round", "line-join": "round" },
              paint: {
                "line-width": 5,
                "line-color": [
                  "match",
                  ["get", "severity"],
                  "free",
                  "#58be82",
                  "slow",
                  "#e6b455",
                  "heavy",
                  "#ef795e",
                  "#ef4c68",
                ],
              },
            });
            m.addLayer({
              id: "weather-dots",
              type: "circle",
              source: "weather-points",
              paint: {
                "circle-radius": 6,
                "circle-color": [
                  "case",
                  ["!", ["get", "known"]],
                  "#8898a1",
                  ["get", "rain"],
                  "#7ac3f9",
                  "#ead690",
                ],
                "circle-stroke-color": "#14212a",
                "circle-stroke-width": 2,
              },
            });
            m.addSource("destination", { type: "geojson", data: empty });
            m.addLayer({
              id: "destination-dot",
              type: "circle",
              source: "destination",
              paint: {
                "circle-radius": 10,
                "circle-color": "#fff",
                "circle-stroke-color": "#58c9ff",
                "circle-stroke-width": 5,
              },
            });
            m.addLayer({
              id: "destination-core",
              type: "circle",
              source: "destination",
              paint: { "circle-radius": 3, "circle-color": "#192732" },
            });
            m.addSource("search-radius", { type: "geojson", data: empty });
              m.addLayer({
                id: "search-radius-fill",
                type: "fill",
                source: "search-radius",
                paint: {
                  "fill-color": "#56c9ff",
                  "fill-opacity": 0.1,
                },
              });
              m.addLayer({
                id: "search-radius-outline",
                type: "line",
                source: "search-radius",
                paint: {
                  "line-color": "#56c9ff",
                  "line-width": 2,
                  "line-dasharray": [3, 2],
                  "line-opacity": 0.75,
                },
              });
            setReady(true);
            latest.current.onMapReady();
            publishView();
          });
        } catch {
          if (!disposed) {
            setFatal(true);
            latest.current.onError(
              "Não foi possível carregar o mapa. Verifique a conexão e tente novamente.",
            );
          }
        }
      };
      void init();
      return () => {
        disposed = true;
        marker.current?.remove();
        marker.current = null;
        weatherPopup.current?.remove();
        weatherMarkers.current.forEach((marker) => marker.remove());
        weatherMarkers.current = [];
        quickPopups.current.forEach((popup) => popup.remove());
        quickPopups.current = [];
        quickMarkers.current.forEach((mItem) => mItem.remove());
        quickMarkers.current = [];
        map.current?.remove();
        map.current = null;
      };
    }, [retry]);

    useEffect(() => {
      const m = map.current;
      if (!ready || !m) return;
      const route = m.getSource("route") as mapboxgl.GeoJSONSource;
      route.setData(
        props.journey
          ? {
              type: "Feature",
              properties: {},
              geometry: props.journey.route.geometry,
            }
          : empty,
      );
      (m.getSource("destination") as mapboxgl.GeoJSONSource).setData(
        props.destination
          ? {
              type: "Feature",
              properties: {},
              geometry: {
                type: "Point",
                coordinates: [
                  props.destination.position.lon,
                  props.destination.position.lat,
                ],
              },
            }
          : empty,
      );
      if (props.journey && props.screen === "preview") overview();
      if (props.screen === "driving") recenter();
    }, [ready, props.journey, props.destination, props.screen]);

    useEffect(() => {
      const m = map.current,
        p = props.position,
        library = engine.current;
      if (!ready || !m || !p || !library) return;
      if (!marker.current) {
        const el = document.createElement("div");
        el.className = "person-marker";
        marker.current = new library.Marker({
          element: el,
          rotationAlignment: "map",
          pitchAlignment: "viewport",
        })
          .setLngLat([p.lon, p.lat])
          .addTo(m);
      }
      const el = marker.current.getElement();
      const isDriving = props.screen === "driving";
      el.className = `person-marker ${isDriving ? "vehicle-marker" : ""}`;
      el.setAttribute(
        "aria-label",
        isDriving
          ? "Seu veículo, visto em terceira pessoa"
          : "Sua posição no GPS",
      );
      const mode = isDriving ? "car" : "position";
      if (el.dataset.mode !== mode) {
        el.dataset.mode = mode;
        el.innerHTML = isDriving
          ? carMarkup
          : '<div class="person-pulse"></div><div class="person-arrow"><svg width="24" height="24" viewBox="0 0 24 24" fill="currentColor"><path d="m12 2 9 19-9-5-9 5Z"/></svg></div>';
      }
      const access = accessToRoad(props.journey, p);
      (m.getSource("road-access") as mapboxgl.GeoJSONSource).setData(
        access
          ? {
              type: "Feature",
              properties: {},
              geometry: {
                type: "LineString",
                coordinates: [
                  [p.lon, p.lat],
                  [access.road_position.lon, access.road_position.lat],
                ],
              },
            }
          : empty,
      );
      heading.current = navigationHeading(p, props.journey, heading.current);
      marker.current.setLngLat([p.lon, p.lat]).setRotation(heading.current);
      weatherMarkers.current.forEach((weatherMarker) => {
        const point = weatherMarker.getLngLat();
        weatherMarker.getElement().style.display =
          isDriving && distance(p, { lat: point.lat, lon: point.lng }) < 180
            ? "none"
            : "";
      });
      if (follow.current) moveToPerson(900);
    }, [ready, props.position, props.screen, props.journey]);

    useEffect(() => {
      const m = map.current,
        library = engine.current;
      if (!ready || !m || !library) return;
      weatherMarkers.current.forEach((marker) => marker.remove());
      weatherMarkers.current = [];
      weatherPopup.current?.remove();
      (m.getSource("weather-points") as mapboxgl.GeoJSONSource).setData({
        type: "FeatureCollection",
        features: props.weatherPoints.map((sample) => ({
          type: "Feature",
          properties: {
            rain: rainState(sample.weather) === "rain",
            known: rainState(sample.weather) !== "unknown",
          },
          geometry: {
            type: "Point",
            coordinates: [sample.position.lon, sample.position.lat],
          },
        })),
      });
      for (const sample of props.weatherPoints) {
        const weather = sample.weather;
        const state = rainState(weather);
        const wet = state === "rain";
        const element = document.createElement("button");
        element.type = "button";
        element.className = `route-weather-marker ${state === "unknown" ? "unknown-location-marker" : wet ? "rain-location-marker" : "clear-location-marker"}`;
        const sun = `<svg viewBox="0 0 28 28" fill="none" aria-hidden="true"><circle cx="14" cy="14" r="5" stroke="currentColor" stroke-width="1.6"/><path d="M14 2v3m0 18v3M2 14h3m18 0h3M5.5 5.5l2 2m13 13 2 2m0-17-2 2m-13 13-2 2" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg>`;
        const cloud = `<svg viewBox="0 0 28 28" fill="none" aria-hidden="true"><path d="M7 21a6 6 0 0 1 0-12 8 8 0 0 1 15 1 5.5 5.5 0 0 1-1 11Z" stroke="currentColor" stroke-width="1.6" fill="#294857"/></svg>`;
        element.innerHTML =
          state === "unknown" || !weather
            ? "?"
            : wet
              ? rainMarkup
              : weather.code === 0
                ? sun
                : cloud;
        element.setAttribute(
          "aria-label",
          `${formatDistance(sample.distance_m)} do trajeto: ${weather?.condition ?? "clima indisponível"}${weather ? `, ${Math.round(weather.temperature_c)} graus` : ""}`,
        );
        element.addEventListener("click", (event) => {
          event.stopPropagation();
          weatherPopup.current?.remove();
          const content = document.createElement("div");
          const title = document.createElement("strong");
          title.textContent = `${formatDistance(sample.distance_m)} do trajeto`;
          content.append(title);
          const condition = document.createElement("span");
          condition.textContent = weather
            ? `${weather.condition} · ${Math.round(weather.temperature_c)}°C · ${weather.precipitation_mm.toLocaleString("pt-BR")} mm`
            : "Sem dados para este ponto";
          content.append(condition);
          const time = document.createElement("small");
          time.textContent = weather
            ? `Dados ${formatTime(weather.at)} · ${(weather.rain_sources ?? [weather.source]).join(" + ")}${weather.rain_consensus === "disagree" ? " · fontes divergem sobre chuva" : ""}`
            : "Aguardando próxima atualização";
          content.append(time);
          weatherPopup.current = new library.Popup({
            offset: 20,
            className: "weather-point-popup",
            closeButton: true,
          })
            .setLngLat([sample.position.lon, sample.position.lat])
            .setDOMContent(content)
            .addTo(m);
        });
        const weatherMarker = new library.Marker({
          element,
          anchor: "center",
          offset: [0, -15],
        })
          .setLngLat([sample.position.lon, sample.position.lat])
          .addTo(m);
        if (
          props.screen === "driving" &&
          props.position &&
          distance(props.position, sample.position) < 100
        )
          element.style.display = "none";
        weatherMarkers.current.push(weatherMarker);
      }
    }, [ready, props.weatherPoints, props.screen]);

    useEffect(() => {
      const m = map.current,
        library = engine.current;
      if (!ready || !m || !library) return;
      placeMarkers.current.forEach((placeMarker) => placeMarker.remove());
      placeMarkers.current = [];
      const places = props.screen === "home" ? props.placeResults : [];
      if (!places.length) return;
      const bounds = new library.LngLatBounds();
      for (const place of places) {
        const element = document.createElement("button");
        element.type = "button";
        element.className = "place-pin";
        element.setAttribute("aria-label", `Ir para ${place.name}`);
        element.innerHTML = pinMarkup;
        const label = document.createElement("span");
        label.className = "place-pin-label";
        label.textContent = place.name;
        element.append(label);
        element.addEventListener("click", (event) => {
          event.stopPropagation();
          latest.current.onChoosePoint(place);
        });
        placeMarkers.current.push(
          new library.Marker({ element, anchor: "bottom" })
            .setLngLat([place.position.lon, place.position.lat])
            .addTo(m),
        );
        // Marker() turns the element into an image called "Map marker"; the pin
        // is a button that chooses this place.
        element.setAttribute("role", "button");
        element.setAttribute("aria-label", `Ir para ${place.name}`);
        bounds.extend([place.position.lon, place.position.lat]);
      }
      if (props.position)
        bounds.extend([props.position.lon, props.position.lat]);
      // Like a maps search: frame every result and stop following the GPS.
      follow.current = false;
      setFollowing(false);
      const height = container.current?.clientHeight ?? 800;
      m.fitBounds(bounds, {
        // Leave room above the pins for the top bar, the results banner and
        // the weather card, and below them for the home sheet.
        padding: {
          top: 250,
          bottom: Math.min(height * 0.42, 330),
          left: 60,
          right: 60,
        },
        pitch: 0,
        maxZoom: 16,
        duration: reducedMotion ? 0 : 800,
      });
      // The GPS position is read once for the framing, not on every update.
    }, [ready, props.placeResults, props.screen]);

    useEffect(() => {
      const m = map.current;
      if (!ready || !m) return;
      const visible = props.trafficConfigured && props.trafficVisible;
      (m.getSource("traffic-segments") as mapboxgl.GeoJSONSource).setData({
        type: "FeatureCollection",
        features: visible
          ? (props.trafficReport?.samples ?? [])
              .filter((sample) => freshTrafficSample(sample))
              .map((sample) => ({
                type: "Feature",
                properties: { severity: sample.flow!.severity },
                geometry: sample.flow!.geometry,
              }))
          : [],
      });
      if (!visible) {
        if (m.getLayer("tomtom-flow-layer"))
          m.setLayoutProperty("tomtom-flow-layer", "visibility", "none");
        return;
      }
      const tiles = [
        `${window.location.origin}/api/traffic/tiles/{z}/{x}/{y}.png?v=${props.trafficEpoch}`,
      ];
      if (m.getSource("tomtom-flow")) {
        (m.getSource("tomtom-flow") as mapboxgl.RasterTileSource).setTiles(
          tiles,
        );
        m.setLayoutProperty("tomtom-flow-layer", "visibility", "visible");
      } else {
        m.addSource("tomtom-flow", {
          type: "raster",
          tiles,
          tileSize: 256,
          minzoom: 0,
          maxzoom: 22,
          attribution:
            '<a href="https://www.tomtom.com/" target="_blank" rel="noopener">© TomTom</a>',
        });
        m.addLayer(
          {
            id: "tomtom-flow-layer",
            type: "raster",
            source: "tomtom-flow",
            paint: { "raster-opacity": 0.85, "raster-fade-duration": 0 },
          },
          "route-casing",
        );
      }
    }, [
      ready,
      props.trafficConfigured,
      props.trafficVisible,
      props.trafficEpoch,
      props.trafficReport,
    ]);

    useEffect(() => {
      const m = map.current;
      if (!ready || !m) return;
      if (!props.radarFrame || !props.radarHost || !props.radarVisible) {
        if (m.getLayer("rainviewer-layer"))
          m.setLayoutProperty("rainviewer-layer", "visibility", "none");
        return;
      }
      const tiles = [
        `${props.radarHost}${props.radarFrame.path}/256/{z}/{x}/{y}/2/1_1.png`,
      ];
      if (m.getSource("rainviewer")) {
        (m.getSource("rainviewer") as mapboxgl.RasterTileSource).setTiles(
          tiles,
        );
        m.setLayoutProperty("rainviewer-layer", "visibility", "visible");
        m.setPaintProperty(
          "rainviewer-layer",
          "raster-opacity",
          props.radarOpacity,
        );
      } else {
        // RainViewer's current public API is capped at z7. Mapbox overzooms those
        // tiles at street zoom; it must not request nonexistent z8–z19 tiles.
        m.addSource("rainviewer", {
          type: "raster",
          tiles,
          tileSize: 256,
          minzoom: 0,
          maxzoom: 7,
          attribution:
            '<a href="https://www.rainviewer.com/" target="_blank" rel="noopener">RainViewer</a>',
        });
        m.addLayer(
          {
            id: "rainviewer-layer",
            type: "raster",
            source: "rainviewer",
            paint: {
              "raster-opacity": props.radarOpacity,
              "raster-resampling": "linear",
              "raster-fade-duration": 180,
            },
          },
          "route-casing",
        );
      }
    }, [
      ready,
      props.radarFrame,
      props.radarHost,
      props.radarVisible,
      props.radarOpacity,
    ]);

    useEffect(() => {
  const m = map.current;
  if (!ready || !m) return;
  const source = m.getSource("search-radius") as
    | mapboxgl.GeoJSONSource
    | undefined;
  if (!source) return;
  if (!props.quickCenter || !props.quickRadiusM) {
    source.setData(empty);
    return;
  }
  source.setData(radiusCircleGeoJSON(props.quickCenter, props.quickRadiusM));
}, [ready, props.quickCenter, props.quickRadiusM]);

useEffect(() => {
  const m = map.current,
    library = engine.current;
  if (!ready || !m || !library) return;

  quickPopups.current.forEach((popup) => popup.remove());
  quickPopups.current = [];
  quickMarkers.current.forEach((mItem) => mItem.remove());
  quickMarkers.current = [];

  const places = props.quickPlaces ?? [];
  if (!places.length) return;

  let minLon = Infinity,
    minLat = Infinity,
    maxLon = -Infinity,
    maxLat = -Infinity;

  for (const place of places) {
    const { lat, lon } = place.position;
    minLon = Math.min(minLon, lon);
    minLat = Math.min(minLat, lat);
    maxLon = Math.max(maxLon, lon);
    maxLat = Math.max(maxLat, lat);

    const status = statusClass(place.status);
    const pin = document.createElement("button");
    pin.type = "button";
    pin.className = `quick-place-pin is-${status}`;
    pin.setAttribute("aria-label", place.name);

    const content = document.createElement("div");
    content.className = "quick-popup-card";

    const title = document.createElement("strong");
    title.textContent = place.name;
    content.append(title);

    const meta = document.createElement("small");
    const durationText =
      place.duration_s != null ? `${formatDuration(place.duration_s)} · ` : "";
    const statusText = statusLabel(place.status);
    meta.textContent = `${durationText}${statusText}`;
    meta.className = `status-badge ${status}`;
    content.append(meta);

    const goBtn = document.createElement("button");
    goBtn.type = "button";
    goBtn.className = "quick-popup-go";
    goBtn.textContent = "Ir agora";
    goBtn.addEventListener("click", (e) => {
      e.stopPropagation();
      props.onSelectQuickPlace?.(place);
    });
    content.append(goBtn);

    const popup = new library.Popup({
      offset: 18,
      closeButton: true,
      closeOnClick: false,
      className: "quick-place-popup",
    })
      .setLngLat([lon, lat])
      .setDOMContent(content)
      .addTo(m);

    const markerItem = new library.Marker({ element: pin, anchor: "center" })
      .setLngLat([lon, lat])
      .setPopup(popup)
      .addTo(m);

    quickMarkers.current.push(markerItem);
    quickPopups.current.push(popup);
  }

  if (props.quickCenter) {
    minLon = Math.min(minLon, props.quickCenter.lon);
    minLat = Math.min(minLat, props.quickCenter.lat);
    maxLon = Math.max(maxLon, props.quickCenter.lon);
    maxLat = Math.max(maxLat, props.quickCenter.lat);
  }

  if (Number.isFinite(minLon)) {
    follow.current = false;
    setFollowing(false);
    m.fitBounds(
      [
        [minLon, minLat],
        [maxLon, maxLat],
      ],
      {
        padding: { top: 210, bottom: 160, left: 60, right: 60 },
        maxZoom: 15,
        duration: reducedMotion ? 0 : 750,
      },
    );
  }
}, [ready, props.quickPlaces, reducedMotion]);

    return (
      <>
        <div
          ref={container}
          className={`navigation-map ${props.picking ? "picking" : ""}`}
          aria-label="Mapa da navegação com radar de chuva"
          data-view={
            props.screen === "driving" && following
              ? "third-person"
              : "overview"
          }
        />
        <RainAtmosphere
          map={ready ? map.current : null}
          host={props.radarHost}
          frame={props.radarFrame}
          live={props.radarLive}
          enabled={
            props.radarVisible && props.radarOpacity > 0 && !reducedMotion
          }
        />
        {!ready && !fatal && (
          <div className="map-loading">
            <span className="spinner" /> Carregando o caminho…
          </div>
        )}
        {fatal && (
          <div className="map-failed">
            <p>Não foi possível carregar o mapa.</p>
            <button onClick={() => setRetry((n) => n + 1)}>
              Tentar novamente
            </button>
          </div>
        )}
        {props.screen === "driving" && !following && (
          <button className="follow-button" onClick={recenter}>
            Voltar à navegação
          </button>
        )}
      </>
    );
  },
);
