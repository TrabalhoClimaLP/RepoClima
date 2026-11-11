import { CarFront, RefreshCw, AlertTriangle } from "lucide-react";
import type { TrafficReport } from "../types";
import { Modal } from "./Modal";
import {
  trafficColors,
  trafficLabels,
  trafficSummary,
  freshTrafficSample,
} from "../lib/traffic";
import { formatDistance, formatTime } from "../lib/navigation";

interface Props {
  report: TrafficReport | null;
  configured: boolean;
  visible: boolean;
  error: boolean;
  busy: boolean;
  onVisible: (value: boolean) => void;
  onRefresh: () => void;
  onClose: () => void;
}
export function TrafficPanel(props: Props) {
  return (
    <Modal title="Trânsito ao vivo" onClose={props.onClose}>
      <div className="traffic-panel-header">
        <CarFront size={32} />
        <div>
          <strong>TomTom Traffic</strong>
          <p>
            {props.error
              ? "Atualização indisponível"
              : props.configured
                ? "Fluxo nas vias e trechos próximos ao trajeto"
                : "Dados de trânsito indisponíveis no momento"}
          </p>
        </div>
        <button
          className="icon-button"
          disabled={props.busy}
          onClick={props.onRefresh}
          aria-label="Atualizar trânsito"
        >
          <RefreshCw size={20} className={props.busy ? "spinning" : ""} />
        </button>
      </div>
      <label className="toggle-row">
        <span>
          <CarFront size={20} /> Mostrar trânsito no mapa
        </span>
        <input
          type="checkbox"
          checked={props.visible}
          disabled={!props.configured}
          onChange={(e) => props.onVisible(e.target.checked)}
        />
        <span className="toggle-track" />
      </label>
      <div className="traffic-legend">
        {(["free", "slow", "heavy", "closed"] as const).map((level) => (
          <span key={level}>
            <i style={{ background: trafficColors[level] }} />
            {trafficLabels[level]}
          </span>
        ))}
      </div>
      {props.report && (
        <>
          <h3 className="traffic-report-title">
            {trafficSummary(props.report)}
          </h3>
          <p className="traffic-timestamp">
            Consulta {formatTime(props.report.fetched_at)} · atualização a cada
            minuto
          </p>
          <div className="traffic-samples">
            {props.report.samples.map((sample, i) => {
              const known = freshTrafficSample(sample),
                flow = sample.flow;
              return (
                <div className="traffic-sample-row" key={i}>
                  <span
                    className="traffic-indicator"
                    style={{
                      background:
                        known && flow
                          ? trafficColors[flow.severity]
                          : "#627888",
                    }}
                  />
                  <div>
                    <strong>
                      {sample.distance_m === 0
                        ? "Início da rota"
                        : `${formatDistance(sample.distance_m)} do início`}
                    </strong>
                    <small>
                      {known && flow
                        ? trafficLabels[flow.severity]
                        : "Sem dados recentes neste trecho"}
                    </small>
                  </div>
                  {known && flow && (
                    <span className="traffic-speed">
                      {flow.road_closure ? (
                        <AlertTriangle size={18} />
                      ) : (
                        <>
                          <strong>
                            {Math.round(flow.current_speed_kmh)}{" "}
                            <small>km/h</small>
                          </strong>
                          <small>
                            livre: {Math.round(flow.free_flow_speed_kmh)} km/h
                          </small>
                        </>
                      )}
                    </span>
                  )}
                </div>
              );
            })}
          </div>
        </>
      )}
      <p className="traffic-detail-note">
        A cobertura varia por via. As consultas usam o segmento TomTom mais
        próximo do ponto; vias paralelas podem ter condições diferentes. A
        previsão de chegada continua sendo a estimativa OSRM, sem correção pelo
        trânsito.
      </p>
      <a
        className="radar-source"
        href="https://www.tomtom.com/traffic-index/"
        target="_blank"
        rel="noreferrer"
      >
        Dados de trânsito © TomTom ↗
      </a>
    </Modal>
  );
}
