import { useEffect, useRef, useState } from "react";
import { ArrowRight, Clock3, LocateFixed, MapPin, Search } from "lucide-react";
import type { Coordinate, Place } from "../types";
import { searchPlaces } from "../lib/api";
import { readPlaces } from "../lib/storage";
import { Modal } from "./Modal";
import { formatDuration } from "../lib/navigation";
import { statusClass, statusLabel } from "../lib/placeStatus";

export function DestinationSearch({
  center,
  located,
  onChoose,
  onClose,
  onPickMap,
}: {
  center: Coordinate;
  located: boolean;
  onChoose: (place: Place) => void;
  onClose: () => void;
  onPickMap: () => void;
}) {
  const [query, setQuery] = useState("");
  const [results, setResults] = useState<Place[]>([]);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const controller = useRef<AbortController | null>(null);
  const recent = readPlaces("recent").slice(0, 5);
  useEffect(() => () => controller.current?.abort(), []);
  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    controller.current?.abort();
    const request = new AbortController();
    controller.current = request;
    setBusy(true);
    setMessage("");
    setResults([]);
    try {
      const places = await searchPlaces(query.trim(), center, request.signal);
      if (request.signal.aborted) return;
      setResults(places);
      if (!places.length)
        setMessage(
          "Nenhum lugar encontrado. Experimente incluir a cidade no endereço.",
        );
    } catch (e) {
      if (!request.signal.aborted) setMessage((e as Error).message);
    } finally {
      if (!request.signal.aborted) setBusy(false);
    }
  };
  return (
    <Modal title="Para onde vamos?" onClose={onClose} full>
      <div className="search-origin">
        <span className="origin-indicator" />
        <div>
          <strong>Sua localização</strong>
          <small>
            {located
              ? "Posição encontrada pelo GPS"
              : "O GPS encontra seu ponto de partida"}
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
          value={query}
          onChange={(e) => {
            setQuery(e.target.value);
            setMessage("");
          }}
          placeholder="Lugar, endereço ou cidade"
          minLength={3}
          maxLength={200}
          required
          autoComplete="off"
          enterKeyHint="search"
        />
        <button type="submit" aria-label="Buscar destino" disabled={busy}>
          {busy ? <span className="spinner" /> : <Search size={21} />}
        </button>
      </form>
      <p className="search-helper">
        Digite o destino e toque na lupa para buscar.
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
      <div className="place-list">
        {results.map((place, i) => (
          <button className="place-row" key={i} onClick={() => onChoose(place)}>
            <span className="place-icon">
              <MapPin size={20} />
            </span>
            <span>
              <strong>{place.name}</strong>
              <small>{place.address}</small>
              {(place.duration_s != null || place.status) && (
                <small className="place-meta">
                  {place.duration_s != null && (
                    <span>{formatDuration(place.duration_s)}</span>
                  )}
                  {place.status && (
                    <span className={`status-badge ${statusClass(place.status)}`}>
                      {statusLabel(place.status)}
                    </span>
                  )}
                </small>
              )}
            </span>
            <ArrowRight size={18} />
          </button>
        ))}
      </div>
      {!results.length && !busy && !message && (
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
    </Modal>
  );
}
