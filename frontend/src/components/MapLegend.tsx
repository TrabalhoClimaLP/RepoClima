import {
  CarFront,
  ChevronDown,
  ChevronRight,
  ChevronUp,
  CloudRain,
  X,
} from "lucide-react";
import type { RadarFrame } from "../types";
import {
  RAIN_LEGEND_ITEMS,
  TRAFFIC_LEGEND_ITEMS,
  legendSummary,
} from "../lib/mapLegend";
import { formatTime } from "../lib/navigation";

interface Props {
  open: boolean;
  onToggleOpen: () => void;
  radarFrame: RadarFrame | null;
  radarVisible: boolean;
  radarLive: boolean;
  radarError: boolean;
  onToggleRadar: (visible: boolean) => void;
  onOpenRadar: () => void;
  trafficConfigured: boolean;
  trafficVisible: boolean;
  trafficError: boolean;
  onToggleTraffic: (visible: boolean) => void;
  onOpenTraffic: () => void;
  hasRoute: boolean;
}

export function MapLegend(props: Props) {
  const summary = legendSummary(props);

  return (
    <div className={`map-legend ${props.open ? "is-open" : ""}`}>
      {props.open && (
        <section
          id="map-legend-panel"
          className="map-legend-panel"
          aria-label="Legenda de trânsito e chuva"
        >
          <div className="map-legend-header">
            <strong>Camadas e legenda</strong>
            <button
              type="button"
              className="icon-button"
              onClick={props.onToggleOpen}
              aria-label="Fechar legenda do mapa"
            >
              <X size={16} />
            </button>
          </div>

          <div className="map-legend-section">
            <div className="map-legend-section-head">
              <span className="map-legend-title">
                <CarFront size={14} />
                Trânsito (TomTom)
              </span>
              <div className="map-legend-controls">
                <button
                  type="button"
                  className={`legend-chip ${props.trafficConfigured && props.trafficVisible ? "active" : ""}`}
                  disabled={!props.trafficConfigured}
                  aria-pressed={props.trafficConfigured && props.trafficVisible}
                  onClick={() => props.onToggleTraffic(!props.trafficVisible)}
                >
                  {!props.trafficConfigured
                    ? "Indisp."
                    : props.trafficVisible
                      ? "Ativo"
                      : "Oculto"}
                </button>
                <button
                  type="button"
                  className="legend-link"
                  onClick={() => {
                    props.onToggleOpen();
                    props.onOpenTraffic();
                  }}
                >
                  Detalhes <ChevronRight size={13} />
                </button>
              </div>
            </div>

            <div className="map-legend-traffic-grid">
              {TRAFFIC_LEGEND_ITEMS.map((item) => (
                <span key={item.level} className="legend-traffic-item">
                  <i style={{ background: item.color }} aria-hidden="true" />
                  <span>{item.label}</span>
                </span>
              ))}
            </div>
            {props.trafficError && (
              <p className="map-legend-note">
                Falha ao carregar fluxo de trânsito neste momento.
              </p>
            )}
          </div>

          <div className="map-legend-section">
            <div className="map-legend-section-head">
              <span className="map-legend-title">
                <CloudRain size={14} />
                Chuva (RainViewer)
              </span>
              <div className="map-legend-controls">
                <button
                  type="button"
                  className={`legend-chip ${props.radarVisible ? "active" : ""}`}
                  aria-pressed={props.radarVisible}
                  onClick={() => props.onToggleRadar(!props.radarVisible)}
                >
                  {props.radarVisible ? "Ativo" : "Oculto"}
                </button>
                <button
                  type="button"
                  className="legend-link"
                  onClick={() => {
                    props.onToggleOpen();
                    props.onOpenRadar();
                  }}
                >
                  Ajustar <ChevronRight size={13} />
                </button>
              </div>
            </div>

            <div className="map-legend-rain-grid">
              {RAIN_LEGEND_ITEMS.map((item) => (
                <span
                  key={item.id}
                  className="legend-rain-item"
                  title={item.detail}
                >
                  <span
                    className={`legend-rain-swatch ${item.activeRain ? "is-active" : "is-weak"}`}
                    style={{
                      background: item.overlayColor,
                      borderColor: item.borderColor,
                    }}
                    aria-hidden="true"
                  >
                    {item.activeRain && <CloudRain size={10} />}
                  </span>
                  <span>
                    <b>{item.label}</b>
                    {!item.activeRain && <small>sem gotas</small>}
                  </span>
                </span>
              ))}
            </div>

            <p className="map-legend-note">
              {props.radarError
                ? "Radar indisponível no momento."
                : props.radarFrame
                  ? props.radarLive
                    ? `Quadro ${formatTime(props.radarFrame.time * 1000)} · eco cinza (< 10 dBZ) mostra apenas a mancha.`
                    : `Quadro histórico (${formatTime(props.radarFrame.time * 1000)}) · exibindo apenas a mancha.`
                  : "Conectando ao radar de precipitação…"}
            </p>
          </div>

          {props.hasRoute && (
            <div className="map-legend-route-dots">
              <span>
                <i className="dot-rain" aria-hidden="true" /> Chuva na rota
              </span>
              <span>
                <i className="dot-dry" aria-hidden="true" /> Sem chuva
              </span>
              <span>
                <i className="dot-unknown" aria-hidden="true" /> Sem dados
              </span>
            </div>
          )}
        </section>
      )}

      <button
        type="button"
        className="radar-map-caption map-legend-trigger"
        onClick={props.onToggleOpen}
        aria-expanded={props.open}
        aria-controls="map-legend-panel"
        aria-label={
          props.open
            ? "Recolher legenda de trânsito e chuva"
            : "Expandir legenda de trânsito e chuva"
        }
      >
        <span className="legend-trigger-group">
          <span
            className={summary.radarMuted ? "status-dot muted" : "status-dot"}
          />
          <CloudRain size={12} aria-hidden="true" />
          <span>{summary.radarText}</span>
        </span>
        <span className="legend-trigger-divider" aria-hidden="true" />
        <span className="legend-trigger-group">
          <span
            className={`legend-traffic-line ${summary.trafficActive ? "" : "muted"}`}
            aria-hidden="true"
          />
          <span>{summary.trafficText}</span>
        </span>
        {props.open ? <ChevronDown size={13} /> : <ChevronUp size={13} />}
      </button>
    </div>
  );
}