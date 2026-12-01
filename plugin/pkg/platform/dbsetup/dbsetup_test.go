package dbsetup

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/platform/settings"
)

// sqliteSettings are the app's settings for a SQLite file of its own.
func sqliteSettings(t *testing.T) []byte {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"database": map[string]string{"sqlitePath": filepath.Join(t.TempDir(), db.SQLiteFile)}})
	return b
}

func waitCheck(t *testing.T, d *Database) Status {
	t.Helper()
	for i := 0; i < 200; i++ {
		if c := d.Check(context.Background()); !c.Opening {
			return c
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("still opening")
	return Status{}
}

func TestDatabaseOpens(t *testing.T) {
	cfg, err := settings.Database(sqliteSettings(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	d := Open(context.Background(), cfg, nil, db.Open)
	defer d.Close()
	c := waitCheck(t, d)
	if !c.OK || c.Engine != "sqlite" || c.SchemaVersion < 1 || c.Where != cfg.SQLitePath {
		t.Errorf("%+v", c)
	}
}

func TestDatabaseOpenFailureKeepsTheAppRunning(t *testing.T) {
	failing := func(context.Context, db.Config) (*db.DB, error) { return nil, errors.New("connection refused") }
	d := Open(context.Background(), db.Config{Engine: db.PostgreSQL, Host: "h", Port: 5432, Database: "n", User: "u", Password: "secret"}, nil, failing)
	c := waitCheck(t, d)
	if c.OK || c.Message != "connection refused" || c.Where != "h:5432/n" || strings.Contains(c.Where, "secret") {
		t.Errorf("%+v", c)
	}
	d.Close() // closing what never opened is fine
}

func TestDatabaseSettingsRefused(t *testing.T) {
	cfg, err := settings.Database([]byte(`{"database":{"engine":"oracle"}}`), nil)
	opened := false
	d := Open(context.Background(), cfg, err, func(context.Context, db.Config) (*db.DB, error) {
		opened = true
		return nil, nil
	})
	if c := d.Check(context.Background()); c.OK || c.Message == "" || opened {
		t.Errorf("%+v, opened %v", c, opened)
	}
}
