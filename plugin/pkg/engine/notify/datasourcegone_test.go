package notify

import (
	"context"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
)

func readErrorOf(uid, status string) card.Payload {
	a := alert(status, "")
	a.Labels = map[string]string{"alertname": "DatasourceError", "datasource_uid": uid}
	a.Annotations = map[string]string{"Error": "AADSTS7000215: invalid secret", card.StateReasonAnnotation: "MissingSeries"}
	return card.Payload{Status: status, Alerts: []card.Alert{a}}
}

// The "can't read" alert of a datasource whose rule went with the datasource resolves like one that recovered (Grafana says
// MissingSeries for both); the card says the rule was removed when the datasource is gone, and "reads Azure again" when it
// is still there.
func TestAReadErrorOfARemovedDatasourceEndsWithTheRuleRemoved(t *testing.T) {
	for gone, want := range map[bool]string{true: "alert rule removed", false: "reads azure again"} {
		f := &fakeBot{}
		n, _ := eventsNotifier(t, f)
		n.datasourceGone = func(_ context.Context, uid string) bool { return gone && uid == "tenant-b" }
		sendAll(t, n, readErrorOf("tenant-b", "firing"))
		f.Calls = nil
		notifyCall(t, n, readErrorOf("tenant-b", "resolved"))
		if s := strings.ToLower(notifytest.LastUpdate(t, f)); !strings.Contains(s, want) {
			t.Errorf("datasource gone %v: the card lacks %q:\n%s", gone, want, s)
		}
	}
}

// A datasource that is gone raises no card: the last firing notification of its errors rule opens none.
func TestAFiringReadErrorOfARemovedDatasourceOpensNoCard(t *testing.T) {
	f := &fakeBot{}
	n, _ := eventsNotifier(t, f)
	n.datasourceGone = func(_ context.Context, uid string) bool { return uid == "tenant-b" }
	if code, _ := notifyCall(t, n, readErrorOf("tenant-b", "firing")); code != 204 || len(f.Calls) != 0 || len(n.messages.Open()) != 0 {
		t.Errorf("answered %d, calls %v, open cards %d; want no card", code, f.Calls, len(n.messages.Open()))
	}
	if code, _ := notifyCall(t, n, readErrorOf("tenant-c", "firing")); code != 200 && code != 204 || len(n.messages.Open()) != 1 {
		t.Errorf("a datasource that is there: answered %d, open cards %d; want its card", code, len(n.messages.Open()))
	}
}

// A model's route moves from one datasource to another: the old rule's alert resolves while the new owner's rule raises it,
// in either order. The resolve of the old one is no recovery while the other rule fires it, so the card goes on (one card,
// no Recovered); once nothing fires it, the resolve closes the card.
func TestARouteMoveDoesNotRecoverTheCard(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	ruleB := alert("firing", "Unhealthy")
	ruleB.Labels = map[string]string{}
	for k, v := range alert("firing", "Unhealthy").Labels {
		ruleB.Labels[k] = v
	}
	ruleB.Labels["alertname"] = "Health model alert: Tenant B"
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	sendAll(t, n, firing)
	var fires []card.Alert
	n.firingNow = func(context.Context, map[string]string) ([]card.Alert, error) { return fires, nil }
	// The new owner's rule raises it first, then the old rule's alert resolves
	fires = []card.Alert{ruleB}
	notifyCall(t, n, card.Payload{Alerts: []card.Alert{ruleB}})
	if code, _ := notifyCall(t, n, card.Payload{Alerts: []card.Alert{alert("resolved", "Unhealthy")}}); code != 204 {
		t.Fatalf("answered %d", code)
	}
	c, _ := n.messages.Get(degradedKey(firing))
	if c.Resolved || len(n.messages.Open()) != 1 {
		t.Errorf("the card closed on the old rule's resolve: resolved %v, open %d", c.Resolved, len(n.messages.Open()))
	}
	for _, k := range kinds(mem) {
		if k == alertevents.Recovered {
			t.Error("a Recovered event")
		}
	}
	// Nothing fires it any more: the resolve closes the card
	fires = nil
	notifyCall(t, n, card.Payload{Alerts: []card.Alert{alert("resolved", "Unhealthy")}})
	if c, _ := n.messages.Get(degradedKey(firing)); !c.Resolved {
		t.Error("the card stays open with nothing firing")
	}
}

// The sync round closes the open "can't read" cards of datasources that are not there before it removes their rules: the
// provisioned datasource's card (no datasource) and a datasource that is still there are left.
func TestTheRoundClosesTheReadErrorCardsOfGoneDatasources(t *testing.T) {
	f := &fakeBot{}
	n, _ := eventsNotifier(t, f)
	for _, uid := range []string{"tenant-b", "tenant-c", ""} {
		sendAll(t, n, readErrorOf(uid, "firing"))
	}
	if err := n.EndReadErrorsOfGoneDatasources(t.Context(), []string{"tenant-b", "azxmod-healthmodels-datasource"}); err != nil {
		t.Fatal(err)
	}
	open := 0
	closed := map[string]bool{}
	for key, c := range n.messages.Open() {
		open++
		lead, _ := c.Payload.Lead()
		closed[lead.Labels["datasource_uid"]] = false
		_ = key
	}
	if open != 2 || len(closed) != 2 {
		t.Errorf("open cards %d (%v); want the two of the datasources still there", open, closed)
	}
	if _, ok := closed["tenant-c"]; ok {
		t.Error("tenant-c's card is still open")
	}
}
