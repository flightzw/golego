package scalar

import "slices"

// ServerVariable defines a template variable in an OpenAPI Server URL.
type ServerVariable struct {
	Default     string   `json:"default,omitempty"`
	Enum        []string `json:"enum,omitempty"`
	Description string   `json:"description,omitempty"`
}

// Server defines an OpenAPI server override for the Scalar UI.
type Server struct {
	URL         string                    `json:"url"`
	Description string                    `json:"description,omitempty"`
	Variables   map[string]ServerVariable `json:"variables,omitempty"`
}

// PathRouting configures path-based routing instead of hash-based routing.
type PathRouting struct {
	BasePath string `json:"basePath"`
}

// WithServers overrides the OpenAPI servers list in the Scalar UI.
func WithServers(servers ...Server) Option {
	cloned := make([]Server, len(servers))
	for i, srv := range servers {
		srvCopy := srv
		if srv.Variables != nil {
			vars := make(map[string]ServerVariable, len(srv.Variables))
			for k, v := range srv.Variables {
				v.Enum = slices.Clone(v.Enum)
				vars[k] = v
			}
			srvCopy.Variables = vars
		}
		cloned[i] = srvCopy
	}
	return func(o *Options) {
		o.config[keyServers] = cloned
	}
}

// WithBaseServerURL sets the base URL used to resolve relative OpenAPI server URLs.
func WithBaseServerURL(baseURL string) Option {
	return func(o *Options) {
		o.config[keyBaseServerURL] = baseURL
	}
}

// WithProxyURL sets the CORS proxy URL for API test requests (e.g., "https://proxy.scalar.com").
func WithProxyURL(proxyURL string) Option {
	return func(o *Options) {
		o.config[keyProxyURL] = proxyURL
	}
}

// WithPathRouting enables path-based routing under the given basePath.
func WithPathRouting(basePath string) Option {
	return func(o *Options) {
		o.config[keyPathRouting] = PathRouting{BasePath: basePath}
	}
}
