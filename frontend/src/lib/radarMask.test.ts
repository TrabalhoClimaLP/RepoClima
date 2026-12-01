import { describe, expect, it } from "vitest";
import {
  maskedStreak,
  radarAlpha,
  radarColorStrength,
  radarTilePosition,
  rainAppearance,
} from "./radarMask";

describe("rain follows radar geography, not GPS weather", () => {
  it("resolves visible coordinates and longitude wrapping into the same tile", () => {
    expect(radarTilePosition(-47.88, -15.79, 7)?.key).toBe("7/46/69");
    expect(radarTilePosition(312.12, -15.79, 7)?.key).toBe("7/46/69");
    expect(radarTilePosition(0, 90, 7)).toBeNull();
  });
  it("treats transparent and missing radar pixels as no animation mask", () => {
    const pixels = {
      width: 2,
      height: 1,
      data: new Uint8ClampedArray([0, 163, 224, 0, 0, 163, 224, 255]),
    };
    expect(radarAlpha(pixels, 0.1, 0.5)).toBe(0);
    expect(radarAlpha(pixels, 0.8, 0.5)).toBe(1);
    expect(radarAlpha(null, 0.8, 0.5)).toBe(0);
  });
  it("clips complete streak sections at the edge of the rainy patch", () => {
    const segments = maskedStreak(10, 0, 12, (_x, y) => (y < 6 ? 1 : 0));
    expect(segments.length).toBeGreaterThan(0);
    expect(segments.every((s) => s[1] < 6 && s[3] < 6)).toBe(true);
    expect(maskedStreak(10, 0, 12, () => 0)).toHaveLength(0);
  });
  it("renders light rain much more subtly than heavy rain using the actual palette", () => {
    const light = radarColorStrength(136, 221, 238, 255),
      heavy = radarColorStrength(255, 68, 0, 255);
    expect(light).toBeLessThan(heavy / 5);
    expect(rainAppearance(light).density).toBeLessThan(
      rainAppearance(heavy).density / 3,
    );
    expect(rainAppearance(light).opacity).toBeLessThan(0.1);
    expect(rainAppearance(heavy).length).toBeLessThan(10);
    expect(rainAppearance(0).density).toBe(0);
    expect(radarColorStrength(255, 68, 0, 0)).toBe(0);
    // Bege claro já é garoa; os cinzas (eco que não chega ao chão) não geram gotas.
    expect(radarColorStrength(222, 208, 151, 190)).toBeGreaterThan(0);
    expect(radarColorStrength(130, 123, 105, 73)).toBe(0);
    expect(radarColorStrength(99, 97, 89, 200)).toBe(0);
  });
});
