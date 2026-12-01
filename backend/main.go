// RepoClima: an HTTP API for road routes with current weather along the way.
// It uses only the standard library. Live traffic optionally uses a TomTom key.
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const userAgent = "RepoClima/1.0 (+https://github.com/TrabalhoClimaLP/RepoClima)"

type Coordinate struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

func (c Coordinate) valid() bool {
	return !math.IsNaN(c.Lat) && !math.IsNaN(c.Lon) && !math.IsInf(c.Lat, 0) && !math.IsInf(c.Lon, 0) && c.Lat >= -85 && c.Lat <= 85 && c.Lon >= -180 && c.Lon <= 180
}

type RouteRequest struct {
	Origin      *Coordinate  `json:"origin"`
	Destination *Coordinate  `json:"destination"`
	Points      []Coordinate `json:"points,omitempty"`
	Samples     int          `json:"samples,omitempty"`
	AvoidRain   bool         `json:"avoid_rain,omitempty"`
}

// GeoJSON uses [longitude, latitude], while the API's named coordinates use lat/lon.
type Geometry struct {
	Type        string      `json:"type"`
	Coordinates [][]float64 `json:"coordinates"`
}
type Maneuver struct {
	Position  Coordinate `json:"position"`
	Type      string     `json:"type"`
	Modifier  string     `json:"modifier"`
	Exit      int        `json:"exit,omitempty"`
	Road      string     `json:"road"`
	DistanceM float64    `json:"distance_m"`
	DurationS float64    `json:"duration_s"`
	AlongM    float64    `json:"along_m"`
}
type Route struct {
	Geometry     Geometry    `json:"geometry"`
	DistanceM    float64     `json:"distance_m"`
	DurationS    float64     `json:"duration_s"`
	Steps        []Maneuver  `json:"steps"`
	OriginAccess *RoadAccess `json:"origin_access,omitempty"`
}

// The GPS fix remains unchanged. Routing starts on a real drivable segment.
type RoadAccess struct {
	Requested    Coordinate `json:"requested"`
	RoadPosition Coordinate `json:"road_position"`
	DistanceM    float64    `json:"distance_m"`
	Name         string     `json:"name"`
}
type WeatherData struct {
	TemperatureC    float64    `json:"temperature_c"`
	Code            int        `json:"code"`
	Condition       string     `json:"condition"`
	PrecipitationMM float64    `json:"precipitation_mm"`
	Raining         bool       `json:"raining"`
	IntervalS       int        `json:"interval_s"`
	VisibilityM     *float64   `json:"visibility_m"`
	VisibilityAt    *time.Time `json:"visibility_at"`
	IsDay           bool       `json:"is_day"`
	At              time.Time  `json:"at"`
	Source          string     `json:"source"`
	// Fontes que opinaram sobre a chuva e o resultado: agree, disagree ou single.
	RainSources   []string `json:"rain_sources"`
	RainConsensus string   `json:"rain_consensus"`
}
type WeatherSample struct {
	Position  Coordinate   `json:"position"`
	DistanceM float64      `json:"distance_m"`
	Weather   *WeatherData `json:"weather"`
	Error     string       `json:"error,omitempty"`
}
type RouteResponse struct {
	Route          Route           `json:"route"`
	Weather        []WeatherSample `json:"weather"`
	Partial        bool            `json:"partial"`
	GeneratedAt    time.Time       `json:"generated_at"`
	Traffic        *TrafficReport  `json:"traffic,omitempty"`
	RouteSelection *RouteSelection `json:"route_selection,omitempty"`
}
type Place struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	Address      string     `json:"address"`
	Position     Coordinate `json:"position"`
	DurationS    *float64   `json:"duration_s,omitempty"`
	Status       string     `json:"status"`
	OpeningHours string     `json:"-"`
}
type RadarFrame struct {
	Time int64  `json:"time"`
	Path string `json:"path"`
}
type Radar struct {
	Host      string `json:"host"`
	Generated int64  `json:"generated"`
	Radar     struct {
		Past []RadarFrame `json:"past"`
	} `json:"radar"`
}
type weatherCacheEntry struct {
	data    WeatherData
	expires time.Time
}
type placeCacheEntry struct {
	places  []Place
	expires time.Time
}

type API struct {
	suggestions                                 *placeSuggestions
	traffic                                     *TrafficClient
	appointments                                *AppointmentStore
	http                                        *http.Client
	osrmURL, weatherURL, geocodingURL, radarURL string
	workers                                     int
	slots                                       chan struct{} // Global cap, including requests from multiple users.
	weatherMu                                   sync.Mutex
	weatherCache                                map[string]weatherCacheEntry
	metURL                                      string
	metCache                                    map[string]metForecast
	metPending                                  map[string]chan struct{}
	weatherTimeout                              time.Duration
	searchMu                                    sync.Mutex
	nextSearch                                  time.Time
	placesCache                                 map[string]placeCacheEntry
	radarMu                                     sync.Mutex
	radarCache                                  *Radar
	radarExpires                                time.Time
	now                                         func() time.Time
}

func newAPI() *API {
	a := &API{
		suggestions: newPlaceSuggestions(),
		http:        &http.Client{Timeout: 10 * time.Second}, workers: 4, slots: make(chan struct{}, 8),
		osrmURL: env("OSRM_URL", "https://router.project-osrm.org"), weatherURL: env("WEATHER_URL", "https://api.open-meteo.com"),
		geocodingURL: env("GEOCODING_URL", "https://nominatim.openstreetmap.org"), radarURL: env("RADAR_URL", "https://api.rainviewer.com/public/weather-maps.json"),
		weatherCache: make(map[string]weatherCacheEntry), placesCache: make(map[string]placeCacheEntry),
		metURL: env("MET_URL", "https://api.met.no"), metCache: make(map[string]metForecast), metPending: make(map[string]chan struct{}),
		weatherTimeout: 8 * time.Second,
	}
	a.traffic = newTrafficClient(a)

	store, err := newAppointmentStore(env("APPOINTMENTS_FILE", filepath.Join("data", "appointments.json")))

	if err != nil {
		log.Fatalf("erro ao iniciar armazenamento de compromissos: %v", err)
	}
	a.appointments = store

	return a
}
func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func main() {
	if err := loadLocalEnv(".env.local"); err != nil {
		log.Fatal(err)
	}
	addr := flag.String("addr", env("ADDR", "127.0.0.1:8080"), "HTTP listen address")
	webDir := flag.String("web", env("WEB_DIR", "../frontend/dist"), "directory of the built frontend")
	flag.Parse()
	api := newAPI()
	server := &http.Server{Addr: *addr, Handler: api.handler(*webDir), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 40 * time.Second, IdleTimeout: 60 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	api.startAppointmentScheduler(ctx, defaultCheckInterval)
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	log.Printf("RepoClima API: http://%s", *addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
func (a *API) handler(webDir string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) { respond(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("POST /api/route-weather", a.routeWeather)
	mux.HandleFunc("GET /api/places", a.places)
	mux.HandleFunc("GET /api/places/{id}", a.placeDetails)
	mux.HandleFunc("GET /api/places/suggest", a.suggestPlaces)
	mux.HandleFunc("GET /api/weather", a.currentWeather)
	mux.HandleFunc("POST /api/weather/route", a.refreshRouteWeather)
	mux.HandleFunc("GET /api/radar", a.radar)
	mux.HandleFunc("GET /api/traffic/status", a.trafficStatus)
	mux.HandleFunc("POST /api/traffic/route", a.trafficRoute)
	mux.HandleFunc("GET /api/traffic/tiles/{z}/{x}/{tile}", a.trafficTile)
	mux.HandleFunc("POST /api/appointments", a.createAppointment)
	mux.HandleFunc("GET /api/appointments", a.listAppointments)
	mux.HandleFunc("DELETE /api/appointments/{id}", a.deleteAppointment)
	mux.HandleFunc("POST /api/appointments/{id}/snooze", a.snoozeAppointment)
	mux.HandleFunc("PATCH /api/appointments/{id}/origin", a.updateAppointmentOrigin)
	mux.HandleFunc("GET /api/notifications", a.listNotifications)
	mux.HandleFunc("DELETE /api/notifications/{id}", a.dismissNotification)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { fail(w, 404, "not_found", "Endpoint não encontrado.") })
	files := http.FileServer(http.Dir(webDir))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			fail(w, 405, "method_not_allowed", "Método não permitido.")
			return
		}
		if _, err := os.Stat(filepath.Join(webDir, "index.html")); err != nil {
			fail(w, 404, "frontend_not_built", "Inicie o frontend com npm run dev ou gere o build com npm run build.")
			return
		}
		files.ServeHTTP(w, r)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "geolocation=(self)")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		// Vite proxies /api in development; production is served from the same origin.
		origin := r.Header.Get("Origin")
		if origin != "" {
			parsed, err := url.Parse(origin)
			allowed := os.Getenv("ALLOWED_ORIGIN")
			if err != nil || (parsed.Host != r.Host && origin != allowed) {
				fail(w, 403, "origin_denied", "Origem não permitida.")
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(204)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
		defer cancel()
		mux.ServeHTTP(w, r.WithContext(ctx))
	})
}
func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func fail(w http.ResponseWriter, status int, code, message string) {
	respond(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]) != "application/json" {
		fail(w, 415, "content_type", "Envie application/json.")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(v); err != nil {
		fail(w, 400, "invalid_json", "Corpo JSON inválido.")
		return false
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		fail(w, 400, "invalid_json", "Envie um único objeto JSON.")
		return false
	}
	return true
}

// Provider calls always inherit cancellation and have a bounded response size.
func (a *API) get(ctx context.Context, address string, result any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	response, err := a.http.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return fmt.Errorf("provider HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, (8<<20)+1))
	if err != nil {
		return err
	}
	if len(data) > 8<<20 {
		return errors.New("provider response too large")
	}
	return json.Unmarshal(data, result)
}
func (r RouteRequest) coordinates() ([]Coordinate, error) {
	points := r.Points
	if len(points) > 0 {
		if r.Origin != nil || r.Destination != nil {
			return nil, errors.New("Use origin/destination ou points, sem misturar os formatos.")
		}
	} else {
		if r.Origin == nil || r.Destination == nil {
			return nil, errors.New("Informe origin e destination.")
		}
		points = []Coordinate{*r.Origin, *r.Destination}
	}
	if len(points) < 2 || len(points) > 25 {
		return nil, errors.New("Informe entre 2 e 25 pontos.")
	}
	for i, p := range points {
		if !p.valid() {
			return nil, errors.New("Coordenadas inválidas. Use lat entre -85 e 85 e lon entre -180 e 180.")
		}
		if i > 0 && distance(points[i-1], p) < 1 {
			return nil, errors.New("Escolha pontos consecutivos diferentes.")
		}
	}
	if r.Samples != 0 && (r.Samples < 2 || r.Samples > 16) {
		return nil, errors.New("samples deve estar entre 2 e 16.")
	}
	return points, nil
}
func (a *API) routeWeather(w http.ResponseWriter, r *http.Request) {
	var request RouteRequest
	if !decode(w, r, &request) {
		return
	}
	points, err := request.coordinates()
	if err != nil {
		fail(w, 400, "invalid_coordinates", err.Error())
		return
	}
	candidates, err := a.routeCandidates(r.Context(), points, request.AvoidRain)
	if err != nil {
		if r.Context().Err() != nil {
			fail(w, 504, "timeout", "O cálculo demorou demais. Tente novamente.")
		} else {
			fail(w, 502, "routing_unavailable", "Não foi possível traçar a rota. Tente outro destino ou tente novamente.")
		}
		return
	}

	var route Route
	var weather []WeatherSample
	var selection *RouteSelection
	var traffic TrafficReport
	var trafficWork sync.WaitGroup

	if request.AvoidRain && len(candidates) > 1 {
		// Com filtro climático ativo, escolhe primeiro a rota vencedora e só então consulta o tráfego dela.
		route, weather, selection = a.evaluateRouteAlternatives(r.Context(), candidates, request.Samples, true)
		trafficPoints := make([]TrafficInput, 0, 6)
		for _, point := range sampleRoute(route.Geometry.Coordinates, min(6, len(weather))) {
			trafficPoints = append(trafficPoints, TrafficInput{Position: point.Position, DistanceM: point.DistanceM})
		}
		traffic = a.traffic.report(r.Context(), trafficPoints)
	} else {
		route = candidates[0]
		samples := routeSamples(route, request.Samples)
		trafficPoints := make([]TrafficInput, 0, 6)
		for _, point := range sampleRoute(route.Geometry.Coordinates, min(6, len(samples))) {
			trafficPoints = append(trafficPoints, TrafficInput{Position: point.Position, DistanceM: point.DistanceM})
		}
		trafficWork.Add(1)
		go func() { defer trafficWork.Done(); traffic = a.traffic.report(r.Context(), trafficPoints) }()
		route, weather, selection = a.evaluateRouteAlternatives(r.Context(), candidates[:1], request.Samples, request.AvoidRain)
		trafficWork.Wait()
	}

	result := RouteResponse{
		Route:          route,
		Weather:        weather,
		GeneratedAt:    time.Now().UTC(),
		Traffic:        &traffic,
		RouteSelection: selection,
	}
	for _, sample := range result.Weather {
		if sample.Weather == nil {
			result.Partial = true
		}
	}
	if r.Context().Err() != nil {
		fail(w, 504, "timeout", "A consulta demorou demais. Tente novamente.")
		return
	}
	respond(w, 200, result)
}

func (a *API) route(ctx context.Context, points []Coordinate) (Route, error) {
	routes, err := a.routeCandidates(ctx, points, false)
	if err != nil {
		return Route{}, err
	}
	return routes[0], nil
}

func (a *API) routeCandidates(ctx context.Context, points []Coordinate, alternatives bool) ([]Route, error) {
	access, nearestErr := a.nearestRoad(ctx, points[0])
	if nearestErr != nil {
		access = RoadAccess{Requested: points[0], RoadPosition: points[0]}
	}
	snapped := append([]Coordinate(nil), points...)
	snapped[0] = access.RoadPosition
	routes, err := a.routeGeometry(ctx, snapped, alternatives)
	// The geometrically closest segment may belong to an isolated/private road.
	// Retry normal OSRM snapping so it can select a connected drivable entrance.
	if err != nil && nearestErr == nil && access.DistanceM > 5 && ctx.Err() == nil {
		routes, err = a.routeGeometry(ctx, points, alternatives)
		access.Name = ""
	}
	if err != nil {
		return nil, err
	}
	for i := range routes {
		routeAccess := access
		routeAccess.RoadPosition = Coordinate{Lat: routes[i].Geometry.Coordinates[0][1], Lon: routes[i].Geometry.Coordinates[0][0]}
		routeAccess.DistanceM = distance(routeAccess.Requested, routeAccess.RoadPosition)
		if routeAccess.Name == "" && len(routes[i].Steps) > 0 {
			routeAccess.Name = routes[i].Steps[0].Road
		}
		routes[i].OriginAccess = &routeAccess
	}
	return routes, nil
}

func (a *API) routeGeometry(ctx context.Context, points []Coordinate, alternatives bool) ([]Route, error) {
	parts := make([]string, len(points))
	for i, p := range points {
		parts[i] = fmt.Sprintf("%.6f,%.6f", p.Lon, p.Lat)
	}
	radii := make([]string, len(points))
	for i := range radii {
		radii[i] = "unlimited"
	}
	query := url.Values{
		"overview":   {"full"},
		"geometries": {"geojson"},
		"steps":      {"true"},
		"snapping":   {"default"},
		"radiuses":   {strings.Join(radii, ";")},
	}
	if alternatives {
		query.Set("alternatives", "true")
	}
	address := strings.TrimRight(a.osrmURL, "/") + "/route/v1/driving/" + strings.Join(parts, ";") + "?" + query.Encode()
	var body struct {
		Code   string             `json:"code"`
		Routes []osrmRoutePayload `json:"routes"`
	}
	if err := a.get(ctx, address, &body); err != nil {
		return nil, err
	}
	if body.Code != "Ok" || len(body.Routes) == 0 {
		return nil, errors.New("no route")
	}
	limit := len(body.Routes)
	if !alternatives {
		limit = 1
	} else if limit > maxAlternativeRoutes {
		limit = maxAlternativeRoutes
	}
	routes := make([]Route, 0, limit)
	var firstErr error
	for _, raw := range body.Routes[:limit] {
		parsed, err := parseOSRMRoute(raw)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		routes = append(routes, parsed)
	}
	if len(routes) == 0 {
		if firstErr != nil {
			return nil, firstErr
		}
		return nil, errors.New("incomplete route")
	}
	return routes, nil
}

func (a *API) nearestRoad(ctx context.Context, position Coordinate) (RoadAccess, error) {
	child, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	address := fmt.Sprintf("%s/nearest/v1/driving/%.6f,%.6f?number=1", strings.TrimRight(a.osrmURL, "/"), position.Lon, position.Lat)
	var body struct {
		Code      string `json:"code"`
		Waypoints []struct {
			Location []float64 `json:"location"`
			Name     string    `json:"name"`
		} `json:"waypoints"`
	}
	if err := a.get(child, address, &body); err != nil {
		return RoadAccess{}, err
	}
	if body.Code != "Ok" || len(body.Waypoints) == 0 || len(body.Waypoints[0].Location) != 2 {
		return RoadAccess{}, errors.New("no drivable road found")
	}
	point := Coordinate{Lat: body.Waypoints[0].Location[1], Lon: body.Waypoints[0].Location[0]}
	if !point.valid() {
		return RoadAccess{}, errors.New("invalid nearest road coordinate")
	}
	return RoadAccess{Requested: position, RoadPosition: point, DistanceM: distance(position, point), Name: body.Waypoints[0].Name}, nil
}

// Contrato de chuva (issue #25): chuva ativa exige precipitação medida no
// intervalo do provedor. O código WMO sozinho nunca indica chuva, e neve não
// conta como chuva. 0,1 mm é a resolução da Open-Meteo.
const rainThresholdMM = 0.1

func snowCode(code int) bool { return code >= 71 && code <= 77 || code == 85 || code == 86 }
func isRaining(code int, precipitationMM float64) bool {
	return precipitationMM >= rainThresholdMM && !snowCode(code)
}

// O texto acompanha o campo raining: um código de chuva sem precipitação no
// intervalo aparece como "Nublado", e precipitação com código seco, como "Chuva".
func condition(code int, raining bool) string {
	switch {
	case code >= 95:
		return "Trovoadas"
	case snowCode(code):
		return "Neve"
	case raining:
		return "Chuva"
	case code == 0:
		return "Céu limpo"
	case code <= 2:
		return "Entre nuvens"
	case code == 3:
		return "Nublado"
	case code == 45 || code == 48:
		return "Nevoeiro"
	case code >= 51 && code <= 67 || code >= 80 && code <= 82:
		return "Nublado"
	default:
		return "Condição variável"
	}
}
func queryCoordinate(r *http.Request) (Coordinate, error) {
	lat, a := strconv.ParseFloat(r.URL.Query().Get("lat"), 64)
	lon, b := strconv.ParseFloat(r.URL.Query().Get("lon"), 64)
	p := Coordinate{lat, lon}
	if a != nil || b != nil || !p.valid() {
		return p, errors.New("Informe lat e lon válidas.")
	}
	return p, nil
}
func (a *API) currentWeather(w http.ResponseWriter, r *http.Request) {
	p, err := queryCoordinate(r)
	if err != nil {
		fail(w, 400, "invalid_coordinates", err.Error())
		return
	}
	data, err := a.weather(r.Context(), p)
	if err != nil {
		fail(w, 502, "weather_unavailable", "Clima indisponível no momento.")
		return
	}
	respond(w, 200, data)
}

var (
	reSiglaNum  = regexp.MustCompile(`(?i)\b(SQS|SQN|CLN|CLS|SHIS|QI|QL)\s*0*(\d+)\b`)
	reSiglaSolo = regexp.MustCompile(`(?i)\b(SQS|SQN|CLN|CLS|SHIS|QI|QL)\b`)
	reBloco     = regexp.MustCompile(`(?i)\b(?:bloco|bl)\.?\s*([A-Z])\b`)
)

func normalizeDFAddress(q string) string {
	q = strings.Join(strings.Fields(q), " ")
	achouSigla := reSiglaSolo.MatchString(q)
	q = reSiglaNum.ReplaceAllStringFunc(q, func(m string) string {
		p := reSiglaNum.FindStringSubmatch(m)
		return strings.ToUpper(p[1]) + " " + p[2]
	})
	q = reSiglaSolo.ReplaceAllStringFunc(q, strings.ToUpper)
	q = reBloco.ReplaceAllStringFunc(q, func(m string) string {
		p := reBloco.FindStringSubmatch(m)
		return "Bloco " + strings.ToUpper(p[1])
	})
	lower := strings.ToLower(q)
	if achouSigla && !strings.Contains(lower, "brasília") && !strings.Contains(lower, "brasilia") {
		q += ", Brasília, DF"
	}
	return q
}

const (
	dfMinLat = -16.05
	dfMaxLat = -15.50
	dfMinLon = -48.28
	dfMaxLon = -47.30
)

// Nominatim: left,top,right,bottom = lon_min,lat_max,lon_max,lat_min
var dfViewbox = fmt.Sprintf("%.2f,%.2f,%.2f,%.2f", dfMinLon, dfMaxLat, dfMaxLon, dfMinLat)

func inDF(c Coordinate) bool {
	return c.Lat >= dfMinLat && c.Lat <= dfMaxLat && c.Lon >= dfMinLon && c.Lon <= dfMaxLon
}

// Nominatim requests are explicit submissions, serialized at <=1 request/second.

var siglasDF = map[string]string{
	"SQS": "Superquadra Sul", "SQN": "Superquadra Norte",
	"CLN": "Comércio Local Norte", "CLS": "Comércio Local Sul",
	"SHIS": "Setor de Habitações Individuais Sul",
	"QI":   "Quadra Interna", "QL": "Quadra do Lago",
}

var reBlocoFim = regexp.MustCompile(`(?i),?\s*Bloco [A-Z]\b`)

type nominatimItem struct {
	Name      string            `json:"name"`
	Display   string            `json:"display_name"`
	Lat       string            `json:"lat"`
	Lon       string            `json:"lon"`
	OsmType   string            `json:"osm_type"`
	OsmID     int64             `json:"osm_id"`
	ExtraTags map[string]string `json:"extratags"`
}

// Variantes da consulta, da mais específica para a mais genérica.
func dfQueryCandidates(q string) []string {
	out := []string{q}
	add := func(s string) {
		s = strings.TrimSpace(s)
		for _, o := range out {
			if o == s {
				return
			}
		}
		out = append(out, s)
	}
	semBloco := reBlocoFim.ReplaceAllString(q, "")
	add(semBloco)
	extenso := reSiglaNum.ReplaceAllStringFunc(semBloco, func(m string) string {
		p := reSiglaNum.FindStringSubmatch(m)
		return siglasDF[strings.ToUpper(p[1])] + " " + p[2]
	})
	add(extenso)
	return out
}

func (a *API) aguardaNominatim(ctx context.Context) error {
	if wait := time.Until(a.nextSearch); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	a.nextSearch = time.Now().Add(1100 * time.Millisecond)
	return nil
}

// #30 viabilidade

const (
	StatusAberto24h       = "ABERTO_24H"
	StatusViavel          = "VIÁVEL"
	StatusFechandoEmBreve = "FECHANDO_EM_BREVE"
	StatusFechado         = "FECHADO"
	StatusDesconhecido    = "DESCONHECIDO"
	fechandoEmBreveMin    = 60
)

var brt = time.FixedZone("BRT", -3*3600)

// weekSchedule[dia] = intervalos em minutos desde 00:00 (0=domingo ... 6=sábado).
type weekSchedule [7][][2]int

var (
	reDiaTok = regexp.MustCompile(`^(?:Mo|Tu|We|Th|Fr|Sa|Su)(?:-(?:Mo|Tu|We|Th|Fr|Sa|Su))?(?:,(?:Mo|Tu|We|Th|Fr|Sa|Su)(?:-(?:Mo|Tu|We|Th|Fr|Sa|Su))?)*$`)
	reHora   = regexp.MustCompile(`^(\d{1,2}):(\d{2})-(\d{1,2}):(\d{2})$`)
	diaIdx   = map[string]int{"Su": 0, "Mo": 1, "Tu": 2, "We": 3, "Th": 4, "Fr": 5, "Sa": 6}
)

func parseDias(tok string) []int {
	var out []int
	for _, part := range strings.Split(tok, ",") {
		ini, fim, isRange := strings.Cut(part, "-")
		a := diaIdx[ini]
		b := a
		if isRange {
			b = diaIdx[fim]
		}
		for d := a; ; d = (d + 1) % 7 {
			out = append(out, d)
			if d == b {
				break
			}
		}
	}
	return out
}

func parseIntervalos(s string) ([][2]int, bool) {
	var out [][2]int
	for _, part := range strings.Split(s, ",") {
		m := reHora.FindStringSubmatch(strings.TrimSpace(part))
		if m == nil {
			return nil, false
		}
		h1, _ := strconv.Atoi(m[1])
		m1, _ := strconv.Atoi(m[2])
		h2, _ := strconv.Atoi(m[3])
		m2, _ := strconv.Atoi(m[4])
		ini, fim := h1*60+m1, h2*60+m2
		if m1 > 59 || m2 > 59 || ini >= 1440 || fim > 1440 {
			return nil, false
		}
		if fim <= ini {
			fim += 1440
		}
		out = append(out, [2]int{ini, fim})
	}
	return out, len(out) > 0
}

func parseOpeningHours(raw string) (weekSchedule, bool) {
	var sched weekSchedule
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return sched, false
	}
	if raw == "24/7" {
		for d := range sched {
			sched[d] = [][2]int{{0, 1440}}
		}
		return sched, true
	}
	for _, rule := range strings.Split(raw, ";") {
		rule = strings.TrimSpace(rule)
		if rule == "" {
			continue
		}
		dias := []int{0, 1, 2, 3, 4, 5, 6}
		resto := rule
		if first, rest, found := strings.Cut(rule, " "); found {
			if strings.HasPrefix(first, "PH") || strings.HasPrefix(first, "SH") {
				continue
			}
			if reDiaTok.MatchString(first) {
				dias = parseDias(first)
				resto = strings.TrimSpace(rest)
			}
		}
		if low := strings.ToLower(resto); low == "off" || low == "closed" {
			for _, d := range dias {
				sched[d] = nil
			}
			continue
		}
		iv, ok := parseIntervalos(resto)
		if !ok {
			return sched, false
		}
		for _, d := range dias {
			sched[d] = iv
		}
	}
	return sched, true
}

func is24h(s weekSchedule) bool {
	for _, ivs := range s {
		if len(ivs) == 0 || ivs[0][0] != 0 || ivs[0][1] < 1440 {
			return false
		}
	}
	return true
}

func abertoEm(s weekSchedule, t time.Time) (bool, int) {
	dia := int(t.Weekday())
	minutos := t.Hour()*60 + t.Minute()
	for _, iv := range s[dia] {
		if minutos >= iv[0] && minutos < iv[1] {
			return true, iv[1] - minutos
		}
	}
	ontem := (dia + 6) % 7
	for _, iv := range s[ontem] {
		if iv[1] > 1440 && minutos+1440 >= iv[0] && minutos+1440 < iv[1] {
			return true, iv[1] - (minutos + 1440)
		}
	}
	return false, 0
}

// Considera a hora em que a pessoa CHEGA (agora + deslocamento).
func statusFuncionamento(raw string, agora time.Time, deslocamento time.Duration) string {
	sched, ok := parseOpeningHours(raw)
	if !ok {
		return StatusDesconhecido
	}
	if is24h(sched) {
		return StatusAberto24h
	}
	aberto, restante := abertoEm(sched, agora.In(brt).Add(deslocamento))
	switch {
	case !aberto:
		return StatusFechado
	case restante <= fechandoEmBreveMin:
		return StatusFechandoEmBreve
	default:
		return StatusViavel
	}
}

// Tempo (segundos) da origem até cada destino, em UMA chamada OSRM /table.
func (a *API) travelTimes(ctx context.Context, origin Coordinate, dests []Coordinate) ([]*float64, error) {
	out := make([]*float64, len(dests))
	if len(dests) == 0 {
		return out, nil
	}
	parts := []string{fmt.Sprintf("%.6f,%.6f", origin.Lon, origin.Lat)}
	idx := make([]string, len(dests))
	for i, d := range dests {
		parts = append(parts, fmt.Sprintf("%.6f,%.6f", d.Lon, d.Lat))
		idx[i] = strconv.Itoa(i + 1)
	}
	query := url.Values{"sources": {"0"}, "destinations": {strings.Join(idx, ";")}, "annotations": {"duration"}}
	address := strings.TrimRight(a.osrmURL, "/") + "/table/v1/driving/" + strings.Join(parts, ";") + "?" + query.Encode()
	var body struct {
		Code      string       `json:"code"`
		Durations [][]*float64 `json:"durations"`
	}
	child, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	if err := a.get(child, address, &body); err != nil {
		return out, err
	}
	if body.Code != "Ok" || len(body.Durations) != 1 || len(body.Durations[0]) != len(dests) {
		return out, errors.New("resposta inválida do OSRM /table")
	}
	copy(out, body.Durations[0])
	return out, nil
}

func (a *API) enrichViability(ctx context.Context, origin Coordinate, places []Place) []Place {
	out := make([]Place, len(places))
	copy(out, places)
	dests := make([]Coordinate, len(out))
	for i, pl := range out {
		dests[i] = pl.Position
	}
	tempos, err := a.travelTimes(ctx, origin, dests)
	if err != nil {
		log.Printf("places: OSRM /table falhou: %v", err)
	}
	agora := time.Now()
	for i := range out {
		var desloc time.Duration
		if tempos[i] != nil {
			secs := *tempos[i]
			out[i].DurationS = &secs
			desloc = time.Duration(secs * float64(time.Second))
		}
		out[i].Status = statusFuncionamento(out[i].OpeningHours, agora, desloc)
	}
	// Ordena do mais próximo para o mais distante.
	todosComTempo := true
	for _, pl := range out {
		if pl.DurationS == nil {
			todosComTempo = false
			break
		}
	}
	slices.SortStableFunc(out, func(a, b Place) int {
		if todosComTempo {
			return cmp.Compare(*a.DurationS, *b.DurationS)
		}
		return cmp.Compare(distance(origin, a.Position), distance(origin, b.Position))
	})
	return out
}

func osmID(t string, id int64) string {
	if t == "" || id == 0 {
		return ""
	}
	return strings.ToUpper(t[:1]) + strconv.FormatInt(id, 10)
}

// ---------- busca ----------

type placesError struct {
	status        int
	code, message string
}

func (a *API) lookupPlaces(ctx context.Context, q, key string) ([]Place, *placesError) {
	a.searchMu.Lock()
	defer a.searchMu.Unlock()
	if cached, ok := a.placesCache[key]; ok && time.Now().Before(cached.expires) {
		return cached.places, nil
	}
	places := make([]Place, 0, 6)
	for _, cand := range dfQueryCandidates(q) {
		if err := a.aguardaNominatim(ctx); err != nil {
			return nil, &placesError{504, "timeout", "Busca cancelada."}
		}
		query := url.Values{
			"q": {cand}, "format": {"jsonv2"}, "limit": {"6"}, "accept-language": {"pt-BR"},
			"viewbox": {dfViewbox}, "bounded": {"1"},
			"extratags": {"1"},
		}
		log.Printf("places: tentando q=%q", cand)
		var values []nominatimItem
		if err := a.get(ctx, strings.TrimRight(a.geocodingURL, "/")+"/search?"+query.Encode(), &values); err != nil {
			log.Printf("places: erro do Nominatim: %v", err)
			return nil, &placesError{502, "search_unavailable", "Não foi possível buscar lugares. Tente novamente."}
		}
		for _, v := range values {
			lat, e1 := strconv.ParseFloat(v.Lat, 64)
			lon, e2 := strconv.ParseFloat(v.Lon, 64)
			position := Coordinate{lat, lon}
			if e1 != nil || e2 != nil || !position.valid() || !inDF(position) {
				continue
			}
			name := v.Name
			if name == "" {
				name, _, _ = strings.Cut(v.Display, ",")
			}
			places = append(places, Place{
				ID:           osmID(v.OsmType, v.OsmID),
				Name:         name,
				Address:      v.Display,
				Position:     position,
				OpeningHours: v.ExtraTags["opening_hours"],
			})
		}
		if len(places) > 0 {
			break
		}
	}
	if len(places) > 0 {
		if len(a.placesCache) > 200 {
			clear(a.placesCache)
		}
		a.placesCache[key] = placeCacheEntry{places, time.Now().Add(10 * time.Minute)}
	}
	return places, nil
}

// Nominatim requests are explicit submissions, serialized at <=1 request/second.
func (a *API) places(w http.ResponseWriter, r *http.Request) {
	p, err := queryCoordinate(r)
	if err != nil {
		fail(w, 400, "invalid_coordinates", err.Error())
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if n := len([]rune(q)); n < 3 || n > 200 {
		fail(w, 400, "invalid_query", "Digite entre 3 e 200 caracteres.")
		return
	}
	q = normalizeDFAddress(q) // #28
	key := fmt.Sprintf("%s|%.2f|%.2f", strings.ToLower(q), p.Lat, p.Lon)
	a.searchMu.Lock()
	defer a.searchMu.Unlock()
	if cached, ok := a.placesCache[key]; ok && time.Now().Before(cached.expires) {
		respond(w, 200, cached.places)
		return
	}
	if wait := time.Until(a.nextSearch); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-r.Context().Done():
			fail(w, 504, "timeout", "Busca cancelada.")
			return
		}
	}
	a.nextSearch = time.Now().Add(1100 * time.Millisecond)
	query := url.Values{"q": {q}, "format": {"jsonv2"}, "limit": {"6"}, "accept-language": {"pt-BR"}, "viewbox": {fmt.Sprintf("%f,%f,%f,%f", max(-180, p.Lon-.3), min(85, p.Lat+.3), min(180, p.Lon+.3), max(-85, p.Lat-.3))}, "bounded": {"0"}}
	var values []struct {
		Name    string `json:"name"`
		Display string `json:"display_name"`
		Lat     string `json:"lat"`
		Lon     string `json:"lon"`
	}
	if err := a.get(r.Context(), strings.TrimRight(a.geocodingURL, "/")+"/search?"+query.Encode(), &values); err != nil {
		fail(w, 502, "search_unavailable", "Não foi possível buscar lugares. Tente novamente.")
		return
	}
	places := make([]Place, 0, len(values))
	for _, v := range values {
		lat, e1 := strconv.ParseFloat(v.Lat, 64)
		lon, e2 := strconv.ParseFloat(v.Lon, 64)
		position := Coordinate{lat, lon}
		if e1 != nil || e2 != nil || !position.valid() {
			continue
		}
		name := v.Name
		if name == "" {
			name, _, _ = strings.Cut(v.Display, ",")
		}
		places = append(places, Place{
			Name:     name,
			Address:  v.Display,
			Position: position,
		})
	}
	if len(a.placesCache) > 200 {
		clear(a.placesCache)
	}
	a.placesCache[key] = placeCacheEntry{places, time.Now().Add(10 * time.Minute)}
	respond(w, 200, places)
}

// ---------- #31: detalhes sob demanda (2ª instância) ----------

type DayHours struct {
	Day    string   `json:"day"`
	Closed bool     `json:"closed"`
	Hours  []string `json:"hours"` // ex.: ["08:00-12:00", "14:00-18:00"]
}

type PlaceDetails struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	Address      string     `json:"address"`
	Position     Coordinate `json:"position"`
	OpeningHours string     `json:"opening_hours"` // texto bruto do OpenStreetMap
	Schedule     []DayHours `json:"schedule"`      // grade por dia (vazia se não houver horário)
	Status       string     `json:"status"`
	Phone        string     `json:"phone,omitempty"`
	Website      string     `json:"website,omitempty"`
}

type detailsEntry struct {
	data    PlaceDetails
	expires time.Time
}

var (
	reOsmID      = regexp.MustCompile(`^[NWR][0-9]{1,15}$`)
	detailsMu    sync.Mutex
	detailsCache = map[string]detailsEntry{}
	// ordem de exibição: segunda a domingo (índices de weekSchedule: 0=domingo)
	ordemDias = [7]int{1, 2, 3, 4, 5, 6, 0}
	nomesDia  = [7]string{"Domingo", "Segunda-feira", "Terça-feira", "Quarta-feira", "Quinta-feira", "Sexta-feira", "Sábado"}
)

func hhmm(m int) string {
	if m > 1440 { // intervalo que passa da meia-noite
		m -= 1440
	}
	return fmt.Sprintf("%02d:%02d", m/60, m%60)
}

// Transforma o horário bruto do OSM em uma grade legível por dia.
func buildSchedule(raw string) []DayHours {
	sched, ok := parseOpeningHours(raw)
	if !ok {
		return []DayHours{}
	}
	out := make([]DayHours, 0, 7)
	for _, d := range ordemDias {
		dh := DayHours{Day: nomesDia[d], Hours: []string{}}
		for _, iv := range sched[d] {
			dh.Hours = append(dh.Hours, hhmm(iv[0])+"-"+hhmm(iv[1]))
		}
		dh.Closed = len(dh.Hours) == 0
		out = append(out, dh)
	}
	return out
}

func (a *API) placeDetails(w http.ResponseWriter, r *http.Request) {
	id := strings.ToUpper(strings.TrimSpace(r.PathValue("id")))
	if !reOsmID.MatchString(id) {
		fail(w, 400, "invalid_id", "ID inválido. Use o formato N123456, W123456 ou R123456.")
		return
	}

	detailsMu.Lock()
	cached, ok := detailsCache[id]
	detailsMu.Unlock()
	if ok && time.Now().Before(cached.expires) {
		cached.data.Status = statusFuncionamento(cached.data.OpeningHours, time.Now(), 0)
		respond(w, 200, cached.data)
		return
	}

	// Mesmo limite de 1 req/s do Nominatim usado na busca.
	a.searchMu.Lock()
	defer a.searchMu.Unlock()
	if err := a.aguardaNominatim(r.Context()); err != nil {
		fail(w, 504, "timeout", "Consulta cancelada.")
		return
	}
	query := url.Values{
		"osm_ids": {id}, "format": {"jsonv2"}, "accept-language": {"pt-BR"},
		"extratags": {"1"}, "addressdetails": {"1"},
	}
	var values []nominatimItem
	if err := a.get(r.Context(), strings.TrimRight(a.geocodingURL, "/")+"/lookup?"+query.Encode(), &values); err != nil {
		log.Printf("placeDetails: erro do Nominatim: %v", err)
		fail(w, 502, "details_unavailable", "Não foi possível carregar os detalhes. Tente novamente.")
		return
	}
	if len(values) == 0 {
		fail(w, 404, "not_found", "Lugar não encontrado.")
		return
	}
	v := values[0]
	lat, e1 := strconv.ParseFloat(v.Lat, 64)
	lon, e2 := strconv.ParseFloat(v.Lon, 64)
	pos := Coordinate{lat, lon}
	if e1 != nil || e2 != nil || !pos.valid() || !inDF(pos) {
		fail(w, 404, "not_found", "Lugar não encontrado no Distrito Federal.")
		return
	}
	name := v.Name
	if name == "" {
		name, _, _ = strings.Cut(v.Display, ",")
	}
	raw := v.ExtraTags["opening_hours"]
	phone := v.ExtraTags["phone"]
	if phone == "" {
		phone = v.ExtraTags["contact:phone"]
	}
	website := v.ExtraTags["website"]
	if website == "" {
		website = v.ExtraTags["contact:website"]
	}
	data := PlaceDetails{
		ID: id, Name: name, Address: v.Display, Position: pos,
		OpeningHours: raw, Schedule: buildSchedule(raw),
		Status: statusFuncionamento(raw, time.Now(), 0),
		Phone:  phone, Website: website,
	}

	detailsMu.Lock()
	if len(detailsCache) > 200 {
		clear(detailsCache)
	}
	detailsCache[id] = detailsEntry{data, time.Now().Add(30 * time.Minute)}
	detailsMu.Unlock()
	respond(w, 200, data)
}

func (a *API) radar(w http.ResponseWriter, r *http.Request) {
	a.radarMu.Lock()
	defer a.radarMu.Unlock()
	if a.radarCache != nil && time.Now().Before(a.radarExpires) {
		respond(w, 200, a.radarCache)
		return
	}
	var data Radar
	if err := a.get(r.Context(), a.radarURL, &data); err != nil {
		fail(w, 502, "radar_unavailable", "Radar indisponível. A rota continua disponível.")
		return
	}
	host, err := url.Parse(data.Host)
	if err != nil || host.Scheme != "https" || !strings.HasSuffix(host.Hostname(), ".rainviewer.com") || len(data.Radar.Past) == 0 {
		fail(w, 502, "radar_unavailable", "Nenhum quadro de radar disponível.")
		return
	}
	for _, frame := range data.Radar.Past {
		if !strings.HasPrefix(frame.Path, "/v2/radar/") || strings.ContainsAny(frame.Path, "?#") || frame.Time <= 0 {
			fail(w, 502, "radar_unavailable", "Quadro de radar inválido.")
			return
		}
	}
	a.radarCache = &data
	a.radarExpires = time.Now().Add(3 * time.Minute)
	respond(w, 200, data)
}
func radians(d float64) float64 { return d * math.Pi / 180 }
func distance(a, b Coordinate) float64 {
	lat, lon := radians(b.Lat-a.Lat), radians(b.Lon-a.Lon)
	h := math.Pow(math.Sin(lat/2), 2) + math.Cos(radians(a.Lat))*math.Cos(radians(b.Lat))*math.Pow(math.Sin(lon/2), 2)
	return 6371008.8 * 2 * math.Asin(math.Sqrt(min(1, max(0, h))))
}

// Sample by cumulative road length (not array index), keeping both endpoints.
func sampleRoute(geometry [][]float64, count int) []WeatherSample {
	cumulative := make([]float64, len(geometry))
	for i := 1; i < len(geometry); i++ {
		cumulative[i] = cumulative[i-1] + distance(Coordinate{geometry[i-1][1], geometry[i-1][0]}, Coordinate{geometry[i][1], geometry[i][0]})
	}
	total := cumulative[len(cumulative)-1]
	result := make([]WeatherSample, count)
	segment := 1
	for i := range count {
		target := total * float64(i) / float64(count-1)
		for segment < len(geometry)-1 && cumulative[segment] < target {
			segment++
		}
		length := cumulative[segment] - cumulative[segment-1]
		fraction := 0.0
		if length > 0 {
			fraction = (target - cumulative[segment-1]) / length
		}
		a, b := geometry[segment-1], geometry[segment]
		result[i] = WeatherSample{Position: Coordinate{a[1] + (b[1]-a[1])*fraction, a[0] + (b[0]-a[0])*fraction}, DistanceM: target}
	}
	return result
}
