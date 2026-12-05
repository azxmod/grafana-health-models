package records

import (
	"slices"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
)

// What a gone team or model leaves behind: its mutes, held notifications, deliveries and window targets are dropped.

// ForgetTeams drops the mutes and held notifications of the teams that are gone (and of their Following copies), with
// what the mutes held.
func (s *Records) ForgetTeams(ids ...string) error {
	return s.forget(func(group string) bool {
		team, _ := card.SplitTeamGroup(group)
		if id, ok := card.FollowOf(team); ok {
			team = id
		}
		return slices.Contains(ids, team)
	}, func(w Window) (Window, bool) { return w, true }, func(team string) bool { return slices.Contains(ids, team) })
}

// WindowsForgetting are the windows ForgetModel would change, without changing anything: the ones that would lose
// targets as they would be (trimmed) and those that would go (as they are), so the caller can bring their annotations
// up to date before the records are written.
func (s *Records) WindowsForgetting(same func(modelID string) bool) (trimmed, removed []Window) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, w := range s.windows {
		next := trimTargets(w, same)
		switch {
		case len(next.Targets) == 0:
			removed = append(removed, w)
		case len(next.Targets) != len(w.Targets):
			trimmed = append(trimmed, next)
		}
	}
	return trimmed, removed
}

func trimTargets(w Window, same func(modelID string) bool) Window {
	w.Targets = slices.DeleteFunc(slices.Clone(w.Targets), func(t maintenance.Target) bool { return same(t.ModelID) })
	return w
}

// ForgetModel drops the mutes and held notifications of the model, for every team, and its targets from the maintenance
// windows (a window left without a target goes); same says whether a model ID is the model's. The annotations of the
// windows it changes are brought up to date first (WindowsForgetting), so a stop between leaves no band of a window
// that is gone.
func (s *Records) ForgetModel(same func(modelID string) bool) error {
	return s.forget(func(group string) bool { return same(card.ModelOfGroup(group)) },
		func(w Window) (Window, bool) {
			w = trimTargets(w, same)
			return w, len(w.Targets) > 0
		}, nil)
}

func (s *Records) forget(group func(string) bool, window func(Window) (Window, bool), team func(string) bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	for g := range s.mutes {
		if group(g) {
			delete(s.mutes, g)
			s.touch(state.KindMute, g)
			changed = true
		}
	}
	for g := range s.held {
		if group(g) {
			delete(s.held, g)
			s.touch(state.KindMute, g)
			changed = true
		}
	}
	for id, w := range s.windows {
		next, keep := window(w)
		switch {
		case !keep:
			delete(s.windows, id)
			s.touch(state.KindWindow, id)
			changed = true
		case len(next.Targets) != len(w.Targets):
			s.windows[id] = next
			s.touch(state.KindWindow, id)
			changed = true
		}
	}
	for t := range s.deliveries {
		if team != nil && team(t) {
			s.dropTeamDeliveries(t)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return s.save()
}

// Forget removes the cards and windows with these keys and IDs outright: the development seed takes back what it wrote
// (pkg/features/devseed), which has no mutes, held notifications or annotations.
func (s *Records) Forget(cardKeys, windowIDs []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range cardKeys {
		delete(s.cards, k)
		delete(s.intents, k)
		s.touch(state.KindCard, k)
		s.touch(state.KindIntent, k)
	}
	for _, id := range windowIDs {
		delete(s.windows, id)
		s.touch(state.KindWindow, id)
	}
	return s.save()
}
