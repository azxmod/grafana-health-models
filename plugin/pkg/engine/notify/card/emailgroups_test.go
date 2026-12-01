package card

import (
	"strings"
	"testing"
)

func linkTitles(ls []emailLink) string {
	var out []string
	for _, l := range ls {
		out = append(out, l.title)
	}
	return strings.Join(out, ",")
}

func wantTitles(t *testing.T, what string, got []emailLink, want string) {
	t.Helper()
	if g := linkTitles(got); g != want {
		t.Errorf("%s: %q, want %q", what, g, want)
	}
}

func groupsOf(n Notice) emailGroups {
	return emailState(n).emailLinks(strings.TrimRight(n.Payload.ExternalURL, "/"))
}

func TestEmailGroupsOfAnAzureAlert(t *testing.T) {
	n := emailNotice()
	g := groupsOf(n)
	wantTitles(t, "grafana", g.grafana, "Open model,Open entity,Timeline")
	wantTitles(t, "actions", g.actions, "Acknowledge,Mute,Resolve")
	wantTitles(t, "azure", g.azure, "Health model,Alert")

	e := EmailMessage(n)
	i := strings.Index(e.HTML, ">Open model<")
	j := strings.Index(e.HTML, ">Acknowledge<")
	k := strings.Index(e.HTML, "In Azure: ")
	if i < 0 || j < i || k < j {
		t.Errorf("order in the HTML: model %d, acknowledge %d, azure %d", i, j, k)
	}
	if !strings.Contains(e.HTML, `class="hm-link" style="color:#1f4e9f;text-decoration:underline">Alert</a>`) {
		t.Errorf("the Azure links aren't quiet text links:\n%s", e.HTML)
	}
	if strings.Count(e.HTML, "https://portal.azure.com/#alert") != 1 {
		t.Errorf("the Azure alert's address isn't there once")
	}
	order := []string{"Open model: ", "Timeline: ", "Acknowledge: ", "Resolve: ", "Health model in Azure: https://portal.azure.com/#@t/resource/m", "Alert in Azure: https://portal.azure.com/#alert"}
	at := -1
	for _, o := range order {
		p := strings.Index(e.Text, o)
		if p <= at {
			t.Errorf("%q is missing or out of order in the text:\n%s", o, e.Text)
		}
		at = p
	}
}

func TestEmailGroupsOfAGrafanaAlert(t *testing.T) {
	n := Notice{Payload: Payload{Alerts: []Alert{grafanaAlert("firing", "Unhealthy")}, ExternalURL: "http://g:3000/"}, Team: "7", Resolve: "tok"}
	g := groupsOf(n)
	wantTitles(t, "grafana", g.grafana, "Open model,Open entity,Timeline,Alert in Grafana")
	wantTitles(t, "actions", g.actions, "Mute,Resolve")
	// no Azure alert; the model's link in Azure stays
	wantTitles(t, "azure", g.azure, "Health model")
	if strings.Contains(EmailMessage(n).Text, "Alert in Azure") {
		t.Errorf("a Grafana alert has an Azure alert link")
	}
}

func TestEmailGroupsOfAnErrorCard(t *testing.T) {
	n := Notice{Payload: errorPayload("firing", "failed to retrieve Azure access token")}
	n.Payload.ExternalURL = "http://g:3000"
	g := groupsOf(n)
	if len(g.actions)+len(g.azure) != 0 {
		t.Errorf("an error card has actions or Azure links: %+v", g)
	}
	if e := EmailMessage(n); strings.Contains(e.HTML, "In Azure") {
		t.Errorf("an error card has an Azure line")
	}
}

func TestEmailGroupsOfAFollowerCopy(t *testing.T) {
	n := emailNotice()
	n.Follow = &Following{}
	g := groupsOf(n)
	if len(g.actions) != 0 {
		t.Errorf("a copy has actions: %s", linkTitles(g.actions))
	}
	e := EmailMessage(n)
	// the mode note ends the last row of buttons, before the Azure line
	m := strings.Index(e.HTML, ">"+CopyLabel+"</span>")
	if m < strings.Index(e.HTML, ">Timeline<") || m > strings.Index(e.HTML, "In Azure: ") {
		t.Errorf("the mode note isn't at the end of the buttons:\n%s", e.HTML)
	}
}

func TestEmailGroupsOfATestCard(t *testing.T) {
	n := emailNotice()
	n.Payload.Alerts[0].Labels[LabelTestCard] = "true"
	g := groupsOf(n)
	wantTitles(t, "grafana", g.grafana, "Open model,Open entity")
	if len(g.actions) != 0 {
		t.Errorf("a test card has actions: %s", linkTitles(g.actions))
	}
	e := EmailMessage(n)
	if strings.Contains(e.HTML, "Acknowledge") || strings.Contains(e.HTML, ">Alert</a>") {
		t.Errorf("a test card has an alert's links")
	}
}
