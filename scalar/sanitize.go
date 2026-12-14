package scalar

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var styleBreakPattern = regexp.MustCompile(`(?i)</\s*style[^>]*>`)

var allowedImageDataMIMEs = []string{
	"data:image/svg+xml",
	"data:image/png",
	"data:image/x-icon",
	"data:image/vnd.microsoft.icon",
	"data:image/webp",
	"data:image/gif",
	"data:image/jpeg",
}

func hasControlChars(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func isAllowedImageDataURI(rawURL string) bool {
	lower := strings.ToLower(rawURL)
	for _, mime := range allowedImageDataMIMEs {
		if !strings.HasPrefix(lower, mime) {
			continue
		}
		rest := lower[len(mime):]
		if strings.HasPrefix(rest, ",") || strings.HasPrefix(rest, ";") {
			return true
		}
	}
	return false
}

// validateAssetURL validates URLs placed into HTML attributes or fetched by Scalar
// (CDN, spec URL, sources, favicon). It allows relative paths, absolute http(s) URLs,
// and optionally safe image data URIs (for favicon), while rejecting dangerous schemes.
func validateAssetURL(rawURL, fieldName string, allowImageDataURI bool) error {
	if strings.TrimSpace(rawURL) == "" {
		return fmt.Errorf("%w: %s must not be empty", ErrInvalidConfig, fieldName)
	}
	if hasControlChars(rawURL) {
		return fmt.Errorf("%w: %s contains control characters", ErrInvalidConfig, fieldName)
	}
	if allowImageDataURI && strings.HasPrefix(strings.ToLower(rawURL), "data:") {
		if !isAllowedImageDataURI(rawURL) {
			return fmt.Errorf("%w: %s data URI must use a supported image MIME type", ErrInvalidConfig, fieldName)
		}
		return nil
	}
	if strings.HasPrefix(rawURL, "//") {
		return fmt.Errorf("%w: %s must not be protocol-relative", ErrInvalidConfig, fieldName)
	}

	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("%w: invalid %s: %w", ErrInvalidConfig, fieldName, err)
	}
	if u.Scheme != "" {
		scheme := strings.ToLower(u.Scheme)
		if (scheme != "http" && scheme != "https") || u.Hostname() == "" || u.Opaque != "" {
			return fmt.Errorf("%w: %s must use http(s) or be a relative path", ErrInvalidConfig, fieldName)
		}
		return nil
	}
	if u.Host != "" || u.Opaque != "" {
		return fmt.Errorf("%w: invalid relative %s", ErrInvalidConfig, fieldName)
	}
	return nil
}

func sanitizeCSS(css string) string {
	for css != "" {
		next := styleBreakPattern.ReplaceAllString(css, "")
		if len(next) == len(css) {
			break
		}
		css = next
	}
	return css
}
