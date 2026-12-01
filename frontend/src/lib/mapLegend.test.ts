import { describe, expect, it } from "vitest";
import {
  RAIN_LEGEND_ITEMS,
  TRAFFIC_LEGEND_ITEMS,
  legendSummary,
} from "./mapLegend";
import { radarColorStrength } from "./radarMask";
import { trafficColors, trafficLabels } from "./traffic";

describe("unified map legend", () => {
  it("matches TomTom traffic line colors and labels", () => {
    expect(TRAFFIC_LEGEND_ITEMS.map((item) => item.level)).toEqual([
      "free",
      "slow",
      "heavy",
      "closed",
    ]);
    for (const item of TRAFFIC_LEGEND_ITEMS) {
      expect(item.color).toBe(trafficColors[item.level]);
      expect(item.label).toBe(trafficLabels[item.level]);
    }
  });

  it("aligns translucent rain tiers with the radarMask rain threshold", () => {
    const weak = RAIN_LEGEND_ITEMS.find((item) => item.id === "weak_echo");
    expect(weak).toBeDefined();
    expect(weak!.activeRain).toBe(false);
    expect(radarColorStrength(...weak!.rgb, 190)).toBe(0);

    const active = RAIN_LEGEND_ITEMS.filter((item) => item.activeRain);
    const strengths = active.map((item) =>
      radarColorStrength(...item.rgb, 255),
    );
    expect(strengths[0]).toBeGreaterThan(0);
    for (let i = 1; i < strengths.length; i++) {
      expect(strengths[i]).toBeGreaterThan(strengths[i - 1]);
    }
  });

  it("summarizes live, historical, hidden and error states for both layers", () => {
    const frame = { time: 1_794_394_800, path: "/v2/radar/live" };

    const live = legendSummary({
      radarFrame: frame,
      radarVisible: true,
      radarLive: true,
      radarError: false,
      trafficConfigured: true,
      trafficVisible: true,
      trafficError: false,
    });
    expect(live.radarText).toMatch(/^Chuva · /);
    expect(live.radarMuted).toBe(false);
    expect(live.trafficText).toBe("Trânsito");
    expect(live.trafficActive).toBe(true);

    const historical = legendSummary({
      radarFrame: frame,
      radarVisible: true,
      radarLive: false,
      radarError: false,
      trafficConfigured: true,
      trafficVisible: false,
      trafficError: false,
    });
    expect(historical.radarText).toMatch(/^Histórico · /);
    expect(historical.radarMuted).toBe(true);
    expect(historical.trafficText).toBe("Trânsito oculto");
    expect(historical.trafficActive).toBe(false);

    const unavailable = legendSummary({
      radarFrame: null,
      radarVisible: true,
      radarLive: false,
      radarError: true,
      trafficConfigured: false,
      trafficVisible: true,
      trafficError: false,
    });
    expect(unavailable.radarText).toBe("Radar indisponível");
    expect(unavailable.radarMuted).toBe(true);
    expect(unavailable.trafficText).toBe("Trânsito off");
    expect(unavailable.trafficMuted).toBe(true);
  });
});