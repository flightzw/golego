package scalar

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ErrInvalidConfig indicates an invalid or conflicting Scalar configuration option.
var ErrInvalidConfig = errors.New("scalar: invalid config")

// DefaultCDN is the default Scalar API Reference script URL.
const DefaultCDN = "https://cdn.jsdelivr.net/npm/@scalar/api-reference"

const (
	keyURL                        = "url"
	keyContent                    = "content"
	keySources                    = "sources"
	keyTitle                      = "title"
	keySlug                       = "slug"
	keyTheme                      = "theme"
	keyLayout                     = "layout"
	keyDarkMode                   = "darkMode"
	keyForceDarkModeState         = "forceDarkModeState"
	keyHideDarkModeToggle         = "hideDarkModeToggle"
	keyWithDefaultFonts           = "withDefaultFonts"
	keyCustomCSS                  = "customCss"
	keyShowSidebar                = "showSidebar"
	keyHideSearch                 = "hideSearch"
	keySearchHotKey               = "searchHotKey"
	keyHideModels                 = "hideModels"
	keyHideModelNames             = "hideModelNames"
	keyHideTestRequestButton      = "hideTestRequestButton"
	keyHideClientButton           = "hideClientButton"
	keyShowOperationID            = "showOperationId"
	keyDocumentDownloadType       = "documentDownloadType"
	keyShowDeveloperTools         = "showDeveloperTools"
	keyDefaultOpenAllTags         = "defaultOpenAllTags"
	keyDefaultOpenFirstTag        = "defaultOpenFirstTag"
	keyExpandAllModelSections     = "expandAllModelSections"
	keyExpandAllResponses         = "expandAllResponses"
	keyTagsSorter                 = "tagsSorter"
	keyOperationsSorter           = "operationsSorter"
	keyOperationTitleSource       = "operationTitleSource"
	keyOrderSchemaPropertiesBy    = "orderSchemaPropertiesBy"
	keyOrderRequiredProperties1st = "orderRequiredPropertiesFirst"
	keyIsLoading                  = "isLoading"
	keyDefaultHTTPClient          = "defaultHttpClient"
	keyHiddenClients              = "hiddenClients"
	keyAuthentication             = "authentication"
	keyPersistAuth                = "persistAuth"
	keyServers                    = "servers"
	keyBaseServerURL              = "baseServerURL"
	keyProxyURL                   = "proxyUrl"
	keyPathRouting                = "pathRouting"
	keyLocalization               = "localization"
	keyMetaData                   = "metaData"
	keyFavicon                    = "favicon"
	keyTelemetry                  = "telemetry"
	keyAgent                      = "agent"
	keyMCP                        = "mcp"
	keyPluginURLs                 = "pluginUrls"
)

// Option configures Scalar rendering options.
type Option func(*Options)

type docSourceKind uint8

const (
	docSourceNone docSourceKind = iota
	docSourceURL
	docSourceContent
	docSourceFile
	docSourceSources
)

// Options holds the resolved Scalar page and configuration settings.
type Options struct {
	config       map[string]any
	cdn          string
	overrideCSS  string
	customHeadJS string
	customBodyJS string
	sourceKind   docSourceKind
	specURL      string
	specContent  string
	specFile     string
	sources      []Source
	err          error
}

func (o *Options) clearRawSources() {
	delete(o.config, keyURL)
	delete(o.config, keyContent)
	delete(o.config, keySources)
}

func (o *Options) setErr(err error) {
	if o.err == nil && err != nil {
		o.err = err
	}
}

// Source defines a single OpenAPI document source when configuring multiple documents.
type Source struct {
	Title   string `json:"title,omitempty"`
	Slug    string `json:"slug,omitempty"`
	URL     string `json:"url,omitempty"`
	Content string `json:"content,omitempty"`
	Default bool   `json:"default,omitempty"`
}

// WithSpecURL sets the URL of the OpenAPI document to load, overriding any previous document source.
func WithSpecURL(specURL string) Option {
	return func(o *Options) {
		o.clearRawSources()
		o.sourceKind = docSourceURL
		o.specURL = specURL
	}
}

// WithSpecContent sets inline OpenAPI JSON or YAML content, overriding any previous document source.
func WithSpecContent(content string) Option {
	return func(o *Options) {
		o.clearRawSources()
		o.sourceKind = docSourceContent
		o.specContent = content
	}
}

// WithSpecBytes sets inline OpenAPI JSON or YAML content from a byte slice, overriding any previous document source.
func WithSpecBytes(specBytes []byte) Option {
	copied := string(specBytes)
	return func(o *Options) {
		o.clearRawSources()
		o.sourceKind = docSourceContent
		o.specContent = copied
	}
}

// WithSpecFile loads inline OpenAPI JSON or YAML content from a local file path, overriding any previous document source.
func WithSpecFile(path string) Option {
	return func(o *Options) {
		o.clearRawSources()
		o.sourceKind = docSourceFile
		o.specFile = path
	}
}

// WithSources configures multiple OpenAPI document sources, overriding any previous document source.
func WithSources(sources ...Source) Option {
	cloned := slices.Clone(sources)
	return func(o *Options) {
		o.clearRawSources()
		o.sourceKind = docSourceSources
		o.sources = cloned
	}
}

// WithDocumentTitle sets the document title in Scalar configuration (distinct from metaData.title).
func WithDocumentTitle(title string) Option {
	return func(o *Options) {
		o.config[keyTitle] = title
	}
}

// WithSlug sets the document slug used in navigation and routing URLs.
func WithSlug(slug string) Option {
	return func(o *Options) {
		o.config[keySlug] = slug
	}
}

// WithCDN sets the CDN script URL for @scalar/api-reference.
func WithCDN(cdn string) Option {
	return func(o *Options) {
		o.cdn = cdn
	}
}

// WithOverrideCSS injects page-level CSS inside a <style> tag in <head>.
func WithOverrideCSS(css string) Option {
	return func(o *Options) {
		o.overrideCSS = css
	}
}

// WithCustomHeadJS injects custom JavaScript inside <head> before the page body renders.
func WithCustomHeadJS(js string) Option {
	return func(o *Options) {
		o.customHeadJS = js
	}
}

// WithCustomBodyJS injects custom JavaScript inside <body> after Scalar initialization.
func WithCustomBodyJS(js string) Option {
	return func(o *Options) {
		o.customBodyJS = js
	}
}

// WithConfig sets an arbitrary Scalar configuration key-value pair for forward compatibility.
func WithConfig(key string, value any) Option {
	return func(o *Options) {
		if strings.TrimSpace(key) == "" {
			o.setErr(fmt.Errorf("%w: config key must not be empty", ErrInvalidConfig))
			return
		}
		if key == keyURL || key == keyContent || key == keySources {
			o.sourceKind = docSourceNone
			o.clearRawSources()
		}
		o.config[key] = value
	}
}
