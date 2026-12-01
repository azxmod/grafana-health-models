package card

import (
	"strings"
	"testing"
)

// One image theme is one plain url; only both themes carry the themed urls Teams chooses from.
func TestCardImageThemes(t *testing.T) {
	p := Payload{ExternalURL: "http://grafana/", Alerts: []Alert{alert("firing", "Unhealthy")}}
	for name, tc := range map[string]struct {
		img    GraphImage
		url    string
		themed bool
	}{
		"dark":  {GraphImage{Dark: "https://images/dark.png"}, `"url":"https://images/dark.png"`, false},
		"light": {GraphImage{Light: "https://images/light.png"}, `"url":"https://images/light.png"`, false},
		"both":  {GraphImage{Dark: "https://images/dark.png", Light: "https://images/light.png"}, `"url":"https://images/dark.png"`, true},
	} {
		s := cardJSON(t, p, tc.img)
		if !strings.Contains(s, tc.url) || strings.Contains(s, "themedUrls") != tc.themed {
			t.Errorf("%s: want %s, themedUrls %v:\n%s", name, tc.url, tc.themed, s)
		}
	}
}
