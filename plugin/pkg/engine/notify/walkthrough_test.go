package notify

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// timedHistory answers entityHistory with the states and the times they began.
type timedHistory struct {
	base   graph.Querier
	points []graph.StatePoint
}

func (h *timedHistory) QueryFramesBetween(ctx context.Context, q map[string]any, from, to string) ([]frames.Frame, error) {
	if q["queryType"] != "entityHistory" {
		return h.base.QueryFramesBetween(ctx, q, from, to)
	}
	states, times := make([]any, len(h.points)), make([]any, len(h.points))
	for i, p := range h.points {
		states[i], times[i] = p.State, float64(p.At.UnixMilli())
	}
	return []frames.Frame{{Name: "checkout", Cols: map[string][]any{"State": states, "Time": times}}}, nil
}

// A lost resolve ends at the entity's first Healthy moment in its history, not when the plugin noticed; the timeline's
// recovery says it was noticed late, and the duration follows the history.
func TestALostResolveEndsWhereTheHistoryFirstSaysHealthy(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	graphOf(t, n, "Healthy")
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	firing.Alerts[0].EndsAt = time.Time{} // (a firing alert has no end)
	sendAll(t, n, firing)
	key := degradedKey(firing)
	c, _ := n.messages.Get(key)
	since := c.Timeline.Since
	healthy := since.Add(30 * time.Minute)
	n.pics.Graphs = &timedHistory{base: n.pics.Graphs, points: []graph.StatePoint{{At: since, State: "Unhealthy"}, {At: healthy, State: "Healthy"}, {At: time.Now(), State: "Healthy"}}}
	alertmanagerOf(n).Seen(card.Payload{Alerts: []card.Alert{alert("resolved", "Unhealthy")}})
	missedFor(t, n, key, time.Hour)
	if !look(t, n, key) {
		t.Fatal("the lost resolve didn't close the card")
	}
	for _, e := range mem.Events() {
		if e.Kind != alertevents.Recovered {
			continue
		}
		if !e.At.Equal(healthy) || e.Detail["openSeconds"] != int64(1800) || e.Detail["noticedLate"] != true || e.Detail["noticedAt"] == "" {
			t.Errorf("recovered at %v with %v; want %v, 1800 s, noticed late", e.At, e.Detail, healthy)
		}
		return
	}
	t.Fatalf("no recovered event: %v", kinds(mem))
}

func TestRecoveredAtIsTheStartOfTheLastHealthyRun(t *testing.T) {
	at := time.Now()
	p := func(m int, state string) graph.StatePoint {
		return graph.StatePoint{At: at.Add(time.Duration(m) * time.Minute), State: state}
	}
	for name, tc := range map[string]struct {
		points []graph.StatePoint
		want   int
		ok     bool
	}{
		"one recovery":         {[]graph.StatePoint{p(0, "Unhealthy"), p(5, "Healthy"), p(9, "Healthy")}, 5, true},
		"failed again between": {[]graph.StatePoint{p(0, "Unhealthy"), p(3, "Healthy"), p(4, "Unhealthy"), p(8, "Healthy"), p(9, "Healthy")}, 8, true},
		"does not end healthy": {[]graph.StatePoint{p(0, "Unhealthy"), p(3, "Healthy"), p(9, "Unhealthy")}, 0, false},
		"healthy all along":    {[]graph.StatePoint{p(0, "Healthy"), p(9, "Healthy")}, 0, false},
		"empty":                {nil, 0, false},
	} {
		got, ok := graph.RecoveredAt(tc.points, at)
		if ok != tc.ok || (ok && !got.Equal(at.Add(time.Duration(tc.want)*time.Minute))) {
			t.Errorf("%s: got %v %v, want +%d min %v", name, got, ok, tc.want, tc.ok)
		}
	}
}

// An end that Grafana did set on the alert is the recovery's own time: the history doesn't override it.
func TestALostResolveKeepsAnEndGrafanaSet(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	graphOf(t, n, "Healthy")
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	ended := time.Now().Add(-20 * time.Minute).Truncate(time.Second)
	firing.Alerts[0].EndsAt = ended
	sendAll(t, n, firing)
	key := degradedKey(firing)
	c, _ := n.messages.Get(key)
	n.pics.Graphs = &timedHistory{base: n.pics.Graphs, points: []graph.StatePoint{{At: c.Timeline.Since, State: "Unhealthy"}, {At: ended.Add(10 * time.Minute), State: "Healthy"}, {At: time.Now(), State: "Healthy"}}}
	alertmanagerOf(n).Seen(card.Payload{Alerts: []card.Alert{alert("resolved", "Unhealthy")}})
	missedFor(t, n, key, time.Hour)
	if !look(t, n, key) {
		t.Fatal("the lost resolve didn't close the card")
	}
	for _, e := range mem.Events() {
		if e.Kind == alertevents.Recovered && !e.At.Equal(ended) {
			t.Errorf("recovered at %v, want the alert's own end %v", e.At, ended)
		}
	}
}

// The mention row names the tags, never their IDs.
func TestThePostedEventNamesTheTagsItMentioned(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	n.ops = func() Operations {
		return Operations{Notifications: true, Teams: []Team{{Targets: map[string]string{card.KindTeams: "19:chan@thread.tacv2"},
			Mentions: []card.Mention{{Tag: "NTZiYWJjZGVm=", Name: "oncall", Rules: map[string]string{"Unhealthy": card.MentionOnce}}}}}}
	}
	sendAll(t, n, card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}})
	for _, e := range mem.Events() {
		if e.Kind == alertevents.Posted {
			if got := e.Detail["mentions"]; got == nil || strings.Contains(strings.Join(got.([]string), ","), "NTZi") || got.([]string)[0] != "oncall" {
				t.Errorf("mentions = %v; want the tag's name", got)
			}
			return
		}
	}
	t.Fatalf("no posted event: %v", kinds(mem))
}

// A failed delivery tells a short reason; the raw error (with the address and its IDs) stays in the log.
func TestExplainHidesTheRawError(t *testing.T) {
	raw := errors.New(`Post "https://smba.example/emea/v3/conversations/19:abc@thread.tacv2/activities": dial tcp 10.0.0.1:443: i/o timeout`)
	got := card.Explain(raw)
	if strings.Contains(got, "https") || strings.Contains(got, "19:abc") || got == "" {
		t.Errorf("Explain(%v) = %q", raw, got)
	}
	f := &card.Failure{Reason: "The Workflow link is refused: Post \"https://x.example/hook?sig=1\": EOF", Err: raw}
	if got := card.Explain(f); got != "The Workflow link is refused" {
		t.Errorf("Explain(failure) = %q", got)
	}
	if got := card.Explain(&card.Failure{Reason: "The channel wasn't found: check the channel ID", Err: raw}); got != "The channel wasn't found: check the channel ID" {
		t.Errorf("a reason without an address was changed: %q", got)
	}
}

// A reason that starts with "Resolved manually" doesn't say it twice.
func TestPlainReasonDropsTheRepeatedWords(t *testing.T) {
	for in, want := range map[string]string{
		"Resolved manually: rolled back": "rolled back",
		"resolved manually - fixed":      "fixed",
		"  Resolved manually ":           "",
		"rolled back":                    "rolled back",
		"Resolved manually by script":    "by script",
	} {
		if got := plainReason(in); got != want {
			t.Errorf("plainReason(%q) = %q, want %q", in, got, want)
		}
	}
}

// An "until it recovers" mute that ends with the alert (it recovered, or the card was resolved manually) puts an Unmuted
// row on its timeline.
func TestAMuteThatEndsWithTheAlertHasAnUnmutedRow(t *testing.T) {
	for _, name := range []string{"recovered", "resolved manually"} {
		t.Run(name, func(t *testing.T) {
			f := &fakeBot{}
			n, mem := eventsNotifier(t, f)
			n.signer = card.NewSigner("s")
			firing := notifytest.On("checkout", "firing", "Unhealthy")
			sendAll(t, n, firing)
			group := card.GroupKey(firing)
			key := records.CardKeyOf(card.KindTeams, group)
			if err := n.messages.SetMute(group, records.Mute{Muted: card.Muted{By: "bob"}, At: time.Now(), Held: &records.HeldRef{}}); err != nil {
				t.Fatal(err)
			}
			if name == "recovered" {
				sendAll(t, n, notifytest.On("checkout", "resolved", "Healthy"))
			} else {
				rec, _ := n.messages.Get(key)
				if _, err := n.Close(context.Background(), card.Claims{Key: key, Ref: rec.Ref}, "alice", false); err != nil {
					t.Fatal(err)
				}
			}
			for _, e := range mem.Events() {
				if e.Kind == alertevents.Unmuted {
					if e.Detail["mutedBy"] != "bob" {
						t.Errorf("detail %v", e.Detail)
					}
					return
				}
			}
			t.Fatalf("no unmuted event: %v", kinds(mem))
		})
	}
}

// A card first posted when what held its notification ends has its incident number, like any other card.
func TestACardPostedOnReleaseHasAnIncidentNumber(t *testing.T) {
	f := &fakeBot{}
	n, _ := eventsNotifier(t, f)
	firing := notifytest.On("checkout", "firing", "Unhealthy")
	group := card.GroupKey(firing)
	if err := n.messages.SetMute(group, records.Mute{Muted: card.Muted{Until: time.Now().Add(time.Hour), By: "editor"}, At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	sendAll(t, n, firing)
	if f.Posts != 0 {
		t.Fatalf("%d cards while muted", f.Posts)
	}
	m, _ := n.messages.MuteOf(group, time.Now())
	if _, _, err := n.messages.EndMute(group, &m); err != nil {
		t.Fatal(err)
	}
	if err := n.messages.FinishMute(group); err != nil {
		t.Fatal(err)
	}
	n.ReleaseHeld(context.Background())
	c, ok := n.messages.Get(records.CardKeyOf(card.KindTeams, group))
	if !ok || f.Posts != 1 || c.Timeline == nil || c.Timeline.Number == 0 {
		t.Fatalf("posts %d, card %+v; want a card with a number", f.Posts, c.Timeline)
	}
	if got := n.draw(records.CardKeyOf(card.KindTeams, group), c, card.Notice{Payload: *c.Payload}).IncidentNumber; got != c.Timeline.Number {
		t.Errorf("drawn with %d, want %d", got, c.Timeline.Number)
	}
}

// A delivery failure on the timeline says the short reason, never the address with its conversation IDs.
func TestADeliveryFailureOnTheTimelineHasTheShortReason(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	p := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	raw := errors.New(`teams bot: POST https://smba.example/v3/conversations/19:abc@thread.tacv2: dial tcp 10.0.0.1:443: i/o timeout`)
	n.noteDeliveryOf(dest{kind: card.KindTeams}, p, raw)
	for _, e := range mem.Events() {
		if e.Kind == alertevents.DeliveryFailed {
			if got, _ := e.Detail["error"].(string); got == "" || strings.Contains(got, "smba") || strings.Contains(got, "19:abc") || strings.Contains(e.Key, "19:abc") {
				t.Errorf("error %q, key %q; want a short reason", got, e.Key)
			}
			return
		}
	}
	t.Fatalf("no delivery_failed event: %v", kinds(mem))
}
