package notify

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/images"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// fakeChannel is a channel of another kind that updates its cards, recording what it was asked.
type fakeChannel struct {
	calls []string
	n     int
}

var _ card.Updater = (*fakeChannel)(nil)

func (c *fakeChannel) Name() string { return "fake" }

func (c *fakeChannel) Post(_ context.Context, target string, _ card.Notice) (card.Ref, error) {
	c.n++
	c.calls = append(c.calls, "post "+target)
	return card.Ref{Kind: "chat", ID: json.RawMessage(`"m` + string(rune('0'+c.n)) + `"`)}, nil
}

func (c *fakeChannel) Update(_ context.Context, ref card.Ref, _ card.Notice) error {
	c.calls = append(c.calls, "update "+string(ref.ID))
	return nil
}

func (c *fakeChannel) Reply(_ context.Context, ref card.Ref, lines []card.ThreadLine, _ time.Time) error {
	var texts []string
	for _, l := range lines {
		texts = append(texts, l.Text)
	}
	c.calls = append(c.calls, "reply "+string(ref.ID)+" "+strings.Join(texts, " / "))
	return nil
}

func TestEachKindGetsItsCardAndItsUpdates(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	chat := &fakeChannel{}
	n.channels["chat"] = chat
	n.ops = teamsOps(Team{ID: "7",
		Targets: map[string]string{card.KindTeams: "19:app-a@thread.tacv2", "chat": "chat-a"}})
	state := "Unhealthy"
	n.pics.Graphs = fakeGraphs(t, &state)
	ctx := context.Background()
	a := alert("firing", "Unhealthy")
	firing := card.Payload{Alerts: []card.Alert{a}}
	_, deps := n.pics.Of(ctx, firing, false, images.Stable{}, nil)
	if err := n.send(ctx, firing, card.GraphImage{}, deps); err != nil {
		t.Fatal(err)
	}
	// The watcher redraws each card in the channel that posted it
	state = "Healthy"
	for kind := range n.channels {
		n.check(ctx, records.CardKeyOf(kind, card.TeamGroup("7", card.GroupKey(firing))))
	}
	r := alert("resolved", "Unhealthy")
	if err := n.send(ctx, card.Payload{Alerts: []card.Alert{r}}, card.GraphImage{}, nil); err != nil {
		t.Fatal(err)
	}
	// Teams: app-a's Teams channel; chat: its chat target
	if got := strings.Join(f.PostedTo, "|"); got != "19:app-a@thread.tacv2" {
		t.Errorf("Teams posts: %s", got)
	}
	want := []string{"post chat-a", `update "m1"`, `reply "m1" Payments  Healthy / Checkout  Healthy · 25 min`}
	if strings.Join(chat.calls, "\n") != strings.Join(want, "\n") {
		t.Errorf("chat calls:\n%s\nwant:\n%s", strings.Join(chat.calls, "\n"), strings.Join(want, "\n"))
	}
	if len(f.Calls) != 3 || f.Posts != 1 {
		t.Errorf("Teams calls = %v; want one card, its resolve and one reply for the path and the card (no redraw: the card was drawn a moment ago)", f.Calls)
	}
}
