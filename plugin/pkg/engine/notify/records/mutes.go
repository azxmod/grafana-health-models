package records

import (
	"maps"
	"slices"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
)

// The mutes as the records keep them (the mutes section). Muting, its resource and its watcher step are the mute
// package's (features/mute); what a mute holds back, and how a notification is held, are the core's (holds.go).

// Mute is one muted commitment. Until is when it ends; zero: when the card resolves ("until it recovers").
type Mute struct {
	card.Muted
	At time.Time `json:"at"`
	// The names the Mute page and the Configuration page show
	Commitment string `json:"commitment,omitempty"`
	Model      string `json:"model,omitempty"`
	// Held is the group of a notification held back while muted, when no card was open to update (its keys only):
	// what of it still fires is posted when the mute ends
	Held *HeldRef `json:"held,omitempty"`
	// Ended: the mute is over and what it held is with the windows' (Records.held); the record stays until its
	// cards are redrawn without it, so a stop in between redraws them on the next start
	Ended bool `json:"ended,omitempty"`
}

// OnCard is the mute as the card shows it; nil when not muted.
func (m *Mute) OnCard() *card.Muted {
	if m == nil {
		return nil
	}
	return &m.Muted
}

// Active is whether the mute still holds at now.
func (m Mute) Active(now time.Time) bool {
	return !m.Ended && (m.Until.IsZero() || now.Before(m.Until))
}

// Shown is the mute as the pages show it, without the notification it holds back.
func (m Mute) Shown() *Mute {
	m.Held = nil
	return &m
}

// MuteOf is the group's mute while it holds.
func (s *Records) MuteOf(group string, now time.Time) (Mute, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.mutes[group]
	return m, ok && m.Active(now)
}

// SetMute keeps the group's mute.
func (s *Records) SetMute(group string, m Mute) error {
	return s.SetMuteIf(group, m, nil)
}

// StaleMute is the refusal of a mute or an unmute made from a page that showed another mute than the one standing:
// Current is the standing one (Muted: there is one).
type StaleMute struct {
	Current Mute
	Muted   bool
}

func (e *StaleMute) Error() string { return "the mute changed since the page was read" }

// checkSeen compares the mute a page showed (seen: the start of the mute in RFC 3339, "none" for no mute; nil: not
// checked) with the one standing (s.mu held).
func (s *Records) checkSeen(group string, seen *string) error {
	if seen == nil {
		return nil
	}
	cur, ok := s.mutes[group]
	muted := ok && cur.Active(time.Now())
	at := "none"
	if muted {
		at = cur.At.UTC().Format(time.RFC3339Nano)
	}
	if t, err := time.Parse(time.RFC3339Nano, *seen); *seen != "none" && err == nil {
		*seen = t.UTC().Format(time.RFC3339Nano)
	}
	if *seen != at {
		return &StaleMute{Current: cur, Muted: muted}
	}
	return nil
}

// SetMuteIf keeps the group's mute unless seen says the page showed another one than the one standing (*StaleMute);
// the check and the change are one step under the lock.
func (s *Records) SetMuteIf(group string, m Mute, seen *string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkSeen(group, seen); err != nil {
		return err
	}
	s.mutes[group] = m
	s.touch(state.KindMute, group)
	return s.save()
}

// EndMuteIf ends the group's mute like EndMute(group, nil), unless seen says the page showed another one than the one
// standing (*StaleMute).
func (s *Records) EndMuteIf(group string, seen *string) (ended Mute, ok bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkSeen(group, seen); err != nil {
		return Mute{}, false, err
	}
	return s.endMuteLocked(group, nil)
}

// EndMute ends the group's mute (seen nil: whichever it is; else only if it's still the one seen, the same start and
// end, so a mute set again meanwhile stays). What it held moves to the held notifications in the same write (the core's
// ReleaseHeld posts it once nothing else holds it), and the mute stays, Ended, until its cards are redrawn
// (FinishMute). ok is false when there was none to end.
func (s *Records) EndMute(group string, seen *Mute) (ended Mute, ok bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.endMuteLocked(group, seen)
}

func (s *Records) endMuteLocked(group string, seen *Mute) (ended Mute, ok bool, err error) {
	ended, ok = s.mutes[group]
	if !ok || ended.Ended || (seen != nil && (!ended.At.Equal(seen.At) || !ended.Until.Equal(seen.Until))) {
		return Mute{}, false, nil
	}
	if ended.Held != nil {
		s.held[group] = *ended.Held
		ended.Held = nil
	}
	ended.Ended = true
	s.mutes[group] = ended
	s.touch(state.KindMute, group)
	return ended, true, s.save()
}

// FinishMute forgets an ended mute once its cards are redrawn, unless the group was muted again meanwhile.
func (s *Records) FinishMute(group string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m, ok := s.mutes[group]; !ok || !m.Ended {
		return nil
	}
	delete(s.mutes, group)
	s.touch(state.KindMute, group)
	return s.save()
}

// ResolveMute ends an "until it recovers" mute when its group resolves (the resolve redraws the card), with nothing
// left to post.
func (s *Records) ResolveMute(group string, seen Mute) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m, ok := s.mutes[group]; !ok || !m.At.Equal(seen.At) || !m.Until.Equal(seen.Until) {
		return nil
	}
	delete(s.mutes, group)
	delete(s.held, group)
	s.touch(state.KindMute, group)
	return s.save()
}

// DropRecoveryMutes ends the "until it recovers" mutes of an incident closed manually (Resolve): the card's group and
// its Following copies' (which close with it), with what they held, as a resolve does. It returns the mutes it
// ended by group, for the alert's timeline.
func (s *Records) DropRecoveryMutes(group string) (map[string]Mute, error) {
	_, base := card.SplitTeamGroup(group)
	s.mu.Lock()
	defer s.mu.Unlock()
	ended := map[string]Mute{}
	for g, m := range s.mutes {
		team, b := card.SplitTeamGroup(g)
		_, copied := card.FollowOf(team)
		if (g == group || copied && b == base) && m.Until.IsZero() && !m.Ended {
			delete(s.mutes, g)
			delete(s.held, g)
			s.touch(state.KindMute, g)
			ended[g] = m
		}
	}
	if len(ended) == 0 {
		return nil, nil
	}
	if err := s.save(); err != nil {
		return nil, err
	}
	return ended, nil
}

// orphanGrace is how long a mute with no card and nothing held is left before it counts as orphaned (a card may be
// about to be posted).
const orphanGrace = 24 * time.Hour

// OrphanMutes are the "until it recovers" mutes nothing will end: every card of their group is resolved or closed
// (closed manually, or its resolve came while nobody looked), or there is no card at all and nothing held for the
// incident (the card was pruned, or its model or team is gone). A resolve ends such a mute by itself; this finds the
// ones it never reached. A card that recovered less than settle ago (the flap cooldown) may fire again, so its mute
// stays until then. By group.
func (s *Records) OrphanMutes(now time.Time, settle time.Duration) map[string]Mute {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]Mute{}
	for g, m := range s.mutes {
		if m.Ended || !m.Until.IsZero() {
			continue
		}
		cards, open := 0, false
		for k, c := range s.cards {
			if GroupOfKey(k) == g {
				cards++
				// A card resolved less than settle ago may flap: it is not over yet
				open = open || !c.Resolved || (settle > 0 && c.Closed == nil && now.Sub(c.At) < settle)
			}
		}
		intending := false
		for k := range s.intents {
			intending = intending || GroupOfKey(k) == g
		}
		switch {
		case open || intending:
		case cards > 0:
			out[g] = m
		case m.Held == nil && now.Sub(m.At) > orphanGrace:
			out[g] = m
		}
	}
	return out
}

// AllMutes is a copy of the stored mutes by group, ended ones included.
func (s *Records) AllMutes() map[string]Mute {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.mutes)
}

// CardsOf are the group's cards by key, one per channel kind.
func (s *Records) CardsOf(group string) map[string]Card {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]Card{}
	for k, c := range s.cards {
		if GroupOfKey(k) == group {
			out[k] = c
		}
	}
	return out
}

// MuteTarget is the group behind a Mute link's key, with the names to show: from its newest card (any channel),
// else from its mute. IsError is the "can't read Azure" card, which has no mute; Resolved says the card has
// recovered (no "until it recovers" then).
type MuteTarget struct {
	Group, Commitment, Model string
	// Team is the Grafana team whose card it is
	Team              string
	IsError, Resolved bool
}

// MuteTarget finds the group of a Mute link's key (card.MuteKey).
func (s *Records) MuteTarget(key string) (t MuteTarget, ok bool) {
	defer func() {
		t.Team, _ = card.SplitTeamGroup(t.Group)
		if id, ok := card.FollowOf(t.Team); ok {
			t.Team = id
		}
	}()
	s.mu.Lock()
	defer s.mu.Unlock()

	var newest time.Time
	found := false
	for _, k := range slices.Sorted(maps.Keys(s.cards)) {
		c := s.cards[k]
		g := GroupOfKey(k)
		if card.MuteKey(g) != key || c.Payload == nil || (found && !c.At.After(newest)) {
			continue
		}
		a, _ := c.Payload.Lead()
		t = MuteTarget{Group: g, Commitment: a.Labels["commitment"], Model: a.Labels["model"],
			IsError: a.Labels["alertname"] == "DatasourceError", Resolved: c.Resolved}
		newest, found = c.At, true
	}
	if found {
		return t, true
	}
	for g, m := range s.mutes {
		if card.MuteKey(g) == key {
			return MuteTarget{Group: g, Commitment: m.Commitment, Model: m.Model, Resolved: true}, true
		}
	}
	return MuteTarget{}, false
}
