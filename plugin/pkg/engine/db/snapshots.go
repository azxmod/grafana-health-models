package db

import (
	"context"
	"database/sql"
	"errors"
	"time"
	"unicode/utf8"
)

// Snapshot is one row of hm_snapshots: what a source's poll read, as the source gave it (a document the poll and the
// datasource agree on; here it is opaque text), and when. Kind says what it is (the model list, one model), Model is
// "" for the list.
type Snapshot struct {
	Kind, Model string
	Body        string
	ReadAt      time.Time
}

// SaveSnapshot stores the snapshot, replacing the one of its kind and model.
func (d *DB) SaveSnapshot(ctx context.Context, s Snapshot) error {
	if s.Kind == "" || s.ReadAt.IsZero() || utf8.RuneCountInString(s.Model) > MaxModelIDLen {
		return errors.New("db: a snapshot needs a kind and a time, and a model ID up to the limit")
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	at := s.ReadAt.UTC().UnixMicro()
	res, err := tx.ExecContext(ctx, d.engine.bind(`UPDATE hm_snapshots SET body = ?, read_at = ? WHERE kind = ? AND model_id = ?`), s.Body, at, s.Kind, s.Model)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := tx.ExecContext(ctx, d.engine.insertIgnore("hm_snapshots", "kind", "model_id", "body", "read_at"), s.Kind, s.Model, s.Body, at); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Snapshot is the stored snapshot of the kind and model; ok is false when there is none.
func (d *DB) Snapshot(ctx context.Context, kind, model string) (Snapshot, bool, error) {
	s := Snapshot{Kind: kind, Model: model}
	var at int64
	err := d.sql.QueryRowContext(ctx, d.engine.bind(`SELECT body, read_at FROM hm_snapshots WHERE kind = ? AND model_id = ?`), kind, model).Scan(&s.Body, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return Snapshot{}, false, nil
	}
	if err != nil {
		return Snapshot{}, false, err
	}
	s.ReadAt = time.UnixMicro(at).UTC()
	return s, true, nil
}

// KeepSnapshots deletes the snapshots of the kind whose model is not in keep: the models the source no longer lists.
func (d *DB) KeepSnapshots(ctx context.Context, kind string, keep []string) error {
	rows, err := d.sql.QueryContext(ctx, d.engine.bind(`SELECT model_id FROM hm_snapshots WHERE kind = ?`), kind)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, k := range keep {
		have[k] = true
	}
	var gone []string
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			rows.Close()
			return err
		}
		if !have[m] {
			gone = append(gone, m)
		}
	}
	rows.Close()
	for _, m := range gone {
		if _, err := d.sql.ExecContext(ctx, d.engine.bind(`DELETE FROM hm_snapshots WHERE kind = ? AND model_id = ?`), kind, m); err != nil {
			return err
		}
	}
	return nil
}
