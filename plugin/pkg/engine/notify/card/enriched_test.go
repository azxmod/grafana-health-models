package card

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// The enriched alert's labels are annotation tags in Grafana's state history, which skips a value over 512
// characters: free text is cut, and the links (the longest model ID and entity name, a SAS link for the image) fit.
func TestEnrichedLabelsFitGrafanasTagStorage(t *testing.T) {
	a := alert("firing", "Unhealthy")
	a.Labels["model_id"] = "/subscriptions/00000000-0000-0000-0000-00000000000a/resourceGroups/" + strings.Repeat("g", 90) +
		"/providers/Microsoft.CloudHealth/healthmodels/" + strings.Repeat("m", 64)
	a.Labels["entity"] = strings.Repeat("e", 100)
	a.Labels["commitment"] = strings.Repeat("C", 900)
	a.Labels["model"] = strings.Repeat("n", 700)
	p := Payload{ExternalURL: "https://ca-" + strings.Repeat("x", 30) + ".nicehill-0123abcd.uksouth.azurecontainerapps.io", Alerts: []Alert{a}}
	sas := "https://" + strings.Repeat("s", 24) + ".blob.core.windows.net/alert-images/enriched/" + strings.Repeat("a", 32) +
		"-Unhealthy-20261022T091200Z.png?sv=2025-07-05&spr=https&se=2027-10-22T09%3A12%3A00Z&sr=b&sp=r&sig=" + strings.Repeat("S", 60)
	e := EnrichedAlert(Notice{Payload: p, Image: GraphImage{Stable: sas}})
	for k, v := range e.Labels {
		if n := utf8.RuneCountInString(v); n > healthmodels.MaxLabelRunes || utf8.RuneCountInString(k) > 100 {
			t.Errorf("label %s has %d characters", k, n)
		}
	}
	if e.Labels["image_url"] != sas || e.Labels["entity_url"] == "" {
		t.Errorf("labels %v; want the image's link and the entity's kept whole", e.Labels)
	}
}
