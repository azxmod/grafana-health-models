package card

import (
	"encoding/json"
	"strings"
	"testing"
)

// The model is a fact of the card, always shown (the tenant is in the image's caption), escaped for Teams, and absent
// from an alert without a model; the email has it as a Model fact and no Tenant fact.
func TestModelIsAFactOfTheTeamsCardAndTheEmail(t *testing.T) {
	a := alert("firing", "Unhealthy")
	a.Labels["model"] = "AWS *prod*"
	p := Payload{Alerts: []Alert{a}, ExternalURL: "http://g:3000"}
	with, _ := json.Marshal(AdaptiveMessage(Notice{Payload: p}))
	if !strings.Contains(string(with), `"text":"Model: AWS \\*prod\\*"`) {
		t.Errorf("the Teams card lacks the model line, escaped: %s", with)
	}
	if strings.Contains(string(with), "Tenant") {
		t.Errorf("the card says a tenant: %s", with)
	}
	delete(a.Labels, "model")
	without, _ := json.Marshal(AdaptiveMessage(Notice{Payload: Payload{Alerts: []Alert{a}}}))
	if strings.Contains(string(without), "Model:") {
		t.Errorf("a card without a model says one: %s", without)
	}

	e := EmailMessage(emailNotice())
	if !strings.Contains(e.Text, "Model: shop") || strings.Contains(e.Text, "Tenant") || strings.Contains(e.HTML, "Tenant") {
		t.Errorf("the email's facts are wrong:\n%s", e.Text)
	}
}

// A collapsed card shows no model line: it is inside the hidden details, whatever the width; a firing card has it
// among its details, not in the header rows.
func TestModelIsInTheDetailsNotTheHeader(t *testing.T) {
	for _, state := range []string{"firing", "resolved"} {
		msg := AdaptiveMessage(Notice{Payload: Payload{Alerts: []Alert{alert(state, "Unhealthy")}}})
		content := msg["attachments"].([]any)[0].(map[string]any)["content"].(map[string]any)
		visible, hidden := 0, 0
		for _, item := range content["body"].([]any) {
			raw, _ := json.Marshal(item)
			if !strings.Contains(string(raw), "Model: shop") {
				continue
			}
			if c, ok := item.(map[string]any); ok && c["isVisible"] == false {
				hidden++
			} else if c["type"] == "TextBlock" {
				visible++
			}
		}
		if state == "resolved" && (hidden != 1 || visible != 0) {
			t.Errorf("a collapsed card must have the model only in its hidden details: hidden %d, visible %d", hidden, visible)
		}
		if state == "firing" && hidden+visible != 1 {
			t.Errorf("a firing card says the model once: %d", hidden+visible)
		}
	}
}
