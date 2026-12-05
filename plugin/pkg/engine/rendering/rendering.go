package rendering

import (
	"encoding/json"
	"strings"
)

// The image themes: each card graph is rendered once in Dark or in Light, or in Both (twice; Teams shows the one
// that matches each viewer's theme).
const (
	ThemeDark  = "dark"
	ThemeLight = "light"
	ThemeBoth  = "both"
)

// Settings are the app's rendering settings (jsonData rendering).
type Settings struct {
	// Enabled is whether the cards get a health graph image: the app renders and uploads one for each card. Off: no
	// renders, no uploads.
	Enabled bool `json:"enabled"`
	// ImageTheme is ThemeDark (the default), ThemeLight or ThemeBoth.
	ImageTheme string `json:"imageTheme"`
}

// Themes are the themes each image is rendered in: one, or dark and light for ThemeBoth. Anything else is dark.
func Themes(imageTheme string) []string {
	switch NormalizeTheme(imageTheme) {
	case ThemeLight:
		return []string{ThemeLight}
	case ThemeBoth:
		return []string{ThemeDark, ThemeLight}
	}
	return []string{ThemeDark}
}

// NormalizeTheme is the image theme as written ("Light ", "BOTH"), else dark.
func NormalizeTheme(v string) string {
	switch t := strings.ToLower(strings.TrimSpace(v)); t {
	case ThemeLight, ThemeBoth:
		return t
	}
	return ThemeDark
}

// ParseSettings reads jsonData's rendering (values may be text, as provisioning writes an environment variable): on
// unless rendering.enabled is false, dark images unless rendering.imageTheme is light or both.
func ParseSettings(jsonData []byte) Settings {
	var s struct {
		Rendering struct {
			Enabled    Bool   `json:"enabled"`
			ImageTheme string `json:"imageTheme"`
		} `json:"rendering"`
	}
	_ = json.Unmarshal(jsonData, &s)
	r := Settings{Enabled: true, ImageTheme: NormalizeTheme(s.Rendering.ImageTheme)}
	if s.Rendering.Enabled.Set {
		r.Enabled = s.Rendering.Enabled.Value
	}
	return r
}
