package dbtest

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
)

// DB is an empty SQLite database in the test's temporary folder, closed when the test ends.
func DB(t testing.TB) *db.DB {
	t.Helper()
	d, err := db.Open(context.Background(), db.Config{SQLitePath: filepath.Join(t.TempDir(), db.SQLiteFile)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}
