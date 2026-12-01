package notify

import (
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// One alert that an Assigned team and a Following team got is one OpenAlert with a team each, whose Mute keys find it.
func TestOpenAlertsGroupsTheTeamsThatGotTheCard(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	n.ops = followOps("")
	if got := n.messages.OpenAlerts(); len(got) != 0 {
		t.Fatalf("open alerts before any card: %+v", got)
	}
	sendAll(t, n, inState("checkout", "firing", "Degraded"))

	got := n.messages.OpenAlerts()
	if len(got) != 1 {
		t.Fatalf("open alerts = %+v, want one", got)
	}
	a := got[0]
	if a.ModelID != notifytest.ShopID || a.Entity != "checkout" || a.Commitment != "Checkout" || a.Model != "shop" ||
		a.Severity != "Sev1" || a.State != "Degraded" || a.AzureAlertID == "" ||
		!a.Fired.Equal(time.Date(2026, 10, 22, 9, 12, 0, 0, time.UTC)) {
		t.Errorf("the alert's facts: %+v", a)
	}
	if len(a.Teams) != 3 {
		t.Fatalf("teams = %+v, want the owner, the Assigned team and the Following copy", a.Teams)
	}
	byTeam := map[string]records.OpenAlertTeam{}
	for _, tm := range a.Teams {
		byTeam[tm.Team] = tm
		if _, base := card.SplitTeamGroup(tm.Group); base != a.Base || tm.MuteKey != card.MuteKey(tm.Group) || len(tm.Cards) != 1 {
			t.Errorf("team %s: %+v", tm.Team, tm)
		}
	}
	if byTeam["2"].Follow || !byTeam["1"].Follow {
		t.Errorf("follow flags: %+v", byTeam)
	}
	// Either team's Mute key finds the same alert; an unknown key finds none
	for _, tm := range a.Teams {
		if b, ok := n.messages.OpenAlertOf(tm.MuteKey); !ok || b.Base != a.Base {
			t.Errorf("OpenAlertOf(%s) = %+v %v", tm.Team, b, ok)
		}
	}
	if _, ok := n.messages.OpenAlertOf("0000"); ok {
		t.Error("an unknown key found an alert")
	}
	// A resolved alert is not open
	sendAll(t, n, inState("checkout", "resolved", "Degraded"))
	if got := n.messages.OpenAlerts(); len(got) != 0 {
		t.Errorf("open alerts after the resolve: %+v", got)
	}
}

// An Azure alert that is acknowledged, or one Grafana raised, has no Azure alert to acknowledge.
func TestOpenAlertsAzureAlertID(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	p := inState("checkout", "firing", "Unhealthy")
	p.Alerts[0].Labels["azure_state"] = "Acknowledged"
	sendAll(t, n, p)
	if got := n.messages.OpenAlerts(); len(got) != 1 || got[0].AzureAlertID != "" {
		t.Errorf("acknowledged: %+v", got)
	}
}
