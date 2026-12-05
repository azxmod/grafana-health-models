package records

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"maps"
	"slices"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/state"
)

// How the records sit in the state (pkg/engine/state): a document per card, intent, mute and window, written through
// Batch with state.Any (only the lock's holder writes records, so there is no one to conflict with). The records keep
// their maps in memory and note each document they change (touch); a save marshals and writes only those (dirty), and
// only when they differ from the ones last read or written (snap). A save of one card costs one document, not all of them.
//
// What a mute or a window holds back (held) is not a document of its own: it travels inside the mute's document
// (muteDoc), so ending a mute, which hands its held notification on, is one write. A group held by a window alone
// (no mute) has a document with HoldOnly set.

// muteDoc is a mute's document: the mute, and what is held back for its group.
type muteDoc struct {
	Mute
	// Hold is the notification held back for the group (Records.held)
	Hold *HeldRef `json:"hold,omitempty"`
	// HoldOnly: there is no mute, only a hold (by a maintenance window)
	HoldOnly bool `json:"holdOnly,omitempty"`
}

// snapshot is the raw JSON of the documents as last read or written, by kind and key.
type snapshot map[string]map[string][]byte

// recordKinds are the kinds the records keep in memory.
var recordKinds = []string{state.KindCard, state.KindIntent, state.KindDelivery, state.KindWindow, state.KindMute}

// loadRecords reads every kind of document into the maps (s.mu held).
func (s *Records) loadRecords() { s.loadKinds(recordKinds) }

// loadKinds reads the documents of the kinds into their maps (s.mu held) and notes the state's version of each: what
// the other kinds hold stays as it is.
func (s *Records) loadKinds(kinds []string) {
	if s.snap == nil {
		s.snap = snapshot{}
	}
	if s.dirty == nil {
		s.dirty = map[string]map[string]struct{}{}
	}
	if s.ver == nil {
		s.ver = map[string]uint64{}
	}
	for _, kind := range kinds {
		s.ver[kind] = s.st.Version(kind)
		s.snap[kind] = map[string][]byte{}
		delete(s.dirty, kind)
		switch kind {
		case state.KindCard:
			s.cards = map[string]Card{}
		case state.KindIntent:
			s.intents = map[string]intent{}
		case state.KindDelivery:
			s.deliveries = map[string]map[string]Delivery{}
		case state.KindWindow:
			s.windows = map[string]Window{}
		case state.KindMute:
			s.mutes, s.held = map[string]Mute{}, map[string]HeldRef{}
		}
		for _, d := range s.st.Cached(kind) {
			if err := s.decode(kind, d); err != nil {
				slog.Warn("Reading a record from the state failed; leaving it out", "kind", kind, "key", d.Key, "error", err)
				continue
			}
			s.snap[kind][d.Key] = d.Data
		}
	}
}

// decode puts a document into the map of its kind (s.mu held).
func (s *Records) decode(kind string, d state.Doc) error {
	k := d.Key
	switch kind {
	case state.KindCard:
		var c Card
		err := d.Decode(&c)
		s.cards[k] = c
		return err
	case state.KindIntent:
		var in intent
		err := d.Decode(&in)
		s.intents[k] = in
		return err
	case state.KindDelivery:
		var del Delivery
		if err := d.Decode(&del); err != nil {
			return err
		}
		team, kind, _ := strings.Cut(k, "/")
		if s.deliveries[team] == nil {
			s.deliveries[team] = map[string]Delivery{}
		}
		s.deliveries[team][kind] = del
		return nil
	case state.KindWindow:
		var w Window
		if err := d.Decode(&w); err != nil {
			return err
		}
		s.windows[k] = w
		return nil
	case state.KindMute:
		var m muteDoc
		if err := d.Decode(&m); err != nil {
			return err
		}
		if !m.HoldOnly {
			s.mutes[k] = m.Mute
		}
		if m.Hold != nil {
			s.held[k] = *m.Hold
		}
		return nil
	}
	return nil
}

// touch notes that the record of the kind and key was changed or removed, so the next save looks at its document (s.mu
// held). A mute and the notification held for its group are one document: both touch the group under KindMute, a
// delivery is by team and channel kind ("7/teams").
func (s *Records) touch(kind, key string) {
	if s.dirty == nil {
		s.dirty = map[string]map[string]struct{}{}
	}
	if s.dirty[kind] == nil {
		s.dirty[kind] = map[string]struct{}{}
	}
	s.dirty[kind][key] = struct{}{}
}

// dropTeamDeliveries removes the results of every channel kind of the team (s.mu held).
func (s *Records) dropTeamDeliveries(team string) {
	for kind := range s.deliveries[team] {
		s.touch(state.KindDelivery, team+"/"+kind)
	}
	delete(s.deliveries, team)
}

// document is what the records hold for the kind and key as a document's value; ok is false when they hold none.
func (s *Records) document(kind, key string) (v any, ok bool) {
	switch kind {
	case state.KindCard:
		v, ok = s.cards[key]
	case state.KindIntent:
		v, ok = s.intents[key]
	case state.KindWindow:
		v, ok = s.windows[key]
	case state.KindDelivery:
		team, k, _ := strings.Cut(key, "/")
		v, ok = s.deliveries[team][k]
	case state.KindMute:
		m, muted := s.mutes[key]
		h, held := s.held[key]
		switch {
		case muted && held:
			return muteDoc{Mute: m, Hold: &h}, true
		case muted:
			return muteDoc{Mute: m}, true
		case held:
			return muteDoc{HoldOnly: true, Hold: &h}, true
		}
	}
	return v, ok
}

// flushChunk is the documents one transaction of a flush writes at most.
const flushChunk = 500

// verifyFlush, set by the tests, is called after each flush with what the records stand for, so a change that forgot to
// touch its document fails where it is made.
var verifyFlush func(s *Records)

// desired is the documents the records stand for, marshalled, by kind and key (every record: the tests compare it with
// snap).
func (s *Records) desired() (snapshot, error) {
	out := snapshot{}
	for _, kind := range recordKinds {
		out[kind] = map[string][]byte{}
		for _, key := range s.keys(kind) {
			v, _ := s.document(kind, key)
			b, err := json.Marshal(v)
			if err != nil {
				return nil, err
			}
			out[kind][key] = b
		}
	}
	return out, nil
}

// keys are the keys the records hold documents for, by kind.
func (s *Records) keys(kind string) []string {
	var out []string
	switch kind {
	case state.KindCard:
		out = slices.Collect(maps.Keys(s.cards))
	case state.KindIntent:
		out = slices.Collect(maps.Keys(s.intents))
	case state.KindWindow:
		out = slices.Collect(maps.Keys(s.windows))
	case state.KindDelivery:
		for team, m := range s.deliveries {
			for k := range m {
				out = append(out, team+"/"+k)
			}
		}
	case state.KindMute:
		set := map[string]bool{}
		for g := range s.mutes {
			set[g] = true
		}
		for g := range s.held {
			set[g] = true
		}
		out = slices.Collect(maps.Keys(set))
	}
	slices.Sort(out)
	return out
}

// flush writes the documents of the records touched since the last write, when they differ from snap, in one Batch
// ordered so that a stop between files leaves a state the plugin recovers from: cards, windows, mutes, deliveries, and
// intents last (a card recorded and its intent not yet dropped is settled at start as posted, settleIntents). A write
// that fails keeps them touched, so the next save tries again.
func (s *Records) flush() error {
	s.marshaled = 0
	byKind := map[string][]state.Op{}
	for _, kind := range recordKinds {
		for _, key := range slices.Sorted(maps.Keys(s.dirty[kind])) {
			v, ok := s.document(kind, key)
			if !ok {
				if _, had := s.snap[kind][key]; had {
					byKind[kind] = append(byKind[kind], state.Op{Kind: kind, Key: key, Rev: state.Any, Delete: true})
				}
				continue
			}
			b, err := json.Marshal(v)
			if err != nil {
				return err
			}
			s.marshaled++
			if !bytes.Equal(b, s.snap[kind][key]) {
				byKind[kind] = append(byKind[kind], state.Op{Kind: kind, Key: key, Rev: state.Any, Value: json.RawMessage(b)})
			}
		}
	}
	// The units of a write: a card and its intent (the same key) are one, so the card recorded or forgotten and its
	// intent dropped are never split by a stop or by a chunk's end. The units are in the order a stop recovers from.
	var units [][]state.Op
	intents := map[string]state.Op{}
	for _, op := range byKind[state.KindIntent] {
		intents[op.Key] = op
	}
	for _, op := range byKind[state.KindCard] {
		unit := []state.Op{op}
		if in, ok := intents[op.Key]; ok {
			unit = append(unit, in)
			delete(intents, op.Key)
		}
		units = append(units, unit)
	}
	for _, kind := range []string{state.KindWindow, state.KindMute, state.KindDelivery} {
		for _, op := range byKind[kind] {
			units = append(units, []state.Op{op})
		}
	}
	for _, op := range byKind[state.KindIntent] {
		if _, ok := intents[op.Key]; ok {
			units = append(units, []state.Op{op})
		}
	}
	// A big change (a retention that forgets thousands of cards) is written chunk by chunk, each its own transaction, so
	// none holds the database's write lock or the lease's check for long. The chunks keep the order of the units, so a
	// stop between two leaves a state the plugin recovers from; what was not written stays touched.
	for len(units) > 0 {
		var ops []state.Op
		n := 0
		for n < len(units) && (n == 0 || len(ops)+len(units[n]) <= flushChunk) {
			ops = append(ops, units[n]...)
			n++
		}
		if err := s.st.Batch(ops...); err != nil {
			return err
		}
		for _, op := range ops {
			if op.Delete {
				delete(s.snap[op.Kind], op.Key)
			} else {
				s.snap[op.Kind][op.Key] = op.Value.(json.RawMessage)
			}
		}
		units = units[n:]
	}
	s.dirty = map[string]map[string]struct{}{}
	if verifyFlush != nil {
		verifyFlush(s)
	}
	return nil
}
