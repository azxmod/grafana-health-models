package card

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func alert(status, state string) Alert {
	return Alert{
		Status: status,
		Labels: map[string]string{
			"alertname": "Health model alert", "model": "shop", "model_id": "/subscriptions/0/resourceGroups/rg/providers/Microsoft.CloudHealth/healthmodels/shop",
			"entity": "checkout", "commitment": "Checkout", "state": state, "severity": "Sev1",
			"description": "Checkout is " + state, "azure_alert_url": "https://portal.azure.com/#alert", "azure_state": "New", "azure_alert_id": "/subscriptions/0/providers/Microsoft.AlertsManagement/alerts/a1",
			"azure_model_url": "https://portal.azure.com/#@t/resource/m",
			"fired":           "2026-10-22T09:12:00Z",
		},
		StartsAt: time.Date(2026, 10, 22, 9, 36, 0, 0, time.UTC),
		EndsAt:   time.Date(2026, 10, 22, 9, 37, 0, 0, time.UTC),
	}
}

func cardJSON(t *testing.T, p Payload, image GraphImage) string {
	t.Helper()
	b, err := json.Marshal(AdaptiveMessage(Notice{Payload: p, Image: image}))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCardFiringLeadsWithTheWorstState(t *testing.T) {
	p := Payload{ExternalURL: "http://grafana/", Alerts: []Alert{alert("firing", "Degraded"), alert("firing", "Unhealthy")}}
	s := cardJSON(t, p, GraphImage{Dark: "https://images/dark.png", Light: "https://images/light.png"})
	for _, want := range []string{
		`"text":"Checkout is unhealthy"`, `"color":"Attention","name":"ErrorCircle"`, `"style":"Attention","text":"Sev1","type":"Badge"`, `"style":"Default","text":"New","type":"Badge"`,
		`"speak":"Checkout is unhealthy in shop"`, `"fallbackText":"Checkout is unhealthy"`,
		`"altText":"Health graph of shop, focused on Checkout (Unhealthy)"`, `"targetWidth":"atLeast:Narrow"`,
		`"themedUrls":[{"theme":"Light","url":"https://images/light.png"}]`,
		`"type":"Image","url":"https://images/dark.png"`, `"maxLines":3`,

		`"url":"http://grafana/a/azxmod-healthmodels-app/models/%2Fsubscriptions%2F0%2FresourceGroups%2Frg%2Fproviders%2FMicrosoft.CloudHealth%2Fhealthmodels%2Fshop?entity=checkout"`,
		// Split buttons: Grafana on the click, Azure in the dropdown
		`{"iconUrl":"icon:HeartPulse","menuActions":[{"iconUrl":"icon:Open","title":"Health model in Azure","type":"Action.OpenUrl","url":"https://portal.azure.com/#@t/resource/m"}],"title":"Health model","type":"Action.OpenUrl"`,
		// Timeline is a button of its own
		`{"iconUrl":"icon:History","title":"Timeline","type":"Action.OpenUrl","url":"http://grafana/a/azxmod-healthmodels-app/alerts?handle=` + MuteKey(GroupKey(p)) + `\u0026section=timeline"}`,
		`{"iconUrl":"icon:Checkmark","menuActions":[{"iconUrl":"icon:Open","title":"Alert in Azure","type":"Action.OpenUrl","url":"https://portal.azure.com/#alert"},{"iconUrl":"icon:AlertSnooze","title":"Mute","type":"Action.OpenUrl","url":"http://grafana/a/azxmod-healthmodels-app/mute?card=` + MuteKey(GroupKey(p)) + `"}]`,
		`"title":"Acknowledge","type":"Action.OpenUrl","url":"http://grafana/a/azxmod-healthmodels-app/acknowledge?alert=%2Fsubscriptions%2F0%2Fproviders%2FMicrosoft.AlertsManagement%2Falerts%2Fa1"}`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("card lacks %s:\n%s", want, s)
		}
	}
	// Teams drops links with both encoded slashes and "&"
	var c struct {
		Attachments []struct {
			Content struct {
				Actions []struct{ URL string } `json:"actions"`
			} `json:"content"`
		} `json:"attachments"`
	}
	_ = json.Unmarshal([]byte(s), &c)
	for _, a := range c.Attachments[0].Content.Actions {
		if strings.Contains(a.URL, "%2F") && strings.Contains(a.URL, "&") {
			t.Errorf("link with encoded slashes and &: %s", a.URL)
		}
	}
}

// The narrow variants are in the JSON: the toggle (in the header) is a chevron at every width, the mode and the badges
// are in the header from the standard width and one row under it below (metaRow).
func TestCardNarrowVariants(t *testing.T) {
	a := alert("resolved", "Unhealthy")
	a.Labels["owner"] = "Ops"
	b, _ := json.Marshal(AdaptiveMessage(Notice{Payload: Payload{Alerts: []Alert{a}}, Follow: &Following{}}))
	s := string(b)
	for _, want := range []string{
		`"targetWidth":"atLeast:standard","type":"Column"`,                // the mode and the badges in the header
		`"spacing":"Small","targetWidth":"VeryNarrow","type":"ColumnSet"`, // the row under the title
	} {
		if !strings.Contains(s, want) {
			t.Errorf("card lacks %s:\n%s", want, s)
		}
	}
}

func TestCardResolvedIsCollapsed(t *testing.T) {
	s := cardJSON(t, Payload{Alerts: []Alert{alert("resolved", "Degraded")}}, GraphImage{Dark: "https://images/dark.png"})
	for _, want := range []string{
		`"style":"Subtle","text":"Sev1","type":"Badge"`,
		`"targetElements":["details","showDetails","hideDetails"]`, `"type":"Action.ToggleVisibility"`,
		`"id":"showDetails"`, `"title":"Details"`, `"id":"hideDetails"`, `"title":"Hide details"`, `"name":"ChevronDown"`, `"name":"ChevronUp"`,
		`"id":"details","isVisible":false,"items":[{"isSubtle":true,"size":"Small","spacing":"None","text":"Model: shop"`, `"altText":"Health graph of shop`, `"type":"Image","url":"https://images/dark.png"`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("collapsed card lacks %s:\n%s", want, s)
		}
	}
	if !strings.Contains(s, `{"actions":[{"iconUrl":"icon:HeartPulse"`) || !strings.Contains(s, `"type":"ActionSet"`) {
		t.Errorf("the buttons aren't in the collapsed details:\n%s", s)
	}
	// No big button, and the facts aren't repeated in the details
	for _, not := range []string{`"Show details"`, `"FactSet"`} {
		if strings.Contains(s, not) {
			t.Errorf("collapsed card has %s", not)
		}
	}
}

func TestCardResolved(t *testing.T) {
	s := cardJSON(t, Payload{Alerts: []Alert{alert("resolved", "Degraded")}}, GraphImage{})
	for _, want := range []string{`"text":"Checkout recovered"`, `"color":"Good","name":"CheckmarkCircle"`, `"title":"Health model in Azure"`} {
		if !strings.Contains(s, want) {
			t.Errorf("card lacks %s:\n%s", want, s)
		}
	}
	for _, not := range []string{`"Acknowledge"`, `"Mute"`, `"type":"Image"`, `Checkout is Degraded`, `"Show details"`, `"Alert in Grafana"`} {
		if strings.Contains(s, not) {
			t.Errorf("resolved card has %s", not)
		}
	}
}

func TestCardDatasourceError(t *testing.T) {
	a := Alert{Status: "firing", Labels: map[string]string{"alertname": "DatasourceError"},
		Annotations: map[string]string{"Error": `token "expired"`}}
	s := cardJSON(t, Payload{Alerts: []Alert{a}}, GraphImage{})
	for _, want := range []string{`"text":"Grafana can't read Azure"`, `"name":"ErrorCircle"`, `"text":"Grafana can't sign in to Azure"`, `"id":"details","isVisible":false`, `"text":"token \"expired\""`,
		`/alerting/grafana/azxmod-healthmodels-errors/view"`} {
		if !strings.Contains(s, want) {
			t.Errorf("card lacks %s:\n%s", want, s)
		}
	}
	if strings.Contains(s, `"Mute"`) || !strings.Contains(s, `"title":"Alert in Grafana"`) {
		t.Error("an error card should have only Alert in Grafana")
	}
	for _, mode := range []string{ModeOwner, ModeAssigned, ModeFollowing} {
		if strings.Contains(s, `"text":"`+mode+`"`) {
			t.Errorf("an error card has no mode column, found %s", mode)
		}
	}
	if m := (cardState{alert: a, isError: true}).mode(); m != "" {
		t.Errorf("error card mode %q", m)
	}
	if m := (cardState{alert: Alert{Labels: map[string]string{"model_id": "m"}}}).mode(); m != ModeAssigned {
		t.Errorf("entity card mode %q", m)
	}
}

// TestWriteCardSamples writes sample cards (the Adaptive Card, without the message envelope) for the Adaptive Card
// Previewer or the Designer: UPDATE_CARD_SAMPLES=1 go test ./pkg/engine/notify/card -run TestWriteCardSamples
func TestWriteCardSamples(t *testing.T) {
	if os.Getenv("UPDATE_CARD_SAMPLES") == "" {
		t.Skip("set UPDATE_CARD_SAMPLES=1 to write teams-app/samples")
	}
	// The test model's graph (graph-dark.png, graph-light.png in the same folder), embedded so the samples render
	// offline; cards sent to Teams link their images instead (size limits)
	dataURI := func(name string) string {
		b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "teams-app", "samples", name))
		if err != nil {
			t.Fatal(err)
		}
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b)
	}
	img := GraphImage{Dark: dataURI("graph-dark.png"), Light: dataURI("graph-light.png")}
	errAlert := Alert{Status: "firing", Labels: map[string]string{"alertname": "DatasourceError"},
		Annotations: map[string]string{"Error": "access token expired"}, StartsAt: time.Date(2026, 10, 22, 9, 36, 0, 0, time.UTC)}
	payload := func(status, state string) Payload {
		return Payload{ExternalURL: "https://grafana.example.com/", Alerts: []Alert{alert(status, state)}}
	}
	muted := &Muted{Until: time.Date(2026, 10, 22, 14, 0, 0, 0, time.UTC), By: "admin", Reason: "deploying a fix"}
	for name, c := range map[string]map[string]any{
		"firing-unhealthy": AdaptiveMessage(Notice{Payload: payload("firing", "Unhealthy"), Image: img}),
		"firing-degraded":  AdaptiveMessage(Notice{Payload: payload("firing", "Degraded"), Image: img}),
		"firing-muted":     AdaptiveMessage(Notice{Payload: payload("firing", "Unhealthy"), Image: img, Mute: muted}),
		"firing-no-image":  AdaptiveMessage(Notice{Payload: payload("firing", "Unhealthy")}),
		"resolved":         AdaptiveMessage(Notice{Payload: payload("resolved", "Unhealthy"), Image: img, Cause: "Cause: Web frontend"}),
		"resolved-mention": AdaptiveMessage(Notice{Payload: payload("resolved", "Unhealthy"), Image: img, Cause: "Cause: Web frontend", Notify: []Tag{{ID: "a", Name: "oncall"}}}),
		"cant-read-azure":  AdaptiveMessage(Notice{Payload: Payload{ExternalURL: "https://grafana.example.com/", Alerts: []Alert{errAlert}}}),
	} {
		content := c["attachments"].([]any)[0].(map[string]any)["content"]
		b, err := json.MarshalIndent(content, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join("..", "..", "..", "..", "..", "teams-app", "samples", name+".json"), append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCardDatasourceErrorResolved(t *testing.T) {
	a := Alert{Status: "resolved", Labels: map[string]string{"alertname": "DatasourceError"},
		Annotations: map[string]string{"Error": `token "expired"`}, EndsAt: time.Date(2026, 10, 22, 9, 37, 0, 0, time.UTC)}
	s := cardJSON(t, Payload{Alerts: []Alert{a}}, GraphImage{})
	for _, want := range []string{`"text":"Grafana reads Azure again"`, `"color":"Good","name":"CheckmarkCircle"`,
		`/alerting/grafana/azxmod-healthmodels-errors/view"`} {
		if !strings.Contains(s, want) {
			t.Errorf("card lacks %s:\n%s", want, s)
		}
	}
	if strings.Contains(s, "expired") {
		t.Error("a resolved error card still shows the error")
	}
}

func TestCardTestAlerts(t *testing.T) {
	a := alert("firing", "Unhealthy")
	a.Labels["test"] = "true"
	p := Payload{Alerts: []Alert{a}}
	if s := cardJSON(t, p, GraphImage{}); !strings.Contains(s, `"text":"TEST · Checkout is unhealthy"`) {
		t.Errorf("test card isn't marked:\n%s", s)
	}
	if k := GroupKey(p); !strings.HasPrefix(k, "test|") {
		t.Errorf("groupKey = %q, want a test| key apart from the real alert's", k)
	}
}

func TestCardAcknowledgedBadge(t *testing.T) {
	a := alert("firing", "Degraded")
	a.Labels["azure_state"] = "Acknowledged"
	a.Labels["severity"] = "Sev2"
	s := cardJSON(t, Payload{Alerts: []Alert{a}}, GraphImage{})
	for _, want := range []string{`{"appearance":"Tint","fallback":{"isSubtle":true,"size":"Small","text":"Ack","type":"TextBlock"},"icon":"Checkmark","shape":"Rounded","size":"Medium","style":"Default","text":"Ack","tooltip":"Acknowledged in Azure","type":"Badge"}`,
		`"style":"Warning","text":"Sev2","type":"Badge"`} {
		if !strings.Contains(s, want) {
			t.Errorf("card lacks %s:\n%s", want, s)
		}
	}
	if strings.Contains(s, `"title":"Severity"`) {
		t.Error("severity is still a fact")
	}
}

func TestCardFiringOrder(t *testing.T) {
	s := cardJSON(t, Payload{Alerts: []Alert{alert("firing", "Unhealthy")}}, GraphImage{Dark: "https://images/dark.png"})
	desc, img := strings.Index(s, `"text":"Checkout is Unhealthy"`), strings.Index(s, `"type":"Image"`)
	if desc < 0 || img < 0 || desc > img {
		t.Errorf("want the description, then the graph: %d %d", desc, img)
	}
	if strings.Contains(s, "Since ") || strings.Contains(s, "{{DATE") {
		t.Errorf("the card has a date line: %s", s)
	}
	if strings.Contains(s, `"FactSet"`) {
		t.Error("the facts table is back")
	}
}

func TestCardLongDescription(t *testing.T) {
	a := alert("firing", "Unhealthy")
	s := cardJSON(t, Payload{Alerts: []Alert{a}}, GraphImage{})
	if strings.Contains(s, "More") {
		t.Errorf("a short description has a More toggle:\n%s", s)
	}
	a.Labels["description"] = strings.Repeat("Orders fail and are retried. ", 8)
	s = cardJSON(t, Payload{Alerts: []Alert{a}}, GraphImage{})
	for _, want := range []string{`"id":"descShort","isSubtle":true,"maxLines":3`, `"id":"descFull","isSubtle":true,"isVisible":false`,
		`"targetElements":["descShort","descFull","moreDescription","lessDescription"]`, `"text":"More"`, `"id":"lessDescription","isVisible":false`} {
		if !strings.Contains(s, want) {
			t.Errorf("long description lacks %s:\n%s", want, s)
		}
	}
}

func TestCardAcknowledgedHasNoAcknowledgeButton(t *testing.T) {
	a := alert("firing", "Unhealthy")
	a.Labels["azure_state"] = "Acknowledged"
	s := cardJSON(t, Payload{Alerts: []Alert{a}}, GraphImage{})
	if strings.Contains(s, `"title":"Acknowledge"`) || !strings.Contains(s, `"title":"Alert in Azure"`) {
		t.Errorf("an acknowledged alert should offer Alert in Azure, not Acknowledge:\n%s", s)
	}
}

func TestCardStatusLine(t *testing.T) {
	p := Payload{Alerts: []Alert{alert("firing", "Unhealthy")}}
	if s := cardJSON(t, p, GraphImage{}); strings.Contains(s, "Graph not shown") {
		t.Error("a card without a problem has a status line")
	}
	s := cardJSON(t, p, GraphImage{Problem: "rendering failed (timeout)"})
	if !strings.Contains(s, `"text":"Graph not shown: rendering failed (timeout)"`) || !strings.Contains(s, `"name":"Warning","size":"xxSmall"`) {
		t.Errorf("no status line:\n%s", s)
	}
}
