package notify

import (
	"context"
	"encoding/json"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
)

// The core's tests use the shared fixture (notifytest) under short names.
type fakeBot = notifytest.FakeBot

var alert = notifytest.Alert

func testNotifier(t *testing.T, f *fakeBot) (*Notifier, string) {
	file := filepath.Join(t.TempDir(), "state")
	return &Notifier{channels: map[string]card.Poster{card.KindTeams: f}, messages: newRecords(file), ops: shopOps}, file
}

var alertmanagers sync.Map // *Notifier → *notifytest.Alertmanager

// alertmanagerOf is the notifier's fake Alertmanager, made its firingNow on first use.
func alertmanagerOf(n *Notifier) *notifytest.Alertmanager {
	v, loaded := alertmanagers.LoadOrStore(n, notifytest.NewAlertmanager())
	am := v.(*notifytest.Alertmanager)
	if !loaded {
		n.firingNow = am.Read
		n.activeNow = am.ActiveNow
	}
	return am
}

// sendAll sends the notifications without images, after the Alertmanager has seen them.
func sendAll(t *testing.T, n *Notifier, ps ...card.Payload) {
	t.Helper()
	am := alertmanagerOf(n)
	for _, p := range ps {
		am.Seen(p)
		if err := n.send(context.Background(), p, card.GraphImage{}, nil); err != nil {
			t.Fatal(err)
		}
	}
}

// offOps are the operations with Notifications off.
func offOps() Operations { return Operations{} }

// shopOps are the operations of the tests: Notifications on, every alert to one team of ID "" (its groups are the
// notification groups themselves, card.TeamGroup) on the fake bot's channel and the chat channel.
func shopOps() Operations {
	return Operations{Notifications: true, Teams: []Team{{
		Targets: map[string]string{card.KindTeams: "19:chan@thread.tacv2", "chat": "chat-channel"}}}}
}

// teamsOps are the operations with Notifications on and the teams.
func teamsOps(teams ...Team) func() Operations {
	return func() Operations { return Operations{Notifications: true, Teams: teams} }
}

func cardJSON(t *testing.T, p card.Payload, image card.GraphImage) string {
	t.Helper()
	b, err := json.Marshal(card.AdaptiveMessage(card.Notice{Payload: p, Image: image}))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// ageImages makes the card's last redraw old enough for the watcher to draw it again for a changed path.
func ageImages(t *testing.T, n *Notifier, key string) {
	t.Helper()
	c, ok := n.messages.Get(key)
	if !ok || c.Timeline == nil {
		t.Fatalf("no timeline on card %q", key)
	}
	tl := c.Timeline.Clone()
	tl.Redrawn = tl.Redrawn.Add(-time.Hour)
	c.Timeline = tl
	if err := n.messages.Put(key, c); err != nil {
		t.Fatal(err)
	}
}
