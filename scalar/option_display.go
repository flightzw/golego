package scalar

import "fmt"

// DocumentDownloadType configures available OpenAPI document download formats.
type DocumentDownloadType string

// Supported OpenAPI document download types.
const (
	DocumentDownloadJSON   DocumentDownloadType = "json"
	DocumentDownloadYAML   DocumentDownloadType = "yaml"
	DocumentDownloadBoth   DocumentDownloadType = "both"
	DocumentDownloadDirect DocumentDownloadType = "direct"
	DocumentDownloadNone   DocumentDownloadType = "none"
)

// DeveloperToolsVisibility controls when the developer tools toolbar is shown.
type DeveloperToolsVisibility string

// Supported developer tools visibility options.
const (
	DeveloperToolsAlways    DeveloperToolsVisibility = "always"
	DeveloperToolsLocalhost DeveloperToolsVisibility = "localhost"
	DeveloperToolsNever     DeveloperToolsVisibility = "never"
)

// TagsSorter defines how tags are sorted in the sidebar.
type TagsSorter string

// Supported tag sorting strategies.
const (
	TagsSorterAlpha TagsSorter = "alpha"
)

// OperationsSorter defines how operations are sorted within tags.
type OperationsSorter string

// Supported operation sorting strategies.
const (
	OperationsSorterAlpha  OperationsSorter = "alpha"
	OperationsSorterMethod OperationsSorter = "method"
)

// OperationTitleSource defines where operation titles are derived from.
type OperationTitleSource string

// Supported operation title sources.
const (
	OperationTitleSourceSummary OperationTitleSource = "summary"
	OperationTitleSourcePath    OperationTitleSource = "path"
)

// SchemaPropertiesOrder defines how schema properties are ordered.
type SchemaPropertiesOrder string

// Supported schema property ordering strategies.
const (
	SchemaPropertiesOrderAlpha    SchemaPropertiesOrder = "alpha"
	SchemaPropertiesOrderPreserve SchemaPropertiesOrder = "preserve"
)

// WithShowSidebar controls whether the navigation sidebar is displayed.
func WithShowSidebar(show bool) Option {
	return func(o *Options) {
		o.config[keyShowSidebar] = show
	}
}

// WithHideSearch controls whether the search bar is hidden.
func WithHideSearch(hide bool) Option {
	return func(o *Options) {
		o.config[keyHideSearch] = hide
	}
}

// WithSearchHotKey sets the keyboard shortcut used to trigger search (e.g., "k").
func WithSearchHotKey(hotKey string) Option {
	return func(o *Options) {
		o.config[keySearchHotKey] = hotKey
	}
}

// WithHideModels controls whether schema models are hidden from the reference UI.
func WithHideModels(hide bool) Option {
	return func(o *Options) {
		o.config[keyHideModels] = hide
	}
}

// WithHideModelNames controls whether model names are hidden in schemas.
func WithHideModelNames(hide bool) Option {
	return func(o *Options) {
		o.config[keyHideModelNames] = hide
	}
}

// WithHideTestRequestButton controls whether the "Test Request" button is hidden.
func WithHideTestRequestButton(hide bool) Option {
	return func(o *Options) {
		o.config[keyHideTestRequestButton] = hide
	}
}

// WithHideClientButton controls whether the Scalar client button is hidden.
func WithHideClientButton(hide bool) Option {
	return func(o *Options) {
		o.config[keyHideClientButton] = hide
	}
}

// WithShowOperationID controls whether OpenAPI operation IDs are displayed.
func WithShowOperationID(show bool) Option {
	return func(o *Options) {
		o.config[keyShowOperationID] = show
	}
}

// WithDocumentDownloadType configures the document download formats exposed in the UI.
func WithDocumentDownloadType(downloadType DocumentDownloadType) Option {
	return func(o *Options) {
		if downloadType == "" {
			o.setErr(fmt.Errorf("%w: documentDownloadType must not be empty", ErrInvalidConfig))
			return
		}
		o.config[keyDocumentDownloadType] = string(downloadType)
	}
}

// WithShowDeveloperTools controls when the developer tools toolbar is displayed.
func WithShowDeveloperTools(visibility DeveloperToolsVisibility) Option {
	return func(o *Options) {
		if visibility == "" {
			o.setErr(fmt.Errorf("%w: showDeveloperTools must not be empty", ErrInvalidConfig))
			return
		}
		o.config[keyShowDeveloperTools] = string(visibility)
	}
}

// WithDefaultOpenAllTags controls whether all tags are expanded by default.
func WithDefaultOpenAllTags(open bool) Option {
	return func(o *Options) {
		o.config[keyDefaultOpenAllTags] = open
	}
}

// WithDefaultOpenFirstTag controls whether the first tag is expanded by default.
func WithDefaultOpenFirstTag(open bool) Option {
	return func(o *Options) {
		o.config[keyDefaultOpenFirstTag] = open
	}
}

// WithExpandAllModelSections controls whether all model sections are expanded by default.
func WithExpandAllModelSections(expand bool) Option {
	return func(o *Options) {
		o.config[keyExpandAllModelSections] = expand
	}
}

// WithExpandAllResponses controls whether all operation response sections are expanded by default.
func WithExpandAllResponses(expand bool) Option {
	return func(o *Options) {
		o.config[keyExpandAllResponses] = expand
	}
}

// WithTagsSorter configures how tags are sorted in the sidebar.
func WithTagsSorter(sorter TagsSorter) Option {
	return func(o *Options) {
		if sorter == "" {
			o.setErr(fmt.Errorf("%w: tagsSorter must not be empty", ErrInvalidConfig))
			return
		}
		o.config[keyTagsSorter] = string(sorter)
	}
}

// WithOperationsSorter configures how operations are sorted within tags.
func WithOperationsSorter(sorter OperationsSorter) Option {
	return func(o *Options) {
		if sorter == "" {
			o.setErr(fmt.Errorf("%w: operationsSorter must not be empty", ErrInvalidConfig))
			return
		}
		o.config[keyOperationsSorter] = string(sorter)
	}
}

// WithOperationTitleSource configures whether operation titles use summary or path.
func WithOperationTitleSource(source OperationTitleSource) Option {
	return func(o *Options) {
		if source == "" {
			o.setErr(fmt.Errorf("%w: operationTitleSource must not be empty", ErrInvalidConfig))
			return
		}
		o.config[keyOperationTitleSource] = string(source)
	}
}

// WithOrderSchemaPropertiesBy configures how schema properties are ordered.
func WithOrderSchemaPropertiesBy(order SchemaPropertiesOrder) Option {
	return func(o *Options) {
		if order == "" {
			o.setErr(fmt.Errorf("%w: orderSchemaPropertiesBy must not be empty", ErrInvalidConfig))
			return
		}
		o.config[keyOrderSchemaPropertiesBy] = string(order)
	}
}

// WithOrderRequiredPropertiesFirst controls whether required schema properties appear first.
func WithOrderRequiredPropertiesFirst(first bool) Option {
	return func(o *Options) {
		o.config[keyOrderRequiredProperties1st] = first
	}
}

// WithIsLoading controls whether the loading indicator is forced on.
func WithIsLoading(loading bool) Option {
	return func(o *Options) {
		o.config[keyIsLoading] = loading
	}
}
