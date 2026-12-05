package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	"modernc.org/sqlite"
)

// isBusy is whether err is SQLite's busy answer (SQLITE_BUSY, whatever its extended code).
func isBusy(err error) bool {
	var se *sqlite.Error
	return errors.As(err, &se) && se.Code()&0xff == 5
}

// DB is the plugin's database, migrated to the current schema.
type DB struct {
	sql    *sql.DB
	engine Engine
}

// Open connects, pings and migrates. A failed migration leaves the schema as the last complete one.
func Open(ctx context.Context, cfg Config) (*DB, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	e := cfg.engine()
	if e == SQLite {
		if err := os.MkdirAll(filepath.Dir(cfg.SQLitePath), 0o750); err != nil {
			return nil, fmt.Errorf("db: %w", err)
		}
	}
	driver, dsn := cfg.driverAndDSN()
	sqlDB, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, fmt.Errorf("db: %w", err)
	}
	cfg.applyPool(sqlDB)
	pingCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := ping(pingCtx, sqlDB, e); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("db: %s: %w", e, err)
	}
	if err := migrate(ctx, sqlDB, e); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	return &DB{sql: sqlDB, engine: e}, nil
}

// ping makes the first connection. SQLite's switch to WAL (the first open of a database, or of one still in the
// rollback journal) needs the file to itself and answers busy at once instead of waiting, so a busy answer is retried.
func ping(ctx context.Context, d *sql.DB, e Engine) error {
	for {
		err := d.PingContext(ctx)
		if err == nil || e != SQLite || !isBusy(err) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func (c Config) applyPool(d *sql.DB) {
	open, idle, life := c.MaxOpenConns, c.MaxIdleConns, c.ConnMaxLifetime
	if open == 0 {
		open = 10
	}
	if idle == 0 {
		idle = 2
	}
	if life == 0 {
		life = 30 * time.Minute
	}
	if c.engine() == SQLite {
		// WAL: readers don't wait for the writer. Writers still take turns (_txlock=immediate, busy_timeout), so a few
		// connections serve the reads while one writes.
		open, idle = 4, 4
	}
	d.SetMaxOpenConns(open)
	d.SetMaxIdleConns(idle)
	d.SetConnMaxLifetime(life)
}

// Engine is the engine in use.
func (d *DB) Engine() Engine { return d.engine }

// Close closes the connections.
func (d *DB) Close() error { return d.sql.Close() }

// Ping checks the connection.
func (d *DB) Ping(ctx context.Context) error { return d.sql.PingContext(ctx) }

// SchemaVersion is the highest migration applied.
func (d *DB) SchemaVersion(ctx context.Context) (int, error) {
	var v sql.NullInt64
	err := d.sql.QueryRowContext(ctx, "SELECT MAX(version) FROM hm_schema_migrations").Scan(&v)
	return int(v.Int64), err
}

// SQL is the connection pool, for the packages that keep their own tables here (pkg/engine/state: the documents and the
// lease); their migrations are this package's.
func (d *DB) SQL() *sql.DB { return d.sql }
