package db

import (
	"context"
	"database/sql"
	"time"
)

// Flapper is an entity that changed state often: its transitions after a time (Diagnostics).
type Flapper struct {
	Model, Entity string
	Changes       int
	// First and Last are the times of its first and last change after since
	First, Last time.Time
}

// Flapping are the entities with at least min transitions after since, most changes first. The window is read through
// the index on occurred_at (migration 0005), not by scanning every model's rows.
func (d *DB) Flapping(ctx context.Context, since time.Time, min int) ([]Flapper, error) {
	rows, err := d.sql.QueryContext(ctx, d.engine.bind(
		`SELECT model_id, entity_id, COUNT(*), MIN(occurred_at), MAX(occurred_at) FROM hm_history`+d.engine.viaTimeIndex()+` WHERE occurred_at > ?
		 GROUP BY model_id, entity_id HAVING COUNT(*) >= ? ORDER BY COUNT(*) DESC, model_id, entity_id`),
		since.UTC().UnixMicro(), min)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Flapper
	for rows.Next() {
		var f Flapper
		var first, last int64
		if err := rows.Scan(&f.Model, &f.Entity, &f.Changes, &first, &last); err != nil {
			return nil, err
		}
		f.First, f.Last = time.UnixMicro(first).UTC(), time.UnixMicro(last).UTC()
		out = append(out, f)
	}
	return out, rows.Err()
}

// OldestHistory is the time of the oldest transition; ok is false for an empty history.
func (d *DB) OldestHistory(ctx context.Context) (time.Time, bool, error) {
	var us sql.NullInt64
	if err := d.sql.QueryRowContext(ctx, `SELECT MIN(occurred_at) FROM hm_history`).Scan(&us); err != nil || !us.Valid {
		return time.Time{}, false, err
	}
	return time.UnixMicro(us.Int64).UTC(), true, nil
}
