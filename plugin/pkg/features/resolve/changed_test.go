package resolve

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
)

// What fires is read before the notifier's lock is taken; under it the record is checked unchanged since. A
// notification that lands in between changes it: the POST answers 409 and closes nothing.
func TestARecordChangedWhileReadingStopsTheClose(t *testing.T) {
	s := &firedStub{answered: true} // nothing fires: Resolve is offered
	x, tok := onStub(t, s, firing)
	s.onRead = func() { notifytest.Send(t, x.n.HandleNotify, x.am, resolved) }
	updates := len(x.bot.Updates)
	code, _, body := x.call("Editor", "member", http.MethodPost, tok, url.Values{"action": {Resolve}})
	if code != http.StatusConflict || !strings.Contains(body, "changed") {
		t.Fatalf("a notification during the read: %d %s, want 409", code, body)
	}
	if last := notifytest.LastUpdate(t, x.bot); strings.Contains(last, "closed by") || len(x.bot.Updates) != updates+1 {
		t.Errorf("the card was closed, or redrawn more than by the notification itself:\n%s", last)
	}
	// Read again, nothing changes meanwhile: the card (resolved by Grafana now) is simply closed already
	s.onRead = nil
	if _, a, body := x.call("Editor", "member", http.MethodGet, tok, nil); a.Outcome != Closed {
		t.Errorf("after the notification: %s, want Closed", body)
	}
}
