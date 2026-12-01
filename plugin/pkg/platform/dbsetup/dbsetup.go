package dbsetup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
)

// Database is one app instance's handle on the plugin's own database. The connection is shared by the instances of
// the process with the same settings (sharedDBs), because a settings save makes a new instance every time: the new one
// finds the open database, its migrations run, instead of connecting again. A database that doesn't open leaves the
// app running without it; the handle says why.
type Database struct {
	cfg      db.Config
	parseErr error
	sh       *sharedDB
	released bool
}

// sharedDB is one open (or opening) database and the instances using it.
type sharedDB struct {
	key  string
	refs int // guarded by the pool's mutex

	mu   sync.Mutex
	done bool // the open has ended, with db or err
	db   *db.DB
	err  error
}

// dbPool keeps the databases of the process by the key of their settings.
type dbPool struct {
	mu sync.Mutex
	m  map[string]*sharedDB
}

var sharedDBs = &dbPool{m: map[string]*sharedDB{}}

// dbKey identifies the settings of a connection (the password by its hash).
func dbKey(c db.Config) string {
	pw := sha256.Sum256([]byte(c.Password))
	return strings.Join([]string{string(c.Engine), c.Host, strconv.Itoa(c.Port), c.Database, c.User,
		hex.EncodeToString(pw[:]), c.SSLMode, c.SQLitePath}, "\x00")
}

// Open takes the process's database for cfg, opening it in the background when no instance has it yet, and
// returns at once (parseErr: the settings are wrong, nothing is opened). open is db.Open (tests replace it).
func Open(ctx context.Context, cfg db.Config, parseErr error, open func(context.Context, db.Config) (*db.DB, error)) *Database {
	d := &Database{cfg: cfg, parseErr: parseErr}
	if parseErr != nil {
		log.DefaultLogger.Error("The database settings are refused; the app runs without its database", "error", parseErr)
		return d
	}
	key := dbKey(cfg)
	p := sharedDBs
	p.mu.Lock()
	sh, ok := p.m[key]
	if !ok {
		sh = &sharedDB{key: key}
		p.m[key] = sh
	}
	sh.refs++
	p.mu.Unlock()
	d.sh = sh
	if ok {
		return d
	}
	go func() {
		handle, err := open(ctx, cfg)
		p.mu.Lock()
		sh.mu.Lock()
		sh.db, sh.err, sh.done = handle, err, true
		switch {
		case err != nil:
			// A failed open isn't kept: the next instance tries again
			if p.m[key] == sh {
				delete(p.m, key)
			}
			log.DefaultLogger.Error("The app can't open its database; it runs without it", "engine", d.engineName(), "error", err)
		case sh.refs == 0:
			_ = handle.Close()
			sh.db = nil
		default:
			log.DefaultLogger.Info("The app opened its database", "engine", d.engineName(), "where", d.where())
		}
		sh.mu.Unlock()
		p.mu.Unlock()
	}()
	return d
}

// errOpening is why the state can't be read while the database is still being opened.
var errOpening = errors.New("the database is still opening")

// errNoDatabase is why there is no handle when the app has no database.
var errNoDatabase = errors.New("no database configured")

// Source is where the app's state lives: this database, whenever it has opened. Until then, and when its settings were
// refused, the store reads and writes nothing and says why (Handle's error); it never falls back to memory.
func (d *Database) Source() state.Source {
	if d.sh == nil {
		return state.Source{Key: "no database", DB: d.Handle}
	}
	return state.Source{Key: d.sh.key, DB: d.Handle}
}

// Handle is the open database, or why there is none.
func (d *Database) Handle() (*db.DB, error) {
	if d == nil || d.sh == nil {
		// No database: its settings were refused (parseErr says why), or the app has none
		if d != nil && d.parseErr != nil {
			return nil, d.parseErr
		}
		return nil, errNoDatabase
	}
	d.sh.mu.Lock()
	defer d.sh.mu.Unlock()
	switch {
	case !d.sh.done:
		return nil, errOpening
	case d.sh.err != nil:
		return nil, d.sh.err
	case d.sh.db == nil:
		return nil, errors.New("the database is closed")
	}
	return d.sh.db, nil
}

// NotSet is whether the app has no database at all: not one setting of it is made, so nothing can be stored. Settings that
// were refused (a half set one) are not it.
func (d *Database) NotSet() bool { return d.sh == nil && d.cfg == (db.Config{}) }

// Configured is whether the settings were accepted, so that a database is opening or open (false: refused).
func (d *Database) Configured() bool { return d.sh != nil }

// Close lets this instance's hold go; the connection is closed when no instance of the process uses it any more (one
// still opening is closed as soon as it has opened).
func (d *Database) Close() {
	if d.sh == nil || d.released {
		return
	}
	d.released = true
	p := sharedDBs
	p.mu.Lock()
	defer p.mu.Unlock()
	d.sh.refs--
	if d.sh.refs > 0 {
		return
	}
	if p.m[d.sh.key] == d.sh {
		delete(p.m, d.sh.key)
	}
	d.sh.mu.Lock()
	defer d.sh.mu.Unlock()
	if d.sh.db != nil {
		_ = d.sh.db.Close()
		d.sh.db = nil
	}
}

func (d *Database) engineName() string {
	if d.cfg.Engine == "" {
		return string(db.SQLite)
	}
	return string(d.cfg.Engine)
}

// where is the file, or the server and database name (never the user or the password).
func (d *Database) where() string {
	if d.engineName() == string(db.SQLite) {
		return d.cfg.SQLitePath
	}
	host := d.cfg.Host
	if d.cfg.Port != 0 {
		host += ":" + strconv.Itoa(d.cfg.Port)
	}
	return host + "/" + d.cfg.Database
}

// Status is what the Configuration page shows of the database (resource GET /connections).
type Status struct {
	Engine string `json:"engine"`
	Where  string `json:"where"`
	// SchemaVersion is the highest migration applied; 0 when the database isn't reachable
	SchemaVersion int  `json:"schemaVersion"`
	OK            bool `json:"ok"`
	// Opening: the instance has just started and is still connecting and migrating
	Opening bool   `json:"opening,omitempty"`
	Message string `json:"message,omitempty"`
}

// Check pings the database and reads its schema version.
func (d *Database) Check(ctx context.Context) Status {
	c := Status{Engine: d.engineName(), Where: d.where()}
	if d.parseErr != nil {
		c.Message = d.parseErr.Error()
		return c
	}
	d.sh.mu.Lock()
	handle, err, done := d.sh.db, d.sh.err, d.sh.done
	d.sh.mu.Unlock()
	switch {
	case !done:
		c.Opening = true
		return c
	case err != nil:
		c.Message = err.Error()
		return c
	case handle == nil:
		c.Message = "the database is closed"
		return c
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := handle.Ping(ctx); err != nil {
		c.Message = err.Error()
		return c
	}
	v, err := handle.SchemaVersion(ctx)
	if err != nil {
		c.Message = err.Error()
		return c
	}
	c.OK, c.SchemaVersion = true, v
	return c
}
