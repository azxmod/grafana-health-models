package maintenance

import (
	"os"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// Every save of the records is checked against what they stand for: a change that forgot to touch its record fails.
func TestMain(m *testing.M) {
	records.VerifyFlushes()
	os.Exit(m.Run())
}
