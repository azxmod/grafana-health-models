package db

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"strconv"
	"time"

	"github.com/go-sql-driver/mysql"
)

// Engine is a database engine the plugin can use.
type Engine string

const (
	SQLite     Engine = "sqlite"
	PostgreSQL Engine = "postgres"
	MySQL      Engine = "mysql"
)

// SQLiteFile is the conventional name of the SQLite file.
const SQLiteFile = "healthmodels.db"

// Config says which database to open. The zero value is SQLite at SQLitePath.
type Config struct {
	Engine   Engine // empty: SQLite
	Host     string // PostgreSQL, MySQL; a path starting with "/" is a unix socket (MySQL)
	Port     int    // 0: the engine's default
	Database string
	User     string
	Password string
	// SSLMode is PostgreSQL's sslmode (disable, require, verify-ca, verify-full; empty: its default, prefer) or
	// MySQL's tls (true, false, skip-verify, preferred; empty: the driver's default, false).
	SSLMode string
	// SQLitePath is the database file; the app takes it from its settings.
	SQLitePath string

	// Pool limits; 0 takes the defaults (SQLite uses a small pool of its own).
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

func (c Config) engine() Engine {
	if c.Engine == "" {
		return SQLite
	}
	return c.Engine
}

func (c Config) validate() error {
	switch c.engine() {
	case SQLite:
		if c.SQLitePath == "" {
			return errors.New("db: SQLite needs a path")
		}
	case PostgreSQL, MySQL:
		if c.Host == "" || c.Database == "" || c.User == "" {
			return fmt.Errorf("db: %s needs host, database and user", c.engine())
		}
	default:
		return fmt.Errorf("db: unknown engine %q", c.Engine)
	}
	return nil
}

func (c Config) address(defaultPort int) string {
	port := c.Port
	if port == 0 {
		port = defaultPort
	}
	return net.JoinHostPort(c.Host, strconv.Itoa(port))
}

// driverAndDSN is the database/sql driver name and its connection string.
func (c Config) driverAndDSN() (driver, dsn string) {
	switch c.engine() {
	case PostgreSQL:
		u := url.URL{
			Scheme:  "postgres",
			User:    url.UserPassword(c.User, c.Password),
			Host:    c.address(5432),
			Path:    "/" + c.Database,
			RawPath: "/" + url.PathEscape(c.Database),
		}
		if c.SSLMode != "" {
			u.RawQuery = url.Values{"sslmode": {c.SSLMode}}.Encode()
		}
		return "pgx", u.String()
	case MySQL:
		m := mysql.NewConfig()
		m.User, m.Passwd, m.DBName = c.User, c.Password, c.Database
		m.Net, m.Addr = "tcp", c.address(3306)
		if len(c.Host) > 0 && c.Host[0] == '/' {
			m.Net, m.Addr = "unix", c.Host
		}
		m.Collation = "utf8mb4_bin"
		m.Params = map[string]string{"charset": "utf8mb4"}
		m.TLSConfig = c.SSLMode
		return "mysql", m.FormatDSN()
	}
	// A file URI: the path's ?, # and % are escaped, so they stay part of the path. auto_vacuum (incremental) takes
	// effect only on a database made with it, which is why it is the first pragma: the prunes then give their pages back (reclaim).
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(c.SQLitePath)}
	u.RawQuery = url.Values{"_pragma": {"auto_vacuum(2)", "busy_timeout(10000)", "foreign_keys(1)", "journal_mode(WAL)", "synchronous(NORMAL)"}, "_txlock": {"immediate"}}.Encode()
	return "sqlite", u.String()
}
