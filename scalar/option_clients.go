package scalar

import "slices"

// Known HTTP client identifiers supported by Scalar code snippet generation.
const (
	ClientAsyncHTTP    = "asynchttp"
	ClientAxios        = "axios"
	ClientCljHTTP      = "clj_http"
	ClientCoHTTP       = "cohttp"
	ClientCurl         = "curl"
	ClientFetch        = "fetch"
	ClientGuzzle       = "guzzle"
	ClientHTTP         = "http"
	ClientHTTP1        = "http1.1"
	ClientHTTP2        = "http2"
	ClientHTTPClient   = "httpclient"
	ClientHTTPie       = "httpie"
	ClientHTTPXAsync   = "httpxasync"
	ClientHTTPXSync    = "httpxsync"
	ClientHttr         = "httr"
	ClientJQuery       = "jquery"
	ClientLibCurl      = "libcurl"
	ClientNative       = "native"
	ClientNetHTTP      = "nethttp"
	ClientNSURLSession = "nsurlsession"
	ClientOfetch       = "ofetch"
	ClientOkHTTP       = "okhttp"
	ClientPython3      = "python3"
	ClientRequest      = "request"
	ClientRequests     = "requests"
	ClientReqwest      = "reqwest"
	ClientRestMethod   = "restmethod"
	ClientRestSharp    = "restsharp"
	ClientUndici       = "undici"
	ClientUnirest      = "unirest"
	ClientWebRequest   = "webrequest"
	ClientWget         = "wget"
	ClientXHR          = "xhr"
)

// HTTPClientConfig configures the default HTTP client shown in code examples.
type HTTPClientConfig struct {
	TargetKey string `json:"targetKey"`
	ClientKey string `json:"clientKey"`
}

// WithDefaultHTTPClient sets the default target language and client for code samples.
func WithDefaultHTTPClient(targetKey, clientKey string) Option {
	return func(o *Options) {
		o.config[keyDefaultHTTPClient] = HTTPClientConfig{
			TargetKey: targetKey,
			ClientKey: clientKey,
		}
	}
}

// WithHideAllClients hides all HTTP client code samples in the UI.
func WithHideAllClients() Option {
	return func(o *Options) {
		o.config[keyHiddenClients] = true
	}
}

// WithHiddenClients hides the specified HTTP clients from the code sample selector.
func WithHiddenClients(clients ...string) Option {
	cloned := slices.Clone(clients)
	if cloned == nil {
		cloned = []string{}
	}
	return func(o *Options) {
		o.config[keyHiddenClients] = cloned
	}
}

// WithHiddenClientsByTarget hides HTTP clients grouped by target language
// (values may be booleans or slices of client keys).
func WithHiddenClientsByTarget(targets map[string]any) Option {
	cloned := make(map[string]any, len(targets))
	for k, v := range targets {
		if s, ok := v.([]string); ok {
			cloned[k] = slices.Clone(s)
			continue
		}
		cloned[k] = v
	}
	return func(o *Options) {
		o.config[keyHiddenClients] = cloned
	}
}
