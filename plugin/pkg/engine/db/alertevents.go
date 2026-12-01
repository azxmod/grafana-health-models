package db

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
)

// AlertEvent is one row of hm_alert_events: something that happened to an alert (an alert is its model, entity and the
// time it fired). Key is the event's natural key: an event written again with the same key stays one row. Kind, Actor,
// Card (the card's key), Team and Detail (JSON) are what the timeline shows; the database reads none of them.
type AlertEvent struct {
	Model, Entity string
	// Fired is when the alert fired (microseconds); zero when unknown
	Fired time.Time
	Key   string
	At    time.Time
	Kind  string
	Actor string
	// Card is the card's key and Team the Grafana team's ID, where the event belongs to one
	Card, Team string
	Detail     string
	// ImageID is the image of the alert's tree at the event (hm_images); "" none
	ImageID string
	// Incident is what the event does to the incident's end (hm_incidents), done in the transaction that stores the
	// event, and only when the event is new
	Incident IncidentChange
}

// firedTolerance is how far apart two readings of an alert's fired time may be and still be the same alert (the
// datasource and the cards round it differently).
const firedTolerance = 2 * time.Second

func keyHash(key string) string {
	h := sha256.Sum256([]byte(key))
	return hex.EncodeToString(h[:16])
}

// firedKind is the kind of the event that opens an alert's timeline (alertevents.Fired).
const firedKind = "fired"

// openedMicros is the time an alert is keyed by (opened_at): microseconds, 0 when unknown.
func openedMicros(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMicro()
}

// AddAlertEvent stores the event; one with the same alert and key is stored once, the first stays. The exception is the
// Fired event written for an alert nobody was told about (no image): the event of the card that is posted later
// replaces its detail, actor, card and image.
func (d *DB) AddAlertEvent(ctx context.Context, e AlertEvent) error {
	if e.Kind == "" || e.Key == "" || e.At.IsZero() || utf8.RuneCountInString(e.Model) > MaxModelIDLen || utf8.RuneCountInString(e.Entity) > MaxEntityIDLen {
		return errors.New("db: an alert event needs a kind, a key and a time, and IDs up to the limit")
	}
	team := e.Team
	if utf8.RuneCountInString(team) > MaxEntityIDLen {
		team = string([]rune(team)[:MaxEntityIDLen])
	}
	actor := e.Actor
	if utf8.RuneCountInString(actor) > MaxModelIDLen {
		actor = string([]rune(actor)[:MaxModelIDLen])
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, d.engine.insertIgnore("hm_alert_events", "model_id", "entity_key", "opened_at", "event_key", "entity_id", "occurred_at", "kind", "actor", "card_key", "team", "image_id", "detail"),
		ids.ModelKey(e.Model), strings.ToLower(e.Entity), openedMicros(e.Fired), keyHash(e.Key), e.Entity, e.At.UTC().UnixMicro(), e.Kind, actor, e.Card, team, e.ImageID, e.Detail)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 && e.Kind == firedKind && e.ImageID != "" {
		if _, err := tx.ExecContext(ctx, d.engine.bind(`UPDATE hm_alert_events SET image_id = ?, detail = ?, actor = ?, card_key = ?, team = ?
			WHERE model_id = ? AND entity_key = ? AND opened_at = ? AND event_key = ? AND image_id = ''`),
			e.ImageID, e.Detail, actor, e.Card, team, ids.ModelKey(e.Model), strings.ToLower(e.Entity), openedMicros(e.Fired), keyHash(e.Key)); err != nil {
			return err
		}
	}
	if n, _ := res.RowsAffected(); n > 0 && e.Incident != NoChange && !e.Fired.IsZero() {
		switch e.Incident {
		case EndsIncident:
			err = d.endIncident(ctx, tx, e.Model, e.Entity, e.Fired, e.At)
		case ReopensIncident:
			err = d.reopenIncident(ctx, tx, e.Model, e.Entity, e.Fired, e.At)
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// AlertEvents are the events of the alert (the model by its key, the entity's name compared without case, the fired time within a moment of
// the given one), oldest first.
func (d *DB) AlertEvents(ctx context.Context, model, entity string, fired time.Time) ([]AlertEvent, error) {
	f := openedMicros(fired)
	rows, err := d.sql.QueryContext(ctx, d.engine.bind(`SELECT entity_id, opened_at, occurred_at, kind, actor, card_key, team, detail, event_key, image_id
		FROM hm_alert_events WHERE model_id = ? AND entity_key = ? AND opened_at BETWEEN ? AND ? ORDER BY occurred_at, event_key`),
		ids.ModelKey(model), strings.ToLower(entity), f-firedTolerance.Microseconds(), f+firedTolerance.Microseconds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AlertEvent
	for rows.Next() {
		e := AlertEvent{Model: model}
		var fm, at int64
		if err := rows.Scan(&e.Entity, &fm, &at, &e.Kind, &e.Actor, &e.Card, &e.Team, &e.Detail, &e.Key, &e.ImageID); err != nil {
			return nil, err
		}
		if fm != 0 {
			e.Fired = time.UnixMicro(fm).UTC()
		}
		e.At = time.UnixMicro(at).UTC()
		out = append(out, e)
	}
	return out, rows.Err()
}

// AlertEventsFiredIn are the events of the model's alerts that fired in [from, to], oldest first: the incidents the
// History view lists are made of them.
func (d *DB) AlertEventsFiredIn(ctx context.Context, model string, from, to time.Time) ([]AlertEvent, error) {
	rows, err := d.sql.QueryContext(ctx, d.engine.bind(`SELECT entity_id, opened_at, occurred_at, kind, actor, card_key, team, detail, event_key, image_id
		FROM hm_alert_events WHERE model_id = ? AND opened_at > 0 AND opened_at BETWEEN ? AND ? ORDER BY occurred_at, event_key`),
		ids.ModelKey(model), openedMicros(from), openedMicros(to))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AlertEvent
	for rows.Next() {
		e := AlertEvent{Model: model}
		var fm, at int64
		if err := rows.Scan(&e.Entity, &fm, &at, &e.Kind, &e.Actor, &e.Card, &e.Team, &e.Detail, &e.Key, &e.ImageID); err != nil {
			return nil, err
		}
		e.Fired, e.At = time.UnixMicro(fm).UTC(), time.UnixMicro(at).UTC()
		out = append(out, e)
	}
	return out, rows.Err()
}

// AlertIncidentAt is the fired time under which the events of the entity's incident that covers the instant at are
// stored: an alert raised again within an incident (Degraded to Unhealthy: another severity, another fired time) belongs
// to the incident that was open then. The incident that started last before at and went on until it is the one (within
// the tolerance); ok is false when none is.
func (d *DB) AlertIncidentAt(ctx context.Context, model, entity string, at time.Time) (fired time.Time, ok bool, err error) {
	var f int64
	err = d.sql.QueryRowContext(ctx, d.engine.bind(`SELECT opened_at FROM hm_alert_events WHERE model_id = ? AND entity_key = ? AND opened_at > 0 AND opened_at <= ?
		GROUP BY opened_at HAVING MAX(occurred_at) >= ? ORDER BY opened_at DESC LIMIT 1`),
		ids.ModelKey(model), strings.ToLower(entity), openedMicros(at)+firedTolerance.Microseconds(), at.UnixMicro()-firedTolerance.Microseconds()).Scan(&f)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	if f == 0 {
		return time.Time{}, true, nil
	}
	return time.UnixMicro(f).UTC(), true, nil
}

// AlertEventsFrom is the time of the oldest event stored: the timelines are complete from there on; zero when there
// is none.
func (d *DB) AlertEventsFrom(ctx context.Context) (time.Time, error) {
	var at sql.NullInt64
	if err := d.sql.QueryRowContext(ctx, `SELECT MIN(occurred_at) FROM hm_alert_events`).Scan(&at); err != nil || !at.Valid {
		return time.Time{}, err
	}
	return time.UnixMicro(at.Int64).UTC(), nil
}

// PruneAlertEvents deletes the events that happened before the time; it returns how many.
func (d *DB) PruneAlertEvents(ctx context.Context, before time.Time) (int64, error) {
	return d.deleteChunked(ctx, "hm_alert_events", []string{"model_id", "entity_key", "opened_at", "event_key"}, "occurred_at < ?", before.UTC().UnixMicro())
}
