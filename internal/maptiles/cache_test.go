package maptiles

import (
	"context"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestTileCachePersistsAndIdentifiesApp(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if !strings.HasPrefix(r.UserAgent(), "RepoClima/") {
			t.Error("missing application user agent")
		}
		w.Header().Set("Cache-Control", "public, max-age=604800")
		if err := png.Encode(w, image.NewRGBA(image.Rect(0, 0, 256, 256))); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	dir := t.TempDir()
	first := New(dir, server.URL+"/{z}/{x}/{y}.png")
	defer first.Close()
	task := job{z: 14, x: 6000, y: 8000, key: "14-6000-8000"}
	img, expiry, err := first.fetch(context.Background(), task)
	if err != nil || img == nil || !expiry.After(time.Now().Add(6*24*time.Hour)) {
		t.Fatalf("initial tile: %v", err)
	}
	second := New(dir, first.template)
	defer second.Close()
	if _, _, err := second.fetch(context.Background(), task); err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 1 {
		t.Errorf("disk cache ignored: %d requests", requests.Load())
	}
}

func TestTileErrorDoesNotFloodProvider(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.WriteHeader(429) }))
	defer server.Close()
	cache := New(t.TempDir(), server.URL+"/{z}/{x}/{y}.png")
	defer cache.Close()
	done := make(chan struct{}, 1)
	cache.Get(2, 1, 1, func() { done <- struct{}{} })
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("tile callback not called")
	}
	for range 20 {
		cache.Get(2, 1, 1, nil)
	}
	if requests.Load() != 1 {
		t.Errorf("failed tile repeatedly fetched: %d", requests.Load())
	}
}
