import {
  Bookmark,
  CalendarClock,
  CarFront,
  History,
  Info,
  Radar,
  RotateCcw,
  Search,
  Trash2,
} from "lucide-react";
import { Modal } from "./Modal";

export function AppMenu({
  onClose,
  onSearch,
  onSaved,
  onRecent,
  onRadar,
  onTraffic,
  onAbout,
  onClearHistory,
  onResetFilters,
  onAppointments,
  alertCount,
  recentCount,
}: {
  onClose: () => void;
  onSearch: () => void;
  onSaved: () => void;
  onRecent: () => void;
  onRadar: () => void;
  onTraffic: () => void;
  onAbout: () => void;
  onClearHistory: () => void;
  onResetFilters: () => void;
  onAppointments: () => void;
  alertCount: number;
  recentCount: number;
}) {
  const open = (action: () => void) => {
    onClose();
    action();
  };
  return (
    <Modal title="Menu do RepoClima" onClose={onClose} drawer>
      <p className="menu-intro">Seu próximo caminho começa aqui.</p>
      <nav className="drawer-links" aria-label="Atalhos do aplicativo">
        <button onClick={() => open(onSearch)}>
          <Search size={20} />
          Buscar destino
        </button>
        <button onClick={() => open(onAppointments)}>
          <CalendarClock size={20} />
          Compromissos e alertas{" "}
          {alertCount > 0 && <span>{alertCount}</span>}
        </button>
        <button onClick={() => open(onSaved)}>
          <Bookmark size={20} />
          Meus lugares
        </button>
        <button onClick={() => open(onRecent)}>
          <History size={20} />
          Destinos recentes <span>{recentCount}</span>
        </button>
        <button onClick={() => open(onRadar)}>
          <Radar size={20} />
          Radar de chuva
        </button>
        <button onClick={() => open(onTraffic)}>
          <CarFront size={20} />
          Trânsito ao vivo
        </button>
        <button onClick={() => open(onAbout)}>
          <Info size={20} />
          Sobre o RepoClima
        </button>
      </nav>
      <div className="drawer-data">
        <h3>Dados deste navegador</h3>
        <p>
          Histórico e preferências ficam neste dispositivo. Os lugares salvos
          têm sua própria lista.
        </p>
        <button
          className="text-button"
          disabled={!recentCount}
          onClick={onClearHistory}
        >
          <Trash2 size={18} />
          Limpar histórico
        </button>
        <button className="text-button" onClick={onResetFilters}>
          <RotateCcw size={18} />
          Restaurar filtros
        </button>
      </div>
    </Modal>
  );
}
