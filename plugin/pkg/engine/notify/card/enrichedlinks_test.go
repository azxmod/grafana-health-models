package card

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// A link that is too long for a label is shortened by leaving the model ID's slashes unescaped (the model's too),
// and a link that still is, is left out instead of stored in part.
func TestEnrichedLinksThatDoNotFitAreShortenedOrLeftOut(t *testing.T) {
	long := func(n int) Payload {
		a := alert("firing", "Unhealthy")
		a.Labels["model_id"] = "/subscriptions/0/resourceGroups/" + strings.Repeat("g", n) + "/providers/Microsoft.CloudHealth/healthmodels/shop"
		return Payload{ExternalURL: "https://grafana.example.net", Alerts: []Alert{a}}
	}
	fits := func(l map[string]string) {
		t.Helper()
		for k, v := range l {
			if utf8.RuneCountInString(v) > healthmodels.MaxLabelRunes {
				t.Errorf("label %s has %d characters", k, utf8.RuneCountInString(v))
			}
		}
	}

	// Only the escaped slashes make the model's link too long: it keeps its page with the slashes as they are (the
	// entity's link is longer still, so the model's stands in for it)
	e := EnrichedAlert(Notice{Payload: long(330)})
	fits(e.Labels)
	if u := e.Labels["model_url"]; !strings.Contains(u, "var-model=/subscriptions/0/resourceGroups/") || strings.Contains(u, "%2F") {
		t.Errorf("model_url %s; want the model ID with its slashes as they are", u)
	}
	if e.Labels["entity_url"] != e.Labels["model_url"] {
		t.Errorf("entity_url %q; want the model's link in its place", e.Labels["entity_url"])
	}

	// Too long however it is written: both links are left out, the card's text stays
	e = EnrichedAlert(Notice{Payload: long(600), Image: GraphImage{Stable: "https://images/" + strings.Repeat("a", 600)}})
	fits(e.Labels)
	for _, k := range []string{"model_url", "entity_url", "image_url"} {
		if v, ok := e.Labels[k]; ok {
			t.Errorf("label %s kept with %d characters", k, len(v))
		}
	}
	if e.Labels["summary"] == "" || e.Labels["commitment"] == "" {
		t.Errorf("labels %v; want the text kept", e.Labels)
	}

	// Only the entity's link is too long: the model's overview stands in for it
	p := long(150)
	p.Alerts[0].Labels["entity"] = strings.Repeat("e", 250)
	e = EnrichedAlert(Notice{Payload: p})
	fits(e.Labels)
	if e.Labels["entity_url"] == "" || e.Labels["entity_url"] != e.Labels["model_url"] {
		t.Errorf("entity_url %q, model_url %q; want the model's link in place of the entity's", e.Labels["entity_url"], e.Labels["model_url"])
	}
}
