package db

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
)

func sqliteConfig(t *testing.T) Config {
	return Config{SQLitePath: filepath.Join(t.TempDir(), "state", SQLiteFile)}
}

func TestSQLite(t *testing.T) { runSuite(t, sqliteConfig(t)) }

func TestSQLiteConcurrentOpen(t *testing.T) { concurrentOpen(t, sqliteConfig(t)) }

// A database made by the plugin is incremental-vacuum: pruning images gives their pages back to the file.
func TestSQLitePruneGivesPagesBack(t *testing.T) {
	ctx := context.Background()
	cfg := sqliteConfig(t)
	d, err := Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var mode int
	if err := d.sql.QueryRow("PRAGMA auto_vacuum").Scan(&mode); err != nil || mode != 2 {
		t.Fatalf("auto_vacuum = %d, %v; want 2 (incremental)", mode, err)
	}
	for i := range 40 {
		png := make([]byte, 100_000)
		png[0] = byte(i)
		if _, err := d.PutImage(ctx, Image{PNG: png, Theme: "dark", Width: 1, Height: 1, Created: t0}); err != nil {
			t.Fatal(err)
		}
	}
	pages := func() int {
		var n int
		if err := d.sql.QueryRow("PRAGMA page_count").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	full := pages()
	if n, err := d.PruneImages(ctx, t0.Add(time.Hour), nil); err != nil || n != 40 {
		t.Fatalf("pruned %d, %v", n, err)
	}
	if after := pages(); after > full/2 {
		t.Errorf("the file has %d pages after the prune, %d before", after, full)
	}
}

func TestSQLiteSurvivesReopen(t *testing.T) {
	ctx := context.Background()
	cfg := sqliteConfig(t)
	d, err := Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	_ = d.RecordTransitions(ctx, []Transition{{"m", "e", t0, "", Healthy, ""}})
	d.Close()
	d, err = Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, ok, _ := d.LastTransition(ctx, "m", "e", t0); !ok {
		t.Fatal("change lost")
	}
}

func TestNewerSchemaRefused(t *testing.T) {
	ctx := context.Background()
	cfg := sqliteConfig(t)
	d, err := Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.sql.Exec("INSERT INTO hm_schema_migrations VALUES (99, 'future', 0)"); err != nil {
		t.Fatal(err)
	}
	d.Close()
	if _, err := Open(ctx, cfg); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Fatalf("got %v", err)
	}
}

func TestConfigValidate(t *testing.T) {
	for _, c := range []Config{{}, {Engine: PostgreSQL, Host: "h"}, {Engine: "oracle"}, {Engine: MySQL, Database: "d", User: "u"}} {
		if _, err := Open(context.Background(), c); err == nil {
			t.Errorf("accepted %+v", c)
		}
	}
}

func TestDSN(t *testing.T) {
	user, pass, name := "u@x", "p@ss/w:rd?#% &=", "h m/é"
	_, pg := Config{Engine: PostgreSQL, Host: "db", Database: name, User: user, Password: pass, SSLMode: "require"}.driverAndDSN()
	pc, err := pgconn.ParseConfig(pg)
	if err != nil || pc.User != user || pc.Password != pass || pc.Database != name || pc.Host != "db" || pc.Port != 5432 {
		t.Errorf("%s: %+v, %v", pg, pc, err)
	}
	_, my := Config{Engine: MySQL, Host: "db", Port: 3307, Database: name, User: user, Password: pass, SSLMode: "true"}.driverAndDSN()
	mc, err := mysql.ParseDSN(my)
	if err != nil || mc.User != user || mc.Passwd != pass || mc.DBName != name || mc.Addr != "db:3307" || mc.Collation != "utf8mb4_bin" {
		t.Errorf("%s: %+v, %v", my, mc, err)
	}
}

// A database file whose path has the characters of a URI still opens at that path.
func TestSQLitePathWithSpecialCharacters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a b?c#d%25e", SQLiteFile)
	d, err := Open(context.Background(), Config{SQLitePath: path})
	if err != nil {
		t.Fatal(err)
	}
	d.Close()
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

func TestFailedMigrationRollsBack(t *testing.T) {
	ctx := context.Background()
	cfg := sqliteConfig(t)
	driver, dsn := cfg.driverAndDSN()
	if err := os.MkdirAll(filepath.Dir(cfg.SQLitePath), 0o750); err != nil {
		t.Fatal(err)
	}
	sqlDB, err := sql.Open(driver, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	bad := []migration{{version: 1, name: "bad", statements: []string{"CREATE TABLE half (a INTEGER)", "CREATE TABLE half (a INTEGER)"}}}
	if err := migrateWith(ctx, sqlDB, SQLite, bad); err == nil {
		t.Fatal("a failing migration succeeded")
	}
	var n int
	if err := sqlDB.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name IN ('half', 'hm_schema_migrations')").Scan(&n); err != nil || n != 0 {
		t.Fatalf("left behind: %d tables, %v", n, err)
	}
	// The real migrations still apply.
	if err := migrate(ctx, sqlDB, SQLite); err != nil {
		t.Fatal(err)
	}
}

func TestReleaseFailureDiscardsTheConnection(t *testing.T) {
	ctx := context.Background()
	d, err := Open(ctx, sqliteConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	conn, err := d.sql.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	failing := func(context.Context, bool) error { return errors.New("unlock failed") }
	if err := release(ctx, conn, failing, nil); err == nil || !strings.Contains(err.Error(), "unlock failed") {
		t.Fatalf("release error not returned: %v", err)
	}
	conn.Close()
	if open := d.sql.Stats().OpenConnections; open != 0 {
		t.Fatalf("the connection went back to the pool: %d open", open)
	}
	// An earlier error stays the error.
	conn, _ = d.sql.Conn(ctx)
	defer conn.Close()
	first := errors.New("first")
	if err := release(ctx, conn, failing, first); !errors.Is(err, first) {
		t.Fatalf("got %v", err)
	}
}

func TestLongIDsRefused(t *testing.T) {
	d, err := Open(context.Background(), sqliteConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	ctx := context.Background()
	ok := Transition{strings.Repeat("é", MaxModelIDLen), strings.Repeat("e", MaxEntityIDLen), t0, "", Healthy, ""}
	if err := d.RecordTransitions(ctx, []Transition{ok}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []Transition{
		{strings.Repeat("m", MaxModelIDLen+1), "e", t0, "", Healthy, ""},
		{"m", strings.Repeat("e", MaxEntityIDLen+1), t0, "", Healthy, ""},
	} {
		if d.RecordTransitions(ctx, []Transition{c}) == nil {
			t.Errorf("accepted %d/%d characters", len(c.Model), len(c.Entity))
		}
	}
	if d.RecordSignalPoints(ctx, []SignalPoint{{"m", "e", strings.Repeat("s", MaxSignalLen+1), t0, Healthy, nil, ""}}) == nil {
		t.Error("accepted a long signal name")
	}
}

func TestBindAndInsertIgnore(t *testing.T) {
	if got := PostgreSQL.bind("a = ? AND b = ?"); got != "a = $1 AND b = $2" {
		t.Error(got)
	}
	if got := SQLite.bind("a = ?"); got != "a = ?" {
		t.Error(got)
	}
	if got := MySQL.insertIgnore("t", "a", "b"); got != "INSERT INTO t (a, b) VALUES (?, ?) ON DUPLICATE KEY UPDATE a = a" {
		t.Error(got)
	}
	if got := PostgreSQL.insertIgnore("t", "a"); got != "INSERT INTO t (a) VALUES ($1) ON CONFLICT DO NOTHING" {
		t.Error(got)
	}
}

func TestMigrationsLoad(t *testing.T) {
	for _, e := range []Engine{SQLite, PostgreSQL, MySQL} {
		m, err := loadMigrations(e)
		if err != nil || len(m) == 0 {
			t.Errorf("%s: %v", e, err)
		}
	}
}
