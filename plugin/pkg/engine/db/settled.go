package db

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
)

// SettledKey names a series of settled reads (hm_settled): what a source returned, for one kind of read, over time
// windows. Model is compared by ModelKey, Entity and Signal lower-cased. Entity may be a resource ID (Resource Health
// events), so it is allowed more characters than an entity name.
type SettledKey struct {
	Source, Model, Entity, Signal, Kind, Version string
}

// MaxSettledEntityLen is the longest Entity of a SettledKey.
const MaxSettledEntityLen = 400

// SettledWindow is one settled window of a series: the reply for [Start, End) as the caller encoded it.
type SettledWindow struct {
	Start, End time.Time
	Body       string
}

func (k SettledKey) normalized() (SettledKey, error) {
	k.Model, k.Entity, k.Signal = ids.ModelKey(k.Model), strings.ToLower(k.Entity), strings.ToLower(k.Signal)
	if k.Source == "" || k.Kind == "" || utf8.RuneCountInString(k.Source) > 32 || utf8.RuneCountInString(k.Kind) > 32 || utf8.RuneCountInString(k.Version) > 64 ||
		utf8.RuneCountInString(k.Model) > MaxModelIDLen || utf8.RuneCountInString(k.Entity) > MaxSettledEntityLen || utf8.RuneCountInString(k.Signal) > MaxSignalLen {
		return k, errors.New("db: a settled series needs a source and a kind (up to 32 characters), a version up to 64 and a model, entity and signal within the limits")
	}
	return k, nil
}

// series is the hash the rows of a series share: the key's parts, so the primary key is short whatever the engine.
func (k SettledKey) series() string {
	h := sha256.Sum256([]byte(strings.Join([]string{k.Source, k.Model, k.Entity, k.Signal, k.Kind, k.Version}, "\x00")))
	return hex.EncodeToString(h[:])
}

// SettledWindows are the series' windows that start in [from, to), oldest first.
func (d *DB) SettledWindows(ctx context.Context, key SettledKey, from, to time.Time) ([]SettledWindow, error) {
	k, err := key.normalized()
	if err != nil {
		return nil, err
	}
	rows, err := d.sql.QueryContext(ctx, d.engine.bind(
		`SELECT window_start, window_end, body FROM hm_settled WHERE series = ? AND window_start >= ? AND window_start < ? ORDER BY window_start`),
		k.series(), from.UTC().UnixMicro(), to.UTC().UnixMicro())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SettledWindow
	for rows.Next() {
		var s, e int64
		var w SettledWindow
		if err := rows.Scan(&s, &e, &w.Body); err != nil {
			return nil, err
		}
		w.Start, w.End = time.UnixMicro(s).UTC(), time.UnixMicro(e).UTC()
		out = append(out, w)
	}
	return out, rows.Err()
}

// SaveSettled stores the windows in one transaction, each as one row: all or none, and a window already stored keeps
// its body (the first read that settled it stays).
func (d *DB) SaveSettled(ctx context.Context, key SettledKey, ws []SettledWindow, at time.Time) error {
	k, err := key.normalized()
	if err != nil {
		return err
	}
	for _, w := range ws {
		if w.Start.IsZero() || !w.End.After(w.Start) {
			return fmt.Errorf("db: a settled window needs a start before its end")
		}
	}
	series := k.series()
	return d.insertAll(ctx, d.engine.insertIgnore("hm_settled", "series", "window_start", "window_end", "source", "model_id", "entity_key", "signal_key", "kind", "version", "stored_at", "body"),
		len(ws), func(i int) []any {
			w := ws[i]
			return []any{series, w.Start.UTC().UnixMicro(), w.End.UTC().UnixMicro(), k.Source, k.Model, k.Entity, k.Signal, k.Kind, k.Version, at.UTC().UnixMicro(), w.Body}
		})
}

// PruneSettled deletes the windows that ended before the cut, and returns how many.
func (d *DB) PruneSettled(ctx context.Context, before time.Time) (int64, error) {
	res, err := d.sql.ExecContext(ctx, d.engine.bind(`DELETE FROM hm_settled WHERE window_end < ?`), before.UTC().UnixMicro())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ForgetSettled deletes every window of the models (a model that is gone).
func (d *DB) ForgetSettled(ctx context.Context, models []string) error {
	for _, m := range models {
		if _, err := d.sql.ExecContext(ctx, d.engine.bind(`DELETE FROM hm_settled WHERE model_id = ?`), ids.ModelKey(m)); err != nil {
			return err
		}
	}
	return nil
}

// ForgetSettledOfGone deletes the settled windows of the models that have a snapshot of the kind and are not in keep:
// the models the source no longer lists. It runs before KeepSnapshots, which forgets the snapshots it finds them by.
func (d *DB) ForgetSettledOfGone(ctx context.Context, kind string, keep []string) error {
	have := map[string]bool{}
	for _, k := range keep {
		have[k] = true
	}
	all, err := d.strings(ctx, `SELECT model_id FROM hm_snapshots WHERE kind = ?`, kind)
	if err != nil {
		return err
	}
	var gone []string
	for _, m := range all {
		if !have[m] {
			gone = append(gone, m)
		}
	}
	return d.ForgetSettled(ctx, gone)
}
