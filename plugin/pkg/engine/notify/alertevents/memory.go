package alertevents

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
	"time"
)

// Memory is a Recorder in memory, for tests: the events as recorded (the first of the same alert and natural key), and
// the images by the hash of their bytes.
type Memory struct {
	mu      sync.Mutex
	events  []Event
	images  map[string][]byte
	numbers map[string]int64
	ends    map[string]time.Time
}

var _ Recorder = (*Memory)(nil)

// Record keeps the event unless the same alert and natural key is there.
func (m *Memory) Record(_ context.Context, e Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, o := range m.events {
		if o.Model == e.Model && o.Entity == e.Entity && o.Fired.Equal(e.Fired) && o.NaturalKey() == e.NaturalKey() {
			// As the database: the Fired event of a posted card (with its image) replaces the one written without a card
			if e.Kind == Fired && o.Image == "" && e.Image != "" {
				e.At = o.At
				m.events[i] = e
			}
			return nil
		}
	}
	m.events = append(m.events, e)
	if e.Fired.IsZero() {
		return nil
	}
	// As the database's incident row follows the events: an ending sets its end, an opening clears it
	k := numberKey(e.Model, e.Entity, e.Fired)
	switch e.Kind {
	case Recovered, Closed, Resolved:
		m.end(k, e.At)
	case Fired, Back, Flapping, State:
		if end, ok := m.ends[k]; ok && !end.After(e.At) {
			delete(m.ends, k)
		}
	}
	return nil
}

// EndIncident records the end of a numbered incident; it only moves forward.
func (m *Memory) EndIncident(_ context.Context, model, entity string, fired, ended time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.end(numberKey(model, entity, fired), ended)
	return nil
}

func (m *Memory) end(k string, at time.Time) {
	if _, ok := m.numbers[k]; ok && at.After(m.ends[k]) {
		m.setEnd(k, at)
	}
}

func (m *Memory) setEnd(k string, t time.Time) {
	if m.ends == nil {
		m.ends = map[string]time.Time{}
	}
	m.ends[k] = t
}

// Events are the events recorded so far, in order.
func (m *Memory) Events() []Event {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Event(nil), m.events...)
}

// Prune forgets the events before the time, and the images no event shows and keep doesn't name.
func (m *Memory) Prune(_ context.Context, before time.Time, keep map[string]bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var left []Event
	shown := map[string]bool{}
	for _, e := range m.events {
		if !e.At.Before(before) {
			left = append(left, e)
			shown[e.Image] = true
		}
	}
	m.events = left
	for id := range m.images {
		if !shown[id] && !keep[id] {
			delete(m.images, id)
		}
	}
	return nil
}

// PutImage keeps the PNG under its hash.
func (m *Memory) PutImage(_ context.Context, _ string, png []byte) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	h := sha256.Sum256(png)
	id := hex.EncodeToString(h[:])
	if m.images == nil {
		m.images = map[string][]byte{}
	}
	m.images[id] = png
	return id, nil
}

// IncidentNumber is the running number of the incident, one per model, entity (without case) and time.
func (m *Memory) IncidentNumber(_ context.Context, model, entity string, fired time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := numberKey(model, entity, fired)
	if m.numbers == nil {
		m.numbers = map[string]int64{}
	}
	if n, ok := m.numbers[k]; ok {
		return n, nil
	}
	n := int64(len(m.numbers) + 1)
	m.numbers[k] = n
	return n, nil
}

// Image is the PNG kept under the id.
func (m *Memory) Image(_ context.Context, id string) ([]byte, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	png, ok := m.images[id]
	return png, ok, nil
}

// Numbers is how many incidents have a number.
func (m *Memory) Numbers() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.numbers)
}

// numberKey is an incident's key: the model and entity without case, the time in whole seconds.
func numberKey(model, entity string, fired time.Time) string {
	return strings.ToLower(strings.TrimSpace(model)) + "|" + strings.ToLower(entity) + "|" + fired.UTC().Truncate(time.Second).Format(time.RFC3339)
}

// IncidentStartNear is the start of the numbered incident of the entity that fired is part of: one that opened within
// gap before it and has no end, or ended no more than gap before it.
func (m *Memory) IncidentStartNear(_ context.Context, model, entity string, fired time.Time, gap time.Duration) (time.Time, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	prefix := strings.ToLower(strings.TrimSpace(model)) + "|" + strings.ToLower(entity) + "|"
	f := fired.Truncate(time.Second)
	var best time.Time
	for k := range m.numbers {
		if !strings.HasPrefix(k, prefix) {
			continue
		}
		t, err := time.Parse(time.RFC3339, k[len(prefix):])
		if err != nil || t.After(f) {
			continue
		}
		if end, ended := m.ends[k]; ended {
			if end.Before(f.Add(-gap)) {
				continue
			}
		} else if t.Before(f.Add(-gap)) {
			continue
		}
		if best.IsZero() || t.Before(best) {
			best = t
		}
	}
	return best, !best.IsZero(), nil
}
