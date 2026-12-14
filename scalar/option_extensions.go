package scalar

import "slices"

// AgentConfig configures Scalar's built-in AI agent integration.
type AgentConfig struct {
	Key      string `json:"key,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
}

// MCPConfig configures Model Context Protocol integration in Scalar.
type MCPConfig struct {
	Name     string `json:"name,omitempty"`
	URL      string `json:"url,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
}

// WithTelemetry enables or disables Scalar analytics telemetry when an analytics plugin is loaded.
func WithTelemetry(enabled bool) Option {
	return func(o *Options) {
		o.config[keyTelemetry] = enabled
	}
}

// WithAgent configures Scalar's AI agent settings.
func WithAgent(cfg AgentConfig) Option {
	return func(o *Options) {
		o.config[keyAgent] = cfg
	}
}

// WithMCP configures Scalar's Model Context Protocol integration.
func WithMCP(cfg MCPConfig) Option {
	return func(o *Options) {
		o.config[keyMCP] = cfg
	}
}

// WithPluginURLs registers external ESM plugin URLs in Scalar's configuration.
func WithPluginURLs(urls ...string) Option {
	cloned := slices.Clone(urls)
	if cloned == nil {
		cloned = []string{}
	}
	return func(o *Options) {
		o.config[keyPluginURLs] = cloned
	}
}
