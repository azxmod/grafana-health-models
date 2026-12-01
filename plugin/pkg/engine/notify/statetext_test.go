package notify

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
)

// stateText is every document of the state in the database in the folder dir ("kind|key|json" lines), to look for
// what must not be in it.
func stateText(t *testing.T, dir string) string { return stateRows(t, dir, "") }

// kindText is the documents of one kind, in the same lines.
func kindText(t *testing.T, dir, kind string) string { return stateRows(t, dir, kind) }

func stateRows(t *testing.T, dir, kind string) string { return statetest.Text(t, dir, kind) }
