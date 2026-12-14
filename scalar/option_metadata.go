package scalar

// MetaData holds HTML/SEO metadata configured via Scalar's metaData option.
type MetaData map[string]any

// MetaOption configures a field within MetaData.
type MetaOption func(MetaData)

// WithMetaData sets or merges HTML metadata fields in Scalar's metaData option.
func WithMetaData(opts ...MetaOption) Option {
	return func(o *Options) {
		md, ok := o.config[keyMetaData].(MetaData)
		if !ok || md == nil {
			md = make(MetaData)
			o.config[keyMetaData] = md
		}

		for _, opt := range opts {
			if opt == nil {
				continue
			}
			opt(md)
		}
	}
}

// WithTitle sets the page title in metaData (and HTML <title>).
func WithTitle(title string) MetaOption {
	return WithMetaKeyValue("title", title)
}

// WithDescription sets the meta description in metaData.
func WithDescription(description string) MetaOption {
	return WithMetaKeyValue("description", description)
}

// WithOGTitle sets the Open Graph title (ogTitle) in metaData.
func WithOGTitle(title string) MetaOption {
	return WithMetaKeyValue("ogTitle", title)
}

// WithOGDescription sets the Open Graph description (ogDescription) in metaData.
func WithOGDescription(description string) MetaOption {
	return WithMetaKeyValue("ogDescription", description)
}

// WithOGImage sets the Open Graph image URL (ogImage) in metaData.
func WithOGImage(imageURL string) MetaOption {
	return WithMetaKeyValue("ogImage", imageURL)
}

// WithMetaKeyValue sets a custom key-value pair in metaData.
func WithMetaKeyValue(key string, value any) MetaOption {
	return func(md MetaData) {
		md[key] = value
	}
}

// WithFavicon sets the favicon URL in Scalar's configuration and HTML <head>.
func WithFavicon(faviconURL string) Option {
	return func(o *Options) {
		o.config[keyFavicon] = faviconURL
	}
}
