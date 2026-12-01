package records

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
)

// newRecords is a store on the database in the folder at path, written without the lock.
func newRecords(path string) *Records {
	return New(state.OpenUnlocked(state.Use(statetest.At(path))))
}

// stateText is every document of the state in the database in the folder dir ("kind|key|json" lines), to look for
// what must not be in it.
func stateText(t *testing.T, dir string) string { return statetest.Text(t, dir, "") }

// kindText is the documents of one kind, in the same lines.
func kindText(t *testing.T, dir, kind string) string { return statetest.Text(t, dir, kind) }

func init() { VerifyFlushes() }
