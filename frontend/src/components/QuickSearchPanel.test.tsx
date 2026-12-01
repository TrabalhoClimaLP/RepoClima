// @vitest-environment jsdom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, describe, expect, it, vi } from "vitest";
import { QuickSearchPanel } from "./QuickSearchPanel";
import type { Place } from "../types";

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

let container: HTMLDivElement | null = null;
let root: Root | null = null;

afterEach(() => {
  if (root) {
    act(() => root?.unmount());
    root = null;
  }
  container?.remove();
  container = null;
  vi.restoreAllMocks();
});

const samplePlaces: Place[] = [
  {
    id: "N1",
    name: "Drogaria Viável",
    address: "CLS 102",
    position: { lat: -15.794, lon: -47.883 },
    duration_s: 240,
    status: "VIÁVEL",
  },
  {
    id: "N2",
    name: "Farmácia Fechada",
    address: "CLS 104",
    position: { lat: -15.798, lon: -47.886 },
    duration_s: 480,
    status: "FECHADO",
  },
];

function renderPanel(props: React.ComponentProps<typeof QuickSearchPanel>) {
  if (!container) {
    container = document.createElement("div");
    document.body.appendChild(container);
    root = createRoot(container);
  }
  act(() => {
    root!.render(<QuickSearchPanel {...props} />);
  });
  return container;
}

describe("QuickSearchPanel", () => {
  it("atualiza o raio de proximidade e exibe a contagem de estabelecimentos alcançáveis", async () => {
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValue({
      ok: true,
      json: async () => samplePlaces,
    } as Response);

    const onRadiusChange = vi.fn();
    const onResults = vi.fn();
    const baseProps = {
      center: { lat: -15.7939, lon: -47.8828 },
      radiusM: 3000,
      onRadiusChange,
      results: [] as Place[],
      onResults,
      onlyReachable: true,
      onOnlyReachableChange: vi.fn(),
      onClose: vi.fn(),
    };

    const host = renderPanel(baseProps);

    const button5Km = Array.from(host.querySelectorAll("button")).find(
      (btn) => btn.textContent?.trim() === "5 km",
    );
    expect(button5Km).toBeTruthy();

    await act(async () => {
      button5Km!.click();
    });

    expect(onRadiusChange).toHaveBeenCalledWith(5000);
    expect(fetchMock).toHaveBeenCalledWith(
      expect.stringContaining(
        "/api/places/nearby?q=farmacia&lat=-15.7939&lon=-47.8828&radius=5000",
      ),
      expect.any(Object),
    );
    expect(onResults).toHaveBeenCalledWith(samplePlaces);

    renderPanel({ ...baseProps, radiusM: 5000, results: samplePlaces });

    expect(host.textContent).toContain("1 de 2 abertos na sua chegada");

    const clearBtn = Array.from(host.querySelectorAll("button")).find(
      (btn) => btn.textContent?.trim() === "Limpar mapa",
    );
    expect(clearBtn).toBeTruthy();

    act(() => {
      clearBtn!.click();
    });
    expect(onResults).toHaveBeenCalledWith([]);
  });
});
