package notify

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
)

// An Assigned subscription's channel for the model is where its card goes, and Resolve is allowed in it.
func TestActChannelOverrideIsUsedAndOwned(t *testing.T) {
	f := &recBot{fakeBot: &fakeBot{}}
	n, _ := testNotifier(t, f.fakeBot)
	n.channels[card.KindTeams] = f
	base := followOps("")
	n.ops = func() Operations {
		o := base()
		o.Targets = func(string, string) map[string]map[string]string {
			return map[string]map[string]string{"2": bot("19:chan@thread.tacv2")}
		}
		o.Channels = func(team string) []string {
			if team == "2" {
				return []string{"19:chan@thread.tacv2"}
			}
			return nil
		}
		return o
	}
	sendAll(t, n, inState("checkout", "firing", "Degraded"))
	if len(f.posted["19:chan@thread.tacv2"]) != 1 || len(f.posted["19:app-b@thread.tacv2"]) != 0 {
		t.Fatalf("the Assigned team's card went to %v, want its override channel", f.PostedTo)
	}
	key := records.CardKeyOf(card.KindTeams, card.TeamGroup("2", card.GroupKey(on("checkout", "firing"))))
	c, ok := n.messages.Get(key)
	if !ok {
		t.Fatal("no record")
	}
	if !n.InOwnersChannel(card.Claims{Key: key, Ref: c.Ref}) {
		t.Error("the card is in the override channel and Resolve must be allowed there")
	}
	found := false
	for _, id := range n.OwnerTeams(c.Ref) {
		found = found || id == "2"
	}
	if !found {
		t.Errorf("owner teams of the override channel: %v", n.OwnerTeams(c.Ref))
	}
}

// A copy through a Workflow link (post only) is posted anew per change once its incident's copy started; a resolve
// posts only when a copy of that incident was posted.
func TestWorkflowCopiesStartWithTheFilterAndEndWithTheirIncident(t *testing.T) {
	post := &notifytest.PostOnly{}
	n, _ := testNotifier(t, &fakeBot{})
	n.channels = map[string]card.Poster{card.KindWorkflow: post}
	base := followOps(ownership.FilterUnhealthy)
	n.ops = func() Operations {
		o := base()
		o.Teams = nil
		o.Route = func(string, string) []string { return nil }
		o.Copies = func(string, string) []ownership.Copy {
			return []ownership.Copy{{Team: "1", Targets: map[string]string{card.KindWorkflow: "https://example.invalid/w"}, Filter: ownership.FilterUnhealthy}}
		}
		return o
	}
	sendAll(t, n, inState("checkout", "firing", "Degraded"))
	if len(post.Posts) != 0 {
		t.Fatal("Degraded started a copy for Unhealthy only")
	}
	sendAll(t, n, inState("checkout", "firing", "Unhealthy"))
	sendAll(t, n, inState("checkout", "firing", "Degraded"))
	if len(post.Posts) != 2 {
		t.Fatalf("posts %d: want the copy anew for Unhealthy and for the drop to Degraded", len(post.Posts))
	}
	sendAll(t, n, inState("checkout", "resolved", "Unhealthy"))
	if len(post.Posts) != 3 {
		t.Errorf("the resolve of a started copy posts: %d", len(post.Posts))
	}
	// A resolve of an incident that never had a copy, or of one already resolved, posts nothing
	sendAll(t, n, inState("checkout", "resolved", "Unhealthy"))
	sendAll(t, n, inState("search", "resolved", "Unhealthy"))
	if len(post.Posts) != 3 {
		t.Errorf("a resolve without a started copy posted: %d", len(post.Posts)-3)
	}
}

// The commitments filter reads the graph once per commitmentTTL, never waits past commitmentWait, and starts no copy
// for an entity it could not read.
func TestCommitmentFilterReadsTheGraphOnceAndFailsClosed(t *testing.T) {
	f := &recBot{fakeBot: &fakeBot{}}
	n, _ := testNotifier(t, f.fakeBot)
	n.channels[card.KindTeams] = f
	n.ops = followOps(ownership.FilterCommitments)
	reads := 0
	fail := false
	n.graphs = func(ctx context.Context, _ string) ([]graph.GraphNode, []graph.GraphEdge, error) {
		reads++
		if fail {
			<-ctx.Done() // a graph that doesn't answer in time
			return nil, nil, ctx.Err()
		}
		return []graph.GraphNode{{ID: "checkout", Commitment: true}}, nil, nil
	}
	sendAll(t, n, inState("checkout", "firing", "Degraded"))
	sendAll(t, n, inState("checkout", "firing", "Unhealthy"))
	if reads != 1 || len(f.posted["19:app-a@thread.tacv2"]) != 1 {
		t.Fatalf("reads %d, copies %d: want one read and the copy started", reads, len(f.posted["19:app-a@thread.tacv2"]))
	}
	fail = true
	start := time.Now()
	sendAll(t, n, inState("search", "firing", "Unhealthy"))
	if time.Since(start) > commitmentWait+2*time.Second {
		t.Errorf("a slow graph held the notification for %v", time.Since(start))
	}
	if len(f.posted["19:app-a@thread.tacv2"]) != 1 {
		t.Error("a copy started for an entity the graph could not tell about")
	}
	if len(f.posted["19:chan@thread.tacv2"]) != 2 {
		t.Error("the owner's card was held back")
	}
}

// A card closed with Resolve while its alert fires closes its open copies with it.
func TestClosingTheCardClosesItsCopies(t *testing.T) {
	f := &recBot{fakeBot: &fakeBot{}}
	n, _ := testNotifier(t, f.fakeBot)
	n.channels[card.KindTeams] = f
	n.ops = followOps("")
	sendAll(t, n, inState("checkout", "firing", "Unhealthy"))
	group := card.GroupKey(on("checkout", "firing"))
	cardKey := records.CardKeyOf(card.KindTeams, card.TeamGroup("2", group))
	c, _ := n.messages.Get(cardKey)
	if _, err := n.Close(context.Background(), card.Claims{Key: cardKey, Ref: c.Ref}, "member", false); err != nil {
		t.Fatal(err)
	}
	cp, ok := n.messages.Get(records.CardKeyOf(card.KindTeams, card.TeamGroup("follow:1", group)))
	if !ok || !cp.Resolved || cp.Closed == nil || cp.Closed.By != "member" || !cp.Stale {
		t.Fatalf("the copy: %+v", cp)
	}
	n.redrawStale(context.Background())
	if b := notifytest.LastUpdate(t, f.fakeBot); !strings.Contains(b, "closed by member") {
		t.Errorf("the copy isn't redrawn closed: %s", b)
	}
}
