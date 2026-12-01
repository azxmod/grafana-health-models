package db

import (
	"strconv"
	"strings"
)

// bind turns a statement written with "?" placeholders into the engine's: PostgreSQL numbers them ($1, $2).
// Statements here never contain a literal "?".
func (e Engine) bind(q string) string {
	if e != PostgreSQL {
		return q
	}
	var b strings.Builder
	n := 0
	for i := 0; i < len(q); i++ {
		if q[i] == '?' {
			n++
			b.WriteString("$" + strconv.Itoa(n))
			continue
		}
		b.WriteByte(q[i])
	}
	return b.String()
}

// insertIgnore is an INSERT that stores nothing when the row's key exists.
func (e Engine) insertIgnore(table string, columns ...string) string {
	cols := strings.Join(columns, ", ")
	marks := strings.TrimSuffix(strings.Repeat("?, ", len(columns)), ", ")
	q := "INSERT INTO " + table + " (" + cols + ") VALUES (" + marks + ")"
	if e == MySQL {
		// Not INSERT IGNORE, which also turns data errors into warnings.
		q += " ON DUPLICATE KEY UPDATE " + columns[0] + " = " + columns[0]
	} else {
		q += " ON CONFLICT DO NOTHING"
	}
	return e.bind(q)
}

// Bind is bind for the packages that keep their own tables in this database (the state's documents and lease).
func (e Engine) Bind(q string) string { return e.bind(q) }

// InsertIgnore is insertIgnore for those packages.
func (e Engine) InsertIgnore(table string, columns ...string) string {
	return e.insertIgnore(table, columns...)
}

// Locking is the suffix of a SELECT that locks the rows it reads until the transaction ends ("": SQLite, whose one
// writer needs none).
func (e Engine) Locking() string {
	if e == SQLite {
		return ""
	}
	return " FOR UPDATE"
}

// viaTimeIndex is the table's suffix that makes SQLite read hm_history through the index on occurred_at: without
// statistics it prefers scanning the key, which reads every row. The other engines' planners choose the index.
func (e Engine) viaTimeIndex() string {
	if e == SQLite {
		return " INDEXED BY hm_history_occurred_at"
	}
	return ""
}
