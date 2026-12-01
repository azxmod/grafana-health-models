package rendering

import (
	"slices"
	"testing"
)

func TestParseSettings(t *testing.T) {
	for in, want := range map[string]Settings{
		`{}`:                                    {Enabled: true, ImageTheme: "dark"},
		`{"rendering":{"enabled":false}}`:       {Enabled: false, ImageTheme: "dark"},
		`{"rendering":{"enabled":""}}`:          {Enabled: true, ImageTheme: "dark"},
		`{"rendering":{"enabled":"false"}}`:     {Enabled: false, ImageTheme: "dark"},
		`{"rendering":{"enabled":" TRUE "}}`:    {Enabled: true, ImageTheme: "dark"},
		`{"rendering":{"imageTheme":"light"}}`:  {Enabled: true, ImageTheme: "light"},
		`{"rendering":{"imageTheme":" Both "}}`: {Enabled: true, ImageTheme: "both"},
		`{"rendering":{"imageTheme":""}}`:       {Enabled: true, ImageTheme: "dark"},
		`{"rendering":{"imageTheme":"sepia"}}`:  {Enabled: true, ImageTheme: "dark"},
	} {
		if got := ParseSettings([]byte(in)); got != want {
			t.Errorf("%s: %+v, want %+v", in, got, want)
		}
	}
}

func TestThemes(t *testing.T) {
	for in, want := range map[string][]string{
		"": {"dark"}, "dark": {"dark"}, "light": {"light"}, "both": {"dark", "light"}, "x": {"dark"},
	} {
		if got := Themes(in); !slices.Equal(got, want) {
			t.Errorf("%q: %v, want %v", in, got, want)
		}
	}
}
