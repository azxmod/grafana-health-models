package dsroute

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
)

func listFrame(partial bool, ids ...string) frames.Frame {
	f := frames.Frame{Partial: partial, Cols: map[string][]any{}}
	for _, id := range ids {
		f.Cols["value"] = append(f.Cols["value"], id)
		f.Cols["name"] = append(f.Cols["name"], "name of "+id)
		f.Cols["text"] = append(f.Cols["text"], "name of "+id+" · in 2 models")
		f.Cols["tenant"] = append(f.Cols["tenant"], "t1")
	}
	return f
}

func TestReadModelListRowsAndLookups(t *testing.T) {
	l := ReadModelList([]frames.Frame{listFrame(false, "A", "B"), listFrame(false, "a", "C")})
	if len(l.Rows) != 4 || l.Partial || l.Failed {
		t.Fatalf("got %+v", l)
	}
	if r, ok := l.Find("  b "); !ok || r.ID != "B" || r.Name != "name of B" || r.Tenant != "t1" {
		t.Fatalf("Find ignores case and space: %+v %v", r, ok)
	}
	if _, ok := l.Find("zzz"); ok {
		t.Fatal("no such model")
	}
	if d := l.Distinct(); len(d) != 3 || d[0].ID != "A" {
		t.Fatalf("a model once, the first datasource's: %+v", d)
	}
	if ids := l.IDs(); len(ids) != 4 {
		t.Fatalf("IDs: %v", ids)
	}
}

func TestReadModelListPartialAndFailed(t *testing.T) {
	// A partial frame of a datasource that answered is partial, not failed; the union's marker has no columns
	l := ReadModelList([]frames.Frame{listFrame(true, "A")})
	if !l.Partial || l.Failed {
		t.Fatalf("got %+v", l)
	}
	l = ReadModelList([]frames.Frame{listFrame(false, "A"), {Partial: true, Cols: map[string][]any{}}})
	if !l.Partial || !l.Failed {
		t.Fatalf("got %+v", l)
	}
}

func TestReadModelListUnjudged(t *testing.T) {
	f := listFrame(false, "A")
	f.Unjudged = []string{" Model-X "}
	l := ReadModelList([]frames.Frame{f})
	if !l.Unjudged("model-x") || l.Unjudged("A") {
		t.Fatalf("got %+v", l)
	}
}
