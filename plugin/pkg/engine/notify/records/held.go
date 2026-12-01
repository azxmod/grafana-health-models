package records

import (
	"maps"
	"slices"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
)

// What mutes and windows hold back (the held section). A notification held back by a mute or a maintenance window is
// kept by its keys only (HeldRef): when nothing holds it any more, the core reads what of its group still fires now
// from Grafana's Alertmanager and posts it; nothing is posted when it all resolved meanwhile.

// HeldRef is a held notification's group, by the labels that make it (card.GroupKey), and Grafana's address for the
// card's links.
type HeldRef struct {
	ModelID string `json:"modelId,omitempty"`
	Entity  string `json:"entity,omitempty"`
	// Error is the "can't read Azure" card's group (alertname DatasourceError)
	Error bool `json:"error,omitempty"`
	// Datasource is the UID of the datasource whose read error it is (empty: the provisioned one's, or not an error)
	Datasource string `json:"datasource,omitempty"`
	// Test and Demo are tools/card's groups
	Test        bool      `json:"test,omitempty"`
	Demo        string    `json:"demo,omitempty"`
	ExternalURL string    `json:"externalURL,omitempty"`
	At          time.Time `json:"at"`
}

// HeldOf is the keys of a notification held back.
func HeldOf(p card.Payload) HeldRef {
	a, _ := p.Lead()
	h := HeldRef{ModelID: a.Labels["model_id"], Entity: a.Labels["entity"], Error: a.Labels["alertname"] == "DatasourceError",
		Test: a.Labels["test"] == "true", Demo: a.Labels["demo"], ExternalURL: p.ExternalURL, At: time.Now().UTC()}
	if h.Error {
		h.Datasource = card.DatasourceOfGroup(card.ReadErrorGroup(a.Labels["datasource_uid"]))
	}
	return h
}

// Labels are the group's labels, which find its alerts (the probe's too: holdOf reads model_id, entity and
// alertname).
func (h HeldRef) Labels() map[string]string {
	l := map[string]string{}
	if h.Error {
		l["alertname"] = "DatasourceError"
		if h.Datasource != "" {
			l["datasource_uid"] = h.Datasource
		}
	} else {
		l["model_id"], l["entity"] = h.ModelID, h.Entity
	}
	if h.Test {
		l["test"] = "true"
	}
	if h.Demo != "" {
		l["demo"] = h.Demo
	}
	return l
}

// Probe is a firing notification of the group with its keys only, to ask what holds it (holdOf, WindowScope):
// the same group, model and entity.
func (h HeldRef) Probe() card.Payload {
	return card.Payload{Status: "firing", ExternalURL: h.ExternalURL, Alerts: []card.Alert{{Status: "firing", Labels: h.Labels()}}}
}

// HeldGroups are the groups a window holds back now, or a mute handed on when it ended (sorted); a mute that still
// holds keeps its own (Mute.Held).
func (s *Records) HeldGroups() []string {
	return slices.Sorted(maps.Keys(s.AllHeld()))
}

// AllHeld is a copy of what is held back, by group.
func (s *Records) AllHeld() map[string]HeldRef {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.held)
}

// ReleasedHeld forgets what was held for the group, once posted (or found resolved), unless it was held again since.
func (s *Records) ReleasedHeld(group string, seen HeldRef) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if h, ok := s.held[group]; !ok || !h.At.Equal(seen.At) {
		return nil
	}
	delete(s.held, group)
	s.touch(state.KindMute, group)
	return s.save()
}

// DropHeld forgets what mutes and windows hold back for the notification group, for every team (card.TeamGroup):
// it resolved, so nothing is posted later.
func (s *Records) DropHeld(group string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	of := func(g string) bool { _, base := card.SplitTeamGroup(g); return base == group }
	for g, m := range s.mutes {
		if of(g) && m.Held != nil {
			m.Held = nil
			s.mutes[g] = m
			s.touch(state.KindMute, g)
		}
	}
	for g := range s.held {
		if of(g) {
			delete(s.held, g)
			s.touch(state.KindMute, g)
		}
	}
	return s.save()
}

// Hold keeps a notification a mute or a window held back (no card was open to update it), by its group's keys, so
// what still fires can be posted when nothing holds it any more. A resolve leaves nothing to post.
func (s *Records) Hold(group string, p card.Payload) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, firing := p.Lead()
	s.touch(state.KindMute, group)
	m, muted := s.mutes[group]
	muted = muted && m.Active(time.Now())
	switch {
	case !firing:
		delete(s.held, group)
		if muted {
			m.Held = nil
			s.mutes[group] = m
		}
	case muted:
		h := HeldOf(p)
		m.Held = &h
		s.mutes[group] = m
		delete(s.held, group) // held once: with the mute, which hands it on when it ends
	default:
		// Held by a maintenance window
		s.held[group] = HeldOf(p)
	}
	return s.save()
}
