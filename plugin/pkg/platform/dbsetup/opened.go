package dbsetup

import "github.com/azxmod/grafana-health-models/pkg/engine/db"

// Opened is a Database over a database that is already open, not shared and not pooled: for tests of what reads the
// handle.
func Opened(handle *db.DB) *Database {
	return &Database{sh: &sharedDB{done: true, db: handle}}
}

// Refused is a Database whose settings were refused, with the reason.
func Refused(err error) *Database {
	return &Database{parseErr: err}
}
