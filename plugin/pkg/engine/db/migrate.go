package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"embed"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed migrations
var migrationFiles embed.FS

// lockName is the name of the lock (MySQL) the migrations take; PostgreSQL's is the number pgLockKey.
const lockName = "hm_migrate"

// pgLockKey is a constant 64-bit key for pg_advisory_lock.
const pgLockKey = 0x617a786d6f64

type migration struct {
	version    int
	name       string
	statements []string
}

// loadMigrations reads the engine's embedded migrations, in version order.
func loadMigrations(e Engine) ([]migration, error) {
	dir := "migrations/" + string(e)
	entries, err := migrationFiles.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []migration
	for _, ent := range entries {
		base := strings.TrimSuffix(ent.Name(), ".sql")
		num, name, ok := strings.Cut(base, "_")
		v, convErr := strconv.Atoi(num)
		if !ok || convErr != nil || base == ent.Name() {
			return nil, fmt.Errorf("db: migration file %q is not NNNN_name.sql", ent.Name())
		}
		body, err := migrationFiles.ReadFile(dir + "/" + ent.Name())
		if err != nil {
			return nil, err
		}
		out = append(out, migration{version: v, name: name, statements: splitStatements(string(body))})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	for i, m := range out {
		if m.version != i+1 {
			return nil, fmt.Errorf("db: migrations for %s must number 1, 2, 3 …: found %d at position %d", e, m.version, i+1)
		}
	}
	return out, nil
}

// splitStatements cuts a migration file at its semicolons and drops "--" comment lines.
func splitStatements(body string) []string {
	var lines []string
	for _, l := range strings.Split(body, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(l), "--") {
			lines = append(lines, l)
		}
	}
	var out []string
	for _, s := range strings.Split(strings.Join(lines, "\n"), ";") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// migrate applies the migrations not yet recorded, holding the engine's lock so that instances starting at once
// apply each one once: the others wait for the lock, then find it recorded.
func migrate(ctx context.Context, d *sql.DB, e Engine) error {
	migs, err := loadMigrations(e)
	if err != nil {
		return err
	}
	return migrateWith(ctx, d, e, migs)
}

func migrateWith(ctx context.Context, d *sql.DB, e Engine, migs []migration) (err error) {
	conn, err := d.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	unlock, err := lock(ctx, conn, e)
	if err != nil {
		return fmt.Errorf("db: migration lock: %w", err)
	}
	defer func() { err = release(context.WithoutCancel(ctx), conn, unlock, err) }()

	if _, err := conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS hm_schema_migrations (
		version INTEGER PRIMARY KEY, name VARCHAR(200) NOT NULL, applied_at_us BIGINT NOT NULL)`); err != nil {
		return fmt.Errorf("db: hm_schema_migrations: %w", err)
	}
	var current sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT MAX(version) FROM hm_schema_migrations").Scan(&current); err != nil {
		return err
	}
	if int(current.Int64) > len(migs) {
		return fmt.Errorf("db: the database is at schema version %d, newer than this plugin's %d", current.Int64, len(migs))
	}
	for _, m := range migs[current.Int64:] {
		if err := apply(ctx, conn, e, m); err != nil {
			return fmt.Errorf("db: migration %04d_%s: %w", m.version, m.name, err)
		}
	}
	return nil
}

// release lets the lock go, even when the caller's context is done. A lock that can't be released may still be
// held by the connection, so the connection is discarded instead of going back to the pool, and the error is
// returned when there is none yet.
func release(ctx context.Context, conn *sql.Conn, unlock func(context.Context, bool) error, err error) error {
	uerr := unlock(ctx, err == nil)
	if uerr == nil {
		return err
	}
	_ = conn.Raw(func(any) error { return driver.ErrBadConn })
	if err == nil {
		return fmt.Errorf("db: migration lock release: %w", uerr)
	}
	return err
}

// apply runs one migration and records it, in a transaction where the engine has transactional DDL (SQLite's
// is the one write transaction lock opened).
func apply(ctx context.Context, conn *sql.Conn, e Engine, m migration) (err error) {
	var exec interface {
		ExecContext(context.Context, string, ...any) (sql.Result, error)
	} = conn
	if e == PostgreSQL {
		tx, err := conn.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer func() {
			if err != nil {
				_ = tx.Rollback()
			}
		}()
		exec = tx
		defer func() {
			if err == nil {
				err = tx.Commit()
			}
		}()
	}
	for _, s := range m.statements {
		if _, err := exec.ExecContext(ctx, s); err != nil {
			return err
		}
	}
	_, err = exec.ExecContext(ctx, e.bind("INSERT INTO hm_schema_migrations (version, name, applied_at_us) VALUES (?, ?, ?)"),
		m.version, m.name, time.Now().UTC().UnixMicro())
	return err
}

// lock takes the migration lock on conn and returns what releases it.
func lock(ctx context.Context, conn *sql.Conn, e Engine) (func(ctx context.Context, ok bool) error, error) {
	switch e {
	case PostgreSQL:
		if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", int64(pgLockKey)); err != nil {
			return nil, err
		}
		return func(ctx context.Context, _ bool) error {
			_, err := conn.ExecContext(ctx, "SELECT pg_advisory_unlock($1)", int64(pgLockKey))
			return err
		}, nil
	case MySQL:
		var got sql.NullInt64
		if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(?, 60)", lockName).Scan(&got); err != nil {
			return nil, err
		}
		if got.Int64 != 1 {
			return nil, errors.New("timed out waiting for another instance's migration")
		}
		return func(ctx context.Context, _ bool) error {
			_, err := conn.ExecContext(ctx, "SELECT RELEASE_LOCK(?)", lockName)
			return err
		}, nil
	}
	// SQLite: the write lock of one transaction, held until the end; busy_timeout makes the others wait.
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return nil, err
	}
	return func(ctx context.Context, ok bool) error {
		end := "COMMIT"
		if !ok {
			end = "ROLLBACK"
		}
		_, err := conn.ExecContext(ctx, end)
		return err
	}, nil
}
