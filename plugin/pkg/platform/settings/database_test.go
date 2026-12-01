package settings

import (
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
)

func TestParseDatabase(t *testing.T) {
	t.Run("SQLite at the path", func(t *testing.T) {
		cfg, err := Database([]byte(`{"database":{"sqlitePath":" /data/hm.db "}}`), nil)
		if err != nil || cfg.Engine != "" || cfg.SQLitePath != "/data/hm.db" {
			t.Errorf("%+v, %v", cfg, err)
		}
	})
	t.Run("provisioned from empty environment variables", func(t *testing.T) {
		js := `{"database":{"engine":"","sqlitePath":"/data/hm.db","host":"","port":"","name":"","user":"","sslMode":""}}`
		cfg, err := Database([]byte(js), map[string]string{"databasePassword": ""})
		if err != nil || cfg.Engine != "" || cfg.Port != 0 {
			t.Errorf("%+v, %v", cfg, err)
		}
	})
	t.Run("PostgreSQL with the port as text", func(t *testing.T) {
		js := `{"database":{"engine":" Postgres ","host":"h","port":"5433","name":"hm","user":"u","sslMode":"require"}}`
		cfg, err := Database([]byte(js), map[string]string{"databasePassword": "pw"})
		want := db.Config{Engine: db.PostgreSQL, Host: "h", Port: 5433, Database: "hm", User: "u", Password: "pw", SSLMode: "require"}
		if err != nil || cfg != want {
			t.Errorf("%+v, %v", cfg, err)
		}
	})
	t.Run("MySQL with a numeric port and the placeholder password", func(t *testing.T) {
		js := `{"database":{"engine":"mysql","host":"h","port":3307,"name":"n","user":"u"}}`
		cfg, err := Database([]byte(js), map[string]string{"databasePassword": "-"})
		if err != nil || cfg.Port != 3307 || cfg.Password != "" {
			t.Errorf("%+v, %v", cfg, err)
		}
	})
	for name, c := range map[string]struct{ js, want string }{
		"unknown engine": {`{"database":{"engine":"oracle"}}`, "oracle"},
		"bad port":       {`{"database":{"engine":"mysql","host":"h","name":"n","user":"u","port":"x"}}`, "port"},
		"port range":     {`{"database":{"engine":"mysql","host":"h","name":"n","user":"u","port":70000}}`, "port"},
		"missing host":   {`{"database":{"engine":"postgres","name":"n","user":"u"}}`, "needs a host"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Database([]byte(c.js), nil)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("error %v, want one with %q", err, c.want)
			}
		})
	}
	t.Run("no path and no server: no database", func(t *testing.T) {
		if _, err := Database(nil, nil); err == nil || !strings.Contains(err.Error(), "none is set up") {
			t.Errorf("error %v", err)
		}
	})
}
