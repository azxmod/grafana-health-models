package db

import (
	"context"
	"database/sql"
	"strings"
	"time"
	"unicode/utf8"
)

// Entity is one row of hm_entities: an entity of a model as last seen. FirstSeen is where its recorded history is
// complete from (for a model read from Azure, the start of the first copy, 30 days back); LastSeen is when the
// recorder or the evaluator last confirmed the history up to.
type Entity struct {
	Model, ID   string
	DisplayName string
	Objective   *float64
	// Parent is the entity's (first) parent in the model; empty for the root
	Parent              string
	FirstSeen, LastSeen time.Time
	// ReconciledAt is when the entity's history was last read from its source in full (the recorder's check for
	// what changed and changed back between two looks); the next read starts there
	ReconciledAt time.Time
}

// SeenEntities stores the entities: new ones with their FirstSeen, known ones with the name, objective and parent as
// they are now, LastSeen moved forward and FirstSeen back when it is earlier. One transaction, one upsert per 500 rows.
func (d *DB) SeenEntities(ctx context.Context, es []Entity) error {
	for _, e := range es {
		if err := checkIDs(e.Model, e.ID, e.LastSeen); err != nil {
			return err
		}
		if e.FirstSeen.IsZero() {
			return errNoFirstSeen
		}
	}
	if len(es) == 0 {
		return nil
	}
	rows := make([]entityRow, 0, len(es))
	index := map[[2]string]int{}
	for _, e := range es {
		r := newEntityRow(e)
		// One statement can't touch a key twice (PostgreSQL refuses): the later sighting takes the descriptive
		// fields, the times merge as they would across statements.
		if i, ok := index[[2]string{e.Model, e.ID}]; ok {
			rows[i] = rows[i].merge(r)
			continue
		}
		index[[2]string{e.Model, e.ID}] = len(rows)
		rows = append(rows, r)
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for len(rows) > 0 {
		n := min(len(rows), seenBatch)
		q, args := d.upsertEntities(rows[:n])
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return err
		}
		rows = rows[n:]
	}
	return tx.Commit()
}

// seenBatch is the rows of one upsert: 8 values each stay far below every engine's limit on parameters.
const seenBatch = 500

type entityRow struct {
	model, id, name, parent string
	obj                     any
	first, last, rec        int64
}

func newEntityRow(e Entity) entityRow {
	var obj any
	if e.Objective != nil {
		obj = *e.Objective
	}
	name := e.DisplayName
	if utf8.RuneCountInString(name) > 400 {
		name = string([]rune(name)[:400])
	}
	first, last := e.FirstSeen.UTC().UnixMicro(), e.LastSeen.UTC().UnixMicro()
	rec := last
	if !e.ReconciledAt.IsZero() {
		rec = e.ReconciledAt.UTC().UnixMicro()
	}
	return entityRow{model: e.Model, id: e.ID, name: name, parent: e.Parent, obj: obj, first: first, last: last, rec: rec}
}

// merge is r followed by later: the later one's name, objective and parent, the earliest first, the latest last and rec.
func (r entityRow) merge(later entityRow) entityRow {
	later.first, later.last, later.rec = min(r.first, later.first), max(r.last, later.last), max(r.rec, later.rec)
	return later
}

// upsertEntities is one INSERT of the rows; a known entity takes the name, objective and parent as they are now,
// first_seen only moves back, last_seen and reconciled_at only forward.
func (d *DB) upsertEntities(rows []entityRow) (string, []any) {
	var b strings.Builder
	b.WriteString("INSERT INTO hm_entities (model_id, entity_id, display_name, health_objective, parent, first_seen, last_seen, reconciled_at) VALUES ")
	args := make([]any, 0, len(rows)*8)
	for i, r := range rows {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString("(?, ?, ?, ?, ?, ?, ?, ?)")
		args = append(args, r.model, r.id, r.name, r.obj, r.parent, r.first, r.last, r.rec)
	}
	if d.engine == MySQL {
		b.WriteString(` AS new ON DUPLICATE KEY UPDATE display_name = new.display_name, health_objective = new.health_objective, parent = new.parent,
			first_seen = LEAST(hm_entities.first_seen, new.first_seen), last_seen = GREATEST(hm_entities.last_seen, new.last_seen),
			reconciled_at = GREATEST(hm_entities.reconciled_at, new.reconciled_at)`)
		return b.String(), args
	}
	least, greatest := "min", "max" // SQLite's scalar forms
	if d.engine == PostgreSQL {
		least, greatest = "LEAST", "GREATEST"
	}
	t := "hm_entities."
	b.WriteString(` ON CONFLICT (model_id, entity_id) DO UPDATE SET display_name = excluded.display_name,
		health_objective = excluded.health_objective, parent = excluded.parent,
		first_seen = ` + least + `(` + t + `first_seen, excluded.first_seen), last_seen = ` + greatest + `(` + t + `last_seen, excluded.last_seen),
		reconciled_at = ` + greatest + `(` + t + `reconciled_at, excluded.reconciled_at)`)
	return d.engine.bind(b.String()), args
}

type dbError string

func (e dbError) Error() string { return string(e) }

const errNoFirstSeen = dbError("db: an entity needs a first-seen time")

// Entities are the model's entities as last seen, by ID.
func (d *DB) Entities(ctx context.Context, model string) (map[string]Entity, error) {
	return d.entities(ctx, model, "")
}

// EntityRow is one entity as last seen; ok is false for one never seen.
func (d *DB) EntityRow(ctx context.Context, model, id string) (Entity, bool, error) {
	m, err := d.entities(ctx, model, id)
	e, ok := m[id]
	return e, ok, err
}

func (d *DB) entities(ctx context.Context, model, id string) (map[string]Entity, error) {
	q := `SELECT entity_id, display_name, health_objective, parent, first_seen, last_seen, reconciled_at FROM hm_entities WHERE model_id = ?`
	args := []any{model}
	if id != "" {
		q += " AND entity_id = ?"
		args = append(args, id)
	}
	rows, err := d.sql.QueryContext(ctx, d.engine.bind(q), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Entity{}
	for rows.Next() {
		e := Entity{Model: model}
		var obj sql.NullFloat64
		var first, last, rec int64
		if err := rows.Scan(&e.ID, &e.DisplayName, &obj, &e.Parent, &first, &last, &rec); err != nil {
			return nil, err
		}
		if obj.Valid {
			f := obj.Float64
			e.Objective = &f
		}
		e.FirstSeen, e.LastSeen, e.ReconciledAt = time.UnixMicro(first).UTC(), time.UnixMicro(last).UTC(), time.UnixMicro(rec).UTC()
		out[e.ID] = e
	}
	return out, rows.Err()
}

// LastSeen is the latest LastSeen of the model's entities: when the model was last evaluated or copied. ok is false
// for a model without entities.
func (d *DB) LastSeen(ctx context.Context, model string) (time.Time, bool, error) {
	var us sql.NullInt64
	err := d.sql.QueryRowContext(ctx, d.engine.bind(`SELECT MAX(last_seen) FROM hm_entities WHERE model_id = ?`), model).Scan(&us)
	if err != nil || !us.Valid {
		return time.Time{}, false, err
	}
	return time.UnixMicro(us.Int64).UTC(), true, nil
}
