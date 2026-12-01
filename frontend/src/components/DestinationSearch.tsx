import { useCallback, useEffect, useRef, useState } from "react";
import {
  ArrowRight,
  Clock3,
  LocateFixed,
  Map as MapIcon,
  MapPin,
  Search,
} from "lucide-react";
import type { Coordinate, Place } from "../types";
import { MAP_RESULTS, searchPlaces, suggestPlaces } from "../lib/api";
import { readPlaces } from "../lib/storage";
import { Modal } from "./Modal";
import { distance, formatDistance, formatDuration } from "../lib/navigation";
import { statusClass, statusLabel } from "../lib/placeStatus";

const STATUS_RANK: Record<string, number> = {
  ABERTO_24H: 0,
  "VIÁVEL": 0,
  FECHANDO_EM_BREVE: 1,
  DESCONHECIDO: 2,
  "": 2,
  FECHADO: 3,
};

function comparePlaces(a: Place, b: Place, origin: Coordinate): number {
  const rankA = STATUS_RANK[a.status ?? ""] ?? 2;
  const rankB = STATUS_RANK[b.status ?? ""] ?? 2;
  if (rankA !== rankB) return rankA - rankB;
  if (
    a.duration_s != null &&
    b.duration_s != null &&
    a.duration_s !== b.duration_s
  ) {
    return a.duration_s - b.duration_s;
  }
  return distance(origin, a.position) - distance(origin, b.position);
}

export function DestinationSearch({
  center,
  located,
  locating,
  onChoose,
  onClose,
  onPickMap,
  onShowOnMap,
}: {
  center: Coordinate;
  located: boolean;
  locating: boolean;
  onChoose: (place: Place) => void;
  onClose: () => void;
  onPickMap: () => void;
  onShowOnMap: (places: Place[], query: string) => void;
}) {
  const [query, setQuery] = useState("");
  const [results, setResults] = useState<Place[]>([]);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [composing, setComposing] = useState(false);
  const [activeIndex, setActiveIndex] = useState(-1);
  const [mapBusy, setMapBusy] = useState(false);
  const controller = useRef<AbortController | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const recent = readPlaces("recent").slice(0, 5);
  const lat = center.lat,
    lon = center.lon;
  const search = useCallback(
    async (value: string, explicit = false) => {
      controller.current?.abort();
      const request = new AbortController();
      controller.current = request;
      setBusy(true);
      setMessage("");
      setResults([]);
      try {
        // Typing shows quick TomTom suggestions. The magnifier runs the DF search,
        // which already returns places ordered by travel time and opening status.
        const places = explicit
          ? await searchPlaces(value, { lat, lon }, request.signal)
          : await suggestPlaces(value, { lat, lon }, request.signal);
        if (request.signal.aborted) return;
        setResults(
          [...places].sort((a, b) => comparePlaces(a, b, { lat, lon })),
        );
        if (!places.length)
          setMessage(
            explicit
              ? "Nenhum lugar encontrado. Experimente incluir a cidade no endereço."
              : "Nenhuma sugestão nessa região. Digite mais detalhes ou busque pela lupa.",
          );
      } catch (e) {
        if (!request.signal.aborted) setMessage((e as Error).message);
      } finally {
        if (!request.signal.aborted) setBusy(false);
      }
    },
    [lat, lon],
  );
  useEffect(() => {
    controller.current?.abort();
    setResults([]);
    setMessage("");
    setBusy(false);
    setActiveIndex(-1);
    const value = query.trim();
    if (!composing && !locating && value.length >= 3)
      timer.current = setTimeout(() => void search(value), 400);
    return () => {
      if (timer.current !== null) clearTimeout(timer.current);
      controller.current?.abort();
    };
  }, [query, composing, locating, search]);
  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    if (timer.current !== null) clearTimeout(timer.current);
    if (!composing && !locating && query.trim().length >= 3)
      void search(query.trim(), true);
  };
  // The list keeps a few suggestions; the map asks for many more nearby pins.
  const showOnMap = async () => {
    const value = query.trim();
    controller.current?.abort();
    const request = new AbortController();
    controller.current = request;
    setMapBusy(true);
    try {
      const places = await suggestPlaces(
        value,
        { lat, lon },
        request.signal,
        false,
        MAP_RESULTS,
      );
      if (!request.signal.aborted)
        onShowOnMap(places.length ? places : results, value);
    } catch {
      if (!request.signal.aborted) onShowOnMap(results, value);
    } finally {
      if (!request.signal.aborted) setMapBusy(false);
    }
  };
  return (
    <Modal title="Para onde vamos?" onClose={onClose} full>
      <div className="search-origin">
        <span className="origin-indicator" />
        <div>
          <strong>{located ? "Sua localização" : "Área da busca"}</strong>
          <small>
            {locating
              ? "Encontrando sua localização…"
              : located
                ? "Sugestões perto de você"
                : "Sugestões perto da área visível do mapa"}
          </small>
        </div>
        <LocateFixed size={18} />
      </div>
      <form className="search-form" onSubmit={submit}>
        <MapPin size={21} />
        <label className="sr-only" htmlFor="destination">
          Destino
        </label>
        <input
          id="destination"
          autoFocus
          data-autofocus
          value={query}
          onChange={(e) => {
            controller.current?.abort();
            if (timer.current !== null) clearTimeout(timer.current);
            setQuery(e.target.value);
            setMessage("");
            setResults([]);
            setBusy(false);
            setActiveIndex(-1);
          }}
          onCompositionStart={() => setComposing(true)}
          onCompositionEnd={() => setComposing(false)}
          role="combobox"
          aria-autocomplete="list"
          aria-expanded={results.length > 0}
          aria-controls="destination-results"
          aria-activedescendant={
            activeIndex >= 0 ? `destination-result-${activeIndex}` : undefined
          }
          onKeyDown={(e) => {
            if (e.nativeEvent.isComposing || !results.length) return;
            if (e.key === "ArrowDown" || e.key === "ArrowUp") {
              e.preventDefault();
              setActiveIndex((index) =>
                e.key === "ArrowDown"
                  ? (index + 1) % results.length
                  : (index <= 0 ? results.length : index) - 1,
              );
            } else if (e.key === "Enter" && activeIndex >= 0) {
              e.preventDefault();
              onChoose(results[activeIndex]);
            }
          }}
          placeholder="Lugar, endereço ou cidade"
          minLength={3}
          maxLength={200}
          required
          autoComplete="off"
          enterKeyHint="search"
        />
        <button
          type="submit"
          aria-label="Buscar destino"
          disabled={busy || locating}
        >
          {busy ? <span className="spinner" /> : <Search size={21} />}
        </button>
      </form>
      <p className="search-helper">
        Digite pelo menos 3 caracteres para ver sugestões. A lupa busca na hora.
      </p>
      {message && (
        <p className="inline-message" role="status">
          {message}
        </p>
      )}
      {busy && (
        <p className="inline-message" role="status">
          Encontrando seu próximo destino…
        </p>
      )}
      {results.length > 0 && !busy && (
        <button
          type="button"
          className="show-on-map"
          disabled={mapBusy}
          onClick={() => void showOnMap()}
        >
          {mapBusy ? <span className="spinner" /> : <MapIcon size={17} />}
          Ver no mapa
        </button>
      )}
      <div
        className="place-list"
        id="destination-results"
        role="listbox"
        aria-label="Sugestões de destino"
        aria-busy={busy}
      >
        {results.map((place, i) => (
          <button
            type="button"
            className="place-row"
            key={i}
            id={`destination-result-${i}`}
            role="option"
            aria-selected={i === activeIndex}
            onClick={() => onChoose(place)}
          >
            <span className="place-icon">
              <MapPin size={20} />
            </span>
            <span>
              <strong>{place.name}</strong>
              <small>{place.address}</small>
              <small className="place-meta">
                <span>
                  {formatDistance(distance(center, place.position))}{" "}
                  {located ? "de você" : "do centro do mapa"}
                </span>
                {place.duration_s != null && (
                  <span>{formatDuration(place.duration_s)} de carro</span>
                )}
                {place.status && (
                  <span className={`status-badge ${statusClass(place.status)}`}>
                    {statusLabel(place.status)}
                  </span>
                )}
              </small>
            </span>
            <ArrowRight size={18} />
          </button>
        ))}
      </div>
      {!results.length && !busy && !message && query.trim().length < 3 && (
        <>
          <div className="section-heading">
            <span>
              {recent.length ? "SEUS ÚLTIMOS DESTINOS" : "UM NOVO CAMINHO"}
            </span>
            <span>↗</span>
          </div>
          {recent.length ? (
            <div className="place-list">
              {recent.map((place, i) => (
                <button
                  className="place-row"
                  key={i}
                  onClick={() => onChoose(place)}
                >
                  <span className="place-icon">
                    <Clock3 size={20} />
                  </span>
                  <span>
                    <strong>{place.name}</strong>
                    <small>{place.address}</small>
                  </span>
                  <ArrowRight size={18} />
                </button>
              ))}
            </div>
          ) : (
            <div className="search-empty">
              <div className="search-empty-art">
                <MapPin size={42} />
                <span />
                <span />
              </div>
              <h3>
                O destino é seu.
                <br />O caminho é com a gente.
              </h3>
              <p>
                Encontre um lugar e veja como está
                <br />o clima até chegar lá.
              </p>
            </div>
          )}
        </>
      )}
      <button className="text-button map-pick-button" onClick={onPickMap}>
        <MapPin size={18} /> Escolher destino no mapa <ArrowRight size={17} />
      </button>
      <p className="search-attribution">
        Locais ©{" "}
        <a href="https://www.tomtom.com/" target="_blank" rel="noreferrer">
          TomTom
        </a>
        {" · "}Distâncias em linha reta
      </p>
    </Modal>
  );
}
