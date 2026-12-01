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
	want := map[string]string{"Aberta": StatusViavel, "Fechando": StatusFechandoEmBreve, "Fecha antes": StatusFechado, "Sem horario": ""}
	for _, place := range places {
		if place.Status != want[place.Name] {
			t.Errorf("%s: got %q, want %q", place.Name, place.Status, want[place.Name])
		}
		if place.DurationS == nil {
			t.Errorf("%s: missing drive time", place.Name)
		}
	}
	if strings.Contains(r.Body.String(), `"status":""`) {
		t.Error("a place without hours must have no status field")
	}
}
