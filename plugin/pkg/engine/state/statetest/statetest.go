// Package statetest opens the databases the state's tests run on: SQLite in a temporary folder, or a PostgreSQL or
// MySQL server (the dbintegration suite). It imports no state package, so the state's own tests can use it.
package statetest

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/kinds"
)

// DB is a new SQLite database in the test's temporary folder, closed when the test ends.
func DB(t testing.TB) *db.DB {
	t.Helper()
	return open(t, db.Config{SQLitePath: filepath.Join(t.TempDir(), "state", db.SQLiteFile)})
}

// Server is the database of a server, an empty one the tests may fill: env is "host:port/database/user/password"
// (AZXMOD_TEST_POSTGRES, AZXMOD_TEST_MYSQL). The test is skipped when env is not set. The state's tables are emptied.
func Server(t testing.TB, e db.Engine, env string) *db.DB {
	t.Helper()
	v := os.Getenv(env)
	if v == "" {
		t.Skipf("%s not set", env)
	}
	parts := strings.SplitN(v, "/", 4)
	if len(parts) != 4 {
		t.Fatalf("%s: want host:port/database/user/password", env)
	}
	host, port, err := net.SplitHostPort(parts[0])
	if err != nil {
		t.Fatal(err)
	}
	p, _ := strconv.Atoi(port)
	cfg := db.Config{Engine: e, Host: host, Port: p, Database: parts[1], User: parts[2], Password: parts[3]}
	if e == db.PostgreSQL {
		cfg.SSLMode = "disable"
	}
	d := open(t, cfg)
	for _, k := range kinds.All {
		if _, err := d.SQL().Exec("DELETE FROM " + k.Table); err != nil {
			t.Fatal(err)
		}
	}
	// The generations keep counting (a server's database outlives the tests); the lock goes
	if _, err := d.SQL().Exec("DELETE FROM hm_lease"); err != nil {
		t.Fatal(err)
	}
	return d
}

var (
	atMu sync.Mutex
	at   = map[string]*db.DB{}
)

// At is the SQLite database in the folder path, opened once per process and kept: tests that open "the same state"
// again (a restart) name the same folder. Not closed: the folder goes with the
// test's temporary directory.
func At(path string) *db.DB {
	if path == "" {
		panic("statetest.At: no folder (use t.TempDir())")
	}
	atMu.Lock()
	defer atMu.Unlock()
	if d, ok := at[path]; ok {
		return d
	}
	d, err := db.Open(context.Background(), db.Config{SQLitePath: filepath.Join(path, db.SQLiteFile)})
	if err != nil {
		panic(err)
	}
	at[path] = d
	return d
}

func open(t testing.TB, cfg db.Config) *db.DB {
	t.Helper()
	d, err := db.Open(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

// Text is the documents of the database in the folder dir as "kind|key|json" lines, of one kind or (kind "") of all,
// for the tests that look for what must not be in the state.
func Text(t testing.TB, dir, kind string) string {
	t.Helper()
	var out strings.Builder
	names := []string{kind}
	if kind == "" {
		names = kinds.Names()
		sort.Strings(names)
	}
	for _, k := range names {
		tb, ok := kinds.Lookup(k)
		if !ok {
			t.Fatalf("statetest: no table for kind %q", k)
		}
		rows, err := At(dir).SQL().Query("SELECT " + tb.Key + ", data FROM " + tb.Table + " ORDER BY " + tb.Key)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var key, data string
			if err := rows.Scan(&key, &data); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			out.WriteString(k + "|" + key + "|" + data + "\n")
		}
		rows.Close()
	}
	return out.String()
}

// Holding makes st (a *state.Store, taken as its Run method to stay clear of the state package) the writer: it takes
// the lock, or fails the test after 5 s.
func Holding(t testing.TB, st interface{ Run(context.Context) error }) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := st.Run(ctx); err != nil {
		t.Fatal(err)
	}
}
