package records

import (
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/state"
)

// Delivery is the last result of posting a team's card through one destination (a channel kind: the Teams bot or
// the Workflow link): either OK or the problem in plain words (card.Explain) with the team's next step
// (card.NextStep; none for an error the channel has no words for), and since when (At: the time the result last
// changed; the same result again is not written). The team's contact point has none: Grafana sends those emails and
// webhooks, not the plugin, and says nothing back.
type Delivery struct {
	At    time.Time `json:"at"`
	OK    bool      `json:"ok"`
	Error string    `json:"error,omitempty"`
	Next  string    `json:"next,omitempty"`
	// Warning: the card was delivered, but without its mentions (a tag Teams refused); it stays until a message that
	// mentions is delivered
	Warning string `json:"warning,omitempty"`
	// ImageWarning: the card was delivered without its graph image, which was too large to embed; it stays until a
	// card with its image is delivered
	ImageWarning string `json:"imageWarning,omitempty"`
	// Checkable: the channel's check sees this failure too (card.Checker), so a check that passes ends it
	Checkable bool `json:"checkable,omitempty"`
}

// SetDelivery keeps the result when it differs from the last one in working or failing or in the problem; At is then
// when it started ("Working since", "Failing since"). The same result again writes nothing, so a normal card isn't an
// extra write.
func (s *Records) SetDelivery(team, kind string, d Delivery) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if last, ok := s.deliveries[team][kind]; ok && last.OK == d.OK && last.Error == d.Error && last.Warning == d.Warning && last.ImageWarning == d.ImageWarning {
		return nil
	}
	if s.deliveries[team] == nil {
		s.deliveries[team] = map[string]Delivery{}
	}
	s.deliveries[team][kind] = d
	s.touch(state.KindDelivery, team+"/"+kind)
	return s.save()
}

// DropDelivery forgets a team's result for a destination whose target changed or was cleared: it says nothing about
// the new target.
func (s *Records) DropDelivery(team, kind string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.deliveries[team][kind]; !ok {
		return nil
	}
	delete(s.deliveries[team], kind)
	s.touch(state.KindDelivery, team+"/"+kind)
	if len(s.deliveries[team]) == 0 {
		delete(s.deliveries, team)
	}
	return s.save()
}

// Deliveries are the last results of a team's destinations, by channel kind.
func (s *Records) Deliveries(team string) map[string]Delivery {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]Delivery{}
	for k, v := range s.deliveries[team] {
		out[k] = v
	}
	return out
}

// AllDeliveries are the last results of every team's destinations, by team and channel kind.
func (s *Records) AllDeliveries() map[string]map[string]Delivery {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]map[string]Delivery{}
	for t, m := range s.deliveries {
		out[t] = map[string]Delivery{}
		for k, v := range m {
			out[t][k] = v
		}
	}
	return out
}
