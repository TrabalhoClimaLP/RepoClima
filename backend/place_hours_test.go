package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func tomtomRange(start, end time.Time) string {
	at := func(t time.Time) string {
		t = t.In(brt)
		return fmt.Sprintf(`{"date":%q,"hour":%d,"minute":%d}`, t.Format("2006-01-02"), t.Hour(), t.Minute())
	}
	return fmt.Sprintf(`{"startTime":%s,"endTime":%s}`, at(start), at(end))
}

func parseHours(t *testing.T, ranges ...string) []openRange {
	var h tomtomOpeningHours
	if err := json.Unmarshal([]byte(`{"timeRanges":[`+strings.Join(ranges, ",")+`]}`), &h); err != nil {
		t.Fatal(err)
	}
	return h.openRanges()
}

func TestStatusFromTomTomHoursUsesArrivalTime(t *testing.T) {
	now := time.Date(2026, 12, 1, 18, 0, 0, 0, brt)
	day := func(h, m int) time.Time { return time.Date(2026, 12, 1, h, m, 0, 0, brt) }
	shop := parseHours(t, tomtomRange(day(8, 0), day(20, 0)), tomtomRange(day(8, 0).AddDate(0, 0, 1), day(20, 0).AddDate(0, 0, 1)))
	cases := []struct {
		name   string
		now    time.Time
		travel time.Duration
		want   string
	}{
		{"aberto com folga", now, 10 * time.Minute, StatusViavel},
		{"fecha em menos de uma hora na chegada", now, 70 * time.Minute, StatusFechandoEmBreve},
		{"fecha antes de a pessoa chegar", now, 2*time.Hour + 5*time.Minute, StatusFechado},
		{"ainda não abriu", day(6, 0), 10 * time.Minute, StatusFechado},
		{"abre no dia seguinte", day(23, 0), 9*time.Hour + 30*time.Minute, StatusViavel},
	}
	for _, c := range cases {
		if got := statusFromRanges(shop, c.now, c.travel); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	// A 24h place comes as one range per day; touching ranges join into one.
	allDay := parseHours(t,
		tomtomRange(day(0, 0), day(23, 59)),
		tomtomRange(day(0, 0).AddDate(0, 0, 1), day(23, 59).AddDate(0, 0, 1)))
	if got := statusFromRanges(allDay, now, 0); got != StatusAberto24h {
		t.Errorf("24h place: got %q", got)
	}
	if got := statusFromRanges(nil, now, 0); got != "" {
		t.Errorf("no hours must give no status, got %q", got)
	}
}

// Suggestions ask TomTom for opening hours, get the drive to every place in one
// OSRM call and answer whether each one is open on arrival.
func TestSuggestionsShowWhetherPlacesAreOpenOnArrival(t *testing.T) {
	now := time.Now()
	poi := func(name string, lon float64, hours string) string {
		opening := ""
		if hours != "" {
			opening = `,"openingHours":{"mode":"nextSevenDays","timeRanges":[` + hours + `]}`
		}
		return fmt.Sprintf(`{"type":"POI","position":{"lat":-15.7486,"lon":%f},"poi":{"name":%q,"categorySet":[{"id":7326}]%s},"address":{"freeformAddress":"Asa Norte"}}`, lon, name, opening)
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/table/v1/driving/") {
			fmt.Fprint(w, `{"code":"Ok","durations":[[300,600,2400,300]]}`)
			return
		}
		if r.URL.Query().Get("openingHours") != "nextSevenDays" {
			t.Errorf("opening hours not requested: %v", r.URL.Query())
		}
		fmt.Fprintf(w, `{"results":[%s,%s,%s,%s]}`,
			poi("Aberta", -47.8861, tomtomRange(now.Add(-2*time.Hour), now.Add(5*time.Hour))),
			poi("Fechando", -47.8862, tomtomRange(now.Add(-2*time.Hour), now.Add(50*time.Minute))),
			poi("Fecha antes", -47.8863, tomtomRange(now.Add(-2*time.Hour), now.Add(30*time.Minute))),
			poi("Sem horario", -47.8864, ""))
	}))
	defer provider.Close()
	a := suggestionTestAPI(provider.URL)
	a.osrmURL = provider.URL
	r := call(t, a.handler(t.TempDir()), "GET", "/api/places/suggest?q=farmacia&lat=-15.7486&lon=-47.886", "")
	var places []Place
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &places) != nil || len(places) != 4 {
		t.Fatalf("status %d: %s", r.Code, r.Body)
	}
	want := map[string]string{"Aberta": StatusViavel, "Fechando": StatusFechandoEmBreve, "Fecha antes": StatusFechado, "Sem horario": StatusDesconhecido}
	for _, place := range places {
		if place.Status != want[place.Name] {
			t.Errorf("%s: got %q, want %q", place.Name, place.Status, want[place.Name])
		}
		if place.DurationS == nil {
			t.Errorf("%s: missing drive time", place.Name)
		}
	}
}

// Davi's rule: unknown hours come first only when closer than the nearest
// open place; then open, closing soon, farther unknown and closed places.
func TestRankingShowsUnknownHoursOnlyWhenCloserThanNearestOpen(t *testing.T) {
	secs := func(s float64) *float64 { return &s }
	origin := Coordinate{Lat: -15.7486, Lon: -47.886}
	north := func(m float64) Coordinate { return Coordinate{Lat: origin.Lat + m/111_195, Lon: origin.Lon} }
	names := func(places []Place) string {
		out := []string{}
		for _, p := range sortPlacesByAvailability(places, origin) {
			out = append(out, p.Name)
		}
		return strings.Join(out, ", ")
	}
	places := []Place{
		{Name: "fechada 50 m", Position: north(50), DurationS: secs(30), Status: StatusFechado},
		{Name: "sem horario 900 m", Position: north(900), DurationS: secs(300)},
		// Nearer first even though the drive takes longer (one-way streets).
		{Name: "aberta 670 m", Position: north(670), DurationS: secs(100), Status: StatusAberto24h},
		{Name: "fecha logo 200 m", Position: north(200), DurationS: secs(60), Status: StatusFechandoEmBreve},
		{Name: "aberta 330 m", Position: north(330), DurationS: secs(120), Status: StatusViavel},
		// Closer than any open place, even if one-way streets make it 4 min away.
		{Name: "sem horario 110 m", Position: north(110), DurationS: secs(240)},
	}
	want := "sem horario 110 m, aberta 330 m, aberta 670 m, fecha logo 200 m, sem horario 900 m, fechada 50 m"
	if got := names(places); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	// With no place known to be open, the unknown ones lead, nearest first.
	none := []Place{
		{Name: "sem horario 500 m", Position: north(500)},
		{Name: "fechada 100 m", Position: north(100), Status: StatusFechado},
		{Name: "sem horario 200 m", Position: north(200)},
	}
	if got := names(none); got != "sem horario 200 m, sem horario 500 m, fechada 100 m" {
		t.Fatalf("no open place: %s", got)
	}
}

// A generic search widens the radius once when fewer open places than the list
// shows were found, and never when TomTom knows no opening hours at all.
func TestGenericSearchWidensRadiusOnlyWhenItCanFindOpenPlaces(t *testing.T) {
	now := time.Now()
	closed := tomtomRange(now.Add(-5*time.Hour), now.Add(-time.Hour))
	open := tomtomRange(now.Add(-time.Hour), now.Add(5*time.Hour))
	poi := func(name string, lat float64, hours string) string {
		opening := ""
		if hours != "" {
			opening = `,"openingHours":{"mode":"nextSevenDays","timeRanges":[` + hours + `]}`
		}
		return fmt.Sprintf(`{"type":"POI","position":{"lat":%f,"lon":-47.886},"poi":{"name":%q,"categorySet":[{"id":7326}]%s},"address":{"freeformAddress":"Asa Norte"}}`, lat, name, opening)
	}
	run := func(t *testing.T, withHours bool) (calls []string, places []Place) {
		hours := func(h string) string {
			if withHours {
				return h
			}
			return ""
		}
		provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			radius := r.URL.Query().Get("radius")
			calls = append(calls, radius)
			results := []string{poi("Perto fechada", -15.7490, hours(closed)), poi("Perto 2 fechada", -15.7495, hours(closed))}
			if radius == "15000" {
				for i := range 6 {
					results = append(results, poi(fmt.Sprintf("Longe aberta %d", i), -15.78-float64(i)*0.001, hours(open)))
				}
			}
			fmt.Fprintf(w, `{"results":[%s]}`, strings.Join(results, ","))
		}))
		defer provider.Close()
		a := suggestionTestAPI(provider.URL)
		r := call(t, a.handler(t.TempDir()), "GET", "/api/places/suggest?q=farmacia&lat=-15.7486&lon=-47.886", "")
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &places) != nil {
			t.Fatalf("status %d: %s", r.Code, r.Body)
		}
		return calls, places
	}
	t.Run("poucas abertas: amplia o raio uma vez", func(t *testing.T) {
		calls, places := run(t, true)
		if strings.Join(calls, ",") != "5000,15000" {
			t.Fatalf("radius requests: %v", calls)
		}
		if len(places) != 6 || places[0].Status != StatusViavel || places[5].Status != StatusViavel {
			t.Fatalf("open places must fill the list: %+v", places)
		}
	})
	t.Run("sem horarios: nao amplia", func(t *testing.T) {
		if calls, _ := run(t, false); strings.Join(calls, ",") != "5000" {
			t.Fatalf("a wider radius cannot find open places without hours: %v", calls)
		}
	})
}

// Only establishments are labelled "Horário não informado": TomTom streets and
// POIs that are residential blocks (category 7303, such as "SQN 110") are not.
func TestOnlyEstablishmentsGetUnknownHours(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"results":[
			{"type":"POI","position":{"lat":-15.7487,"lon":-47.886},"poi":{"name":"Drogaria sem horario","categorySet":[{"id":7326}]},"address":{"freeformAddress":"CLN 110"}},
			{"type":"POI","position":{"lat":-15.7488,"lon":-47.886},"poi":{"name":"SQN 110","categorySet":[{"id":7303003}]},"address":{"freeformAddress":"SQN 110"}},
			{"type":"Street","position":{"lat":-15.7489,"lon":-47.886},"address":{"freeformAddress":"SQN 110 Bloco L"}}
		]}`)
	}))
	defer provider.Close()
	a := suggestionTestAPI(provider.URL)
	r := call(t, a.handler(t.TempDir()), "GET", "/api/places/suggest?q=sqn+110&lat=-15.7486&lon=-47.886", "")
	var places []Place
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &places) != nil || len(places) != 3 {
		t.Fatalf("status %d: %s", r.Code, r.Body)
	}
	got := map[string]string{}
	for _, p := range places {
		got[p.Name] = p.Status
	}
	want := map[string]string{"Drogaria sem horario": StatusDesconhecido, "SQN 110": "", "SQN 110 Bloco L": ""}
	for name, status := range want {
		if got[name] != status {
			t.Errorf("%s: got %q, want %q", name, got[name], status)
		}
	}
}
