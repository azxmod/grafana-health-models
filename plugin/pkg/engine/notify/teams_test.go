package notify

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

func TestBotUpdatesTheCardUntilResolved(t *testing.T) {
	f := &fakeBot{}
	n, file := testNotifier(t, f)
	ctx := context.Background()
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Degraded")}}
	resolved := card.Payload{Alerts: []card.Alert{alert("resolved", "Degraded")}}
	for _, p := range []card.Payload{firing, firing, resolved, firing} {
		if err := n.send(ctx, p, card.GraphImage{}, nil); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		"POST /teams/v3/conversations",
		"PUT /teams/v3/conversations/19:chan@thread.tacv2%3Bmessageid=1/activities/1",  // the same phase: no reply
		"PUT /teams/v3/conversations/19:chan@thread.tacv2%3Bmessageid=1/activities/1",  // resolved
		"POST /teams/v3/conversations/19:chan@thread.tacv2%3Bmessageid=1/activities/1", // "recovered" in the thread
		"POST /teams/v3/conversations", // a new incident after the resolve
	}
	if strings.Join(f.Calls, "\n") != strings.Join(want, "\n") {
		t.Errorf("calls:\n%s\nwant:\n%s", strings.Join(f.Calls, "\n"), strings.Join(want, "\n"))
	}
	// The cards survive a restart: the next resolve updates the second card
	f.Calls = nil
	n.messages = newRecords(file)
	if err := n.send(ctx, resolved, card.GraphImage{}, nil); err != nil {
		t.Fatal(err)
	}
	if len(f.Calls) != 2 || f.Calls[0] != "PUT /teams/v3/conversations/19:chan@thread.tacv2%3Bmessageid=2/activities/2" {
		t.Errorf("after a restart: %v, want an update of the second card and a reply", f.Calls)
	}
}

func TestBotPostsAgainWhenTheCardIsGone(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	p := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	_ = n.send(context.Background(), p, card.GraphImage{}, nil)
	f.Gone = true
	if err := n.send(context.Background(), p, card.GraphImage{}, nil); err != nil {
		t.Fatal(err)
	}
	if f.Posts != 2 {
		t.Errorf("posts = %d, want a new post after the failed update (%v)", f.Posts, f.Calls)
	}
}

func TestBotPostsChangesInTheThread(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	ctx := context.Background()
	img := card.GraphImage{Dark: "https://img/d.png", Light: "https://img/l.png"}
	degraded := card.Payload{Alerts: []card.Alert{alert("firing", "Degraded")}}
	unhealthy := card.Payload{Alerts: []card.Alert{alert("firing", "Degraded"), alert("firing", "Unhealthy")}}
	acked := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	acked.Alerts[0].Labels["azure_state"] = "Acknowledged"
	resolved := card.Payload{Alerts: []card.Alert{alert("resolved", "Unhealthy")}}
	for _, p := range []card.Payload{degraded, unhealthy, unhealthy, acked, resolved} {
		if err := n.send(ctx, p, img, nil); err != nil {
			t.Fatal(err)
		}
	}
	if f.Posts != 1 {
		t.Errorf("posts = %d, want one card", f.Posts)
	}
	want := []struct {
		text  string
		image bool
	}{
		{"Checkout  Degraded → Unhealthy (Sev1)", false}, // text only: the card has the graph
		{"Checkout  Acknowledged", false},
		{"Checkout  Healthy · 25 min", false}, // fired 09:12, ended 09:37
	}
	if len(f.Replies) != len(want) {
		t.Fatalf("%d replies, want %d", len(f.Replies), len(want))
	}
	for i, w := range want {
		b, _ := json.Marshal(f.Replies[i])
		s := string(b)
		if !strings.Contains(s, `"text":"`+w.text+`"`) {
			t.Errorf("reply %d: want %q:\n%s", i, w.text, s)
		}
		if strings.Contains(s, "https://img/d.png") != w.image {
			t.Errorf("reply %d: image = %v, want %v", i, !w.image, w.image)
		}
	}
}
