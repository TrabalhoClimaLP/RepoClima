package incidents

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/TrabalhoClimaLP/RepoClima/internal/domain"
)

func TestPersistenceAndExpiry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "incidents.json")
	now := time.Date(2026, 11, 9, 15, 0, 0, 0, time.UTC)
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	real, err := store.Add(domain.RoadBlock, domain.Coordinate{Lat: -15.8, Lon: -47.9}, "Obra relatada", now)
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.List(now); len(got) != 1 || got[0].ID != real.ID {
		t.Fatalf("wrong live records: %v", got)
	}
	if len(reopened.List(now.Add(2*time.Hour))) != 0 {
		t.Error("expired record remains active")
	}
}

func TestCorruptFileIsPreserved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "incidents.json")
	original := []byte(`{"version":1,"items":`)
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil {
		t.Error("corrupt file accepted")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(original) {
		t.Error("corrupt file overwritten")
	}
}

func TestFailedSaveDoesNotChangeMemory(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(filepath.Join(dir, "incidents.json"))
	if err != nil {
		t.Fatal(err)
	}
	// An existing directory as destination reliably rejects Rename on all hosts.
	if err := os.Mkdir(store.path, 0700); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if _, err := store.Add(domain.RoadBlock, domain.Coordinate{}, "", now); err == nil {
		t.Error("save should fail")
	}
	if len(store.List(now)) != 0 {
		t.Error("failed save changed memory")
	}
}

func TestLegacySimulationIsExcludedWithoutDestroyingRealReports(t *testing.T) {
	path := filepath.Join(t.TempDir(), "incidents.json")
	data := []byte(`{"version":1,"items":[{"id":"real","kind":"Bloqueio","position":{"lat":-15.8,"lon":-47.9},"description":"Obra","created_at":"2026-11-09T15:00:00Z","expires_at":"2026-11-09T17:00:00Z","demo":false},{"id":"simulation","kind":"Bloqueio","position":{"lat":-15.8,"lon":-47.9},"created_at":"2026-11-09T15:00:00Z","expires_at":"2026-11-09T17:00:00Z","demo":true}]}`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	items := store.List(time.Date(2026, 11, 9, 16, 0, 0, 0, time.UTC))
	if len(items) != 1 || items[0].ID != "real" {
		t.Fatalf("legacy migration: %v", items)
	}
	preserved, err := os.ReadFile(path)
	if err != nil || string(preserved) != string(data) {
		t.Error("legacy file was destroyed")
	}
}
