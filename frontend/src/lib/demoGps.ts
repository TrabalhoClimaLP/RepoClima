import { demoEnabled, demoOptions, demoRoute } from "./demo";

// Simulated GPS for the demonstration mode: drives along the planned route at
// about 50 km/h, so driving mode, voice and rerouting can be shown indoors.
const START = { lat: -15.7486, lon: -47.886 }; // SQN 111
const SPEED_MS = 14;
const EARTH_M = 6_371_008.8;

let here = { ...START };
let detourTicks = 0;
let seenRoute: number[][] | null = null;

const simulating = () => demoEnabled() && demoOptions().drive;

function metres(
  a: { lat: number; lon: number },
  b: { lat: number; lon: number },
) {
  const rad = Math.PI / 180;
  const x = (b.lon - a.lon) * rad * Math.cos(((a.lat + b.lat) / 2) * rad);
  const y = (b.lat - a.lat) * rad;
  return Math.hypot(x, y) * EARTH_M;
}

// Moves `here` SPEED_MS metres further along the current route, starting from
// the route point closest to where the car is (the route may have changed).
function step() {
  if (detourTicks > 0) {
    detourTicks--;
    here = {
      lat: here.lat,
      lon: here.lon + 25 / (111_320 * Math.cos((here.lat * Math.PI) / 180)),
    };
    return;
  }
  const route = demoRoute();
  if (!route || route.length < 2) return;
  // A new route that starts far from the car (planned from somewhere else)
  // puts the car at its start; a reroute starts where the car already is.
  if (route !== seenRoute) {
    seenRoute = route;
    const start = { lat: route[0][1], lon: route[0][0] };
    if (metres(here, start) > 300) here = start;
  }
  let nearest = 0;
  for (let i = 1; i < route.length; i++)
    if (
      metres(here, { lat: route[i][1], lon: route[i][0] }) <
      metres(here, { lat: route[nearest][1], lon: route[nearest][0] })
    )
      nearest = i;
  let left = SPEED_MS;
  let point = { ...here };
  for (let i = nearest + 1; i < route.length && left > 0; i++) {
    const next = { lat: route[i][1], lon: route[i][0] };
    const d = metres(point, next);
    if (d >= left) {
      const f = left / d;
      point = {
        lat: point.lat + (next.lat - point.lat) * f,
        lon: point.lon + (next.lon - point.lon) * f,
      };
      left = 0;
    } else {
      point = next;
      left -= d;
    }
  }
  here = point;
}

const position = (): GeolocationPosition =>
  ({
    coords: {
      latitude: here.lat,
      longitude: here.lon,
      accuracy: 5,
      altitude: null,
      altitudeAccuracy: null,
      heading: null,
      speed: SPEED_MS,
    },
    timestamp: Date.now(),
  }) as GeolocationPosition;

// Leaves the route for a few seconds so the app shows a reroute.
export function demoDetour() {
  detourTicks = 6;
}
// Puts the car back at the start of the planned route.
export function demoRestart() {
  const route = demoRoute();
  here = route?.length ? { lat: route[0][1], lon: route[0][0] } : { ...START };
  detourTicks = 0;
}

export function installDemoGps() {
  const geo = navigator.geolocation;
  if (!geo || !demoEnabled()) return;
  const original = {
    get: geo.getCurrentPosition.bind(geo),
    watch: geo.watchPosition.bind(geo),
    clear: geo.clearWatch.bind(geo),
  };
  const timers = new Map<number, ReturnType<typeof setInterval>>();
  let nextId = 1_000_000;
  geo.getCurrentPosition = (success, error, opts) => {
    if (!simulating()) return original.get(success, error, opts);
    setTimeout(() => success(position()), 50);
  };
  geo.watchPosition = (success, error, opts) => {
    if (!simulating()) return original.watch(success, error, opts);
    const id = nextId++;
    setTimeout(() => success(position()), 50);
    timers.set(
      id,
      setInterval(() => {
        step();
        success(position());
      }, 1000),
    );
    return id;
  };
  geo.clearWatch = (id) => {
    const timer = timers.get(id);
    if (timer === undefined) return original.clear(id);
    clearInterval(timer);
    timers.delete(id);
  };
}
