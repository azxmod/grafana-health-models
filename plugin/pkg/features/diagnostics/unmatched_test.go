package diagnostics

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
)

// A firing alert that matches no listed model is a line for Editors and Admins, naming its entity, the model it claims
// and since when; Viewers and a model's own box don't get it.
func TestUnmatchedAlertLine(t *testing.T) {
	f := newDiagFixture(t)
	fired := time.Date(2026, 11, 28, 9, 30, 0, 0, time.UTC)
	inner := f.a.Frames
	f.a.Frames = func(ctx context.Context, queryType string) ([]frames.Frame, error) {
		if queryType != "unmatchedAlerts" {
			return inner(ctx, queryType)
		}
		return []frames.Frame{{Name: "unmatchedAlerts", Cols: map[string][]any{
			"Model": {"orders-hm"}, "Entity name": {"email-cleanup"}, "Entity": {"Email archive clean-up"},
			"Fired": {float64(fired.UnixMilli())}, "Severity": {"Sev4"}}}}, nil
	}
	var found []diagLine
	for _, l := range f.get(t, "Editor", "").Lines {
		if strings.HasPrefix(l.ID, "unmatched-alert-") {
			found = append(found, l)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d unmatched lines, want 1", len(found))
	}
	l := found[0]
	if l.Area != areaModels || l.Severity != sevError || l.ModelName != "orders-hm" || l.Entity != "Email archive clean-up" || !l.Since.Equal(fired) ||
		!strings.Contains(l.What, "orders-hm") || !strings.Contains(l.What, "{at:datetime}") {
		t.Errorf("line = %+v", l)
	}
	for _, role := range []string{"Viewer"} {
		for _, l := range f.get(t, role, "").Lines {
			if strings.HasPrefix(l.ID, "unmatched-alert-") {
				t.Errorf("%s got %+v", role, l)
			}
		}
	}
}
