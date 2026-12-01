package notify

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

func tagNames(tags []card.Tag) string {
	var out []string
	for _, t := range tags {
		out = append(out, t.Name)
	}
	return strings.Join(out, ",")
}

func mentionOps() func() Operations {
	return teamsOps(Team{ID: "7", Targets: map[string]string{card.KindTeams: "19:chan@thread.tacv2"},
		Mentions: []card.Mention{
			{Tag: "t-oncall", Name: "oncall", Rules: map[string]string{"Unhealthy": card.MentionOnce}},
			{Tag: "t-app", Name: "app-team", Rules: map[string]string{"Degraded": card.MentionEvery, "Unhealthy": card.MentionEvery}},
		}})
}

// ageMention makes the card's last mention old enough for the next reply to mention again (card.MentionGap).
func ageMention(t *testing.T, n *Notifier, key string) {
	t.Helper()
	c, ok := n.messages.Get(key)
	if !ok || c.Timeline == nil {
		t.Fatalf("no timeline on card %q", key)
	}
	tl := c.Timeline.Clone()
	tl.MentionedAt = tl.MentionedAt.Add(-time.Hour)
	c.Timeline = tl
	if err := n.messages.Put(key, c); err != nil {
		t.Fatal(err)
	}
}

// A team's tags are mentioned on the first post and on the thread's replies by its rules per state: Once the first
// time a state is reached, Every change at each reply; a reply about what a person did, a recovery and a reply right
// after a mention mention no one.
func TestMentionsFollowTheTeamsRules(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	n.ops = mentionOps()
	ctx := context.Background()
	send := func(p card.Payload) {
		t.Helper()
		if err := n.send(ctx, p, card.GraphImage{}, nil); err != nil {
			t.Fatal(err)
		}
	}
	degraded := card.Payload{Alerts: []card.Alert{alert("firing", "Degraded")}}
	unhealthy := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	acked := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	acked.Alerts[0].Labels["azure_state"] = "Acknowledged"
	resolved := card.Payload{Alerts: []card.Alert{alert("resolved", "Unhealthy")}}
	key := records.CardKeyOf(card.KindTeams, card.TeamGroup("7", card.GroupKey(degraded)))

	send(degraded)
	if len(f.PostTags) != 1 || tagNames(f.PostTags[0]) != "app-team" {
		t.Fatalf("first post (Degraded) mentions %v, want app-team", f.PostTags)
	}
	// Right after the post: Teams limits the messages that mention, so this reply goes without
	send(unhealthy)
	if len(f.ReplyTags) != 1 || f.ReplyTags[0] != nil {
		t.Fatalf("reply within the gap: %v", f.ReplyTags)
	}
	ageMention(t, n, key)
	send(degraded) // back to Degraded: Every change
	if got := tagNames(f.ReplyTags[1]); got != "app-team" {
		t.Errorf("Degraded reply mentions %q, want app-team", got)
	}
	ageMention(t, n, key)
	send(unhealthy) // Unhealthy for the first time since the gap swallowed its Once: oncall, and app-team
	if got := tagNames(f.ReplyTags[2]); got != "oncall,app-team" {
		t.Errorf("Unhealthy reply mentions %q, want oncall,app-team", got)
	}
	ageMention(t, n, key)
	send(acked) // what a person did
	if got := tagNames(f.ReplyTags[3]); got != "" {
		t.Errorf("acknowledged reply mentions %q", got)
	}
	ageMention(t, n, key)
	send(resolved)
	if got := tagNames(f.ReplyTags[4]); got != "" {
		t.Errorf("recovery mentions %q", got)
	}
}

// The card's first post mentions for its state, so the opening reply (the cause's lines) mentions no one for the
// same state, also under Every change; a later reply does, and so does an opening reply for another state.
func TestOpeningReplyRepeatsNoMention(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	n.ops = mentionOps()
	reply := card.Reply{Lines: []card.ThreadLine{{Text: "Payment gateway  Unhealthy"}}}
	posted := time.Now()
	soon, later := posted.Add(40*time.Second), posted.Add(time.Hour)

	tl := &card.Timeline{MentionedState: "Unhealthy", MentionedAt: posted}
	if got := n.mentionFor(card.KindTeams, "7", card.ModelRef{}, tl, "Unhealthy|new", true, reply, soon); len(got) != 0 {
		t.Errorf("the opening reply mentions %q", tagNames(got))
	}
	if got := tagNames(n.mentionFor(card.KindTeams, "7", card.ModelRef{}, tl, "Unhealthy|new", true, reply, later)); got != "oncall,app-team" {
		t.Errorf("the next reply mentions %q, want oncall,app-team", got)
	}
	// A first reply that comes late (long after the post) is a change like any other
	lateOpening := &card.Timeline{MentionedState: "Unhealthy", MentionedAt: posted}
	if got := tagNames(n.mentionFor(card.KindTeams, "7", card.ModelRef{}, lateOpening, "Unhealthy|new", true, reply, later)); got != "oncall,app-team" {
		t.Errorf("a late first reply mentions %q, want oncall,app-team", got)
	}
	other := &card.Timeline{MentionedState: "Degraded", MentionedAt: posted}
	if got := tagNames(n.mentionFor(card.KindTeams, "7", card.ModelRef{}, other, "Unhealthy|new", true, reply, soon.Add(time.Minute))); got != "oncall,app-team" {
		t.Errorf("an opening reply for another state mentions %q", got)
	}
}

// A recovered card keeps the tags its first post mentioned (as evidence), and its update and reply notify no one.
func TestRecoveredCardKeepsItsMentions(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	n.ops = mentionOps()
	ctx := context.Background()
	if err := n.send(ctx, card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}, card.GraphImage{}, nil); err != nil {
		t.Fatal(err)
	}
	if err := n.send(ctx, card.Payload{Alerts: []card.Alert{alert("resolved", "Unhealthy")}}, card.GraphImage{}, nil); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(f.Updates[len(f.Updates)-1])
	last := string(b)
	if !strings.Contains(last, "Checkout recovered") || !strings.Contains(last, "oncall") || !strings.Contains(last, "app-team") {
		t.Errorf("the recovered card lacks the tags its first post mentioned: %s", last)
	}
	for i, tags := range f.ReplyTags {
		if len(tags) != 0 {
			t.Errorf("reply %d mentions %q", i, tagNames(tags))
		}
	}
}

// When the chat refuses a tag on a redraw, the card is drawn without it and forgets the tags, so later redraws don't
// ask for them again.
func TestRefusedTagsOnARedrawAreForgotten(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	n.ops = mentionOps()
	ctx := context.Background()
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	if err := n.send(ctx, firing, card.GraphImage{}, nil); err != nil {
		t.Fatal(err)
	}
	key := records.CardKeyOf(card.KindTeams, card.TeamGroup("7", card.GroupKey(firing)))
	if c, _ := n.messages.Get(key); len(c.Timeline.Notified) == 0 {
		t.Fatal("the first post mentioned no one")
	}
	f.RefuseUpdate = true
	if err := n.send(ctx, card.Payload{Alerts: []card.Alert{alert("resolved", "Unhealthy")}}, card.GraphImage{}, nil); err != nil {
		t.Fatal(err)
	}
	c, _ := n.messages.Get(key)
	if len(c.Timeline.Notified) != 0 || !c.Resolved {
		t.Errorf("after the refused redraw: resolved %v, notified %v", c.Resolved, c.Timeline.Notified)
	}
}

// A tag the chat refuses doesn't hold the card back: it is posted without and the team's delivery says why, until a
// mention gets through.
func TestMentionsRefusedByTheChat(t *testing.T) {
	f := &fakeBot{Refuse: true}
	n, _ := testNotifier(t, f)
	n.ops = mentionOps()
	p := card.Payload{Alerts: []card.Alert{alert("firing", "Degraded")}}
	if err := n.send(context.Background(), p, card.GraphImage{}, nil); err != nil {
		t.Fatal(err)
	}
	if f.Posts != 1 || len(f.PostTags[0]) != 0 {
		t.Fatalf("posts %d, tags %v", f.Posts, f.PostTags)
	}
	d := n.messages.Deliveries("7")[card.KindTeams]
	if !d.OK || d.Warning == "" {
		t.Errorf("delivery: %+v", d)
	}
	// The card keeps no mention line for the next updates
	c, _ := n.messages.Get(records.CardKeyOf(card.KindTeams, card.TeamGroup("7", card.GroupKey(p))))
	if len(c.Timeline.Notified) != 0 {
		t.Errorf("notified: %v", c.Timeline.Notified)
	}
	f.Refuse = false
	n.mentionOnceMore(t, p)
	if d := n.messages.Deliveries("7")[card.KindTeams]; d.Warning != "" {
		t.Errorf("warning after a mention got through: %+v", d)
	}
}

// mentionOnceMore posts a new card of another group that mentions, which the chat takes.
func (n *Notifier) mentionOnceMore(t *testing.T, p card.Payload) {
	t.Helper()
	q := card.Payload{Alerts: []card.Alert{alert("firing", "Degraded")}}
	q.Alerts[0].Labels["entity"] = "search"
	if err := n.send(context.Background(), q, card.GraphImage{}, nil); err != nil {
		t.Fatal(err)
	}
}

// A Following copy and a team without rules mention no one.
func TestMentionsNotOnCopiesOrWithoutRules(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	n.ops = teamsOps(Team{ID: "7", Targets: map[string]string{card.KindTeams: "19:chan@thread.tacv2"}})
	p := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	if err := n.send(context.Background(), p, card.GraphImage{}, nil); err != nil {
		t.Fatal(err)
	}
	if len(f.PostTags) != 1 || len(f.PostTags[0]) != 0 {
		t.Errorf("tags %v", f.PostTags)
	}
	if got := n.mentionsOf(card.FollowTeam("7"), card.KindTeams, card.ModelRef{}); got != nil {
		t.Errorf("a copy's team has mentions: %v", got)
	}
}
