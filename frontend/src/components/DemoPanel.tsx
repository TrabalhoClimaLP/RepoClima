import { Modal } from "./Modal";
import {
  DEMO_OFF,
  DEMO_PRESETS,
  setDemoOptions,
  useDemoOptions,
  type DemoOptions,
} from "../lib/demo";
import { demoDetour, demoRestart } from "../lib/demoGps";

function Choice<K extends keyof DemoOptions>({
  label,
  field,
  choices,
}: {
  label: string;
  field: K;
  choices: [DemoOptions[K], string][];
}) {
  const value = useDemoOptions()[field];
  return (
    <fieldset className="demo-group">
      <legend>{label}</legend>
      <div className="demo-choices">
        {choices.map(([choice, text]) => (
          <button
            type="button"
            key={String(choice)}
            className={`legend-chip ${value === choice ? "active" : ""}`}
            aria-pressed={value === choice}
            onClick={() => setDemoOptions({ [field]: choice })}
          >
            {text}
          </button>
        ))}
      </div>
    </fieldset>
  );
}

// Demonstration mode: simulate real situations (rain on part of the route, a
// storm, traffic, closed shops, a moving car) to test and record the app.
export function DemoPanel({ onClose }: { onClose: () => void }) {
  const { drive } = useDemoOptions();
  return (
    <Modal title="Modo demonstração" onClose={onClose}>
      <p className="demo-intro">
        Simula situações reais para testar e gravar o app. Vale para a próxima
        consulta: refaça a busca ou a rota depois de mudar.
      </p>
      <fieldset className="demo-group">
        <legend>Cenários prontos</legend>
        <div className="demo-choices">
          {DEMO_PRESETS.map((preset) => (
            <button
              type="button"
              key={preset.label}
              className="legend-chip"
              onClick={() => setDemoOptions({ ...DEMO_OFF, ...preset.options })}
            >
              {preset.label}
            </button>
          ))}
        </div>
      </fieldset>
      <Choice
        label="Clima na rota"
        field="weather"
        choices={[
          ["real", "Real"],
          ["rain", "Chuva em toda a rota"],
          ["rain-middle", "Chuva só no meio"],
          ["rain-destination", "Chuva só no destino"],
          ["storm", "Tempestade no meio da rota"],
          ["disagree", "Previsão diverge do radar"],
          ["unknown", "Sem dados de clima"],
          ["dry", "Tempo seco"],
        ]}
      />
      <Choice
        label="Trânsito na rota"
        field="traffic"
        choices={[
          ["real", "Real"],
          ["slow", "Lentidão num trecho"],
          ["heavy", "Trânsito intenso num trecho"],
          ["closed", "Via fechada num trecho"],
          ["rush", "Hora do rush"],
          ["eixao", "Eixão fechado (desvio real)"],
        ]}
      />
      <Choice
        label="Lugares na busca"
        field="places"
        choices={[
          ["real", "Real"],
          ["open", "Todos abertos"],
          ["closing", "Fechando logo"],
          ["closed", "Fechados na chegada"],
          ["mixed", "Situações variadas"],
        ]}
      />
      <Choice
        label="GPS"
        field="drive"
        choices={[
          [false, "Real"],
          [true, "Simular trajeto"],
        ]}
      />
      {drive && (
        <>
          <p className="demo-intro">
            Ligue antes de iniciar o trajeto: o carro parte do início da rota e
            anda sozinho a cerca de 50 km/h.
          </p>
          <div className="demo-choices">
            <button type="button" className="legend-chip" onClick={demoRestart}>
              Voltar ao início da rota
            </button>
            <button type="button" className="legend-chip" onClick={demoDetour}>
              Desviar da rota
            </button>
          </div>
        </>
      )}
      <button
        type="button"
        className="text-button"
        onClick={() => setDemoOptions(DEMO_OFF)}
      >
        Voltar tudo ao real
      </button>
    </Modal>
  );
}
