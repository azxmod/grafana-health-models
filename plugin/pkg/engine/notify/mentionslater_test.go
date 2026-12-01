package notify

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// A card posted in a state that mentions no one shows the tags a later reply mentions, at its cause line, as if it had
// been posted in that state (the reply notifies; the card's redraw doesn't), and its resolved card keeps them.
func TestCardShowsTheTagsALaterReplyMentioned(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	n.ops = teamsOps(Team{ID: "7", Targets: map[string]string{card.KindTeams: "19:chan@thread.tacv2"},
		Mentions: []card.Mention{{Tag: "t-oncall", Name: "oncall", Rules: map[string]string{"Unhealthy": card.MentionOnce}}}})
	ctx := context.Background()
	send := func(state, status string) string {
		t.Helper()
		if err := n.send(ctx, card.Payload{Alerts: []card.Alert{alert(status, state)}}, card.GraphImage{}, nil); err != nil {
			t.Fatal(err)
		}
		if len(f.Updates) == 0 {
			return ""
		}
		b, _ := json.Marshal(f.Updates[len(f.Updates)-1])
		return string(b)
	}
	if send("Degraded", "firing"); len(f.PostTags) != 1 || len(f.PostTags[0]) != 0 {
		t.Fatalf("the Degraded post mentions %v", f.PostTags)
	}
	if last := send("Degraded", "firing"); strings.Contains(last, "oncall") {
		t.Errorf("the card shows a tag before any reply mentioned it: %s", last)
	}
	if last := send("Unhealthy", "firing"); !strings.Contains(last, "oncall") {
		t.Errorf("the card lacks the tag the reply mentioned: %s", last)
	}
	if got := f.ReplyTags[len(f.ReplyTags)-1]; tagNames(got) != "oncall" {
		t.Errorf("the reply mentions %q, want oncall", tagNames(got))
	}
	replies := len(f.ReplyTags)
	if last := send("Unhealthy", "resolved"); !strings.Contains(last, "oncall") {
		t.Errorf("the resolved card lacks the tag: %s", last)
	}
	if len(f.ReplyTags) > replies && tagNames(f.ReplyTags[replies]) != "" {
		t.Errorf("the recovery mentions %q", tagNames(f.ReplyTags[replies]))
	}
}
