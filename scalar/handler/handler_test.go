package handler_test

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	scalargo "github.com/flightzw/golego/scalar"
	"github.com/flightzw/golego/scalar/handler"
)

const spec = `{"openapi":"3.0.3","info":{"title":"Test","version":"1"},"paths":{},"security":[{"bearerAuth":[]}],"x-marker":"preserve-me"}`

type server struct{ *http.ServeMux }

func (s server) HandleFunc(path string, h http.HandlerFunc) { s.ServeMux.HandleFunc(path, h) }

func newServer() server { return server{http.NewServeMux()} }

func register(t *testing.T, s server, cfg handler.Config, opts ...scalargo.Option) {
	t.Helper()
	if err := handler.RegisterScalarDocHTTPServer(s, cfg, opts...); err != nil {
		t.Fatal(err)
	}
}

func get(mux server, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

func TestLocalAccessURLs(t *testing.T) {
	t.Run("with port", func(t *testing.T) {
		var output bytes.Buffer
		previous := log.Writer()
		log.SetOutput(&output)
		t.Cleanup(func() { log.SetOutput(previous) })
		register(t, newServer(), handler.Config{
			Port: "8000", Path: "/docs", SpecPath: "/openapi.json", Docs: []byte(spec),
		})
		for _, want := range []string{"http://localhost:8000/docs", "http://localhost:8000/openapi.json"} {
			if !strings.Contains(output.String(), want) {
				t.Errorf("missing URL %s in logs: %s", want, output.String())
			}
		}
	})

	t.Run("without port", func(t *testing.T) {
		var output bytes.Buffer
		previous := log.Writer()
		log.SetOutput(&output)
		t.Cleanup(func() { log.SetOutput(previous) })
		register(t, newServer(), handler.Config{
			Path: "/docs", SpecPath: "/openapi.json", Docs: []byte(spec),
		})
		for _, want := range []string{"'/docs'", "'/openapi.json'"} {
			if !strings.Contains(output.String(), want) {
				t.Errorf("missing path %s in logs: %s", want, output.String())
			}
		}
	})
}

func TestInvalidPortDoesNotRegisterRoutes(t *testing.T) {
	for _, port := range []string{"0", "-1", "65536", "http", ":8000"} {
		t.Run(port, func(t *testing.T) {
			mux := newServer()
			if err := handler.RegisterScalarDocHTTPServer(mux, handler.Config{
				Port: port, Path: "/docs", SpecPath: "/openapi.json", Docs: []byte(spec),
			}); err == nil {
				t.Fatal("expected invalid port error")
			}
			for _, path := range []string{"/docs", "/openapi.json"} {
				if w := get(mux, path); w.Code != http.StatusNotFound {
					t.Fatalf("invalid port left a route at %s", path)
				}
			}
		})
	}
}

func TestPageUsesScalarRenderer(t *testing.T) {
	opts := append(handler.UseDefaultScalarOptions("Custom title"),
		nil,
		scalargo.WithHideModelNames(true),
		scalargo.WithCustomBodyJS("console.log('custom script')"),
	)
	want, err := scalargo.Render(append(append([]scalargo.Option(nil), opts...), scalargo.WithSpecURL("/openapi.json"))...)
	if err != nil {
		t.Fatal(err)
	}
	mux := newServer()
	register(t, mux, handler.Config{Path: "/docs", SpecPath: "/openapi.json", Docs: []byte(spec)}, opts...)
	w := get(mux, "/docs")
	if w.Code != http.StatusOK || w.Body.String() != want || w.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("response differs from scalar.Render: status=%d headers=%v body=%s", w.Code, w.Header(), w.Body.String())
	}

	_, tail, ok := strings.Cut(w.Body.String(), "Scalar.createApiReference('#app', ")
	if !ok {
		t.Fatal("missing Scalar initialization")
	}
	encoded, _, _ := strings.Cut(tail, ")\n")
	var config map[string]any
	if err := json.Unmarshal([]byte(encoded), &config); err != nil {
		t.Fatal(err)
	}
	if config["showDeveloperTools"] != "localhost" || config["orderSchemaPropertiesBy"] != "preserve" || config["hideModelNames"] != true {
		t.Fatalf("unexpected rendered config fields: %#v", config)
	}
	loc, ok := config["localization"].(map[string]any)
	if !ok || loc["locale"] != "zh-CN" {
		t.Fatalf("unexpected localization config: %#v", config["localization"])
	}
	md, ok := config["metaData"].(map[string]any)
	if !ok || md["title"] != "Custom title" {
		t.Fatalf("unexpected metaData config: %#v", config["metaData"])
	}
}

func TestPageLoadsOriginalSpecFromURL(t *testing.T) {
	mux := newServer()
	register(t, mux, handler.Config{
		Path: "/docs", SpecPath: "/openapi.json", Docs: []byte(spec),
	}, scalargo.WithSpecContent("openapi: 3.1.0"))
	page := get(mux, "/docs").Body.String()
	_, tail, ok := strings.Cut(page, "Scalar.createApiReference('#app', ")
	if !ok {
		t.Fatal("missing Scalar initialization")
	}
	encoded, _, _ := strings.Cut(tail, ")\n")
	var config map[string]any
	if err := json.Unmarshal([]byte(encoded), &config); err != nil {
		t.Fatal(err)
	}
	if config["url"] != "/openapi.json" || config["content"] != nil {
		t.Fatalf("expected relative URL source without embedded content: %v", config)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, config["url"].(string), nil))
	if w.Code != http.StatusOK || w.Body.String() != spec {
		t.Fatalf("spec URL did not return original JSON: %d %s", w.Code, w.Body.String())
	}
	var document map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &document); err != nil {
		t.Fatal(err)
	}
	if document["security"] == nil || document["x-marker"] != "preserve-me" {
		t.Fatalf("spec fields lost: %v", document)
	}
}

func TestOptionsAreNotOverwritten(t *testing.T) {
	opts := make([]scalargo.Option, 1, 4)
	opts[0] = scalargo.WithTheme(scalargo.ThemeKepler)
	a, b := newServer(), newServer()
	register(t, a, handler.Config{Path: "/docs", SpecURL: "https://example.com/DOC_A"}, opts...)
	register(t, b, handler.Config{Path: "/docs", SpecURL: "https://example.com/DOC_B"}, opts...)
	if opts[:cap(opts)][1] != nil {
		t.Fatal("registration modified caller's option backing array")
	}
	if body := get(a, "/docs").Body.String(); !strings.Contains(body, "DOC_A") || strings.Contains(body, "DOC_B") {
		t.Fatalf("first registration serves the wrong spec: %s", body)
	}
}

func TestExternalSpecDoesNotRegisterLocalRoute(t *testing.T) {
	for _, specURL := range []string{"https://example.com/openapi.json", "https://example.com"} {
		t.Run(specURL, func(t *testing.T) {
			mux := newServer()
			register(t, mux, handler.Config{Path: "/docs", SpecURL: specURL})
			if w := get(mux, "/openapi.json"); w.Code != http.StatusNotFound {
				t.Fatalf("external spec created a local route: %d", w.Code)
			}
			if w := get(mux, "/docs"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), specURL) {
				t.Fatalf("external URL missing from page: %d %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestRelativeSpecURL(t *testing.T) {
	for _, specURL := range []string{"/openapi.json", "/openapi.json?x=1", "./openapi.json", "openapi.json"} {
		t.Run(specURL, func(t *testing.T) {
			mux := newServer()
			register(t, mux, handler.Config{Path: "/docs", SpecURL: specURL})
			if w := get(mux, "/openapi.json"); w.Code != http.StatusNotFound {
				t.Fatalf("relative SpecURL created a local route when SpecPath is empty: %d", w.Code)
			}
			w := get(mux, "/docs")
			if w.Code != http.StatusOK {
				t.Fatalf("unexpected status: %d", w.Code)
			}
			_, tail, ok := strings.Cut(w.Body.String(), "Scalar.createApiReference('#app', ")
			if !ok {
				t.Fatal("missing Scalar initialization")
			}
			encoded, _, _ := strings.Cut(tail, ")\n")
			var config map[string]any
			if err := json.Unmarshal([]byte(encoded), &config); err != nil {
				t.Fatal(err)
			}
			if config["url"] != specURL {
				t.Fatalf("expected url %q, got %#v", specURL, config["url"])
			}
		})
	}
}

func TestSpecPathServesOriginalDocs(t *testing.T) {
	for _, tc := range []struct {
		name        string
		docs        string
		contentType string
	}{
		{name: "JSON", docs: spec, contentType: "application/json; charset=utf-8"},
		{name: "YAML", docs: "openapi: 3.0.3\ninfo:\n  title: Test\n  version: '1'\npaths: {}\nx-marker: preserve-me\n", contentType: "application/yaml; charset=utf-8"},
	} {
		for _, specURL := range []string{"", "https://example.com/openapi.json"} {
			t.Run(tc.name+"/"+specURL, func(t *testing.T) {
				mux := newServer()
				register(t, mux, handler.Config{Path: "/docs", SpecPath: "/openapi.json", SpecURL: specURL, Docs: []byte(tc.docs)})
				w := get(mux, "/openapi.json")
				if w.Code != http.StatusOK || w.Body.String() != tc.docs || w.Header().Get("Content-Type") != tc.contentType {
					t.Fatalf("unexpected spec response: status=%d headers=%v body=%s", w.Code, w.Header(), w.Body.String())
				}
				page := get(mux, "/docs")
				wantURL := specURL
				if wantURL == "" {
					wantURL = "/openapi.json"
				}
				if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), wantURL) {
					t.Fatalf("SpecPath changed page source: status=%d body=%s", page.Code, page.Body.String())
				}
			})
		}
	}
}

func TestInvalidConfigDoesNotRegisterRoutes(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  handler.Config
		opts []scalargo.Option
	}{
		{name: "empty page", cfg: handler.Config{Docs: []byte(spec)}},
		{name: "relative page", cfg: handler.Config{Path: "docs", Docs: []byte(spec)}},
		{name: "page query", cfg: handler.Config{Path: "/docs?x=1", Docs: []byte(spec)}},
		{name: "page pattern", cfg: handler.Config{Path: "/docs/{name}", Docs: []byte(spec)}},
		{name: "empty docs", cfg: handler.Config{Path: "/docs", SpecPath: "/openapi.json"}},
		{name: "missing spec source", cfg: handler.Config{Path: "/docs", Docs: []byte(spec)}},
		{name: "blank docs", cfg: handler.Config{Path: "/docs", SpecPath: "/openapi.json", Docs: []byte(" \n\t")}},
		{name: "invalid URL", cfg: handler.Config{Path: "/docs", SpecURL: "%"}},
		{name: "unsafe scheme", cfg: handler.Config{Path: "/docs", SpecURL: "javascript:alert(1)"}},
		{name: "missing host", cfg: handler.Config{Path: "/docs", SpecURL: "https:/openapi.json"}},
		{name: "credentials in URL", cfg: handler.Config{Path: "/docs", SpecURL: "https://user:pass@example.com/openapi.json"}},
		{name: "scheme relative", cfg: handler.Config{Path: "/docs", SpecURL: "//example.com/openapi.json"}},
		{name: "render failure", cfg: handler.Config{Path: "/docs", SpecPath: "/openapi.json", Docs: []byte(spec)}, opts: []scalargo.Option{scalargo.WithCDN("javascript:alert(1)")}},
		{name: "relative spec path", cfg: handler.Config{Path: "/docs", SpecPath: "openapi.json", Docs: []byte(spec)}},
		{name: "spec path query", cfg: handler.Config{Path: "/docs", SpecPath: "/openapi.json?x=1", Docs: []byte(spec)}},
		{name: "conflicting paths", cfg: handler.Config{Path: "/docs", SpecPath: "/docs", Docs: []byte(spec)}},
		{name: "spec route needs docs", cfg: handler.Config{Path: "/docs", SpecPath: "/openapi.json", SpecURL: "https://example.com/openapi.json"}},
		{name: "spec route render failure", cfg: handler.Config{Path: "/docs", SpecPath: "/openapi.json", Docs: []byte(spec)}, opts: []scalargo.Option{scalargo.WithCDN("javascript:alert(1)")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mux := newServer()
			if err := handler.RegisterScalarDocHTTPServer(mux, tc.cfg, tc.opts...); err == nil {
				t.Fatal("expected registration error")
			}
			for _, path := range []string{"/docs", "/openapi.json"} {
				if w := get(mux, path); w.Code != http.StatusNotFound {
					t.Fatalf("failed registration left a route at %s", path)
				}
			}
		})
	}
	if err := handler.RegisterScalarDocHTTPServer(nil, handler.Config{}); err == nil {
		t.Fatal("expected nil server error")
	}
}

func TestCachedPageAndImmutableDocs(t *testing.T) {
	mux := newServer()
	docs := []byte(spec)
	calls := 0
	register(t, mux, handler.Config{Path: "/docs", SpecPath: "/openapi.json", Docs: docs}, func(*scalargo.Options) { calls++ })
	want := get(mux, "/docs").Body.String()
	clear(docs)
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			if w := get(mux, "/docs"); w.Code != http.StatusOK || w.Body.String() != want {
				t.Errorf("cached page changed: status=%d", w.Code)
			}
			if w := get(mux, "/openapi.json"); w.Code != http.StatusOK || w.Body.String() != spec {
				t.Errorf("spec changed after registration: status=%d body=%s", w.Code, w.Body.String())
			}
		})
	}
	wg.Wait()
	if calls != 1 {
		t.Fatalf("options executed %d times; expected once", calls)
	}
}

func TestYAMLUsesScalarRenderer(t *testing.T) {
	const docs = "openapi: 3.0.3\ninfo:\n  title: Test\n  version: '1'\npaths: {}\n"
	want, err := scalargo.Render(scalargo.WithSpecURL("/openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	mux := newServer()
	register(t, mux, handler.Config{Path: "/docs", SpecPath: "/openapi.yaml", Docs: []byte(docs)})
	if w := get(mux, "/docs"); w.Code != http.StatusOK || w.Body.String() != want {
		t.Fatalf("YAML rendering differs from scalar.Render: %d %s", w.Code, w.Body.String())
	}
}
