package scalar

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func extractConfigJSON(t *testing.T, html string) map[string]any {
	t.Helper()

	const marker = "Scalar.createApiReference('#app', "
	start := strings.Index(html, marker)
	if start < 0 {
		t.Fatalf("marker %q not found in HTML:\n%s", marker, html)
	}
	rest := html[start+len(marker):]
	end := strings.Index(rest, ")\n")
	if end < 0 {
		t.Fatalf("closing paren not found after marker in HTML:\n%s", rest)
	}

	rawJSON := rest[:end]
	var cfg map[string]any
	if err := json.Unmarshal([]byte(rawJSON), &cfg); err != nil {
		t.Fatalf("failed to unmarshal config JSON %s: %v", rawJSON, err)
	}
	return cfg
}

func TestRenderDocumentSources(t *testing.T) {
	t.Run("absolute spec URL", func(t *testing.T) {
		html, err := Render(WithSpecURL("https://api.example.com/openapi.json"))
		if err != nil {
			t.Fatalf("Render failed: %v", err)
		}
		cfg := extractConfigJSON(t, html)
		if cfg["url"] != "https://api.example.com/openapi.json" {
			t.Fatalf("unexpected url: %v", cfg["url"])
		}
		if _, ok := cfg["content"]; ok {
			t.Fatalf("content should not be set when url is used")
		}
	})

	t.Run("relative spec URL", func(t *testing.T) {
		for _, specURL := range []string{"/openapi.yaml?version=1", "./openapi.json", "openapi.json"} {
			html, err := Render(WithSpecURL(specURL))
			if err != nil {
				t.Fatalf("Render(%q) failed: %v", specURL, err)
			}
			cfg := extractConfigJSON(t, html)
			if cfg["url"] != specURL {
				t.Fatalf("unexpected relative url: %v", cfg["url"])
			}
		}
	})

	t.Run("last document source wins", func(t *testing.T) {
		html, err := Render(
			WithSpecContent("openapi: 3.1.0"),
			WithSpecURL("/override.json"),
		)
		if err != nil {
			t.Fatalf("Render failed: %v", err)
		}
		cfg := extractConfigJSON(t, html)
		if cfg["url"] != "/override.json" {
			t.Fatalf("expected overridden url, got %#v", cfg["url"])
		}
		if _, ok := cfg["content"]; ok {
			t.Fatalf("expected previous content cleared, got %#v", cfg["content"])
		}

		htmlSources, err := Render(
			WithSpecURL("/old.json"),
			WithSources(Source{Title: "New", URL: "/new.json"}),
		)
		if err != nil {
			t.Fatalf("Render failed: %v", err)
		}
		cfgSources := extractConfigJSON(t, htmlSources)
		if _, ok := cfgSources["url"]; ok {
			t.Fatalf("expected previous url cleared, got %#v", cfgSources["url"])
		}
		if _, ok := cfgSources["sources"].([]any); !ok {
			t.Fatalf("expected sources set, got %#v", cfgSources["sources"])
		}

		htmlRawOverride, err := Render(
			WithSpecURL("/old.json"),
			WithConfig("content", "openapi: 3.1.0"),
		)
		if err != nil {
			t.Fatalf("Render failed: %v", err)
		}
		cfgRaw := extractConfigJSON(t, htmlRawOverride)
		if _, ok := cfgRaw["url"]; ok {
			t.Fatalf("expected previous url cleared by raw config, got %#v", cfgRaw["url"])
		}
		if cfgRaw["content"] != "openapi: 3.1.0" {
			t.Fatalf("expected raw content set, got %#v", cfgRaw["content"])
		}
	})

	t.Run("raw YAML content preserved losslessly", func(t *testing.T) {
		rawYAML := "openapi: 3.1.0\ninfo:\n  title: Demo\nsecurity:\n  - bearerAuth: []\nx-custom-root: preserved\n"
		html, err := Render(WithSpecContent(rawYAML))
		if err != nil {
			t.Fatalf("Render failed: %v", err)
		}
		cfg := extractConfigJSON(t, html)
		if cfg["content"] != rawYAML {
			t.Fatalf("expected raw YAML preserved, got %q", cfg["content"])
		}
	})

	t.Run("spec bytes copied defensively", func(t *testing.T) {
		raw := []byte(`{"openapi":"3.1.0","x-tag":"v1"}`)
		opt := WithSpecBytes(raw)
		raw[0] = 'X'

		html, err := Render(opt)
		if err != nil {
			t.Fatalf("Render failed: %v", err)
		}
		cfg := extractConfigJSON(t, html)
		if cfg["content"] != `{"openapi":"3.1.0","x-tag":"v1"}` {
			t.Fatalf("spec bytes mutated after option creation: %v", cfg["content"])
		}
	})

	t.Run("spec file", func(t *testing.T) {
		dir := t.TempDir()
		specPath := filepath.Join(dir, "openapi.yaml")
		want := "openapi: 3.0.3\ninfo:\n  title: File Spec\n"
		if err := os.WriteFile(specPath, []byte(want), 0o600); err != nil {
			t.Fatalf("write spec file: %v", err)
		}

		html, err := Render(WithSpecFile(specPath))
		if err != nil {
			t.Fatalf("Render failed: %v", err)
		}
		cfg := extractConfigJSON(t, html)
		if cfg["content"] != want {
			t.Fatalf("expected file content %q, got %v", want, cfg["content"])
		}
	})

	t.Run("standalone multiple sources", func(t *testing.T) {
		html, err := Render(WithSources(
			Source{Title: "V1", Slug: "v1", URL: "/v1/openapi.json", Default: true},
			Source{Title: "V2", Slug: "v2", Content: "openapi: 3.1.0"},
		))
		if err != nil {
			t.Fatalf("Render failed: %v", err)
		}
		cfg := extractConfigJSON(t, html)
		sources, ok := cfg["sources"].([]any)
		if !ok || len(sources) != 2 {
			t.Fatalf("expected 2 sources, got %#v", cfg["sources"])
		}
		first := sources[0].(map[string]any)
		if first["title"] != "V1" || first["slug"] != "v1" || first["url"] != "/v1/openapi.json" || first["default"] != true {
			t.Fatalf("unexpected first source: %#v", first)
		}
		second := sources[1].(map[string]any)
		if second["content"] != "openapi: 3.1.0" {
			t.Fatalf("unexpected second source: %#v", second)
		}
	})

	t.Run("raw config source via WithConfig", func(t *testing.T) {
		html, err := Render(WithConfig("url", "/raw/openapi.json"))
		if err != nil {
			t.Fatalf("Render failed: %v", err)
		}
		cfg := extractConfigJSON(t, html)
		if cfg["url"] != "/raw/openapi.json" {
			t.Fatalf("unexpected raw url: %v", cfg["url"])
		}
	})
}

func TestRenderBytesAndHandler(t *testing.T) {
	opts := []Option{
		WithSpecURL("/openapi.json"),
		WithMetaData(WithTitle("Handler Test")),
	}
	want, err := Render(opts...)
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}
	gotBytes, err := RenderBytes(opts...)
	if err != nil {
		t.Fatalf("RenderBytes failed: %v", err)
	}
	if string(gotBytes) != want {
		t.Fatalf("RenderBytes mismatch")
	}

	h, err := Handler(opts...)
	if err != nil {
		t.Fatalf("Handler failed: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/docs", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Fatalf("unexpected Content-Type: %q", ct)
	}
	if rec.Body.String() != want {
		t.Fatalf("handler body mismatch")
	}
}

func TestConfigJSONContract(t *testing.T) {
	html, err := Render(
		WithSpecURL("/openapi.json"),
		WithDocumentTitle("My Service"),
		WithSlug("my-service"),
		WithTheme(ThemeLaserwave),
		WithLayout(LayoutClassic),
		WithDarkMode(true),
		WithForceDarkModeState(ColorModeDark),
		WithHideDarkModeToggle(true),
		WithDefaultFonts(false),
		WithCustomCSS(".scalar-app { color: red; }"),
		WithShowSidebar(false),
		WithHideSearch(true),
		WithSearchHotKey("k"),
		WithHideModels(true),
		WithHideModelNames(true),
		WithHideTestRequestButton(true),
		WithHideClientButton(true),
		WithShowOperationID(true),
		WithDocumentDownloadType(DocumentDownloadJSON),
		WithShowDeveloperTools(DeveloperToolsAlways),
		WithDefaultOpenAllTags(true),
		WithDefaultOpenFirstTag(false),
		WithExpandAllModelSections(true),
		WithExpandAllResponses(true),
		WithTagsSorter(TagsSorterAlpha),
		WithOperationsSorter(OperationsSorterMethod),
		WithOperationTitleSource(OperationTitleSourcePath),
		WithOrderSchemaPropertiesBy(SchemaPropertiesOrderPreserve),
		WithOrderRequiredPropertiesFirst(false),
		WithIsLoading(true),
		WithDefaultHTTPClient("go", ClientNetHTTP),
		WithHiddenClients(ClientUnirest, ClientWget),
		WithAuthentication(
			WithPreferredSecurityScheme("bearerAuth"),
			WithSecurityScheme("bearerAuth", BearerScheme("tok-123")),
		),
		WithAuthentication(
			WithSecurityScheme("apiKey", APIKeyScheme("X-API-Key", APIKeyLocationHeader, "key-1")),
			WithSecurityScheme("basicAuth", BasicScheme("user", "pass")),
			WithSecurityScheme("oauth", OAuth2Scheme(
				OAuth2FlowAuthorizationCode,
				NewOAuth2Flow(
					"https://auth.example.com/authorize",
					"https://auth.example.com/token",
					WithOAuth2ClientID("cid"),
					WithOAuth2ClientSecret("csec"),
					WithOAuth2RedirectURI("https://app.example.com/cb"),
					WithOAuth2PKCE(PKCESHA256),
					WithOAuth2Scopes("read", "write"),
					WithOAuth2CustomToken("id_token"),
					WithOAuth2AdditionalAuthParams(map[string]string{"audience": "api"}),
					WithOAuth2AdditionalTokenParams(map[string]string{"resource": "v1"}),
					WithOAuth2CredentialsLocation(OAuth2CredentialsBody),
				),
			)),
		),
		WithPersistAuth(true),
		WithServers(Server{
			URL:         "https://{env}.api.example.com/v1",
			Description: "Parameterized server",
			Variables: map[string]ServerVariable{
				"env": {
					Default:     "staging",
					Enum:        []string{"staging", "prod"},
					Description: "Environment",
				},
			},
		}),
		WithBaseServerURL("https://api.example.com"),
		WithProxyURL("https://proxy.scalar.com"),
		WithPathRouting("/docs"),
		WithLocalization(Localization{
			Locale:       LocaleZhCN,
			Direction:    TextDirectionLTR,
			Translations: map[string]any{"search": "搜索"},
		}),
		WithMetaData(
			WithTitle("SEO Title"),
			WithDescription("SEO Desc"),
		),
		WithMetaData(
			WithOGTitle("OG Title"),
			WithOGDescription("OG Desc"),
			WithOGImage("https://example.com/og.png"),
			WithMetaKeyValue("twitterCard", "summary"),
		),
		WithFavicon("/favicon.svg"),
		WithTelemetry(false),
		WithAgent(AgentConfig{Key: "agent-key", Disabled: true}),
		WithMCP(MCPConfig{Name: "docs-mcp", URL: "https://mcp.example.com", Disabled: false}),
		WithPluginURLs("https://cdn.example.com/plugin.js"),
		WithConfig("customFlag", "enabled"),
	)
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}

	cfg := extractConfigJSON(t, html)

	expectedPrimitives := map[string]any{
		"url":                          "/openapi.json",
		"title":                        "My Service",
		"slug":                         "my-service",
		"theme":                        "laserwave",
		"layout":                       "classic",
		"darkMode":                     true,
		"forceDarkModeState":           "dark",
		"hideDarkModeToggle":           true,
		"withDefaultFonts":             false,
		"customCss":                    ".scalar-app { color: red; }",
		"showSidebar":                  false,
		"hideSearch":                   true,
		"searchHotKey":                 "k",
		"hideModels":                   true,
		"hideModelNames":               true,
		"hideTestRequestButton":        true,
		"hideClientButton":             true,
		"showOperationId":              true,
		"documentDownloadType":         "json",
		"showDeveloperTools":           "always",
		"defaultOpenAllTags":           true,
		"defaultOpenFirstTag":          false,
		"expandAllModelSections":       true,
		"expandAllResponses":           true,
		"tagsSorter":                   "alpha",
		"operationsSorter":             "method",
		"operationTitleSource":         "path",
		"orderSchemaPropertiesBy":      "preserve",
		"orderRequiredPropertiesFirst": false,
		"isLoading":                    true,
		"persistAuth":                  true,
		"baseServerURL":                "https://api.example.com",
		"proxyUrl":                     "https://proxy.scalar.com",
		"favicon":                      "/favicon.svg",
		"telemetry":                    false,
		"customFlag":                   "enabled",
	}
	for k, want := range expectedPrimitives {
		if cfg[k] != want {
			t.Errorf("cfg[%q] = %#v, want %#v", k, cfg[k], want)
		}
	}

	httpClient := cfg["defaultHttpClient"].(map[string]any)
	if httpClient["targetKey"] != "go" || httpClient["clientKey"] != ClientNetHTTP {
		t.Errorf("unexpected defaultHttpClient: %#v", httpClient)
	}

	hidden := cfg["hiddenClients"].([]any)
	if len(hidden) != 2 || hidden[0] != ClientUnirest || hidden[1] != ClientWget {
		t.Errorf("unexpected hiddenClients: %#v", hidden)
	}

	auth, ok := cfg["authentication"].(map[string]any)
	if !ok {
		t.Fatalf("authentication must be a JSON object, got %T", cfg["authentication"])
	}
	if auth["preferredSecurityScheme"] != "bearerAuth" {
		t.Errorf("unexpected preferredSecurityScheme: %#v", auth["preferredSecurityScheme"])
	}
	schemes := auth["securitySchemes"].(map[string]any)
	if schemes["bearerAuth"].(map[string]any)["token"] != "tok-123" {
		t.Errorf("unexpected bearerAuth scheme: %#v", schemes["bearerAuth"])
	}
	if schemes["apiKey"].(map[string]any)["in"] != "header" {
		t.Errorf("unexpected apiKey scheme: %#v", schemes["apiKey"])
	}
	if schemes["basicAuth"].(map[string]any)["username"] != "user" {
		t.Errorf("unexpected basicAuth scheme: %#v", schemes["basicAuth"])
	}
	oauthFlow := schemes["oauth"].(map[string]any)["flows"].(map[string]any)["authorizationCode"].(map[string]any)
	if oauthFlow["x-usePkce"] != "SHA-256" || oauthFlow["x-scalar-client-id"] != "cid" {
		t.Errorf("unexpected oauth flow: %#v", oauthFlow)
	}
	if oauthFlow["x-tokenName"] != "id_token" || oauthFlow["x-scalar-credentials-location"] != "body" {
		t.Errorf("unexpected oauth extensions: %#v", oauthFlow)
	}

	pathRouting := cfg["pathRouting"].(map[string]any)
	if pathRouting["basePath"] != "/docs" {
		t.Errorf("unexpected pathRouting: %#v", pathRouting)
	}

	loc := cfg["localization"].(map[string]any)
	if loc["locale"] != LocaleZhCN || loc["direction"] != "ltr" {
		t.Errorf("unexpected localization: %#v", loc)
	}
	if loc["translations"].(map[string]any)["search"] != "搜索" {
		t.Errorf("unexpected translations: %#v", loc["translations"])
	}

	md := cfg["metaData"].(map[string]any)
	if md["title"] != "SEO Title" || md["description"] != "SEO Desc" || md["ogTitle"] != "OG Title" || md["twitterCard"] != "summary" {
		t.Errorf("unexpected metaData: %#v", md)
	}

	agent := cfg["agent"].(map[string]any)
	if agent["key"] != "agent-key" || agent["disabled"] != true {
		t.Errorf("unexpected agent: %#v", agent)
	}

	mcp := cfg["mcp"].(map[string]any)
	if mcp["name"] != "docs-mcp" || mcp["url"] != "https://mcp.example.com" {
		t.Errorf("unexpected mcp: %#v", mcp)
	}

	plugins := cfg["pluginUrls"].([]any)
	if len(plugins) != 1 || plugins[0] != "https://cdn.example.com/plugin.js" {
		t.Errorf("unexpected pluginUrls: %#v", plugins)
	}
}

func TestHiddenClientsVariantsAndLocalePreserve(t *testing.T) {
	htmlAll, err := Render(WithSpecURL("/spec.json"), WithHideAllClients())
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}
	if cfg := extractConfigJSON(t, htmlAll); cfg["hiddenClients"] != true {
		t.Fatalf("expected hiddenClients=true, got %#v", cfg["hiddenClients"])
	}

	htmlEmpty, err := Render(WithSpecURL("/spec.json"), WithHiddenClients())
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}
	if list, ok := extractConfigJSON(t, htmlEmpty)["hiddenClients"].([]any); !ok || len(list) != 0 {
		t.Fatalf("expected empty array for hiddenClients, got %#v", extractConfigJSON(t, htmlEmpty)["hiddenClients"])
	}

	htmlByTarget, err := Render(
		WithSpecURL("/spec.json"),
		WithHiddenClientsByTarget(map[string]any{
			"shell": true,
			"node":  []string{"unirest"},
		}),
		WithLocalization(Localization{Direction: TextDirectionRTL, Translations: map[string]any{"ok": "好"}}),
		WithLocale(LocaleAR),
	)
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}
	cfg := extractConfigJSON(t, htmlByTarget)
	byTarget := cfg["hiddenClients"].(map[string]any)
	if byTarget["shell"] != true {
		t.Fatalf("unexpected target map: %#v", byTarget)
	}
	loc := cfg["localization"].(map[string]any)
	if loc["locale"] != LocaleAR || loc["direction"] != "rtl" {
		t.Fatalf("WithLocale should preserve direction, got %#v", loc)
	}
}

func TestHTMLOutputAndTitlePriority(t *testing.T) {
	t.Run("default title", func(t *testing.T) {
		html, err := Render(WithSpecURL("/openapi.json"))
		if err != nil {
			t.Fatalf("Render failed: %v", err)
		}
		if !strings.Contains(html, "<title>API Reference</title>") {
			t.Fatalf("expected default title, got:\n%s", html)
		}
		if strings.Contains(html, `<link rel="icon"`) {
			t.Fatalf("did not expect favicon link when unset")
		}
		if !strings.Contains(html, `<script src="`+DefaultCDN+`"></script>`) {
			t.Fatalf("expected default CDN script tag")
		}
	})

	t.Run("document title fallback and metaData override", func(t *testing.T) {
		htmlDoc, err := Render(WithSpecURL("/openapi.json"), WithDocumentTitle("Doc Title"))
		if err != nil {
			t.Fatalf("Render failed: %v", err)
		}
		if !strings.Contains(htmlDoc, "<title>Doc Title</title>") {
			t.Fatalf("expected Doc Title, got:\n%s", htmlDoc)
		}

		htmlMeta, err := Render(
			WithSpecURL("/openapi.json"),
			WithDocumentTitle("Doc Title"),
			WithMetaData(WithTitle("Meta Title")),
			WithFavicon("/icon.png"),
			WithCDN("https://cdn.example.com/scalar.js"),
			WithOverrideCSS(".custom { color: #111; }"),
			WithCustomHeadJS("window.__HEAD__ = true;"),
			WithCustomBodyJS("window.__BODY__ = true;"),
		)
		if err != nil {
			t.Fatalf("Render failed: %v", err)
		}
		for _, want := range []string{
			"<title>Meta Title</title>",
			`<link rel="icon" href="/icon.png" />`,
			`<script src="https://cdn.example.com/scalar.js"></script>`,
			"<style>.custom { color: #111; }</style>",
			"<script>window.__HEAD__ = true;</script>",
			"<script>window.__BODY__ = true;</script>",
		} {
			if !strings.Contains(htmlMeta, want) {
				t.Errorf("HTML missing %q:\n%s", want, htmlMeta)
			}
		}
	})
}

func TestSecurity(t *testing.T) {
	t.Run("script breakout XSS escaped in JSON and HTML", func(t *testing.T) {
		payload := `</script><script>alert(1)</script>`
		html, err := Render(
			WithSpecContent(payload),
			WithMetaData(WithTitle(payload)),
			WithCustomCSS(payload),
		)
		if err != nil {
			t.Fatalf("Render failed: %v", err)
		}
		if strings.Contains(html, "</script><script>alert(1)</script>") {
			t.Fatalf("unescaped XSS payload found in HTML:\n%s", html)
		}
		cfg := extractConfigJSON(t, html)
		if cfg["content"] != payload {
			t.Fatalf("escaped JSON should decode back to original payload, got %q", cfg["content"])
		}
	})

	t.Run("forward-compatible values and data image favicon", func(t *testing.T) {
		for _, fav := range []string{
			"data:image/svg+xml;base64,PHN2Zz48L3N2Zz4=",
			"data:image/png;base64,iVBORw0KGgo=",
		} {
			html, err := Render(
				WithSpecURL("/ok.json"),
				WithFavicon(fav),
				WithBaseServerURL("//api.example.com/v1"),
				WithDocumentDownloadType(DocumentDownloadType("custom")),
				WithLayout(Layout("custom-layout")),
				WithLocalization(Localization{Locale: LocaleEN, Direction: TextDirection("custom-dir")}),
			)
			if err != nil {
				t.Fatalf("Render(%q) failed: %v", fav, err)
			}
			cfg := extractConfigJSON(t, html)
			if cfg["favicon"] != fav || cfg["baseServerURL"] != "//api.example.com/v1" {
				t.Fatalf("unexpected config: %#v", cfg)
			}
		}
	})

	t.Run("dangerous URLs rejected at HTML asset boundaries", func(t *testing.T) {
		badURLs := []string{
			"",
			"   ",
			"javascript:alert(1)",
			"JAVASCRIPT:alert(1)",
			"data:text/html,<script>alert(1)</script>",
			"data:image/svg+xml.evil,foo",
			"vbscript:msgbox(1)",
			"file:///etc/passwd",
			"//evil.com/spec.json",
			"https://example.com/\nspec.json",
		}
		for _, bad := range badURLs {
			cases := []struct {
				name string
				opt  Option
			}{
				{"CDN", WithCDN(bad)},
				{"SpecURL", WithSpecURL(bad)},
				{"Favicon", WithFavicon(bad)},
				{"Sources", WithSources(Source{URL: bad})},
			}
			for _, tc := range cases {
				opts := []Option{tc.opt}
				if tc.name != "SpecURL" && tc.name != "Sources" {
					opts = append(opts, WithSpecURL("/ok.json"))
				}
				_, err := Render(opts...)
				if !errors.Is(err, ErrInvalidConfig) {
					t.Errorf("%s with %q: expected ErrInvalidConfig, got %v", tc.name, bad, err)
				}
			}
		}
	})

	t.Run("override CSS protects style tag without breaking valid CSS", func(t *testing.T) {
		css := `@import "https://fonts.example.com/a.css"; .btn[data-action="submit"] > span::before { content: "&copy;"; background: url("data:image/svg+xml,<svg></svg>"); } </style></sty</style>le><script>alert(1)</script>`
		html, err := Render(WithSpecURL("/ok.json"), WithOverrideCSS(css))
		if err != nil {
			t.Fatalf("Render failed: %v", err)
		}
		styleStart := strings.Index(html, "<style>")
		styleEnd := strings.Index(html, "</style>")
		if styleStart < 0 || styleEnd < styleStart {
			t.Fatalf("expected <style> block in HTML:\n%s", html)
		}
		styleContent := html[styleStart+len("<style>") : styleEnd]
		if strings.Contains(strings.ToLower(styleContent), "</style") {
			t.Fatalf("sanitized CSS still contains closing style tag: %s", styleContent)
		}
		for _, preserved := range []string{
			`@import "https://fonts.example.com/a.css";`,
			`.btn[data-action="submit"] > span::before`,
			`content: "&copy;"`,
			`url("data:image/svg+xml,<svg></svg>")`,
		} {
			if !strings.Contains(styleContent, preserved) {
				t.Errorf("valid CSS %q was unexpectedly altered: %s", preserved, styleContent)
			}
		}
	})
}

func TestValidationErrors(t *testing.T) {
	t.Run("nil options are ignored", func(t *testing.T) {
		html, err := Render(
			nil,
			WithSpecURL("/ok.json"),
			WithAuthentication(nil, WithPreferredSecurityScheme("bearer")),
			WithMetaData(nil, WithTitle("Safe Title")),
		)
		if err != nil {
			t.Fatalf("expected nil options to be ignored, got %v", err)
		}
		if !strings.Contains(html, "<title>Safe Title</title>") {
			t.Fatalf("expected Safe Title in HTML")
		}
	})

	_, missingFileErr := Render(WithSpecFile(filepath.Join(t.TempDir(), "does-not-exist.yaml")))
	if missingFileErr == nil {
		t.Fatalf("expected error for missing spec file")
	}

	emptyFile := filepath.Join(t.TempDir(), "empty.yaml")
	if err := os.WriteFile(emptyFile, []byte("   \n"), 0o600); err != nil {
		t.Fatalf("write empty file: %v", err)
	}

	cases := []struct {
		name string
		opts []Option
	}{
		{"no document source", nil},
		{"empty spec content", []Option{WithSpecContent("  ")}},
		{"empty spec file path", []Option{WithSpecFile("")}},
		{"empty spec file content", []Option{WithSpecFile(emptyFile)}},
		{"empty sources slice", []Option{WithSources()}},
		{"source missing url and content", []Option{WithSources(Source{Title: "Empty"})}},
		{"source has both url and content", []Option{WithSources(Source{URL: "/a.json", Content: "{}"})}},
		{"empty config key", []Option{WithSpecURL("/ok.json"), WithConfig(" ", 1)}},
		{"empty theme", []Option{WithSpecURL("/ok.json"), WithTheme("")}},
		{"empty layout", []Option{WithSpecURL("/ok.json"), WithLayout("")}},
		{"empty forceDarkModeState", []Option{WithSpecURL("/ok.json"), WithForceDarkModeState("")}},
		{"empty documentDownloadType", []Option{WithSpecURL("/ok.json"), WithDocumentDownloadType("")}},
		{"empty showDeveloperTools", []Option{WithSpecURL("/ok.json"), WithShowDeveloperTools("")}},
		{"empty tagsSorter", []Option{WithSpecURL("/ok.json"), WithTagsSorter("")}},
		{"empty operationsSorter", []Option{WithSpecURL("/ok.json"), WithOperationsSorter("")}},
		{"empty operationTitleSource", []Option{WithSpecURL("/ok.json"), WithOperationTitleSource("")}},
		{"empty orderSchemaPropertiesBy", []Option{WithSpecURL("/ok.json"), WithOrderSchemaPropertiesBy("")}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Render(tc.opts...)
			if !errors.Is(err, ErrInvalidConfig) {
				t.Fatalf("expected ErrInvalidConfig, got %v", err)
			}
		})
	}
}

func TestImmutabilityAndConcurrency(t *testing.T) {
	sources := []Source{{Title: "v1", URL: "/v1.json"}}
	hidden := []string{ClientCurl}
	byTarget := map[string]any{"node": []string{"axios"}}
	plugins := []string{"https://cdn.example.com/p1.js"}
	translations := map[string]any{"search": "Search"}
	scopes := []string{"read"}
	authParams := map[string]string{"prompt": "consent"}
	servers := []Server{{
		URL:       "https://{env}.example.com",
		Variables: map[string]ServerVariable{"env": {Default: "dev", Enum: []string{"dev", "prod"}}},
	}}

	opts := []Option{
		WithSources(sources...),
		WithHiddenClientsByTarget(byTarget),
		WithPluginURLs(plugins...),
		WithLocalization(Localization{Locale: LocaleEN, Translations: translations}),
		WithServers(servers...),
		WithAuthentication(
			WithPreferredSecurityScheme("oauth"),
			WithSecurityScheme("oauth", OAuth2Scheme(
				OAuth2FlowAuthorizationCode,
				NewOAuth2Flow("https://a.example.com", "https://t.example.com",
					WithOAuth2Scopes(scopes...),
					WithOAuth2AdditionalAuthParams(authParams),
				),
			)),
		),
	}
	hiddenOpt := WithHiddenClients(hidden...)

	// Mutate caller inputs after creating options.
	sources[0].Title = "mutated"
	hidden[0] = "mutated"
	byTarget["node"].([]string)[0] = "mutated"
	plugins[0] = "https://evil.example.com/p2.js"
	translations["search"] = "Mutated"
	scopes[0] = "mutated"
	authParams["prompt"] = "mutated"
	servers[0].Variables["env"].Enum[0] = "mutated"

	baseline, err := Render(opts...)
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}
	cfg := extractConfigJSON(t, baseline)
	if cfg["sources"].([]any)[0].(map[string]any)["title"] != "v1" {
		t.Fatalf("sources mutated")
	}
	if cfg["pluginUrls"].([]any)[0] != "https://cdn.example.com/p1.js" {
		t.Fatalf("pluginUrls mutated")
	}
	if cfg["localization"].(map[string]any)["translations"].(map[string]any)["search"] != "Search" {
		t.Fatalf("translations mutated")
	}
	if cfg["servers"].([]any)[0].(map[string]any)["variables"].(map[string]any)["env"].(map[string]any)["enum"].([]any)[0] != "dev" {
		t.Fatalf("server enum mutated")
	}
	if cfg["hiddenClients"].(map[string]any)["node"].([]any)[0] != "axios" {
		t.Fatalf("hiddenClientsByTarget mutated")
	}
	oauthFlow := cfg["authentication"].(map[string]any)["securitySchemes"].(map[string]any)["oauth"].(map[string]any)["flows"].(map[string]any)["authorizationCode"].(map[string]any)
	if oauthFlow["selectedScopes"].([]any)[0] != "read" || oauthFlow["x-scalar-security-query"].(map[string]any)["prompt"] != "consent" {
		t.Fatalf("oauth params mutated: %#v", oauthFlow)
	}

	hiddenHTML, err := Render(WithSpecURL("/spec.json"), hiddenOpt)
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}
	if extractConfigJSON(t, hiddenHTML)["hiddenClients"].([]any)[0] != ClientCurl {
		t.Fatalf("hiddenClients mutated")
	}

	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, renderErr := Render(opts...)
			if renderErr != nil {
				t.Errorf("concurrent Render failed: %v", renderErr)
				return
			}
			if got != baseline {
				t.Errorf("concurrent Render output mismatch")
			}
		}()
	}
	wg.Wait()
}
