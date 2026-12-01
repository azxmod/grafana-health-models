package models

import (
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
)

// A model whose own source could not list completely (it answered empty, or left a definition out) is not stamped,
// while another source lists models; nor is an old stamp acted on.
func TestAModelItsSourceCannotJudgeIsNotStampedOrRemoved(t *testing.T) {
	m, _ := pruneFixture(t)
	now := time.Now()
	f := frame(false, [2]string{"custom/shop", ""})
	f.Unjudged = []string{"custom/gone"}
	m.ApplyPruning([]frames.Frame{f}, now)
	if m.Ops.Get().Models["custom/gone"].MissingSince != nil {
		t.Error("stamped although its source could not judge")
	}
	// Stamped while the source could judge, then it could not: 30 days later it is still there
	f.Unjudged = nil
	m.ApplyPruning([]frames.Frame{f}, now)
	f.Unjudged = []string{"custom/gone"}
	m.ApplyPruning([]frames.Frame{f}, now.Add(31*24*time.Hour))
	if _, ok := m.Ops.Get().Models["custom/gone"]; !ok {
		t.Error("removed on a list its source could not vouch for")
	}
}
