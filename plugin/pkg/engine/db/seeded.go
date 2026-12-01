package db

import (
	"context"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
)

// What the development seed (pkg/features/devseed) needs beyond the plugin's own reads and writes: inserts that say
// which rows were new, and deletes by exact key, so it takes back only what it wrote. Nothing in the running plugin
// deletes by key: retention prunes by time.

// DeleteAlert removes the events of the alert that carry the seed marker of the run (the detail has "seed":"<run>") and,
// when no event is left, its incident (the model by its key, the entity without case, the fired time as AlertEvents
// reads it). Events a person's or the notifier's work wrote are not touched.
func (d *DB) DeleteAlert(ctx context.Context, model, entity string, fired time.Time, run string) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	f := openedMicros(fired)
	lo, hi := f-firedTolerance.Microseconds(), f+firedTolerance.Microseconds()
	mk, ek := ids.ModelKey(model), strings.ToLower(entity)
	if _, err := tx.ExecContext(ctx, d.engine.bind(`DELETE FROM hm_alert_events WHERE model_id = ? AND entity_key = ? AND opened_at BETWEEN ? AND ? AND detail LIKE ?`),
		mk, ek, lo, hi, `%"seed":"`+run+`"%`); err != nil {
		return err
	}
	var left int
	if err := tx.QueryRowContext(ctx, d.engine.bind(`SELECT COUNT(*) FROM hm_alert_events WHERE model_id = ? AND entity_key = ? AND opened_at BETWEEN ? AND ?`),
		mk, ek, lo, hi).Scan(&left); err != nil {
		return err
	}
	if left == 0 {
		if _, err := tx.ExecContext(ctx, d.engine.bind(`DELETE FROM hm_incidents WHERE model_id = ? AND entity_key = ? AND opened_at = ?`),
			mk, ek, incidentMicros(fired)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RecordNewTransitions is RecordTransitions that returns the transitions it stored: one already there (same model, entity
// and instant) stays as it is and is not returned.
func (d *DB) RecordNewTransitions(ctx context.Context, ts []Transition) ([]Transition, error) {
	for _, t := range ts {
		if err := checkIDs(t.Model, t.Entity, t.At); err != nil {
			return nil, err
		}
		if !validState(t.New) || (t.Previous != "" && !validState(t.Previous)) {
			return nil, errState(t.Previous, t.New)
		}
	}
	stored, err := d.insertNew(ctx, d.engine.insertIgnore("hm_history", "model_id", "entity_id", "occurred_at", "previous_state", "new_state", "reason"),
		len(ts), func(i int) []any {
			t := ts[i]
			return []any{t.Model, t.Entity, t.At.UTC().UnixMicro(), t.Previous, t.New, clip(t.Reason)}
		})
	var out []Transition
	for i, ok := range stored {
		if ok {
			out = append(out, ts[i])
		}
	}
	return out, err
}

// RecordNewSignalPoints is RecordSignalPoints that returns the points it stored.
func (d *DB) RecordNewSignalPoints(ctx context.Context, ps []SignalPoint) ([]SignalPoint, error) {
	for _, p := range ps {
		if err := checkIDs(p.Model, p.Entity, p.At); err != nil {
			return nil, err
		}
		if p.Signal == "" || !validState(p.State) {
			return nil, errState("", p.State)
		}
	}
	stored, err := d.insertNew(ctx, d.engine.insertIgnore("hm_signal_history", "model_id", "entity_id", "signal_name", "occurred_at", "health_state", "value", "additional_context"),
		len(ps), func(i int) []any {
			p := ps[i]
			var v any
			if p.Value != nil {
				v = *p.Value
			}
			return []any{p.Model, p.Entity, p.Signal, p.At.UTC().UnixMicro(), p.State, v, clip(p.Context)}
		})
	var out []SignalPoint
	for i, ok := range stored {
		if ok {
			out = append(out, ps[i])
		}
	}
	return out, err
}

func errState(previous, state string) error {
	return dbError("db: unknown state " + previous + " or " + state)
}

// insertNew runs the insert for each row in one transaction and says which rows were stored.
func (d *DB) insertNew(ctx context.Context, query string, n int, args func(i int) []any) ([]bool, error) {
	if n == 0 {
		return nil, nil
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.PrepareContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer stmt.Close()
	stored := make([]bool, n)
	for i := range n {
		res, err := stmt.ExecContext(ctx, args(i)...)
		if err != nil {
			return nil, err
		}
		if c, _ := res.RowsAffected(); c > 0 {
			stored[i] = true
		}
	}
	return stored, tx.Commit()
}

// DeleteTransitions removes the transitions with these keys (model, entity, instant) in one transaction.
func (d *DB) DeleteTransitions(ctx context.Context, ts []Transition) error {
	return d.insertAll(ctx, d.engine.bind(`DELETE FROM hm_history WHERE model_id = ? AND entity_id = ? AND occurred_at = ?`), len(ts),
		func(i int) []any { return []any{ts[i].Model, ts[i].Entity, ts[i].At.UTC().UnixMicro()} })
}

// DeleteSignalPoints removes the signal points with these keys (model, entity, signal, instant) in one transaction.
func (d *DB) DeleteSignalPoints(ctx context.Context, ps []SignalPoint) error {
	return d.insertAll(ctx, d.engine.bind(`DELETE FROM hm_signal_history WHERE model_id = ? AND entity_id = ? AND signal_name = ? AND occurred_at = ?`), len(ps),
		func(i int) []any { return []any{ps[i].Model, ps[i].Entity, ps[i].Signal, ps[i].At.UTC().UnixMicro()} })
}
