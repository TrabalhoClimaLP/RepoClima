package maptiles

import (
	"context"
	"fmt"
	"image/color"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/paulmach/orb"
	"github.com/paulmach/orb/encoding/mvt"
	"github.com/paulmach/orb/geojson"
)

func TestVectorTilesRenderAndShareCachedParentAtHighZoom(t *testing.T) {
	water := orb.Polygon{orb.Ring{{0, 0}, {4096, 0}, {4096, 4096}, {0, 4096}, {0, 0}}}
	data, err := mvt.Marshal(mvt.Layers{{Name: "water", Version: 2, Extent: 4096, Features: []*geojson.Feature{geojson.NewFeature(water)}}})
	if err != nil {
		t.Fatal(err)
	}
	var tileCalls, infoCalls atomic.Int32
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/planet" {
			infoCalls.Add(1)
			fmt.Fprintf(w, `{"tiles":["%s/{z}/{x}/{y}.pbf"],"maxzoom":14}`, server.URL)
			return
		}
		tileCalls.Add(1)
		if r.URL.Path != "/14/10/20.pbf" {
			t.Errorf("wrong parent: %s", r.URL.Path)
		}
		w.Header().Set("Cache-Control", "max-age=604800")
		w.Write(data)
	}))
	defer server.Close()
	cache := NewVector(t.TempDir(), server.URL+"/planet")
	defer cache.Close()
	for _, x := range []int{20, 21} {
		img, _, err := cache.fetch(context.Background(), job{z: 15, x: x, y: 40})
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() != 512 {
			t.Error("vector tile not rendered at high density")
		}
		pixel := color.NRGBAModel.Convert(img.At(256, 256)).(color.NRGBA)
		if pixel.R != 184 || pixel.G != 218 || pixel.B != 231 {
			t.Errorf("water style: %+v", pixel)
		}
	}
	if infoCalls.Load() != 1 || tileCalls.Load() != 1 {
		t.Errorf("duplicate downloads: info=%d tile=%d", infoCalls.Load(), tileCalls.Load())
	}
}
