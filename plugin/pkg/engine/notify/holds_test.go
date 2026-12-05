package notify

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/images"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

func TestWatcherDoesNotReplyWhileMuted(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	state := "Unhealthy"
	n.pics.Graphs = fakeGraphs(t, &state)
	ctx := context.Background()
	p := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	_, deps := n.pics.Of(ctx, p, false, images.Stable{}, nil)
	if err := n.send(ctx, p, card.GraphImage{}, deps); err != nil {
		t.Fatal(err)
	}
	if err := n.messages.SetMute(card.GroupKey(p), records.Mute{Muted: card.Muted{By: "editor"}}); err != nil {
		t.Fatal(err)
	}
	state = "Healthy"
	ageImages(t, n, records.CardKeyOf(card.KindTeams, card.GroupKey(p)))
	n.check(ctx, records.CardKeyOf(card.KindTeams, card.GroupKey(p)))
	if strings.Join(f.Calls, "\n") != notifytest.PostCard+"\n"+notifytest.PutCard1 {
		t.Errorf("calls: %v; want the card redrawn, no thread reply", f.Calls)
	}
	if s := notifytest.LastUpdate(t, f); !strings.Contains(s, "Muted until it recovers") {
		t.Errorf("redrawn card lacks the muted line:\n%s", s)
	}
}

func TestEndMuteLeavesANewerMute(t *testing.T) {
	s := newRecords(t.TempDir())
	old := records.Mute{Muted: card.Muted{Until: time.Now().Add(-time.Minute)}, At: time.Now().Add(-time.Hour)}
	newer := records.Mute{Muted: card.Muted{Until: time.Now().Add(time.Hour)}, At: time.Now()}
	if err := s.SetMute("g", newer); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.EndMute("g", &old); ok {
		t.Error("ended the newer mute")
	}
	if _, ok := s.MuteOf("g", time.Now()); !ok {
		t.Error("the newer mute is gone")
	}
	if _, ok, _ := s.EndMute("g", &newer); !ok {
		t.Error("didn't end the mute it saw")
	}
}
