package notify

import (
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
)

// newRecords is a store on the database in the folder at path, written without the lock ("": its own memory).
func newRecords(path string) *records.Records {
	return records.New(state.OpenUnlocked(state.Use(statetest.At(path))))
}
