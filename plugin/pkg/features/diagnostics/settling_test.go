package diagnostics

import (
	"context"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
)

// openingState is a state whose database is still opening, then holds.
type openingState struct{ opening bool }

func (s *openingState) Lost() string  { return "" }
func (s *openingState) Holding() bool { return !s.opening }
func (s *openingState) ReadError() string {
	if s.opening {
		return "the database is still opening"
	}
	return ""
}

// A read made while the database is still opening (the first page of a fresh start) is not kept: the next one, once the
// state is held, has no "No database" line.
func TestDiagnosticsDoesNotKeepTheLinesOfAStartingPlugin(t *testing.T) {
	f := newDiagFixture(t)
	st := &openingState{opening: true}
	f.a.State = st
	f.a.diag.ttl = 0 // the default
	if l := f.get(t, "Admin", ""); !hasLine(l.Lines, "no-database") {
		t.Fatalf("no No database line while opening: %+v", l.Lines)
	}
	st.opening = false
	if l := f.get(t, "Admin", ""); hasLine(l.Lines, "no-database") {
		t.Errorf("the line of the opening state was kept")
	}
	if f.reads["modelStatus"] != 2 {
		t.Errorf("the status of the starting plugin was kept: %v", f.reads)
	}
}

// The state is held, but the datasource has not read the models made through the API yet: not kept either.
func TestDiagnosticsDoesNotKeepAStatusOfModelsNotReadYet(t *testing.T) {
	f := newDiagFixture(t)
	f.a.diag.ttl = 0
	notRead := true
	f.a.Frames = func(_ context.Context, queryType string) ([]frames.Frame, error) {
		f.reads[queryType]++
		if notRead {
			return statusFrame([4]string{"api (models made through the API)", "", "custom", "the models made through the API are not read yet: no answer yet"}), nil
		}
		return statusFrame([4]string{"Owned", modelOwned, "custom", ""}), nil
	}
	if l := f.get(t, "Admin", ""); !hasLine(l.Lines, "definition-api (models made through the API)") {
		t.Fatalf("no line for the unread models: %v", lineIDs(l.Lines))
	}
	notRead = false
	if l := f.get(t, "Admin", ""); hasLine(l.Lines, "definition-api (models made through the API)") {
		t.Errorf("the status of unread models was kept")
	}
}

func hasLine(lines []diagLine, id string) bool {
	for _, l := range lines {
		if l.ID == id {
			return true
		}
	}
	return false
}
