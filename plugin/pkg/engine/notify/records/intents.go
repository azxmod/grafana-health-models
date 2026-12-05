package records

import (
	"log/slog"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/state"
)

// intent is a card about to be posted (the store's intents, by card key): written before the post, replaced by the
// card's reference after it. One left when the plugin starts means it stopped in between: the card may have been
// posted without its reference being kept.
type intent struct {
	At    time.Time `json:"at"`
	Phase string    `json:"phase,omitempty"`
}

// settleIntents handles the intents a stopped holder left: each is a post that may have reached its channel without
// its reference being kept. It's logged and dropped: the group's next
// notification posts a new card, which may be the second one in that channel.
func (s *Records) settleIntents() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.intents) == 0 {
		return
	}
	for key, in := range s.intents {
		if s.cardRecordedSince(key, in.At) {
			// The card was recorded and the stop came before its intent was dropped (put writes the card first)
			continue
		}
		slog.Warn("The plugin stopped while posting a card; it may be in the channel without the plugin knowing it, "+
			"so the next notification posts a new one", "card", key, "at", in.At)
	}
	for key := range s.intents {
		s.touch(state.KindIntent, key)
	}
	s.intents = map[string]intent{}
	if err := s.save(); err != nil {
		slog.Warn("Saving the state failed", "error", err)
	}
}

// Intend records that a card is about to be posted, before the post. It fails only when this instance isn't the
// state's writer: then nothing may be posted.
func (s *Records) Intend(key, phase string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.intents[key] = intent{At: time.Now().UTC(), Phase: phase}
	s.touch(state.KindIntent, key)
	return s.save()
}

// Unintend drops the intent of a post that failed: nothing reached the channel.
func (s *Records) Unintend(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.intents[key]; !ok {
		return
	}
	delete(s.intents, key)
	s.touch(state.KindIntent, key)
	if err := s.save(); err != nil {
		slog.Warn("Saving the state failed", "error", err)
	}
}

// cardRecordedSince is whether the card was recorded at or after at: the post of its intent finished.
func (s *Records) cardRecordedSince(key string, at time.Time) bool {
	c, ok := s.cards[key]
	return ok && !c.At.Before(at)
}
