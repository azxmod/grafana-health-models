package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"
)

// SignalPoint is one row of hm_signal_history, Azure's getSignalHistory entry: the signal's state changed to State
// at At, with the value it had then.
type SignalPoint struct {
	Model, Entity, Signal string
	At                    time.Time
	State                 string
	Value                 *float64
	Context               string
}

// RecordSignalPoints stores the signal state changes in one transaction; the same (model, entity, signal, instant)
// again stores nothing.
func (d *DB) RecordSignalPoints(ctx context.Context, ps []SignalPoint) error {
	for _, p := range ps {
		if err := checkIDs(p.Model, p.Entity, p.At); err != nil {
			return err
		}
		if p.Signal == "" || utf8.RuneCountInString(p.Signal) > MaxSignalLen || !validState(p.State) {
			return fmt.Errorf("db: signal %q or state %q refused (signal names up to %d characters)", p.Signal, p.State, MaxSignalLen)
		}
	}
	return d.insertAll(ctx, d.engine.insertIgnore("hm_signal_history", "model_id", "entity_id", "signal_name", "occurred_at", "health_state", "value", "additional_context"),
		len(ps), func(i int) []any {
			p := ps[i]
			var v any
			if p.Value != nil {
				v = *p.Value
			}
			return []any{p.Model, p.Entity, p.Signal, p.At.UTC().UnixMicro(), p.State, v, clip(p.Context)}
		})
}

const signalColumns = "model_id, entity_id, signal_name, occurred_at, health_state, value, additional_context"

// SignalPoints are the signal's state changes with from < at <= to, oldest first.
func (d *DB) SignalPoints(ctx context.Context, model, entity, signal string, from, to time.Time) ([]SignalPoint, error) {
	rows, err := d.sql.QueryContext(ctx, d.engine.bind(
		`SELECT `+signalColumns+` FROM hm_signal_history
		 WHERE model_id = ? AND entity_id = ? AND signal_name = ? AND occurred_at > ? AND occurred_at <= ? ORDER BY occurred_at`),
		model, entity, signal, from.UTC().UnixMicro(), to.UTC().UnixMicro())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SignalPoint
	for rows.Next() {
		p, err := scanSignal(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// LastSignalPoint is the signal's last state change at or before t.
func (d *DB) LastSignalPoint(ctx context.Context, model, entity, signal string, t time.Time) (SignalPoint, bool, error) {
	row := d.sql.QueryRowContext(ctx, d.engine.bind(
		`SELECT `+signalColumns+` FROM hm_signal_history
		 WHERE model_id = ? AND entity_id = ? AND signal_name = ? AND occurred_at <= ? ORDER BY occurred_at DESC LIMIT 1`),
		model, entity, signal, t.UTC().UnixMicro())
	p, err := scanSignal(row)
	if errors.Is(err, sql.ErrNoRows) {
		return SignalPoint{}, false, nil
	}
	return p, err == nil, err
}

// LastSignalStates is every signal's last state change of the model, by entity and then signal.
func (d *DB) LastSignalStates(ctx context.Context, model string) (map[string]map[string]SignalPoint, error) {
	rows, err := d.sql.QueryContext(ctx, d.engine.bind(
		`SELECT h.model_id, h.entity_id, h.signal_name, h.occurred_at, h.health_state, h.value, h.additional_context FROM hm_signal_history h
		 JOIN (SELECT entity_id, signal_name, MAX(occurred_at) AS m FROM hm_signal_history WHERE model_id = ? GROUP BY entity_id, signal_name) x
		   ON h.entity_id = x.entity_id AND h.signal_name = x.signal_name AND h.occurred_at = x.m
		 WHERE h.model_id = ?`), model, model)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]SignalPoint{}
	for rows.Next() {
		p, err := scanSignal(rows)
		if err != nil {
			return nil, err
		}
		if out[p.Entity] == nil {
			out[p.Entity] = map[string]SignalPoint{}
		}
		out[p.Entity][p.Signal] = p
	}
	return out, rows.Err()
}

func scanSignal(r interface{ Scan(...any) error }) (SignalPoint, error) {
	var p SignalPoint
	var us int64
	var v sql.NullFloat64
	if err := r.Scan(&p.Model, &p.Entity, &p.Signal, &us, &p.State, &v, &p.Context); err != nil {
		return SignalPoint{}, err
	}
	p.At = time.UnixMicro(us).UTC()
	if v.Valid {
		f := v.Float64
		p.Value = &f
	}
	return p, nil
}
