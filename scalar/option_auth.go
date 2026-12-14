package scalar

import (
	"maps"
	"slices"
)

// AuthConfig represents Scalar's authentication configuration object.
type AuthConfig map[string]any

// AuthOption configures a field within AuthConfig.
type AuthOption func(AuthConfig)

// SecuritySchemeConfig represents pre-filled credentials for a named OpenAPI security scheme.
type SecuritySchemeConfig map[string]any

// OAuth2Option configures an OAuth2FlowConfig.
type OAuth2Option func(*OAuth2FlowConfig)

// APIKeyLocation specifies where an API key is transmitted.
type APIKeyLocation string

// Supported API key locations.
const (
	APIKeyLocationHeader APIKeyLocation = "header"
	APIKeyLocationQuery  APIKeyLocation = "query"
	APIKeyLocationCookie APIKeyLocation = "cookie"
)

// OAuth2FlowType represents an OpenAPI OAuth2 flow type.
type OAuth2FlowType string

// Supported OAuth2 flow types.
const (
	OAuth2FlowAuthorizationCode OAuth2FlowType = "authorizationCode"
	OAuth2FlowClientCredentials OAuth2FlowType = "clientCredentials"
	OAuth2FlowImplicit          OAuth2FlowType = "implicit"
	OAuth2FlowPassword          OAuth2FlowType = "password"
)

// OAuth2PKCEMode configures PKCE behavior via Scalar's x-usePkce extension.
type OAuth2PKCEMode string

// Supported PKCE modes matching Scalar's x-usePkce values.
const (
	PKCESHA256   OAuth2PKCEMode = "SHA-256"
	PKCEPlain    OAuth2PKCEMode = "plain"
	PKCEDisabled OAuth2PKCEMode = "no"
)

// OAuth2CredentialsLocation specifies where OAuth2 client credentials are sent.
type OAuth2CredentialsLocation string

// Supported OAuth2 client credential locations.
const (
	OAuth2CredentialsHeader OAuth2CredentialsLocation = "header"
	OAuth2CredentialsBody   OAuth2CredentialsLocation = "body"
)

// OAuth2FlowConfig holds OAuth2 flow pre-fill settings for Scalar authentication.
type OAuth2FlowConfig struct {
	AuthorizationURL    string                    `json:"authorizationUrl,omitempty"`
	TokenURL            string                    `json:"tokenUrl,omitempty"`
	ClientID            string                    `json:"x-scalar-client-id,omitempty"`
	ClientSecret        string                    `json:"clientSecret,omitempty"`
	RedirectURI         string                    `json:"x-scalar-redirect-uri,omitempty"`
	UsePKCE             OAuth2PKCEMode            `json:"x-usePkce,omitempty"`
	SelectedScopes      []string                  `json:"selectedScopes,omitempty"`
	SecurityQuery       map[string]string         `json:"x-scalar-security-query,omitempty"`
	SecurityBody        map[string]string         `json:"x-scalar-security-body,omitempty"`
	TokenName           string                    `json:"x-tokenName,omitempty"`
	CredentialsLocation OAuth2CredentialsLocation `json:"x-scalar-credentials-location,omitempty"`
}

// WithAuthentication configures authentication pre-fill and preferred security schemes.
// Repeated calls merge into the existing authentication configuration object.
func WithAuthentication(opts ...AuthOption) Option {
	return func(o *Options) {
		auth, ok := o.config[keyAuthentication].(AuthConfig)
		if !ok || auth == nil {
			auth = make(AuthConfig)
			o.config[keyAuthentication] = auth
		}

		for _, opt := range opts {
			if opt == nil {
				continue
			}
			opt(auth)
		}
	}
}

// WithPersistAuth controls whether authentication credentials are persisted in localStorage.
func WithPersistAuth(persist bool) Option {
	return func(o *Options) {
		o.config[keyPersistAuth] = persist
	}
}

// WithPreferredSecurityScheme selects the default security scheme(s) in the UI.
// Pass a single scheme name or multiple entries (strings or []string for AND combinations).
func WithPreferredSecurityScheme(schemes ...any) AuthOption {
	cloned := slices.Clone(schemes)
	return func(a AuthConfig) {
		if len(cloned) == 1 {
			a["preferredSecurityScheme"] = cloned[0]
			return
		}
		a["preferredSecurityScheme"] = cloned
	}
}

// WithSecurityScheme registers pre-filled configuration for a named security scheme
// matching a key in components.securitySchemes.
func WithSecurityScheme(name string, cfg SecuritySchemeConfig) AuthOption {
	cloned := maps.Clone(cfg)
	return func(a AuthConfig) {
		schemes, ok := a["securitySchemes"].(map[string]any)
		if !ok || schemes == nil {
			schemes = make(map[string]any)
			a["securitySchemes"] = schemes
		}
		schemes[name] = cloned
	}
}

// APIKeyScheme builds a SecuritySchemeConfig for an API key security scheme.
func APIKeyScheme(name string, location APIKeyLocation, value string) SecuritySchemeConfig {
	return SecuritySchemeConfig{
		"type":  "apiKey",
		"name":  name,
		"in":    string(location),
		"value": value,
	}
}

// BearerScheme builds a SecuritySchemeConfig for an HTTP bearer token security scheme.
func BearerScheme(token string) SecuritySchemeConfig {
	return SecuritySchemeConfig{
		"type":   "http",
		"scheme": "bearer",
		"token":  token,
	}
}

// BasicScheme builds a SecuritySchemeConfig for an HTTP basic authentication scheme.
func BasicScheme(username, password string) SecuritySchemeConfig {
	return SecuritySchemeConfig{
		"type":     "http",
		"scheme":   "basic",
		"username": username,
		"password": password,
	}
}

// OAuth2Scheme builds a SecuritySchemeConfig for an OAuth2 flow.
func OAuth2Scheme(flow OAuth2FlowType, cfg OAuth2FlowConfig) SecuritySchemeConfig {
	return SecuritySchemeConfig{
		"type": "oauth2",
		"flows": map[string]any{
			string(flow): cfg,
		},
	}
}

// NewOAuth2Flow builds an OAuth2FlowConfig using functional options.
func NewOAuth2Flow(authorizationURL, tokenURL string, opts ...OAuth2Option) OAuth2FlowConfig {
	cfg := OAuth2FlowConfig{
		AuthorizationURL: authorizationURL,
		TokenURL:         tokenURL,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return cfg
}

// WithOAuth2ClientID sets the pre-filled OAuth2 client ID.
func WithOAuth2ClientID(clientID string) OAuth2Option {
	return func(c *OAuth2FlowConfig) {
		c.ClientID = clientID
	}
}

// WithOAuth2ClientSecret sets the pre-filled OAuth2 client secret.
func WithOAuth2ClientSecret(clientSecret string) OAuth2Option {
	return func(c *OAuth2FlowConfig) {
		c.ClientSecret = clientSecret
	}
}

// WithOAuth2RedirectURI sets the OAuth2 redirect URI.
func WithOAuth2RedirectURI(redirectURI string) OAuth2Option {
	return func(c *OAuth2FlowConfig) {
		c.RedirectURI = redirectURI
	}
}

// WithOAuth2PKCE sets the PKCE mode for the OAuth2 flow.
func WithOAuth2PKCE(mode OAuth2PKCEMode) OAuth2Option {
	return func(c *OAuth2FlowConfig) {
		c.UsePKCE = mode
	}
}

// WithOAuth2Scopes sets the pre-selected OAuth2 scopes.
func WithOAuth2Scopes(scopes ...string) OAuth2Option {
	cloned := slices.Clone(scopes)
	return func(c *OAuth2FlowConfig) {
		c.SelectedScopes = cloned
	}
}

// WithOAuth2CustomToken sets a custom token field name via x-tokenName.
func WithOAuth2CustomToken(tokenName string) OAuth2Option {
	return func(c *OAuth2FlowConfig) {
		c.TokenName = tokenName
	}
}

// WithOAuth2AdditionalAuthParams sets extra query parameters for the authorization request.
func WithOAuth2AdditionalAuthParams(params map[string]string) OAuth2Option {
	cloned := maps.Clone(params)
	return func(c *OAuth2FlowConfig) {
		c.SecurityQuery = cloned
	}
}

// WithOAuth2AdditionalTokenParams sets extra body parameters for the token request.
func WithOAuth2AdditionalTokenParams(params map[string]string) OAuth2Option {
	cloned := maps.Clone(params)
	return func(c *OAuth2FlowConfig) {
		c.SecurityBody = cloned
	}
}

// WithOAuth2CredentialsLocation sets where OAuth2 client credentials are transmitted.
func WithOAuth2CredentialsLocation(location OAuth2CredentialsLocation) OAuth2Option {
	return func(c *OAuth2FlowConfig) {
		c.CredentialsLocation = location
	}
}
