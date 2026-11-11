import type { GPSPosition, Journey } from "../types";
import { distance, indexRoute, routeProgress } from "./navigation";

// Keep the vehicle near the lower edge of the usable map, above the dashboard.
// Unlike persistent map padding, this offset does not survive a camera change.
export function chaseCameraLayout(height: number, dashboardHeight: number) {
  const top = Math.min(145, height * 0.23);
  const bottom = Math.max(top + 70, height - dashboardHeight - 30);
  const anchorY = top + (bottom - top) * 0.75;
  return {
    pitch: 57,
    zoom: 16.25,
    offset: [0, anchorY - height / 2] as [number, number],
  };
}

export function navigationHeading(
  position: GPSPosition,
  journey: Journey | null,
  previous: number,
) {
  let heading = previous;
  if (
    position.heading !== null &&
    Number.isFinite(position.heading) &&
    (position.speed === null || position.speed > 0.8)
  ) {
    heading = position.heading;
  } else if (journey) {
    const projected = routeProgress(
      position,
      journey.route,
      indexRoute(journey.route),
    );
    if (projected.distanceM < 100) heading = projected.bearing;
  }
  // Take the short turn across north, rather than spinning through 360 degrees.
  return previous + ((heading - previous + 540) % 360) - 180;
}

// A straight, dashed access guide is distinct from a calculated road route.
// It never relocates the GPS fix or advances road maneuvers before joining it.
export function accessToRoad(
  journey: Journey | null,
  position: GPSPosition | null,
) {
  const access = journey?.route.origin_access;
  if (!access || !position || access.distance_m < 45) return null;
  const meters = distance(position, access.road_position);
  if (
    meters < 35 ||
    distance(position, access.requested) > access.distance_m + 200
  )
    return null;
  const projected = routeProgress(
    position,
    journey!.route,
    indexRoute(journey!.route),
  );
  if (projected.distanceM < 35 || projected.alongM > 100) return null;
  return { ...access, remaining_m: meters };
}
