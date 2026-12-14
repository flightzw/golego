package scalar

import "maps"

// TextDirection defines text layout direction for localization.
type TextDirection string

// Supported text directions.
const (
	TextDirectionLTR  TextDirection = "ltr"
	TextDirectionRTL  TextDirection = "rtl"
	TextDirectionAuto TextDirection = "auto"
)

// Built-in Scalar UI locale identifiers.
const (
	LocaleEN   = "en"
	LocaleZhCN = "zh-CN"
	LocaleZhTW = "zh-TW"
	LocaleJA   = "ja"
	LocaleDE   = "de"
	LocaleFR   = "fr"
	LocaleES   = "es"
	LocalePT   = "pt"
	LocaleRU   = "ru"
	LocaleAR   = "ar"
)

// Localization configures UI language, text direction, and custom translation overrides.
type Localization struct {
	Locale       string         `json:"locale,omitempty"`
	Direction    TextDirection  `json:"direction,omitempty"`
	Translations map[string]any `json:"translations,omitempty"`
}

// WithLocalization sets Scalar's localization configuration.
func WithLocalization(cfg Localization) Option {
	if cfg.Translations != nil {
		cfg.Translations = maps.Clone(cfg.Translations)
	}
	return func(o *Options) {
		o.config[keyLocalization] = cfg
	}
}

// WithLocale sets only the localization locale while preserving any existing direction or translations.
func WithLocale(locale string) Option {
	return func(o *Options) {
		if existing, ok := o.config[keyLocalization].(Localization); ok {
			existing.Locale = locale
			o.config[keyLocalization] = existing
			return
		}
		o.config[keyLocalization] = Localization{Locale: locale}
	}
}
