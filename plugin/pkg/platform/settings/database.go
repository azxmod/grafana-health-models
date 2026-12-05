package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
)

// Database reads the plugin's own database from the app's settings (jsonData.database, the password in
// secureJsonData.databasePassword). An empty engine is SQLite at sqlitePath (no path: no database). The values
// provisioning leaves empty or as "-" count as not set. The error says what is wrong with the settings; the config is
// still filled in, for the status to show where.
func Database(jsonData []byte, secure map[string]string) (db.Config, error) {
	var s struct {
		Database struct {
			Engine     string `json:"engine"`
			Host       string `json:"host"`
			Port       any    `json:"port"`
			Name       string `json:"name"`
			User       string `json:"user"`
			SSLMode    string `json:"sslMode"`
			SQLitePath string `json:"sqlitePath"`
		} `json:"database"`
	}
	_ = json.Unmarshal(jsonData, &s)
	d := s.Database
	cfg := db.Config{
		Engine: db.Engine(strings.ToLower(Unset(d.Engine))), Host: Unset(d.Host), Database: Unset(d.Name),
		User: Unset(d.User), Password: Unset(secure["databasePassword"]), SSLMode: Unset(d.SSLMode),
		SQLitePath: Unset(d.SQLitePath),
	}
	var errs []error
	switch cfg.Engine {
	case "", db.SQLite, db.PostgreSQL, db.MySQL:
	default:
		errs = append(errs, fmt.Errorf("the database engine %q is none of sqlite, postgres and mysql", d.Engine))
		cfg.Engine = ""
	}
	port, err := parsePort(d.Port)
	cfg.Port = port
	if err != nil {
		errs = append(errs, err)
	}
	if cfg.Engine == "" || cfg.Engine == db.SQLite {
		if cfg.SQLitePath == "" {
			errs = append(errs, errors.New("none is set up: set the SQLite file (GRAFANA_DB_PATH) or a PostgreSQL or MySQL server (GRAFANA_DB_ENGINE and the rest)"))
		}
	} else if cfg.Host == "" || cfg.Database == "" || cfg.User == "" {
		errs = append(errs, fmt.Errorf("%s needs a host, a database name and a user", cfg.Engine))
	}
	return cfg, errors.Join(errs...)
}

// parsePort reads the port, a number or a string (provisioning passes the environment's text); empty: the engine's.
func parsePort(v any) (int, error) {
	var text string
	switch p := v.(type) {
	case nil:
		return 0, nil
	case float64:
		text = strconv.FormatFloat(p, 'f', -1, 64)
	case string:
		text = Unset(p)
	}
	if text == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < 1 || n > 65535 {
		return 0, fmt.Errorf("the database port %q is not a port number", text)
	}
	return n, nil
}
