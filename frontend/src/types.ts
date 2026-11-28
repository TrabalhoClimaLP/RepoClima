export interface Coordinate {
  lat: number;
  lon: number;
}
export type PlaceStatus =
  | "ABERTO_24H"
  | "VIÁVEL"
  | "FECHANDO_EM_BREVE"
  | "FECHADO"
  | "DESCONHECIDO";
export interface Place {
  id?: string;
  name: string;
  address: string;
  position: Coordinate;
  duration_s?: number;
  status?: PlaceStatus;
}
export interface DayHours {
  day: string;
  closed: boolean;
  hours: string[];
}
export interface PlaceDetails {
  id: string;
  name: string;
  address: string;
  position: Coordinate;
  opening_hours: string;
  schedule: DayHours[];
  status: PlaceStatus;
  phone?: string;
  website?: string;
}
export interface WeatherData {
  temperature_c: number;
  code: number;
  condition: string;
  precipitation_mm: number;
  interval_s: number;
  visibility_m: number | null;
  visibility_at: string | null;
  is_day: boolean;
  at: string;
  source: string;
}
export interface WeatherSample {
  position: Coordinate;
  distance_m: number;
  weather: WeatherData | null;
  error?: string;
}
export interface Maneuver {
  position: Coordinate;
  type: string;
  modifier: string;
  exit?: number;
  road: string;
  distance_m: number;
  duration_s: number;
  along_m: number;
}
export interface RoadRoute {
  origin_access?: {
    requested: Coordinate;
    road_position: Coordinate;
    distance_m: number;
    name: string;
  };
  geometry: { type: "LineString"; coordinates: [number, number][] };
  distance_m: number;
  duration_s: number;
  steps: Maneuver[];
}
export interface Journey {
  traffic?: TrafficReport;
  route: RoadRoute;
  weather: WeatherSample[];
  partial: boolean;
  generated_at: string;
}
export interface RadarFrame {
  time: number;
  path: string;
}
export interface Radar {
  host: string;
  generated: number;
  radar: { past: RadarFrame[] };
}
export interface GPSPosition extends Coordinate {
  accuracy: number;
  heading: number | null;
  speed: number | null;
  timestamp: number;
}
export type Screen = "home" | "preview" | "driving" | "arrived";

export interface TrafficInput {
  position: Coordinate;
  distance_m: number;
}
export interface TrafficFlow {
  current_speed_kmh: number;
  free_flow_speed_kmh: number;
  current_travel_time_s: number;
  free_flow_travel_time_s: number;
  confidence: number;
  road_closure: boolean;
  severity: "free" | "slow" | "heavy" | "closed";
  geometry: { type: "LineString"; coordinates: [number, number][] };
  queried_at: string;
}
export interface TrafficSample extends TrafficInput {
  flow: TrafficFlow | null;
  error?: string;
}
export interface TrafficReport {
  provider: "TomTom";
  status: "available" | "partial" | "unavailable" | "not_configured";
  samples: TrafficSample[];
  fetched_at: string;
}
export interface TrafficStatus {
  configured: boolean;
  provider: string;
  tiles: string;
  attribution: string;
}
