package notify

import (
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// ageFlapped moves the recovery of every resolved card that flapped back by d.
func ageFlapped(t *testing.T, n *Notifier, d time.Duration) {
	t.Helper()
	for key, c := range n.messages.Flapped() {
		c.At = c.At.Add(-d)
		c.Payload.Alerts[0].EndsAt = c.Payload.Alerts[0].EndsAt.Add(-d)
		if err := n.messages.Put(key, c); err != nil {
			t.Fatal(err)
		}
	}
}

func replyTagCount(f *fakeBot) int {
	n := 0
	for _, tags := range f.ReplyTags {
		n += len(tags)
	}
	return n
}

// A flap mentions nobody, whatever the team's rules say for the state.
func TestAFlapMentionsNobody(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	n.cooldown = 10 * time.Minute
	n.ops = mentionOps()
	sendAll(t, n, flapAlert("firing", "Unhealthy", time.Time{}))
	if len(f.PostTags) == 0 || len(f.PostTags[0]) == 0 {
		t.Fatal("the first post mentions no one; the test has no rule to break")
	}
	before := replyTagCount(f)
	sendAll(t, n, flapAlert("resolved", "Unhealthy", time.Now().Add(-time.Minute)), flapAlert("firing", "Unhealthy", time.Time{}))
	if got := repliesWith(f, "Flapping: fired again"); got != 1 {
		t.Fatalf("%d flap lines", got)
	}
	if got := replyTagCount(f); got != before {
		t.Errorf("the flap's replies mentioned %d tags", got-before)
	}
}

// A stop in the middle of a flap (the card stored open, its update not done) is finished by the next notification as the
// same flap: its line, its event, no mention, and the count is not raised twice.
func TestAStopInTheMiddleOfAFlapIsFinishedAsTheSameFlap(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	n.cooldown = 10 * time.Minute
	n.ops = mentionOps()
	sendAll(t, n, flapAlert("firing", "Unhealthy", time.Time{}), flapAlert("resolved", "Unhealthy", time.Now().Add(-time.Minute)))
	key := records.CardKeyOf(card.KindTeams, card.TeamGroup("7", card.GroupKey(flapAlert("firing", "Unhealthy", time.Time{}))))
	c, ok := n.messages.Get(key)
	if !ok {
		t.Fatal("no card")
	}
	// What the first step of a flap leaves: open and stale, counted, pending
	tl := c.Timeline.Clone()
	tl.Flapped, tl.FlapFrom, tl.FlapRecovered, tl.FlapPending = 1, time.Now().Add(-time.Minute), time.Now().Add(-time.Minute), true
	fired := flapAlert("firing", "Unhealthy", time.Time{})
	c.Timeline, c.Resolved, c.Stale, c.Payload = tl, false, true, &fired
	if err := n.messages.Put(key, c); err != nil {
		t.Fatal(err)
	}
	tags := replyTagCount(f)
	sendAll(t, n, flapAlert("firing", "Unhealthy", time.Time{}))
	c, _ = n.messages.Get(key)
	if f.Posts != 1 || c.Resolved || c.Timeline.Flapped != 1 || c.Timeline.FlapPending {
		t.Errorf("posts %d, resolved %v, flapped %d, pending %v", f.Posts, c.Resolved, c.Timeline.Flapped, c.Timeline.FlapPending)
	}
	if got := repliesWith(f, "Flapping: fired again"); got != 1 {
		t.Errorf("%d flap lines; want 1: %s", got, repliesText(t, f))
	}
	if got := countKind(mem, alertevents.Flapping); got != 1 {
		t.Errorf("%d flapping events; want 1", got)
	}
	if got := replyTagCount(f); got != tags {
		t.Errorf("the finished flap mentioned %d tags", got-tags)
	}
}

// A firing after the cooldown but before the watcher's round still tells how the flapping ended, then opens a new card.
func TestAFiringAfterTheCooldownTellsTheEndFirst(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	n.cooldown = 10 * time.Minute
	sendAll(t, n, flapAlert("firing", "Unhealthy", time.Time{}), flapAlert("resolved", "Unhealthy", time.Now().Add(-time.Minute)),
		flapAlert("firing", "Unhealthy", time.Time{}), flapAlert("resolved", "Unhealthy", time.Now()))
	ageFlapped(t, n, 11*time.Minute)
	sendAll(t, n, flapAlert("firing", "Unhealthy", time.Time{}))
	if got := repliesWith(f, "Recovered after flapping once in"); got != 1 || f.Posts != 2 {
		t.Errorf("%d end lines, %d cards; want 1 and 2: %s", got, f.Posts, repliesText(t, f))
	}
	n.flapEnds(t.Context())
	if got := repliesWith(f, "Recovered after flapping"); got != 1 {
		t.Errorf("the watcher said the end again: %d", got)
	}
}

// The cooldown runs to the new alert's start, not to the notification that tells of it.
func TestTheCooldownIsMeasuredToTheAlertsStart(t *testing.T) {
	for name, tc := range map[string]struct {
		startedAfter time.Duration
		flaps        bool
	}{"started within": {3 * time.Minute, true}, "started after": {11 * time.Minute, false}} {
		t.Run(name, func(t *testing.T) {
			f := &fakeBot{}
			n, _ := testNotifier(t, f)
			n.cooldown = 10 * time.Minute
			sendAll(t, n, flapAlert("firing", "Unhealthy", time.Time{}), flapAlert("resolved", "Unhealthy", time.Now().Add(-15*time.Minute)))
			c, _ := n.messages.Get(flapKey())
			c.At = c.At.Add(-15 * time.Minute)
			if err := n.messages.Put(flapKey(), c); err != nil {
				t.Fatal(err)
			}
			late := flapAlert("firing", "Unhealthy", time.Time{}) // (its notification comes 15 minutes after the recovery)
			late.Alerts[0].StartsAt = time.Now().Add(-15*time.Minute + tc.startedAfter)
			sendAll(t, n, late)
			if flapped := f.Posts == 1; flapped != tc.flaps {
				t.Errorf("posts %d; flaps want %v", f.Posts, tc.flaps)
			}
		})
	}
}

// A Following copy gets the end line as it got the start line.
func TestAFollowingCopyGetsTheEndLineToo(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	n.cooldown = 10 * time.Minute
	n.ops = followOps("")
	sendAll(t, n, flapAlert("firing", "Unhealthy", time.Time{}), flapAlert("resolved", "Unhealthy", time.Now().Add(-time.Minute)),
		flapAlert("firing", "Unhealthy", time.Time{}), flapAlert("resolved", "Unhealthy", time.Now()))
	starts := repliesWith(f, "Flapping: fired again")
	if starts < 2 {
		t.Fatalf("%d start lines; want the card's and the copy's", starts)
	}
	ageFlapped(t, n, 11*time.Minute)
	n.flapEnds(t.Context())
	if got := repliesWith(f, "Recovered after flapping"); got != starts {
		t.Errorf("%d end lines for %d start lines", got, starts)
	}
}

// An "until it recovers" mute lasts until the flapping is over: the team that muted gets no flap lines, and the mute
// is nothing's any more once the card has stayed resolved for the cooldown.
func TestAMuteUntilItRecoversLastsUntilTheFlappingEnds(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	n.cooldown = 10 * time.Minute
	firing := flapAlert("firing", "Unhealthy", time.Time{})
	sendAll(t, n, firing)
	group := card.GroupKey(firing)
	if err := n.messages.SetMute(group, records.Mute{Muted: card.Muted{By: "bob"}, At: time.Now(), Held: &records.HeldRef{}}); err != nil {
		t.Fatal(err)
	}
	sendAll(t, n, flapAlert("resolved", "Unhealthy", time.Now().Add(-time.Minute)))
	if _, ok := n.messages.MuteOf(group, time.Now()); !ok {
		t.Fatal("the mute ended with the first recovery, which may be a flap")
	}
	if got := n.messages.OrphanMutes(time.Now(), n.Cooldown()); len(got) != 0 {
		t.Errorf("the mute is orphaned inside the cooldown: %v", got)
	}
	replies := len(f.Replies)
	sendAll(t, n, flapAlert("firing", "Unhealthy", time.Time{}))
	if got := repliesWith(f, "Flapping: fired again"); got != 0 || len(f.Replies) != replies {
		t.Errorf("the muted team got flap lines: %s", repliesText(t, f))
	}
	if _, ok := n.messages.MuteOf(group, time.Now()); !ok {
		t.Error("the mute ended with the flap")
	}
	sendAll(t, n, flapAlert("resolved", "Unhealthy", time.Now()))
	c, _ := n.messages.Get(flapKey())
	c.At = c.At.Add(-11 * time.Minute)
	c.Payload.Alerts[0].EndsAt = time.Now().Add(-11 * time.Minute)
	if err := n.messages.Put(flapKey(), c); err != nil {
		t.Fatal(err)
	}
	if got := n.messages.OrphanMutes(time.Now(), n.Cooldown()); len(got) != 1 {
		t.Errorf("the mute is not orphaned after the cooldown: %v", got)
	}
	n.flapEnds(t.Context())
	if got := repliesWith(f, "Recovered after flapping"); got != 0 {
		t.Errorf("the team that muted got the end line")
	}
}
