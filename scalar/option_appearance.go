package scalar

import "fmt"

// Theme identifies a built-in or custom Scalar UI theme.
type Theme string

// Built-in Scalar UI theme presets.
const (
	ThemeDefault    Theme = "default"
	ThemeAlternate  Theme = "alternate"
	ThemeMoon       Theme = "moon"
	ThemePurple     Theme = "purple"
	ThemeSolarized  Theme = "solarized"
	ThemeBluePlanet Theme = "bluePlanet"
	ThemeDeepSpace  Theme = "deepSpace"
	ThemeSaturn     Theme = "saturn"
	ThemeKepler     Theme = "kepler"
	ThemeMars       Theme = "mars"
	ThemeLaserwave  Theme = "laserwave"
	ThemeElysiajs   Theme = "elysiajs"
	ThemeFastify    Theme = "fastify"
	ThemeNone       Theme = "none"
)

// Layout defines the API reference layout style.
type Layout string

// Supported Scalar layout styles.
const (
	LayoutModern  Layout = "modern"
	LayoutClassic Layout = "classic"
)

// ColorMode locks the UI color scheme to dark or light mode.
type ColorMode string

// Supported forced color modes.
const (
	ColorModeDark  ColorMode = "dark"
	ColorModeLight ColorMode = "light"
)

// WithTheme sets the color theme for the Scalar UI.
func WithTheme(theme Theme) Option {
	return func(o *Options) {
		if theme == "" {
			o.setErr(fmt.Errorf("%w: theme must not be empty", ErrInvalidConfig))
			return
		}
		o.config[keyTheme] = string(theme)
	}
}

// WithLayout sets the layout mode ("modern" or "classic") for the Scalar UI.
func WithLayout(layout Layout) Option {
	return func(o *Options) {
		if layout == "" {
			o.setErr(fmt.Errorf("%w: layout must not be empty", ErrInvalidConfig))
			return
		}
		o.config[keyLayout] = string(layout)
	}
}

// WithDarkMode controls whether dark mode is enabled by default on initial load.
func WithDarkMode(enabled bool) Option {
	return func(o *Options) {
		o.config[keyDarkMode] = enabled
	}
}

// WithForceDarkModeState forces the Scalar UI to remain in "dark" or "light" mode.
func WithForceDarkModeState(mode ColorMode) Option {
	return func(o *Options) {
		if mode == "" {
			o.setErr(fmt.Errorf("%w: forceDarkModeState must not be empty", ErrInvalidConfig))
			return
		}
		o.config[keyForceDarkModeState] = string(mode)
	}
}

// WithHideDarkModeToggle hides or shows the dark mode toggle button.
func WithHideDarkModeToggle(hide bool) Option {
	return func(o *Options) {
		o.config[keyHideDarkModeToggle] = hide
	}
}

// WithDefaultFonts controls whether Scalar loads its default fonts.
func WithDefaultFonts(enabled bool) Option {
	return func(o *Options) {
		o.config[keyWithDefaultFonts] = enabled
	}
}

// WithCustomCSS passes custom CSS rules into Scalar's configuration object.
func WithCustomCSS(css string) Option {
	return func(o *Options) {
		o.config[keyCustomCSS] = css
	}
}
