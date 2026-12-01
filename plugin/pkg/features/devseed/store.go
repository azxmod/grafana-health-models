package devseed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// snapshotKind is the kind of the snapshots that hold the manifests (model: the tag) and the list of tags (model "").
const snapshotKind = "devseed"

// Seeder writes a plan and takes it back.
type Seeder struct {
	// H is the plugin's database, taken at each call
	H func() (*db.DB, error)
	// Events is the timeline's recorder
	Events alertevents.Recorder
	// Records are the cards and windows
	Records *records.Records
}

// cardKey is the key of a seeded card in the records: a group of its own (the model, the entity, then "seed", the run and the
// card's name) that the notifier's groups, which end at the entity, never equal.
func cardKey(tag, team, model, entity, ref string) string {
	return records.CardKeyOf(card.KindTeams, card.TeamGroup(team, model+"|"+entity+"|seed|"+tag+"|"+ref))
}

// Apply clears the run's tag, then writes the plan, leaving out what real data is in the way of. The manifest holds only
// what was written.
func (s *Seeder) Apply(ctx context.Context, p Plan) (Result, error) {
	d, err := s.H()
	if err != nil {
		return Result{}, err
	}
	if _, err := s.clearTag(ctx, d, p.Tag); err != nil {
		return Result{}, err
	}
	var r Result
	var m Manifest
	alerts, err := s.freeAlerts(ctx, d, p.Alerts, &r)
	if err != nil {
		return r, err
	}
	cards, keys, err := s.freeCards(p)
	if err != nil {
		return r, err
	}
	for _, a := range alerts {
		m.Alerts = append(m.Alerts, AlertKey{Model: a.Model, Entity: a.Entity, Fired: a.Fired})
	}
	m.Cards = keys
	windows := make([]records.Window, len(p.Windows))
	for i, w := range p.Windows {
		w.ID = fmt.Sprintf("seed-%s-%d", p.Tag, i+1)
		windows[i] = records.Window{Window: w, Phase: records.PhaseDone, Began: true, Created: w.Start, Rev: 1, LastBy: w.By, LastAt: w.End, LastWhat: "scheduled it"}
		m.Windows = append(m.Windows, w.ID)
	}
	if err := s.saveManifest(ctx, d, p.Tag, m); err != nil {
		return r, err
	}
	for _, a := range alerts {
		if err := s.writeAlert(ctx, p.Tag, a, &r); err != nil {
			return r, err
		}
	}
	if err := s.writeHistory(ctx, d, p, &m, &r); err != nil {
		return r, err
	}
	for _, w := range windows {
		if err := s.Records.PutWindow(w); err != nil {
			return r, err
		}
		r.Windows++
	}
	for i, c := range cards {
		if err := s.Records.Put(keys[i], cardRecord(keys[i], c)); err != nil {
			return r, err
		}
		r.Cards++
	}
	return r, s.saveManifest(ctx, d, p.Tag, m)
}

// freeAlerts are the alerts that don't meet a real incident: one the database already numbered, or one that would join an
// incident (it opened within the gap of one's start or end), is left out and said so.
func (s *Seeder) freeAlerts(ctx context.Context, d *db.DB, alerts []Alert, r *Result) ([]Alert, error) {
	var out []Alert
	for _, a := range alerts {
		n, err := d.IncidentNumberOf(ctx, a.Model, a.Entity, a.Fired)
		if err != nil {
			return nil, err
		}
		_, near, err := d.IncidentStartNear(ctx, a.Model, a.Entity, a.Fired, db.IncidentGap)
		if err != nil {
			return nil, err
		}
		if n != 0 || near {
			r.Skipped = append(r.Skipped, fmt.Sprintf("incident of %s at %s: the database has one there", a.Entity, a.Fired.Format(time.RFC3339)))
			continue
		}
		out = append(out, a)
	}
	return out, nil
}

// freeCards are the plan's cards and the keys the server makes for them; a key already in the records is refused (the
// seed never replaces a card).
func (s *Seeder) freeCards(p Plan) ([]Card, []string, error) {
	var keys []string
	for _, c := range p.Cards {
		key := cardKey(p.Tag, c.Team, c.Labels["model_id"], c.Labels["entity"], c.Ref)
		if _, ok := s.Records.Get(key); ok {
			return nil, nil, fmt.Errorf("the card %q is in the records already: the seed doesn't replace a card", key)
		}
		keys = append(keys, key)
	}
	return p.Cards, keys, nil
}

// writeHistory stores the transitions and signal points of the entities and signals that have no rows in the span the plan
// gives them (a live evaluator's rows would make the history two stories), and records what was stored in the manifest.
func (s *Seeder) writeHistory(ctx context.Context, d *db.DB, p Plan, m *Manifest, r *Result) error {
	type key struct{ model, entity, signal string }
	span := map[key][2]time.Time{}
	widen := func(k key, at time.Time) {
		w, ok := span[k]
		if !ok || at.Before(w[0]) {
			w[0] = at
		}
		if !ok || at.After(w[1]) {
			w[1] = at
		}
		span[k] = w
	}
	for _, t := range p.Transitions {
		widen(key{t.Model, t.Entity, ""}, t.At)
	}
	for _, g := range p.Signals {
		widen(key{g.Model, g.Entity, g.Signal}, g.At)
	}
	busy := map[key]bool{}
	for k, w := range span {
		from := w[0].Add(-time.Microsecond)
		var n int
		if k.signal == "" {
			ts, err := d.Transitions(ctx, k.model, k.entity, from, w[1])
			if err != nil {
				return err
			}
			n = len(ts)
		} else {
			ps, err := d.SignalPoints(ctx, k.model, k.entity, k.signal, from, w[1])
			if err != nil {
				return err
			}
			n = len(ps)
		}
		if n > 0 {
			busy[k] = true
			what := k.entity
			if k.signal != "" {
				what += " " + k.signal
			}
			r.Skipped = append(r.Skipped, fmt.Sprintf("history of %s %s to %s: the database has rows there", what, w[0].Format(time.RFC3339), w[1].Format(time.RFC3339)))
		}
	}
	var ts []db.Transition
	for _, t := range p.Transitions {
		if !busy[key{t.Model, t.Entity, ""}] {
			ts = append(ts, db.Transition{Model: t.Model, Entity: t.Entity, At: t.At, Previous: t.Previous, New: t.New, Reason: t.Reason})
		}
	}
	stored, err := d.RecordNewTransitions(ctx, ts)
	if err != nil {
		return err
	}
	for _, t := range stored {
		m.Transitions = append(m.Transitions, Transition{Model: t.Model, Entity: t.Entity, At: t.At})
	}
	var ps []db.SignalPoint
	for _, g := range p.Signals {
		if !busy[key{g.Model, g.Entity, g.Signal}] {
			ps = append(ps, db.SignalPoint{Model: g.Model, Entity: g.Entity, Signal: g.Signal, At: g.At, State: g.State, Value: g.Value, Context: g.Context})
		}
	}
	storedSignals, err := d.RecordNewSignalPoints(ctx, ps)
	if err != nil {
		return err
	}
	for _, g := range storedSignals {
		m.Signals = append(m.Signals, Signal{Model: g.Model, Entity: g.Entity, Signal: g.Signal, At: g.At})
	}
	r.Transitions, r.Signals = len(stored), len(storedSignals)
	return nil
}

// Clear takes back the run with the tag, or every run when the tag is empty.
func (s *Seeder) Clear(ctx context.Context, tag string) (Result, error) {
	d, err := s.H()
	if err != nil {
		return Result{}, err
	}
	tags := []string{tag}
	if tag == "" {
		if tags, err = s.tags(ctx, d); err != nil {
			return Result{}, err
		}
	}
	r := Result{Tags: tags}
	for _, t := range tags {
		one, err := s.clearTag(ctx, d, t)
		if err != nil {
			return r, err
		}
		r.Alerts += one.Alerts
		r.Transitions += one.Transitions
		r.Signals += one.Signals
		r.Windows += one.Windows
		r.Cards += one.Cards
	}
	return r, nil
}

func (s *Seeder) clearTag(ctx context.Context, d *db.DB, tag string) (Result, error) {
	snap, ok, err := d.Snapshot(ctx, snapshotKind, tag)
	if err != nil || !ok {
		return Result{}, err
	}
	var m Manifest
	if err := json.Unmarshal([]byte(snap.Body), &m); err != nil {
		return Result{}, fmt.Errorf("the manifest of %q is unreadable: %w", tag, err)
	}
	for _, a := range m.Alerts {
		if err := d.DeleteAlert(ctx, a.Model, a.Entity, a.Fired, tag); err != nil {
			return Result{}, err
		}
	}
	ts := make([]db.Transition, len(m.Transitions))
	for i, t := range m.Transitions {
		ts[i] = db.Transition{Model: t.Model, Entity: t.Entity, At: t.At}
	}
	if err := d.DeleteTransitions(ctx, ts); err != nil {
		return Result{}, err
	}
	ps := make([]db.SignalPoint, len(m.Signals))
	for i, g := range m.Signals {
		ps[i] = db.SignalPoint{Model: g.Model, Entity: g.Entity, Signal: g.Signal, At: g.At}
	}
	if err := d.DeleteSignalPoints(ctx, ps); err != nil {
		return Result{}, err
	}
	if err := s.Records.Forget(m.Cards, m.Windows); err != nil {
		return Result{}, err
	}
	tags, err := s.tags(ctx, d)
	if err != nil {
		return Result{}, err
	}
	tags = slices.DeleteFunc(tags, func(t string) bool { return t == tag })
	if err := s.saveTags(ctx, d, tags); err != nil {
		return Result{}, err
	}
	// The manifest's own row goes with the tag the registry no longer lists
	if err := d.KeepSnapshots(ctx, snapshotKind, append(tags, "")); err != nil {
		return Result{}, err
	}
	return Result{Alerts: len(m.Alerts), Transitions: len(ts), Signals: len(ps), Windows: len(m.Windows), Cards: len(m.Cards)}, nil
}

func (s *Seeder) saveManifest(ctx context.Context, d *db.DB, tag string, m Manifest) error {
	b, _ := json.Marshal(m)
	if err := d.SaveSnapshot(ctx, db.Snapshot{Kind: snapshotKind, Model: tag, Body: string(b), ReadAt: time.Now()}); err != nil {
		return err
	}
	tags, err := s.tags(ctx, d)
	if err != nil {
		return err
	}
	if !slices.Contains(tags, tag) {
		tags = append(tags, tag)
	}
	return s.saveTags(ctx, d, tags)
}

func (s *Seeder) tags(ctx context.Context, d *db.DB) ([]string, error) {
	snap, ok, err := d.Snapshot(ctx, snapshotKind, "")
	if err != nil || !ok {
		return nil, err
	}
	var tags []string
	return tags, json.Unmarshal([]byte(snap.Body), &tags)
}

func (s *Seeder) saveTags(ctx context.Context, d *db.DB, tags []string) error {
	if tags == nil {
		tags = []string{}
	}
	b, _ := json.Marshal(tags)
	return d.SaveSnapshot(ctx, db.Snapshot{Kind: snapshotKind, Body: string(b), ReadAt: time.Now()})
}

// writeAlert numbers the incident, then records its events oldest first (the incident's end follows them). Every event
// carries the run's marker in its detail, which is what Clear deletes by.
func (s *Seeder) writeAlert(ctx context.Context, tag string, a Alert, r *Result) error {
	if s.Events == nil {
		return errors.New("no timeline recorder")
	}
	if _, err := s.Events.IncidentNumber(ctx, a.Model, a.Entity, a.Fired); err != nil {
		return err
	}
	for i, e := range a.Events {
		detail := map[string]any{"seed": tag}
		for k, v := range e.Detail {
			detail[k] = v
		}
		key := ""
		if e.Card != "" {
			key = cardKey(tag, e.Team, a.Model, a.Entity, e.Card)
		}
		err := s.Events.Record(ctx, alertevents.Event{Model: a.Model, Entity: a.Entity, Fired: a.Fired,
			Key: fmt.Sprintf("seed|%s|%d|%d", tag, a.Fired.Unix(), i), At: e.At, Kind: alertevents.Kind(e.Kind), Actor: e.Actor,
			Card: key, Team: e.Team, Detail: detail, Commitment: a.Commitment, ModelName: a.ModelName})
		if err != nil {
			return err
		}
		r.Events++
	}
	r.Alerts++
	return nil
}

func cardRecord(key string, c Card) records.Card {
	return records.Card{
		// the message reference is unique to the card, so no lookup by message finds it for another
		Ref:      card.Ref{Kind: card.KindTeams, ID: json.RawMessage(strconv.Quote(key))},
		Resolved: true,
		At:       c.Closed,
		Closed:   &card.Closed{By: c.By, At: c.Closed, Reason: c.Reason, Why: card.Why(c.Why)},
		Payload: &card.Payload{Status: "resolved", Alerts: []card.Alert{{Status: "resolved", Labels: c.Labels,
			StartsAt: c.Fired, EndsAt: c.Closed}}},
	}
}
