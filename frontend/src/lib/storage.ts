import type { Place } from "../types";

// Validate persisted data because localStorage may contain an older app version.
export function readPlaces(key: "saved" | "recent"): Place[] {
  try {
    const data: unknown = JSON.parse(
      localStorage.getItem(`repoclima:${key}`) ?? "[]",
    );
    if (!Array.isArray(data)) return [];
    return data
      .filter(
        (p): p is Place =>
          typeof p?.name === "string" &&
          typeof p?.address === "string" &&
          Number.isFinite(p?.position?.lat) &&
          Number.isFinite(p?.position?.lon) &&
          Math.abs(p.position.lat) <= 85 &&
          Math.abs(p.position.lon) <= 180,
      )
      .slice(0, 30);
  } catch {
    return [];
  }
}
export const samePlace = (a: Place, b: Place) =>
  Math.abs(a.position.lat - b.position.lat) < 0.0001 &&
  Math.abs(a.position.lon - b.position.lon) < 0.0001;
export function writePlaces(key: "saved" | "recent", places: Place[]) {
  try {
    localStorage.setItem(
      `repoclima:${key}`,
      JSON.stringify(places.slice(0, 30)),
    );
  } catch {
    /* Navigation still works when storage is disabled. */
  }
}
