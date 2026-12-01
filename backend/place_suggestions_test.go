package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func suggestionFeature(name string, lon, lat float64) string {
	return fmt.Sprintf(`{"type":"POI","position":{"lat":%f,"lon":%f},"poi":{"name":%q,"categorySet":[{"id":7332005}]},"address":{"freeformAddress":"CLS 107, Brasília, Distrito Federal, Brasil"}}`, lat, lon, name)
}
func suggestionTestAPI(address string) *API {
	a := newAPI()
	a.suggestions.url = address
	a.suggestions.key = "test-search-key"
	// Travel times come from OSRM; tests that need them start their own mock.
	a.osrmURL = "http://127.0.0.1:1"
	return a
}

func TestSuggestionCategoryAliases(t *testing.T) {
	categoryOf := func(q string) string {
		c, ok := suggestionCategory(q)
		if !ok {
			return ""
		}
		return c.set()
	}
	cases := map[string]string{
		"mer": "7332005", "merc": "7332005", "mercado": "7332005", "supermercado": "7332005",
		"super mercado": "7332005", "mercados perto de mim": "7332005", "mercearia": "9361023",
		"farm": "7326", "farmácia": "7326", "Farmacia": "7326", "drogaria": "7326", "drogarias": "7326",
		"posto": "7311", "posto de gasolina": "7311", "combustível": "7311",
		"padaria": "9361018", "panificadora": "9361018", "hospital": "7321", "pronto-socorro": "7321",
		"restaurante": "7315", "lanchonete": "7315015", "fast food": "7315015", "café": "9376002,9376006",
		"cafeteria": "9376002,9376006", "banco": "7328", "caixa eletrônico": "7397", "24 horas": "7397",
		"estacionamento": "7313,7369", "academia": "7320002", "oficina": "7310004", "mecânico": "7310004",
		"pet shop": "9361064", "bar": "9379004", "bares": "9379004", "shopping": "7373",
	}
	for q, want := range cases {
		if got := categoryOf(q); got != want {
			t.Errorf("%q: got %q, want %q", q, got, want)
		}
	}
	// Names, addresses and words still being typed stay a text search.
	for _, q := range []string{"mercado mm", "Pão de Açúcar", "Oba", "SQN 110", "Drogasil", "Farmácia Popular",
		"far", "res", "pro", "ban", "ba", "Barra", "Residencial", "Projeto", "Hospital Santa Lúcia", "Café do Sol"} {
		if got := categoryOf(q); got != "" {
			t.Errorf("specific name/address treated as generic category: %q → %s", q, got)
		}
	}
}

// Every prefix that triggers a category must lead to the category of the word
// being typed, never to another one listed earlier. Only the markets share a
// prefix on purpose: "mer" and "merc" mean supermarket before "merce" means grocer.
func TestSuggestionCategoryPrefixesAreUnambiguous(t *testing.T) {
	for _, c := range poiCategories {
		if c.minPrefix < 4 {
			continue
		}
		for _, alias := range c.aliases {
			for n := min(len(alias), c.minPrefix); n <= len(alias); n++ {
				got, ok := suggestionCategory(alias[:n])
				if !ok || got.set() != c.set() {
					t.Errorf("prefix %q of %q leads to %q, want %q", alias[:n], alias, got.set(), c.set())
				}
			}
		}
	}
}

// A category search returns the nearest places of that kind, subcategories
// included, even when their names do not contain the typed word.
func TestPharmacySuggestionsUseCategoryAndKeepNearestByDistance(t *testing.T) {
	poi := func(name string, id int, lon, lat float64) string {
		return fmt.Sprintf(`{"type":"POI","position":{"lat":%f,"lon":%f},"poi":{"name":%q,"categorySet":[{"id":%d}]},"address":{"freeformAddress":"Asa Norte, Brasília"}}`, lat, lon, name, id)
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/search/2/nearbySearch/.json" || q.Get("categorySet") != "7326" || q.Get("radius") != "5000" {
			t.Errorf("pharmacy must be a nearby category search: %s %v", r.URL.Path, q)
		}
		fmt.Fprintf(w, `{"results":[%s,%s,%s,%s,%s]}`,
			poi("Farmácia Distante", 7326, -47.8860, -15.7700),
			poi("Drogasil", 7326, -47.8860, -15.7515),
			poi("Loja de Roupas", 9361004, -47.8860, -15.7490),
			poi("Carlos Moura Hair", 7326, -47.8860, -15.7488),
			poi("Mais Leve Estética", 7326, -47.8860, -15.7489))
	}))
	defer provider.Close()
	a := suggestionTestAPI(provider.URL)
	r := call(t, a.handler(t.TempDir()), "GET", "/api/places/suggest?q=drogaria&lat=-15.7486&lon=-47.8860", "")
	var places []Place
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &places) != nil {
		t.Fatalf("status %d: %s", r.Code, r.Body)
	}
	if len(places) != 2 || places[0].Name != "Drogasil" || places[1].Name != "Farmácia Distante" {
		t.Fatalf("nearest pharmacy first; other kinds and beauty salons tagged as pharmacy dropped: %+v", places)
	}
}

func TestCategoryAcceptsSubcategories(t *testing.T) {
	restaurant, _ := suggestionCategory("restaurante")
	if !restaurant.matches(7315) || !restaurant.matches(7315015) || restaurant.matches(7326) || restaurant.matches(73150) {
		t.Fatal("restaurant must accept its subcategories and nothing else")
	}
}

func TestSuggestionsRestrictLocalityNormalizeAndCache(t *testing.T) {
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		q := r.URL.Query()
		if r.URL.Path != "/search/2/nearbySearch/.json" || q.Get("categorySet") != "7332005" || q.Get("q") != "" {
			t.Errorf("generic market must search category, not literal name: %s", r.URL.Path)
		}
		if q.Get("lat") != "-15.7939" || q.Get("lon") != "-47.8828" || q.Get("radius") != "5000" || q.Get("limit") != "100" || q.Get("key") != "test-search-key" {
			t.Error("missing category, region, location or credential")
		}
		if !strings.HasPrefix(r.UserAgent(), "Paondi/") {
			t.Error("missing provider identification")
		}
		near := suggestionFeature("Oba Hortifruti", -47.883, -15.794)
		wrongCategory := strings.Replace(suggestionFeature("Loja de Roupas", -47.883, -15.794), "7332005", "9361", 1)
		fmt.Fprintf(w, `{"results":[%s,%s,%s,%s,%s,%s,{"type":"POI","position":{"lat":90,"lon":400}}]}`,
			suggestionFeature("Pão de Açúcar", -47.90, -15.80), near, near, suggestionFeature("Outro país", -66.92, 10.44), wrongCategory, suggestionFeature("Bl P", -47.883, -15.794))
	}))
	defer provider.Close()
	a := suggestionTestAPI(provider.URL)
	handler := a.handler(t.TempDir())
	for _, query := range []string{"merc", "mercado"} {
		r := call(t, handler, "GET", "/api/places/suggest?q="+query+"&lat=-15.7939&lon=-47.8828", "")
		if r.Code != 200 {
			t.Fatalf("%d: %s", r.Code, r.Body.String())
		}
		var places []Place
		if err := json.Unmarshal(r.Body.Bytes(), &places); err != nil {
			t.Fatal(err)
		}
		if len(places) != 2 || places[0].Name != "Oba Hortifruti" || places[1].Name != "Pão de Açúcar" {
			t.Fatalf("literal, nonlocal, duplicate, misclassified or unordered results: %+v", places)
		}
		if places[0].Address != "CLS 107, Brasília, Distrito Federal, Brasil" {
			t.Fatal(places[0].Address)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("category prefixes did not share cache: %d calls", calls.Load())
	}
}

func TestSuggestionsConcurrentIdenticalQueriesShareProviderResult(t *testing.T) {
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		fmt.Fprintf(w, `{"results":[%s]}`, suggestionFeature("Supermercado", -47.88, -15.79))
	}))
	defer provider.Close()
	a := suggestionTestAPI(provider.URL)
	handler := a.handler(t.TempDir())
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := call(t, handler, "GET", "/api/places/suggest?q=merc&lat=-15.7939&lon=-47.8828", "")
			if r.Code != 200 {
				t.Errorf("%d: %s", r.Code, r.Body.String())
			}
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("duplicate provider calls: %d", calls.Load())
	}
}

func TestSuggestionsValidationAndUnknownData(t *testing.T) {
	a := newAPI()
	handler := a.handler(t.TempDir())
	for _, path := range []string{"/api/places/suggest?q=me&lat=-15.79&lon=-47.88", "/api/places/suggest?q=merc&lat=91&lon=-47.88", "/api/places/suggest?q=merc&lat=NaN&lon=-47.88", "/api/places/suggest?q=merc", "/api/places/suggest?q=merc&lat=-15.79&lon=-47.88&mode=invalid"} {
		if r := call(t, handler, "GET", path, ""); r.Code != 400 {
			t.Fatalf("invalid input accepted: %s (%d)", path, r.Code)
		}
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `{"results":[]}`) }))
	defer provider.Close()
	a.suggestions.url, a.suggestions.key = provider.URL, "test-search-key"
	r := call(t, handler, "GET", "/api/places/suggest?q=merc&lat=-15.79&lon=-47.88", "")
	if r.Code != 200 || strings.TrimSpace(r.Body.String()) != "[]" {
		t.Fatalf("empty results not explicit: %d %s", r.Code, r.Body.String())
	}
}

func TestSuggestionsFailuresAreNotCachedAndDoNotExposeCredential(t *testing.T) {
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			http.Error(w, "private upstream detail test-search-key", 500)
			return
		}
		fmt.Fprint(w, `{"results":[]}`)
	}))
	defer provider.Close()
	a := suggestionTestAPI(provider.URL)
	a.suggestions.interval = 0
	handler := a.handler(t.TempDir())
	path := "/api/places/suggest?q=merc&lat=-15.79&lon=-47.88"
	r := call(t, handler, "GET", path, "")
	if r.Code != 502 || strings.Contains(r.Body.String(), "private") || strings.Contains(r.Body.String(), "test-search-key") {
		t.Fatalf("invalid failure: %d %s", r.Code, r.Body.String())
	}
	if r = call(t, handler, "GET", path, ""); r.Code != 200 {
		t.Fatalf("cached failure: %d", r.Code)
	}
}

func TestSuggestionsWaitingRequestCanCancel(t *testing.T) {
	a := suggestionTestAPI("http://unused")
	a.suggestions.gate <- struct{}{}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	r := httptest.NewRequest("GET", "/api/places/suggest?q=merc&lat=-15.79&lon=-47.88", nil).WithContext(ctx)
	w := httptest.NewRecorder()
	a.handler(t.TempDir()).ServeHTTP(w, r)
	<-a.suggestions.gate
	if w.Code != 504 {
		t.Fatalf("waiting request did not cancel: %d", w.Code)
	}
}

func TestSuggestionsNamedSearchAndExplicitDestination(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search/2/search/Pão de Açúcar.json" || r.URL.Query().Get("categorySet") != "" {
			t.Error("specific name treated as category")
		}
		if r.URL.Query().Get("typeahead") == "false" && r.URL.Query().Get("radius") != "" {
			t.Error("explicit destination unexpectedly restricted to nearby area")
		}
		fmt.Fprintf(w, `{"results":[%s]}`, suggestionFeature("Pão de Açúcar", -48.5, -16.5))
	}))
	defer provider.Close()
	a := suggestionTestAPI(provider.URL)
	a.suggestions.interval = 0
	handler := a.handler(t.TempDir())
	path := "/api/places/suggest?q=P%C3%A3o%20de%20A%C3%A7%C3%BAcar&lat=-15.7939&lon=-47.8828"
	r := call(t, handler, "GET", path, "")
	if r.Code != 200 || strings.TrimSpace(r.Body.String()) != "[]" {
		t.Fatal("automatic search accepted distant result", r.Code, r.Body.String())
	}
	r = call(t, handler, "GET", path+"&mode=search", "")
	if r.Code != 200 || !strings.Contains(r.Body.String(), "Pão de Açúcar") {
		t.Fatal("explicit destination unavailable", r.Code, r.Body.String())
	}
}

// The list shows 6 suggestions; the map asks for up to 30 pins from the same
// cached TomTom answer, nearest first.
func TestSuggestionsMaxReturnsMorePinsFromOneQuery(t *testing.T) {
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		results := make([]string, 0, 40)
		for i := range 40 {
			results = append(results, suggestionFeature(fmt.Sprintf("Mercado %02d", i), -47.8828, -15.7939+float64(i)*0.0005))
		}
		fmt.Fprintf(w, `{"results":[%s]}`, strings.Join(results, ","))
	}))
	defer provider.Close()
	a := suggestionTestAPI(provider.URL)
	a.suggestions.interval = 0
	handler := a.handler(t.TempDir())
	count := func(path string) (int, string) {
		r := call(t, handler, "GET", path, "")
		var places []Place
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &places) != nil {
			t.Fatalf("%s: %d %s", path, r.Code, r.Body)
		}
		return len(places), places[0].Name
	}
	base := "/api/places/suggest?q=mercado&lat=-15.7939&lon=-47.8828"
	if n, first := count(base); n != 6 || first != "Mercado 00" {
		t.Fatalf("list must keep 6 nearest: %d, first %s", n, first)
	}
	if n, first := count(base + "&max=30"); n != 30 || first != "Mercado 00" {
		t.Fatalf("map must get 30 nearest: %d, first %s", n, first)
	}
	if calls.Load() != 1 {
		t.Fatalf("map pins must reuse the cached answer: %d calls", calls.Load())
	}
	for _, bad := range []string{"0", "61", "abc"} {
		if r := call(t, handler, "GET", base+"&max="+bad, ""); r.Code != 400 {
			t.Errorf("max=%s accepted: %d", bad, r.Code)
		}
	}
}

func TestSuggestionsWithoutKeyStayUnavailable(t *testing.T) {
	a := newAPI()
	a.suggestions.key = ""
	r := call(t, a.handler(t.TempDir()), "GET", "/api/places/suggest?q=mercado&lat=-15.79&lon=-47.88", "")
	if r.Code != 503 {
		t.Fatalf("unconfigured search fabricated results: %d %s", r.Code, r.Body.String())
	}
}
