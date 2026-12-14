package scalar

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"strings"
)

const defaultTitle = "API Reference"

var htmlTemplate = template.Must(template.New("scalar-js-api").Parse(`<!doctype html>
<html>
  <head>
    <title>{{.Title}}</title>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    {{- if .Favicon}}
    <link rel="icon" href="{{.Favicon}}" />
    {{- end}}
    {{- if .OverrideCSS}}
    <style>{{.OverrideCSS}}</style>
    {{- end}}
    {{- if .CustomHeadJS}}
    <script>{{.CustomHeadJS}}</script>
    {{- end}}
  </head>
  <body>
    <div id="app"></div>
    <script src="{{.CDN}}"></script>
    <script>
      Scalar.createApiReference('#app', {{.ConfigJSON}})
    </script>
    {{- if .CustomBodyJS}}
    <script>{{.CustomBodyJS}}</script>
    {{- end}}
  </body>
</html>
`))

// Render generates the complete Scalar API Reference HTML page for the provided options.
func Render(opts ...Option) (string, error) {
	b, err := RenderBytes(opts...)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// RenderBytes generates the complete Scalar API Reference HTML page as a byte slice.
func RenderBytes(opts ...Option) ([]byte, error) {
	options, err := buildOptions(opts...)
	if err != nil {
		return nil, err
	}

	if err := resolveAndValidateConfig(options); err != nil {
		return nil, err
	}

	configJSON, err := json.Marshal(options.config)
	if err != nil {
		return nil, fmt.Errorf("scalar: marshal config: %w", err)
	}

	data := map[string]any{
		"Title":        extractTitle(options.config),
		"CDN":          options.cdn,
		"Favicon":      extractString(options.config, keyFavicon),
		"OverrideCSS":  template.CSS(sanitizeCSS(options.overrideCSS)), // #nosec G203 -- sanitized CSS
		"CustomHeadJS": template.JS(options.customHeadJS),              // #nosec G203 -- explicit JS injection point
		"CustomBodyJS": template.JS(options.customBodyJS),              // #nosec G203 -- explicit JS injection point
		"ConfigJSON":   template.JS(configJSON),                        // #nosec G203 -- json.Marshal escapes HTML characters
	}

	var buf bytes.Buffer
	if err := htmlTemplate.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("scalar: execute template: %w", err)
	}
	return buf.Bytes(), nil
}

// Handler pre-renders the Scalar API Reference HTML page once and returns an http.Handler serving it.
func Handler(opts ...Option) (http.Handler, error) {
	body, err := RenderBytes(opts...)
	if err != nil {
		return nil, err
	}
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(body)
	}), nil
}

func buildOptions(opts ...Option) (*Options, error) {
	o := &Options{
		config: make(map[string]any),
		cdn:    DefaultCDN,
	}
	for _, opt := range opts {
		if opt == nil {
			continue
		}
		opt(o)
		if o.err != nil {
			return nil, o.err
		}
	}
	return o, nil
}

func resolveAndValidateConfig(o *Options) error {
	if err := validateAssetURL(o.cdn, "CDN", false); err != nil {
		return err
	}

	if err := resolveDocumentSources(o); err != nil {
		return err
	}

	if favicon, ok := o.config[keyFavicon].(string); ok {
		if err := validateAssetURL(favicon, "favicon", true); err != nil {
			return err
		}
	}

	return nil
}

func resolveDocumentSources(o *Options) error {
	switch o.sourceKind {
	case docSourceURL:
		if err := validateAssetURL(o.specURL, "specURL", false); err != nil {
			return err
		}
		o.config[keyURL] = o.specURL
		return nil
	case docSourceContent:
		if strings.TrimSpace(o.specContent) == "" {
			return fmt.Errorf("%w: spec content must not be empty", ErrInvalidConfig)
		}
		o.config[keyContent] = o.specContent
		return nil
	case docSourceFile:
		if strings.TrimSpace(o.specFile) == "" {
			return fmt.Errorf("%w: spec file path must not be empty", ErrInvalidConfig)
		}
		data, err := os.ReadFile(o.specFile)
		if err != nil {
			return fmt.Errorf("scalar: read spec file %q: %w", o.specFile, err)
		}
		if strings.TrimSpace(string(data)) == "" {
			return fmt.Errorf("%w: spec file %q must not be empty", ErrInvalidConfig, o.specFile)
		}
		o.config[keyContent] = string(data)
		return nil
	case docSourceSources:
		if len(o.sources) == 0 {
			return fmt.Errorf("%w: sources must not be empty", ErrInvalidConfig)
		}
		for i, src := range o.sources {
			hasURL := strings.TrimSpace(src.URL) != ""
			hasContent := strings.TrimSpace(src.Content) != ""
			if hasURL == hasContent {
				return fmt.Errorf("%w: sources[%d] must specify exactly one of URL or Content", ErrInvalidConfig, i)
			}
			if hasURL {
				if err := validateAssetURL(src.URL, fmt.Sprintf("sources[%d].url", i), false); err != nil {
					return err
				}
			}
		}
		o.config[keySources] = o.sources
		return nil
	}

	if rawURL, ok := o.config[keyURL]; ok {
		if s, ok := rawURL.(string); ok {
			if err := validateAssetURL(s, "url", false); err != nil {
				return err
			}
		}
		return nil
	}
	if _, ok := o.config[keyContent]; ok {
		return nil
	}
	if _, ok := o.config[keySources]; ok {
		return nil
	}

	return fmt.Errorf("%w: one of spec URL, content, file, or sources must be configured", ErrInvalidConfig)
}

func extractTitle(cfg map[string]any) string {
	if md, ok := cfg[keyMetaData].(MetaData); ok {
		if titleVal, exists := md["title"]; exists {
			if title := strings.TrimSpace(fmt.Sprintf("%v", titleVal)); title != "" {
				return fmt.Sprintf("%v", titleVal)
			}
		}
	}
	if titleVal, exists := cfg[keyTitle]; exists {
		if title := strings.TrimSpace(fmt.Sprintf("%v", titleVal)); title != "" {
			return fmt.Sprintf("%v", titleVal)
		}
	}
	return defaultTitle
}

func extractString(cfg map[string]any, key string) string {
	if v, ok := cfg[key].(string); ok {
		return v
	}
	return ""
}
