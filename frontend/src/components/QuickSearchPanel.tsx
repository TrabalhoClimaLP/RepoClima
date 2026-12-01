import { useState } from "react";
import { Compass, Search, X } from "lucide-react";
import type { Coordinate, Place } from "../types";
import { fetchNearbyPlaces } from "../lib/api";

const RADII = [
  { label: "1 km", meters: 1000 },
  { label: "3 km", meters: 3000 },
  { label: "5 km", meters: 5000 },
  { label: "10 km", meters: 10000 },
  { label: "20 km", meters: 20000 },
];

const CATEGORIES = [
  { label: "Farmácia", query: "farmacia" },
  { label: "Mercado", query: "mercado" },
  { label: "Padaria", query: "padaria" },
  { label: "Posto", query: "posto" },
  { label: "Restaurante", query: "restaurante" },
];

export function QuickSearchPanel({
  center,
  locating = false,
  radiusM,
  onRadiusChange,
  results,
  onResults,
  onlyReachable,
  onOnlyReachableChange,
  onClose,
}: {
  center: Coordinate;
  locating?: boolean;
  radiusM: number;
  onRadiusChange: (meters: number) => void;
  results: Place[];
  onResults: (places: Place[]) => void;
  onlyReachable: boolean;
  onOnlyReachableChange: (value: boolean) => void;
  onClose: () => void;
}) {
  const [query, setQuery] = useState("farmacia");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const runSearch = async (term: string, radius = radiusM) => {
    if(locating) return;
    const clean = term.trim();
    if (clean.length < 2) return;
    setBusy(true);
    setError("");
    try {
      const found = await fetchNearbyPlaces(clean, center, radius);
      onResults(found);
      if (!found.length) {
        setError("Nenhum estabelecimento com horário encontrado neste raio.");
      }
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const reachableCount = results.filter(
    (p) => p.status === "VIÁVEL" || p.status === "ABERTO_24H",
  ).length;

  return (
    <aside className="quick-search-panel" aria-label="Busca Rápida">
      <div className="quick-search-header">
        <div>
          <span className="eyebrow">BUSCA RÁPIDA</span>
          <h3>Onde dá tempo de chegar</h3>
        </div>
        <button
          type="button"
          className="icon-button"
          onClick={onClose}
          aria-label="Fechar Busca Rápida"
        >
          <X size={19} />
        </button>
      </div>

      <div className="quick-radius-row" role="group" aria-label="Raio de proximidade">
        {RADII.map((r) => (
          <button
            key={r.meters}
            type="button"
            disabled={busy || locating}
            className={`chip ${radiusM === r.meters ? "active" : ""}`}
            onClick={() => {
              onRadiusChange(r.meters);
              void runSearch(query, r.meters);
            }}
          >
            {r.label}
          </button>
        ))}
      </div>

      <div className="quick-categories-row">
        {CATEGORIES.map((cat) => (
          <button
            key={cat.query}
            type="button"
            disabled={busy || locating}
            className={`chip ${query.toLowerCase() === cat.query ? "active" : ""}`}
            onClick={() => {
              setQuery(cat.query);
              void runSearch(cat.query);
            }}
          >
            {cat.label}
          </button>
        ))}
      </div>

      <form
        className="quick-search-form"
        onSubmit={(e) => {
          e.preventDefault();
          void runSearch(query);
        }}
      >
        <input
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="Ou digite um nome (ex.: Drogasil, Pão de Açúcar)"
          minLength={2}
        />
        <button type="submit" disabled={busy || locating} aria-label="Pesquisar no raio">
          {busy || locating ? <span className="spinner" /> : <Search size={18} />}
        </button>
      </form>

      {locating && (
        <p className="inline-message" role="status">
          Obtendo sua localização para centralizar o raio…
        </p>
      )}

      <label className="quick-toggle">
        <input
          type="checkbox"
          checked={onlyReachable}
          onChange={(e) => onOnlyReachableChange(e.target.checked)}
        />
        <span>Mostrar apenas onde dá tempo de chegar agora</span>
      </label>

      {error && <p className="inline-message">{error}</p>}

      {results.length > 0 && (
        <div className="quick-summary">
          <Compass size={15} />
          <span>
            <strong>{reachableCount}</strong> de {results.length} abertos na sua
            chegada
          </span>
          <button
            type="button"
            className="text-button"
            onClick={() => onResults([])}
          >
            Limpar mapa
          </button>
        </div>
      )}
    </aside>
  );
}
