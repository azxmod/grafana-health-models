package card

import (
	"strings"
	"testing"
)

// An entity whose state comes from a nested model says where the failure is, in the Teams card, the email and the
// enriched alert; the nested signal's internal name never shows.
func TestCardTextNamesTheCauseOfANestedModel(t *testing.T) {
	a := alert("firing", "Unhealthy")
	a.Labels["description"] = "nestedhealthmodel-checkout"
	p := Payload{Alerts: []Alert{a}}
	cause := "Cause: Baskets (order-services), via Gateway › Orders › Basket backend"

	s := cardJSON(t, p, GraphImage{Cause: cause})
	if !strings.Contains(s, `"text":"`+cause+`"`) || strings.Contains(s, "nestedhealthmodel") {
		t.Errorf("card: want the cause as the text:\n%s", s)
	}
	m := EmailMessage(Notice{Payload: p, Image: GraphImage{Cause: cause}})
	html, text := m.HTML, m.Text
	if !strings.Contains(html, cause) || !strings.Contains(text, cause) || strings.Contains(html+text, "nestedhealthmodel") {
		t.Errorf("email: want the cause:\n%s", text)
	}
	// No cause (nothing could be read): no internal name either
	if s := cardJSON(t, p, GraphImage{}); strings.Contains(s, "nestedhealthmodel") {
		t.Errorf("card without a cause shows the signal's name:\n%s", s)
	}
	// Another entity's description stays
	a.Labels["description"] = "Error rate"
	if s := cardJSON(t, Payload{Alerts: []Alert{a}}, GraphImage{}); !strings.Contains(s, `"text":"Error rate"`) {
		t.Errorf("description lost:\n%s", s)
	}
}
