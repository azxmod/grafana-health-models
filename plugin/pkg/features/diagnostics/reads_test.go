package diagnostics

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
)

func readsFrame(rows ...[4]any) frames.Frame {
	f := frames.Frame{Name: "sourceReads", Cols: map[string][]any{}}
	for _, r := range rows {
		f.Cols["Source"] = append(f.Cols["Source"], r[0])
		f.Cols["Kind"] = append(f.Cols["Kind"], r[1])
		f.Cols["Over"] = append(f.Cols["Over"], float64(r[2].(int)))
		f.Cols["Slow"] = append(f.Cols["Slow"], float64(9))
		f.Cols["Failed"] = append(f.Cols["Failed"], float64(r[3].(int)))
	}
	return f
}

// A source with enough slow or failed reads in the hour gets one line naming the kinds, most first; a few don't.
func TestReadLines(t *testing.T) {
	got := readLinesOf([]frames.Frame{readsFrame(
		[4]any{"Azure Monitor health models", "Microsoft.ResourceGraph/resources", 4, 1},
		[4]any{"Azure Monitor health models", "Microsoft.CloudHealth/healthmodels/entities", 2, 0},
		[4]any{"Azure Monitor health models", "Microsoft.CloudHealth/healthmodels/relationships", 0, 0},
		[4]any{"Another source", "x", 1, 0},
	)})
	if len(got) != 1 {
		t.Fatalf("%d lines, want 1: %+v", len(got), got)
	}
	want := "Azure reads were slow or failing 7 times in the last hour: Microsoft.ResourceGraph/resources (5), Microsoft.CloudHealth/healthmodels/entities (2)"
	if got[0].What != want || got[0].Severity != sevWarning || got[0].Area != areaPlugin {
		t.Errorf("line = %+v\nwant %q", got[0], want)
	}
}

// A source whose sign-in fails gets a critical line with the reason.
func TestSignInLine(t *testing.T) {
	f := frames.Frame{Name: "sourceSignIn", Cols: map[string][]any{
		"Source": {"Azure Monitor health models"}, "Problem": {"no token within 3 s (managed identity)"}}}
	got := readLinesOf([]frames.Frame{f})
	if len(got) != 1 || got[0].Severity != sevCritical ||
		got[0].What != "Azure sign-in is not available: no token within 3 s (managed identity)" {
		t.Fatalf("lines = %+v", got)
	}
}

// With the sign-in line shown, the lines that only repeat it are dropped; other lines stay.
func TestSignInEchoesDropped(t *testing.T) {
	lines := []diagLine{
		{ID: "signin-azure", What: "Azure sign-in is not available: no token within 3 s (managed identity)"},
		{ID: "listing", What: "The models can't be listed from their source (1 time(s) in a row): Azure sign-in is not available: no token within 3 s (managed identity)"},
		{ID: "other", What: "Something else"},
		{ID: "other-source", What: "The models of Another can't be listed: Another sign-in is not available: connection refused (app registration)"},
	}
	got := withoutSignInEchoes(lines)
	if len(got) != 3 || got[0].ID != "signin-azure" || got[1].ID != "other" || got[2].ID != "other-source" {
		t.Fatalf("lines = %+v", got)
	}
	if got := withoutSignInEchoes(lines[1:]); len(got) != 3 {
		t.Errorf("without a sign-in line nothing is dropped: %+v", got)
	}
}
