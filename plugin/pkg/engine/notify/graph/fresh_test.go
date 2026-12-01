package graph

import (
	"context"
	"errors"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
)

// recordingQuerier records the queries; failFresh fails the ones that ask for fresh states.
type recordingQuerier struct {
	queries   []map[string]any
	failFresh bool
}

func (r *recordingQuerier) QueryFramesBetween(_ context.Context, q map[string]any, _, _ string) ([]frames.Frame, error) {
	r.queries = append(r.queries, q)
	if fresh, _ := q["fresh"].(bool); fresh && r.failFresh {
		return nil, errors.New("throttled")
	}
	return nil, nil
}

// An image of a firing alert asks for the source's own current states (the poll's may be a minute older than the alert);
// any other image, and the watcher's reads of the failing path, don't.
func TestImageReadsAreFreshOnlyWhenAsked(t *testing.T) {
	q := &recordingQuerier{}
	ctx := context.Background()
	_, _, _ = ReadImage(ctx, q, "m", "e", true)
	_, _, _ = ReadOwnImage(ctx, q, "m", true)
	_, _, _ = ReadImage(ctx, q, "m", "e", false)
	_, _, _ = ReadOwnImage(ctx, q, "m", false)
	_, _, _ = ReadFailing(ctx, q, "m", "e")
	for i, want := range []bool{true, true, false, false, false} {
		if got, _ := q.queries[i]["fresh"].(bool); got != want {
			t.Errorf("query %d fresh = %v, want %v", i, got, want)
		}
	}
}

// The image's read asks for the entities that depend on the entity; the watcher's read of the failing path doesn't.
func TestImageReadAsksForDependents(t *testing.T) {
	q := &recordingQuerier{}
	_, _, _ = ReadImage(context.Background(), q, "m", "e", false)
	_, _, _ = ReadFailing(context.Background(), q, "m", "e")
	if got, _ := q.queries[0]["dependents"].(bool); !got {
		t.Error("the image read has no dependents")
	}
	if _, ok := q.queries[1]["dependents"]; ok {
		t.Error("the failing path read asks for dependents")
	}
}

// A fresh read that fails is made again from the stored states: the card still gets its image and thread.
func TestFailedFreshReadFallsBackToTheStoredStates(t *testing.T) {
	q := &recordingQuerier{failFresh: true}
	for name, read := range map[string]func() error{
		"the failing path": func() error { _, _, err := ReadImage(context.Background(), q, "m", "e", true); return err },
		"the own graph":    func() error { _, _, err := ReadOwnImage(context.Background(), q, "m", true); return err },
	} {
		q.queries = nil
		if err := read(); err != nil {
			t.Errorf("%s: %v, want the stored read's answer", name, err)
		}
		if len(q.queries) != 2 {
			t.Fatalf("%s: %d queries, want the fresh one and the stored one", name, len(q.queries))
		}
		if fresh, _ := q.queries[1]["fresh"].(bool); fresh {
			t.Errorf("%s: the second read is fresh too", name)
		}
	}
}
