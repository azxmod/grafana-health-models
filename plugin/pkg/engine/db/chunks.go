package db

import (
	"context"
	"strconv"
	"strings"
)

// pruneChunk is the rows one DELETE of the timeline's tables covers: a prune never holds the write lock for long, and a
// statement stays under the engines' limits on placeholders.
const pruneChunk = 200

// reclaimPages is the pages one prune gives back to the file at most.
const reclaimPages = 2000

// reclaim gives the pages a prune freed back to the file, a bounded number at a time (SQLite made with
// auto_vacuum = incremental; on a database made without it, and on the other engines, there is nothing to do).
func (d *DB) reclaim(ctx context.Context) {
	if d.engine == SQLite {
		_, _ = d.sql.ExecContext(ctx, "PRAGMA incremental_vacuum("+strconv.Itoa(reclaimPages)+")")
	}
}

// marks is n placeholders, "?, ?, ?".
func marks(n int) string { return strings.TrimSuffix(strings.Repeat("?, ", n), ", ") }

func anys(s []string) []any {
	out := make([]any, len(s))
	for i, v := range s {
		out[i] = v
	}
	return out
}

// deleteChunked deletes the rows of the table that where (with its args) names, pruneChunk at a time: each chunk is
// found by its key columns and deleted by them, so no statement locks more than a chunk. It returns how many rows went.
func (d *DB) deleteChunked(ctx context.Context, table string, key []string, where string, args ...any) (int64, error) {
	total, err := d.deleteChunks(ctx, table, key, where, args...)
	if total > 0 {
		d.reclaim(ctx)
	}
	return total, err
}

func (d *DB) deleteChunks(ctx context.Context, table string, key []string, where string, args ...any) (int64, error) {
	cols := strings.Join(key, ", ")
	var total int64
	for {
		rows, err := d.sql.QueryContext(ctx, d.engine.bind("SELECT "+cols+" FROM "+table+" WHERE "+where+" LIMIT "+strconv.Itoa(pruneChunk)), args...)
		if err != nil {
			return total, err
		}
		var vals []any
		n := 0
		for rows.Next() {
			row := make([]any, len(key))
			ptrs := make([]any, len(key))
			for i := range row {
				ptrs[i] = &row[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				rows.Close()
				return total, err
			}
			for i, v := range row {
				if b, ok := v.([]byte); ok {
					row[i] = string(b) // (the MySQL driver gives text as bytes)
				}
			}
			vals = append(vals, row...)
			n++
		}
		rows.Close()
		if err := rows.Err(); err != nil || n == 0 {
			return total, err
		}
		in := cols + " IN (" + marks(n) + ")"
		if len(key) > 1 {
			one := "(" + marks(len(key)) + ")"
			in = "(" + cols + ") IN (" + strings.TrimSuffix(strings.Repeat(one+", ", n), ", ") + ")"
		}
		res, err := d.sql.ExecContext(ctx, d.engine.bind("DELETE FROM "+table+" WHERE "+in), vals...)
		if err != nil {
			return total, err
		}
		c, _ := res.RowsAffected()
		total += c
		if n < pruneChunk {
			return total, nil
		}
	}
}
