package app

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
)

// stateText is every document of the state in the database in the folder dir, one after the other, to look for what
// must not be in it.
func stateText(t *testing.T, dir string) []byte {
	t.Helper()
	return []byte(statetest.Text(t, dir, ""))
}
