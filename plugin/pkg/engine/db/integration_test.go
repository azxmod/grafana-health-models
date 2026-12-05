//go:build dbintegration

package db

import (
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
)

// The same suite against a server: AZXMOD_TEST_POSTGRES and AZXMOD_TEST_MYSQL are "host:port/database/user/password"
// of an empty database (docs/contributing/design/database.md).
//
//	go test -tags dbintegration ./pkg/engine/db
func serverConfig(t *testing.T, e Engine, env string) Config {
	v := os.Getenv(env)
	if v == "" {
		t.Skipf("%s not set", env)
	}
	var addr, db, user, pass string
	parts := strings.SplitN(v, "/", 4)
	if len(parts) != 4 {
		t.Fatalf("%s: want host:port/database/user/password", env)
	}
	addr, db, user, pass = parts[0], parts[1], parts[2], parts[3]
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := strconv.Atoi(port)
	cfg := Config{Engine: e, Host: host, Port: p, Database: db, User: user, Password: pass}
	if e == PostgreSQL {
		cfg.SSLMode = "disable"
	}
	return cfg
}

func TestPostgreSQL(t *testing.T) {
	cfg := serverConfig(t, PostgreSQL, "AZXMOD_TEST_POSTGRES")
	concurrentOpen(t, cfg) // the first Open on the empty database is the concurrent one
	runSuite(t, cfg)
}

func TestMySQL(t *testing.T) {
	cfg := serverConfig(t, MySQL, "AZXMOD_TEST_MYSQL")
	concurrentOpen(t, cfg)
	runSuite(t, cfg)
}
