package state

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/kinds"
)

// The generations (hm_state_gen) and the reads of a kind's table: what the backend's Load and Refresh are made of.

// readGens are the generations of the kinds as stored (a kind without a row is 0).
func readGens(ctx context.Context, d *db.DB) (map[string]int64, error) {
	rows, err := d.SQL().QueryContext(ctx, "SELECT kind, gen FROM "+kinds.GenTable)
	if err != nil {
		return nil, fmt.Errorf("reading the state's generations from the database: %w", err)
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var k string
		var g int64
		if err := rows.Scan(&k, &g); err != nil {
			return nil, fmt.Errorf("reading the state's generations from the database: %w", err)
		}
		out[k] = g
	}
	return out, rows.Err()
}

// readTable are the documents of a kind as the database has them.
func readTable(ctx context.Context, d *db.DB, k *kinds.Kind) (map[string]Doc, error) {
	rows, err := d.SQL().QueryContext(ctx, "SELECT "+k.Key+", rev, data FROM "+k.Table)
	if err != nil {
		return nil, fmt.Errorf("reading the state from the database: %w", err)
	}
	defer rows.Close()
	out := map[string]Doc{}
	for rows.Next() {
		var key, data string
		var rev int64
		if err := rows.Scan(&key, &rev, &data); err != nil {
			return nil, fmt.Errorf("reading the state from the database: %w", err)
		}
		out[key] = Doc{Key: key, Rev: rev, Data: json.RawMessage(data)}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading the state from the database: %w", err)
	}
	return out, nil
}

// bumpGen raises a kind's generation by n in the write's transaction and returns the new number: the n writes of the
// kind in the transaction take the n numbers up to it as their revisions. The migration seeds a row per kind; one that
// is missing is made here.
func bumpGen(ctx context.Context, tx *sql.Tx, e db.Engine, kind string, n int) (int64, error) {
	res, err := tx.ExecContext(ctx, e.Bind("UPDATE "+kinds.GenTable+" SET gen = gen + ? WHERE kind = ?"), n, kind)
	if err != nil {
		return 0, err
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		if _, err := tx.ExecContext(ctx, e.InsertIgnore(kinds.GenTable, "kind", "gen"), kind, n); err != nil {
			return 0, err
		}
	}
	var g int64
	if err := tx.QueryRowContext(ctx, e.Bind("SELECT gen FROM "+kinds.GenTable+" WHERE kind = ?"), kind).Scan(&g); err != nil {
		return 0, err
	}
	return g, nil
}
