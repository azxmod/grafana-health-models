package resolve

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
)

// firedStub is a notify.FiredReader that answers what the test sets.
type firedStub struct {
	alerts   []map[string]string
	answered bool
	gone     bool
	err      error
	onRead   func() // runs when the datasource is asked, as a notification landing meanwhile would
}

func (s *firedStub) read(context.Context, string) ([]map[string]string, bool, bool, error) {
	if s.onRead != nil {
		s.onRead()
	}
	return s.alerts, s.answered, s.gone, s.err
}

// onStub is a fixture whose Alertmanager stays empty (as right after Grafana starts) and whose firedAlerts answers
// what the stub says.
func onStub(t *testing.T, s *firedStub, p card.Payload) (fixture, string) {
	t.Helper()
	bot := &notifytest.FakeBot{}
	n := notify.New(notify.Options{Channels: map[string]card.Poster{card.KindTeams: bot}, State: state.OpenUnlocked(state.Use(statetest.At(filepath.Join(t.TempDir(), "s.json")))),
		FiringNow: notifytest.NewAlertmanager().Read, Operations: teamOps, ResolveSecret: secret})
	x := fixture{n: n, r: New(n, mayMembers, teamAdmins, s.read), am: notifytest.NewAlertmanager(), bot: bot}
	notifytest.Send(t, n.HandleNotify, x.am, p)
	return x, x.token(t)
}

func TestWhatFiresComesFromFiredAlertsNotTheAlertmanager(t *testing.T) {
	// The Alertmanager is empty, firedAlerts lists the entity: it still fires, Resolve is not offered
	s := &firedStub{alerts: []map[string]string{notifytest.Alert("firing", "Unhealthy").Labels}, answered: true}
	x, tok := onStub(t, s, firing)
	if _, a, body := x.call("Editor", "member", http.MethodGet, tok, nil); a.Outcome != Keep {
		t.Errorf("listed by firedAlerts: %s, want Keep", body)
	}
	if code, _, body := x.call("Editor", "member", http.MethodPost, tok, url.Values{"action": {Resolve}}); code != http.StatusConflict {
		t.Errorf("Resolve while firedAlerts lists it: %d %s, want 409", code, body)
	}

	// Another entity listed: this one has stopped
	s.alerts = []map[string]string{{"model_id": notifytest.ShopID, "entity": "web"}}
	if _, a, body := x.call("Editor", "member", http.MethodGet, tok, nil); a.Outcome != Resolve {
		t.Errorf("not listed: %s, want Resolve", body)
	}

	// Can't tell: the read failed, or the source isn't ready: nothing is offered
	s.err = errors.New("Azure unreachable")
	if code, _, body := x.call("Editor", "member", http.MethodGet, tok, nil); code != http.StatusBadGateway || !strings.Contains(body, "Can't tell") {
		t.Errorf("read failed: %d %s, want 502 \"Can't tell\"", code, body)
	}
	s.err, s.answered = nil, false
	if code, _, body := x.call("Editor", "member", http.MethodPost, tok, url.Values{"action": {Resolve}}); code != http.StatusBadGateway {
		t.Errorf("source not ready: %d %s, want 502 and no close", code, body)
	}

	// The model is gone: it no longer exists, Resolve
	s.gone = true
	if _, a, body := x.call("Editor", "member", http.MethodGet, tok, nil); a.Outcome != Resolve {
		t.Errorf("model gone: %s, want Resolve", body)
	}
}

func TestCantReadAzureCardFiresWhileTheReadFails(t *testing.T) {
	readErr := card.Payload{Alerts: []card.Alert{{Status: "firing", Labels: map[string]string{"alertname": "DatasourceError"}, Annotations: map[string]string{"Error": "boom"}}}}
	s := &firedStub{err: errors.New("boom")}
	x, tok := onStub(t, s, readErr)
	if _, a, body := x.call("Editor", "member", http.MethodGet, tok, nil); a.Outcome != Keep {
		t.Errorf("read still fails: %s, want Keep", body)
	}
	s.err, s.answered = nil, true
	if _, a, body := x.call("Editor", "member", http.MethodGet, tok, nil); a.Outcome != Resolve {
		t.Errorf("read works again: %s, want Resolve", body)
	}
}
