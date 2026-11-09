package ui

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/TrabalhoClimaLP/RepoClima/internal/config"
	"github.com/TrabalhoClimaLP/RepoClima/internal/domain"
	"github.com/TrabalhoClimaLP/RepoClima/internal/incidents"
)

func TestIncidentFormUpdatesMapAndPersists(t *testing.T) {
	a := test.NewTempApp(t)
	window := a.NewWindow("RepoClima test")
	defer window.Close()
	window.Resize(fyne.NewSize(1280, 850))
	path := filepath.Join(t.TempDir(), "incidents.json")
	store, err := incidents.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	places := config.BrasiliaPlaces()
	u := &application{window: window, store: store, selected: places[0].Position}
	u.mapView = NewMap(nil, places[0].Position)
	u.build(places)
	result := domain.Journey{Route: domain.Route{Points: []domain.Coordinate{places[0].Position, places[2].Position}, DistanceM: 2500, Duration: 5 * time.Minute}}
	u.last = &result
	u.mapView.SetJourney(result)
	u.renderResults(result)
	form := u.incidentDialog()
	form.Show()
	form.Submit()
	if len(u.last.Incidents) != 1 {
		t.Fatalf("form did not update journey: %+v", u.last.Incidents)
	}
	reopened, err := incidents.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.List(time.Now()); len(got) != 1 || got[0].Position != places[0].Position {
		t.Fatalf("form not persisted: %v", got)
	}
}

func TestSearchResultSelectsNamedDestinationAndPanelFits(t *testing.T) {
	a := test.NewTempApp(t)
	window := a.NewWindow("RepoClima search test")
	defer window.Close()
	window.Resize(fyne.NewSize(1120, 760))
	places := config.BrasiliaPlaces()
	u := &application{window: window, ctx: context.Background()}
	u.mapView = NewMap(nil, places[0].Position)
	u.build(places)
	u.chosen[0] = nil // Select a destination without starting a route request.
	u.searchTarget = 1
	result := domain.Place{Name: "Musée du Louvre", Address: "Paris · France", Position: domain.Coordinate{Lat: 48.8606, Lon: 2.3376}}
	u.results = []domain.Place{result}
	u.resultCaption.SetText("Escolha o local nos resultados:")
	u.resultList.Refresh()
	u.resultBox.Show()
	u.relayout()
	searchPanel, legend := u.overlay.Objects[1], u.overlay.Objects[4]
	if searchPanel.Position().Y+searchPanel.Size().Height > legend.Position().Y-15 {
		t.Error("expanded search overlaps weather legend")
	}
	u.resultList.Select(0)
	if u.destination.Text != result.Name || u.chosen[1] == nil || u.chosen[1].Position != result.Position {
		t.Fatalf("named result not selected: %s, %v", u.destination.Text, u.chosen[1])
	}
	if u.mapView.Center() != result.Position {
		t.Error("map did not follow place in another city")
	}
	if u.resultBox.Visible() {
		t.Error("search results remain open after selection")
	}
}
