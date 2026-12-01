export interface Coordinate {
  lat: number;
  lon: number;
}
// Situação do lugar na hora estimada de chegada, calculada pelo back-end (#30).
export type PlaceStatus =
  | "ABERTO_24H"
  | "VIÁVEL"
  | "FECHANDO_EM_BREVE"
  | "FECHADO"
  | "DESCONHECIDO";

export type LeadMinutes = 0 | 5 | 10 | 15 | 30 | 60;

export interface Place {
  id?: string;
  name: string;
  address: string;
  position: Coordinate;
  // Só a busca pela lupa (GET /api/places) traz tempo de trajeto e situação.
  duration_s?: number;
  status?: PlaceStatus;
}

export interface WeatherData {
  temperature_c: number;
  code: number;
  condition: string;
  precipitation_mm: number;
  // Chuva ativa segundo o backend: precipitação medida no intervalo.
  raining: boolean;
  interval_s: number;
  visibility_m: number | null;
  visibility_at: string | null;
  is_day: boolean;
  at: string;
  source: string;
  // Fontes que opinaram sobre a chuva e o resultado do consenso do backend.
  rain_sources?: string[];
  rain_consensus?: "observed" | "agree" | "disagree" | "single";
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

export interface RouteSelection {
  avoid_rain: boolean;
  alternatives_evaluated: number;
  selected_index: number;
  avoided_rain: boolean;
  avoided_closure: boolean;
  closed_segments: number;
  rain_points: number;
  unknown_points: number;
  total_rain_rate_mmh: number;
}
export interface Journey {
  traffic?: TrafficReport;
  route: RoadRoute;
  weather: WeatherSample[];
  partial: boolean;
  generated_at: string;
  route_selection?: RouteSelection;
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

export interface Appointment {
  id: string;
  title: string;
  origin?: Coordinate;
  origin_label?: string;
  destination: Coordinate;
  destination_label?: string;
  destination_name?: string;
  event_time: string;
  is_outdoor: boolean;
  departure_notified: boolean;
  weather_notified: boolean;
  snooze_until?: string | null;
  weather_snooze_until?: string | null;
  created_at: string;
  lead_minutes: LeadMinutes;
}

export interface AppNotification {
  id: string;
  appointment_id: string;
  type: "departure" | "weather";
  title: string;
  message: string;
  created_at: string;
}

export interface CreateAppointmentInput {
  title: string;
  origin: Coordinate;
  origin_label?: string;
  destination: Coordinate;
  destination_label?: string;
  event_time: string;
  is_outdoor: boolean;
  lead_minutes: LeadMinutes;
}