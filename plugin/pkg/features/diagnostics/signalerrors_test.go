package diagnostics

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
)

func errorsFrame(rows ...[5]string) []frames.Frame {
	f := frames.Frame{Name: "signalErrors", Cols: map[string][]any{}}
	for _, r := range rows {
		f.Cols["Model"] = append(f.Cols["Model"], r[0])
		f.Cols["Entity"] = append(f.Cols["Entity"], r[1])
		f.Cols["Label"] = append(f.Cols["Label"], r[1]+" label")
		f.Cols["Signal"] = append(f.Cols["Signal"], r[2])
		f.Cols["Name"] = append(f.Cols["Name"], r[3])
		f.Cols["Error"] = append(f.Cols["Error"], r[4])
		f.Cols["ReportedAt"] = append(f.Cols["ReportedAt"], float64(time.Date(2026, 5, 4, 9, 30, 0, 0, time.UTC).UnixMilli()))
	}
	return []frames.Frame{f}
}

// A signal with an error is a Warning line for its entity whatever the entity's state, with the error for Editors only;
// one that is also stuck Unknown has one line with both facts.
func TestSignalErrorLines(t *testing.T) {
	a := New(Deps{Frames: func(context.Context, string) ([]frames.Frame, error) {
		return errorsFrame(
			[5]string{"m", "cache", "Resource health", "rh", "not supported (HTTP 422)"},
			[5]string{"m", "db", "Latency", "latency", "metrics query failed"},
		), nil
	}})
	stuck := diagLine{ID: "signal-m-db-latency", What: "The signal latency of db label has no data (Unknown) since {at:datetime}"}
	run := diagRun{full: true, rows: []statusRow{{id: "m", name: "Shop"}}}

	got := a.withSignalErrors(context.Background(), run, []diagLine{stuck})
	if len(got) != 2 {
		t.Fatalf("%d lines, want the stuck one merged and one new: %+v", len(got), got)
	}
	if !strings.Contains(got[0].What, "can't be evaluated and has no data (Unknown) since {at:datetime}: metrics query failed") {
		t.Errorf("merged line = %q", got[0].What)
	}
	l := got[1]
	if l.ID != "signal-error-m-cache-rh" || l.Severity != sevWarning || l.Area != areaEntities || l.ModelName != "Shop" || l.Link == nil || l.Link.Kind != "model" || l.At.IsZero() ||
		l.What != "The signal Resource health of cache label can't be evaluated (last evaluated {at:datetime}): not supported (HTTP 422)" {
		t.Errorf("new line = %+v", l)
	}

	// Without the right to read errors the text is left out
	run.full = false
	for _, l := range a.withSignalErrors(context.Background(), run, nil) {
		if strings.Contains(l.What, "HTTP 422") || strings.Contains(l.What, "query failed") {
			t.Errorf("error text shown to a viewer: %q", l.What)
		}
	}
	// One model asked for: the others' lines stay out
	run.only = "other"
	if got := a.withSignalErrors(context.Background(), run, nil); len(got) != 0 {
		t.Errorf("lines for another model: %+v", got)
	}
}
