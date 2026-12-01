import { describe, expect, it } from "vitest";
import { hasStatus, sortPlaces, statusLabel } from "./placeStatus";
import type { Place } from "../types";

const origin = { lat: -15.7486, lon: -47.886 };
const place = (
  name: string,
  metresNorth: number,
  duration_s?: number,
  status?: Place["status"],
) =>
  ({
    name,
    address: "",
    position: { lat: origin.lat + metresNorth / 111_195, lon: origin.lon },
    duration_s,
    status,
  }) as Place;
const names = (places: Place[]) =>
  sortPlaces(places, origin).map((p) => p.name);

describe("place ranking", () => {
  it("shows unknown hours first only when closer than the nearest open place", () => {
    expect(
      names([
        place("fechada 50 m", 50, 30, "FECHADO"),
        place("sem horario 900 m", 900, 300),
        // Nearer first even though the drive takes longer (one-way streets).
        place("aberta 670 m", 670, 100, "ABERTO_24H"),
        place("fecha logo 200 m", 200, 60, "FECHANDO_EM_BREVE"),
        place("aberta 330 m", 330, 120, "VIÁVEL"),
        place("sem horario 110 m", 110, 240),
      ]),
    ).toEqual([
      "sem horario 110 m",
      "aberta 330 m",
      "aberta 670 m",
      "fecha logo 200 m",
      "sem horario 900 m",
      "fechada 50 m",
    ]);
  });

  it("leads with unknown hours, nearest first, when nothing is known open", () => {
    expect(
      names([
        place("sem horario 500 m", 500),
        place("fechada 100 m", 100, undefined, "FECHADO"),
        place("sem horario 200 m", 200),
      ]),
    ).toEqual(["sem horario 200 m", "sem horario 500 m", "fechada 100 m"]);
  });

  it("shows a status only for establishments, unknown hours included", () => {
    expect(hasStatus("VIÁVEL")).toBe(true);
    expect(hasStatus("DESCONHECIDO")).toBe(true);
    // Addresses and regions come from the server without a status.
    expect(hasStatus(undefined)).toBe(false);
    expect(hasStatus("")).toBe(false);
  });

  it("says when the hours are unknown", () => {
    expect(statusLabel("DESCONHECIDO")).toBe("Horário não informado");
    expect(statusLabel(undefined)).toBe("Horário não informado");
  });
});
