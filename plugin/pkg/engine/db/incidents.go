package db

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
)

// IncidentGap is how long between one alert of an entity ending and the next one starting still makes one incident (the
// same gap the alert lists merge by): Azure and Grafana raise the next severity a moment after closing the last.
const IncidentGap = 2 * time.Minute

// Incident is the key of an incident (the model, the entity and the time its card opened), its running number and, when
// it is over, when it ended. Model is the ID as first written, Entity is lower case.
type Incident struct {
	Number        int64
	Model, Entity string
	Fired         time.Time
	// Ended is when the incident recovered, was resolved or was closed; zero while it is open
	Ended time.Time
}

// incidentMicros is the time an incident is keyed by: whole seconds, as the alert's fired label is (RFC 3339), so the
// webhook's key and the key of an alert read from its source are one.
func incidentMicros(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix() * 1_000_000
}

// IncidentNumber is the incident's number, made when the key is first asked for (hm_incidents); the same key always
// answers the same number, so a notification that is posted again after a stop gets the one it had. The entity is
// compared without case, the model by its key. A key that starts within IncidentGap of the end of the entity's incident
// (or of the start of one that has no end) is that incident, so the lists and the webhook number an escalation alike.
func (d *DB) IncidentNumber(ctx context.Context, model, entity string, fired time.Time) (int64, error) {
	entity = strings.ToLower(entity)
	if fired.IsZero() || utf8.RuneCountInString(model) > MaxModelIDLen || utf8.RuneCountInString(entity) > MaxEntityIDLen {
		return 0, errors.New("db: an incident needs the time it opened, and IDs up to the limit")
	}
	f := incidentMicros(fired)
	mk := ids.ModelKey(model)
	// Asked again (another team's card, a post made again after a stop): the number is there already, and no insert burns one
	if n, err := d.incidentNumber(ctx, mk, entity, f); err == nil {
		return n, nil
	}
	if start, ok, err := d.IncidentStartNear(ctx, model, entity, fired, IncidentGap); err == nil && ok {
		if n, err := d.incidentNumber(ctx, mk, entity, incidentMicros(start)); err == nil {
			return n, nil
		}
	}
	// (two writers asking at once: the insert that finds the row there stores nothing, and both read the one number)
	if _, err := d.sql.ExecContext(ctx, d.engine.insertIgnore("hm_incidents", "model_id", "model_ref", "entity_key", "opened_at"), mk, model, entity, f); err != nil {
		return 0, err
	}
	return d.incidentNumber(ctx, mk, entity, f)
}

func (d *DB) incidentNumber(ctx context.Context, modelKey, entity string, opened int64) (int64, error) {
	var n int64
	err := d.sql.QueryRowContext(ctx, d.engine.bind(`SELECT number FROM hm_incidents WHERE model_id = ? AND entity_key = ? AND opened_at = ?`), modelKey, entity, opened).Scan(&n)
	return n, err
}

// IncidentNumberOf is the number of the incident, 0 when it has none (an alert the plugin never posted).
func (d *DB) IncidentNumberOf(ctx context.Context, model, entity string, fired time.Time) (int64, error) {
	n, err := d.incidentNumber(ctx, ids.ModelKey(model), strings.ToLower(entity), incidentMicros(fired))
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return n, err
}

// IncidentsFiredIn are the model's numbered incidents that opened in [from, to].
func (d *DB) IncidentsFiredIn(ctx context.Context, model string, from, to time.Time) ([]Incident, error) {
	rows, err := d.sql.QueryContext(ctx, d.engine.bind(`SELECT number, entity_key, opened_at, ended_at FROM hm_incidents WHERE model_id = ? AND opened_at BETWEEN ? AND ?`),
		ids.ModelKey(model), incidentMicros(from), incidentMicros(to))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Incident
	for rows.Next() {
		in := Incident{Model: model}
		var f, e int64
		if err := rows.Scan(&in.Number, &in.Entity, &f, &e); err != nil {
			return nil, err
		}
		in.Fired, in.Ended = time.UnixMicro(f).UTC(), endedTime(e)
		out = append(out, in)
	}
	return out, rows.Err()
}

// OpenIncidents are the model's incidents that have no end and opened within the last month (incidentSpan), so the
// alerts firing now, from the stored incidents: the same on every replica and after a restart.
func (d *DB) OpenIncidents(ctx context.Context, model string, now time.Time) ([]Incident, error) {
	rows, err := d.sql.QueryContext(ctx, d.engine.bind(`SELECT number, entity_key, opened_at FROM hm_incidents WHERE model_id = ? AND ended_at = 0 AND opened_at >= ?`),
		ids.ModelKey(model), incidentMicros(now.Add(-incidentSpan)))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Incident
	for rows.Next() {
		in := Incident{Model: model}
		var f int64
		if err := rows.Scan(&in.Number, &in.Entity, &f); err != nil {
			return nil, err
		}
		in.Fired = time.UnixMicro(f).UTC()
		out = append(out, in)
	}
	return out, rows.Err()
}

func endedTime(micros int64) time.Time {
	if micros == 0 {
		return time.Time{}
	}
	return time.UnixMicro(micros).UTC()
}

// IncidentByNumber is the incident with the number; ok is false when there is none.
func (d *DB) IncidentByNumber(ctx context.Context, number int64) (in Incident, ok bool, err error) {
	var f, e int64
	err = d.sql.QueryRowContext(ctx, d.engine.bind(`SELECT number, model_ref, entity_key, opened_at, ended_at FROM hm_incidents WHERE number = ?`), number).Scan(&in.Number, &in.Model, &in.Entity, &f, &e)
	if errors.Is(err, sql.ErrNoRows) {
		return Incident{}, false, nil
	}
	in.Fired, in.Ended = time.UnixMicro(f).UTC(), endedTime(e)
	return in, err == nil, err
}

// PruneIncidents forgets the incidents that opened before the time (the numbers already handed out are not made again).
func (d *DB) PruneIncidents(ctx context.Context, before time.Time) (int64, error) {
	return d.deleteChunked(ctx, "hm_incidents", []string{"number"}, "opened_at < ?", incidentMicros(before))
}

// IncidentChange is what an event does to its incident's end.
type IncidentChange int

const (
	// NoChange leaves the end as it is
	NoChange IncidentChange = iota
	// EndsIncident sets the end to the event's time (the alert recovered, was resolved or was closed)
	EndsIncident
	// ReopensIncident clears an end that is not later than the event (the alert fired or changed again)
	ReopensIncident
)

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// EndIncident records when the incident ended. An end only moves forward, so an event that arrives late or twice leaves
// what a later one said. An incident the plugin never numbered has no row: nothing changes.
func (d *DB) EndIncident(ctx context.Context, model, entity string, fired, ended time.Time) error {
	return d.endIncident(ctx, d.sql, model, entity, fired, ended)
}

// ReopenIncident clears the incident's end when it is not later than at: the alert fired again after it. An end that a
// later event set stays.
func (d *DB) ReopenIncident(ctx context.Context, model, entity string, fired, at time.Time) error {
	return d.reopenIncident(ctx, d.sql, model, entity, fired, at)
}

func (d *DB) endIncident(ctx context.Context, x execer, model, entity string, fired, ended time.Time) error {
	e := ended.UTC().UnixMicro()
	_, err := x.ExecContext(ctx, d.engine.bind(`UPDATE hm_incidents SET ended_at = ? WHERE model_id = ? AND entity_key = ? AND opened_at = ? AND ended_at < ?`),
		e, ids.ModelKey(model), strings.ToLower(entity), incidentMicros(fired), e)
	return err
}

func (d *DB) reopenIncident(ctx context.Context, x execer, model, entity string, fired, at time.Time) error {
	_, err := x.ExecContext(ctx, d.engine.bind(`UPDATE hm_incidents SET ended_at = 0 WHERE model_id = ? AND entity_key = ? AND opened_at = ? AND ended_at <> 0 AND ended_at <= ?`),
		ids.ModelKey(model), strings.ToLower(entity), incidentMicros(fired), at.UTC().UnixMicro())
	return err
}

// incidentSpan is how long before an alert an incident may have opened and still be joined by the alert that follows its
// end: the lookup stays a range of the model's index, and an incident of more than a month is not extended by a new alert.
const incidentSpan = 30 * 24 * time.Hour

// IncidentStartNear is the start of the model's incident of the entity that fired is part of: the earliest that began
// within gap before fired and has no end, or ended no more than gap before fired. For an alert that follows another of
// the entity closely: the next severity of one incident. ok is false when there is none.
func (d *DB) IncidentStartNear(ctx context.Context, model, entity string, fired time.Time, gap time.Duration) (start time.Time, ok bool, err error) {
	f, lo := incidentMicros(fired), incidentMicros(fired.Add(-gap))
	var s sql.NullInt64
	err = d.sql.QueryRowContext(ctx, d.engine.bind(`SELECT MIN(opened_at) FROM hm_incidents WHERE model_id = ? AND entity_key = ? AND opened_at <= ?
		AND opened_at >= ? AND ((ended_at = 0 AND opened_at >= ?) OR (ended_at > 0 AND ended_at >= ?))`),
		ids.ModelKey(model), strings.ToLower(entity), f, incidentMicros(fired.Add(-incidentSpan)), lo, fired.Add(-gap).UTC().UnixMicro()).Scan(&s)
	if err != nil || !s.Valid {
		return time.Time{}, false, err
	}
	return time.UnixMicro(s.Int64).UTC(), true, nil
}
