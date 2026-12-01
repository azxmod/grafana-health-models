package db

import (
	"context"
	"strconv"
	"strings"
	"time"
)

const (
	// pruneEntities is the entities one DELETE covers; every statement is its own short transaction, so a prune
	// never holds the write lock (or a lease) for long.
	pruneEntities = 50
	// pruneGone is the entities that are gone, deleted together in one transaction.
	pruneGone = 200
)

// Prune deletes the history older than before, keeping each entity's (and signal's) newest row older than that: it
// is the state the retained window starts in. It returns the rows deleted.
func (d *DB) Prune(ctx context.Context, before time.Time) (int64, error) {
	total, err := d.pruneHistory(ctx, before)
	if err == nil {
		// The settled reads are cut at the same time (hm_settled: by the window's end)
		var n int64
		n, err = d.PruneSettled(ctx, before)
		total += n
	}
	if total > 0 {
		d.reclaim(ctx)
	}
	return total, err
}

func (d *DB) pruneHistory(ctx context.Context, before time.Time) (int64, error) {
	cut := before.UTC().UnixMicro()
	var total int64
	for _, t := range []struct {
		table string
		keys  []string
	}{{"hm_history", []string{"model_id", "entity_id"}}, {"hm_signal_history", []string{"model_id", "entity_id", "signal_name"}}} {
		n, err := d.pruneTable(ctx, t.table, t.keys, cut)
		total += n
		if err != nil {
			return total, err
		}
	}
	// What is left starts at the cut: an entity's history is complete from there on, not from before it
	if _, err := d.sql.ExecContext(ctx, d.engine.bind(`UPDATE hm_entities SET first_seen = ? WHERE first_seen < ?`), cut, cut); err != nil {
		return total, err
	}
	// An entity not seen since the cut is gone: its rows go too, a batch at a time
	for {
		n, more, err := d.pruneGone(ctx, cut)
		total += n
		if err != nil || !more {
			return total, err
		}
	}
}

// pruneGone deletes the history of one batch of the entities not seen since the cut, and the entities. more is
// whether the batch was full.
func (d *DB) pruneGone(ctx context.Context, cut int64) (deleted int64, more bool, err error) {
	// The batch is read inside the transaction, with its rows locked: an entity seen again meanwhile is not in it.
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, d.engine.bind(`SELECT model_id, entity_id FROM hm_entities WHERE last_seen < ? LIMIT `+strconv.Itoa(pruneGone)+d.engine.Locking()), cut)
	if err != nil {
		return 0, false, err
	}
	var args []any
	for rows.Next() {
		var m, e string
		if err := rows.Scan(&m, &e); err != nil {
			rows.Close()
			return 0, false, err
		}
		args = append(args, m, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, false, err
	}
	if len(args) == 0 {
		return 0, false, nil
	}
	in := " WHERE (model_id, entity_id) IN (" + strings.TrimSuffix(strings.Repeat("(?, ?), ", len(args)/2), ", ") + ")"
	for _, t := range []string{"hm_history", "hm_signal_history", "hm_entities"} {
		res, err := tx.ExecContext(ctx, d.engine.bind("DELETE FROM "+t+in), args...)
		if err != nil {
			return 0, false, err
		}
		if t != "hm_entities" {
			n, _ := res.RowsAffected()
			deleted += n
		}
	}
	return deleted, len(args)/2 == pruneGone, tx.Commit()
}

// pruneTable deletes the rows older than the cut except each key's newest of them, model by model and a few
// entities at a time: one DELETE over the table's primary key per chunk.
func (d *DB) pruneTable(ctx context.Context, table string, keys []string, cut int64) (int64, error) {
	models, err := d.strings(ctx, "SELECT DISTINCT model_id FROM "+table+" WHERE occurred_at < ?", cut)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, m := range models {
		ents, err := d.strings(ctx, "SELECT DISTINCT entity_id FROM "+table+" WHERE model_id = ? AND occurred_at < ?", m, cut)
		if err != nil {
			return total, err
		}
		for len(ents) > 0 {
			n := min(len(ents), pruneEntities)
			q, args := d.pruneStatement(table, keys, m, ents[:n], cut)
			res, err := d.sql.ExecContext(ctx, q, args...)
			if err != nil {
				return total, err
			}
			c, _ := res.RowsAffected()
			total += c
			ents = ents[n:]
		}
	}
	return total, nil
}

// pruneStatement is the DELETE of one chunk: the rows of the entities older than the cut and older than their key's
// newest row older than the cut. MySQL refuses a subquery on the table being deleted from (error 1093), so it joins
// the newest rows as a derived table.
func (d *DB) pruneStatement(table string, keys []string, model string, ents []string, cut int64) (string, []any) {
	marks := strings.TrimSuffix(strings.Repeat("?, ", len(ents)), ", ")
	entArgs := make([]any, len(ents))
	for i, e := range ents {
		entArgs[i] = e
	}
	if d.engine == MySQL {
		on := make([]string, len(keys))
		for i, k := range keys {
			on[i] = "t." + k + " = k." + k
		}
		q := "DELETE t FROM " + table + " t JOIN (SELECT " + strings.Join(keys, ", ") + ", MAX(occurred_at) keep FROM " + table +
			" WHERE model_id = ? AND entity_id IN (" + marks + ") AND occurred_at < ? GROUP BY " + strings.Join(keys, ", ") +
			") k ON " + strings.Join(on, " AND ") + " WHERE t.model_id = ? AND t.entity_id IN (" + marks + ") AND t.occurred_at < k.keep"
		args := append(append([]any{model}, entArgs...), cut, model)
		return q, append(args, entArgs...)
	}
	same := make([]string, len(keys))
	for i, k := range keys {
		same[i] = "x." + k + " = " + table + "." + k
	}
	q := "DELETE FROM " + table + " WHERE model_id = ? AND entity_id IN (" + marks + ") AND occurred_at < ? AND occurred_at < " +
		"(SELECT MAX(x.occurred_at) FROM " + table + " x WHERE " + strings.Join(same, " AND ") + " AND x.occurred_at < ?)"
	args := append(append([]any{model}, entArgs...), cut, cut)
	return d.engine.bind(q), args
}

// strings runs a query of one text column.
func (d *DB) strings(ctx context.Context, q string, args ...any) ([]string, error) {
	rows, err := d.sql.QueryContext(ctx, d.engine.bind(q), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
