package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"
)

// States a transition can carry.
const (
	Healthy   = "Healthy"
	Degraded  = "Degraded"
	Unhealthy = "Unhealthy"
	Unknown   = "Unknown"
)

// The longest IDs, in characters (the MySQL columns' sizes, held on every engine).
const (
	MaxModelIDLen  = 400
	MaxEntityIDLen = 200
	MaxSignalLen   = 100
	maxTextLen     = 4000
)

// Transition is one row of hm_history, Azure's getHistory entry: the entity's state changed at At.
type Transition struct {
	Model, Entity string
	At            time.Time // returned in UTC, microsecond precision
	Previous, New string
	Reason        string
}

func validState(s string) bool {
	switch s {
	case Healthy, Degraded, Unhealthy, Unknown:
		return true
	}
	return false
}

func checkIDs(model, entity string, at time.Time) error {
	if model == "" || entity == "" || at.IsZero() {
		return errors.New("db: a history row needs a model, an entity and a time")
	}
	if utf8.RuneCountInString(model) > MaxModelIDLen || utf8.RuneCountInString(entity) > MaxEntityIDLen {
		return fmt.Errorf("db: model ID up to %d and entity ID up to %d characters", MaxModelIDLen, MaxEntityIDLen)
	}
	return nil
}

func clip(s string) string {
	if utf8.RuneCountInString(s) <= maxTextLen {
		return s
	}
	return string([]rune(s)[:maxTextLen])
}

// RecordTransitions stores the transitions in one transaction: all or none. A transition already stored (same model,
// entity and instant) is left as it is.
func (d *DB) RecordTransitions(ctx context.Context, ts []Transition) error {
	for _, t := range ts {
		if err := checkIDs(t.Model, t.Entity, t.At); err != nil {
			return err
		}
		if !validState(t.New) || (t.Previous != "" && !validState(t.Previous)) {
			return fmt.Errorf("db: unknown state %q or %q", t.Previous, t.New)
		}
	}
	return d.insertAll(ctx, d.engine.insertIgnore("hm_history", "model_id", "entity_id", "occurred_at", "previous_state", "new_state", "reason"),
		len(ts), func(i int) []any {
			t := ts[i]
			return []any{t.Model, t.Entity, t.At.UTC().UnixMicro(), t.Previous, t.New, clip(t.Reason)}
		})
}

func (d *DB) insertAll(ctx context.Context, query string, n int, args func(i int) []any) error {
	if n == 0 {
		return nil
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.PrepareContext(ctx, query)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for i := range n {
		if _, err := stmt.ExecContext(ctx, args(i)...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Transitions are the entity's transitions with from < at <= to, oldest first.
func (d *DB) Transitions(ctx context.Context, model, entity string, from, to time.Time) ([]Transition, error) {
	rows, err := d.sql.QueryContext(ctx, d.engine.bind(
		`SELECT model_id, entity_id, occurred_at, previous_state, new_state, reason FROM hm_history
		 WHERE model_id = ? AND entity_id = ? AND occurred_at > ? AND occurred_at <= ? ORDER BY occurred_at`),
		model, entity, from.UTC().UnixMicro(), to.UTC().UnixMicro())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Transition
	for rows.Next() {
		t, err := scanTransition(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// LastTransition is the entity's last transition at or before t: its state at t. ok is false when there is none.
func (d *DB) LastTransition(ctx context.Context, model, entity string, t time.Time) (Transition, bool, error) {
	row := d.sql.QueryRowContext(ctx, d.engine.bind(
		`SELECT model_id, entity_id, occurred_at, previous_state, new_state, reason FROM hm_history
		 WHERE model_id = ? AND entity_id = ? AND occurred_at <= ? ORDER BY occurred_at DESC LIMIT 1`),
		model, entity, t.UTC().UnixMicro())
	tr, err := scanTransition(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Transition{}, false, nil
	}
	return tr, err == nil, err
}

// LastStates is every entity's last transition of the model: its state now, as far as the record knows.
func (d *DB) LastStates(ctx context.Context, model string) (map[string]Transition, error) {
	rows, err := d.sql.QueryContext(ctx, d.engine.bind(
		`SELECT h.model_id, h.entity_id, h.occurred_at, h.previous_state, h.new_state, h.reason FROM hm_history h
		 JOIN (SELECT entity_id, MAX(occurred_at) AS m FROM hm_history WHERE model_id = ? GROUP BY entity_id) x
		   ON h.entity_id = x.entity_id AND h.occurred_at = x.m
		 WHERE h.model_id = ?`), model, model)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Transition{}
	for rows.Next() {
		t, err := scanTransition(rows)
		if err != nil {
			return nil, err
		}
		out[t.Entity] = t
	}
	return out, rows.Err()
}

func scanTransition(r interface{ Scan(...any) error }) (Transition, error) {
	var t Transition
	var us int64
	if err := r.Scan(&t.Model, &t.Entity, &us, &t.Previous, &t.New, &t.Reason); err != nil {
		return Transition{}, err
	}
	t.At = time.UnixMicro(us).UTC()
	return t, nil
}
