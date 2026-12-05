package db

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"
)

// migrateUpTo applies the engine's migrations 1..n to the empty database of cfg and returns its pool.
func migrateUpTo(t *testing.T, cfg Config, n int) *sql.DB {
	t.Helper()
	ctx := context.Background()
	if cfg.engine() == SQLite {
		if err := os.MkdirAll(dirOf(cfg.SQLitePath), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	driver, dsn := cfg.driverAndDSN()
	pool, err := sql.Open(driver, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	migs, err := loadMigrations(cfg.engine())
	if err != nil {
		t.Fatal(err)
	}
	if err := migrateWith(ctx, pool, cfg.engine(), migs[:n]); err != nil {
		t.Fatal(err)
	}
	return pool
}

func dirOf(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' {
			return path[:i]
		}
	}
	return "."
}

// upgradeTest: a database at migration 14 with incident numbers (one forgotten, leaving a gap) is migrated: the numbers
// stay with their incidents (the model by its key, the time in microseconds), and the next number is above the largest.
// cfg is an empty database of the engine.
func upgradeTest(t *testing.T, cfg Config) {
	ctx := context.Background()
	old := migrateUpTo(t, cfg, 14)
	bind := cfg.engine().bind
	for _, r := range []struct {
		model, entity string
		fired         int64
	}{{"/Subs/Shop", "checkout", 1_700_000_000_000}, {"/Subs/Shop", "search", 1_700_000_060_000}, {"/Subs/Shop", "web", 1_700_000_120_000}} {
		if _, err := old.Exec(bind(`INSERT INTO hm_incidents (model_id, entity_id, fired_at) VALUES (?, ?, ?)`), r.model, r.entity, r.fired); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := old.Exec(`DELETE FROM hm_incidents WHERE entity_id = 'web'`); err != nil {
		t.Fatal(err)
	}
	// History the custom evaluator kept under the file name, and an Azure model's under its ID
	hist := time.UnixMilli(1_700_000_000_000)
	for _, m := range []string{"online-shop", "/Subs/Shop"} {
		if _, err := old.Exec(bind(`INSERT INTO hm_history (model_id, entity_id, occurred_at, previous_state, new_state, reason) VALUES (?, ?, ?, ?, ?, ?)`),
			m, "web", hist.UnixMicro(), "Healthy", "Degraded", ""); err != nil {
			t.Fatal(err)
		}
	}
	d, err := Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	if v, _ := d.SchemaVersion(ctx); v != 21 {
		t.Fatalf("version %d", v)
	}
	for _, m := range []string{"custom/online-shop", "/Subs/Shop"} {
		if ts, err := d.Transitions(ctx, m, "web", hist.Add(-time.Hour), hist.Add(time.Hour)); err != nil || len(ts) != 1 {
			t.Errorf("history of %s: %v, %v", m, ts, err)
		}
	}
	if ts, _ := d.Transitions(ctx, "online-shop", "web", hist.Add(-time.Hour), hist.Add(time.Hour)); len(ts) != 0 {
		t.Errorf("history left under the file name: %v", ts)
	}
	at := time.UnixMilli(1_700_000_000_000)
	if n, _ := d.IncidentNumberOf(ctx, "/subs/SHOP", "Checkout", at); n != 1 {
		t.Errorf("the first incident kept %d, want 1", n)
	}
	in, ok, _ := d.IncidentByNumber(ctx, 2)
	if !ok || in.Model != "/Subs/Shop" || in.Entity != "search" || !in.Fired.Equal(time.UnixMilli(1_700_000_060_000)) {
		t.Errorf("number 2: %+v %v", in, ok)
	}
	if next, err := d.IncidentNumber(ctx, "m", "e", at); err != nil || next <= 2 {
		t.Errorf("the next number %d, %v: want above 2", next, err)
	}
}

func TestSQLiteUpgradeKeepsIncidentNumbers(t *testing.T) { upgradeTest(t, sqliteConfig(t)) }

// revisionSeedTest: a database at migration 16 whose documents have revisions above their kind's generation is
// migrated: every generation is then at least the largest revision of its kind (so a new write's revision is above all
// stored ones), one already above stays, and the migration can run again after a stop partway.
func revisionSeedTest(t *testing.T, cfg Config) {
	ctx := context.Background()
	pool := migrateUpTo(t, cfg, 16)
	bind := cfg.engine().bind
	put := func(table, keycol, key string, rev int64) {
		t.Helper()
		if _, err := pool.Exec(bind("INSERT INTO "+table+" ("+keycol+", rev, changed_at, data) VALUES (?, ?, ?, ?)"), key, rev, 1, "{}"); err != nil {
			t.Fatal(err)
		}
	}
	put("hm_cards", "card_key", "a", 50)
	put("hm_cards", "card_key", "b", 7)
	put("hm_teams", "team_id", "1", 9)
	put("hm_models", "model_key", "m", 5)
	if _, err := pool.Exec("UPDATE hm_state_gen SET gen = 100 WHERE kind = 'model'"); err != nil {
		t.Fatal(err)
	}
	migs, err := loadMigrations(cfg.engine())
	if err != nil {
		t.Fatal(err)
	}
	if err := migrateWith(ctx, pool, cfg.engine(), migs[:17]); err != nil {
		t.Fatal(err)
	}
	gen := func(kind string) int64 {
		var g int64
		if err := pool.QueryRow(bind("SELECT gen FROM hm_state_gen WHERE kind = ?"), kind).Scan(&g); err != nil {
			t.Fatal(err)
		}
		return g
	}
	if g := gen("card"); g < 50 {
		t.Errorf("card generation %d, below its largest revision 50", g)
	}
	if g := gen("team"); g < 9 {
		t.Errorf("team generation %d, below its largest revision 9", g)
	}
	if g := gen("model"); g != 100 {
		t.Errorf("model generation %d, want the 100 it had", g)
	}
	if g := gen("window"); g != 0 {
		t.Errorf("window generation %d with no documents", g)
	}
	if cfg.engine() == SQLite {
		return
	}
	// A stop partway leaves part of it done (MySQL's DDL commits at once): the whole file runs again without error
	conn, err := pool.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for _, s := range migs[16].statements {
		if _, err := conn.ExecContext(ctx, s); err != nil {
			t.Fatalf("running migration 17 again: %v\n%s", err, s)
		}
	}
}

func TestSQLiteRevisionSeed(t *testing.T) { revisionSeedTest(t, sqliteConfig(t)) }
