package customeval

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

// A second replica never evaluates (it doesn't hold the state) and answers from the database, with the same states,
// signal values and history as the one that does; what the holder stops evaluating stays readable for the next.
func TestReplicaReadsTheHoldersStates(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(custom.DirEnv, dir)
	writeModel(t, dir)
	fake := &fakeAnnotations{reply: `{"results":{"A":{"status":200,"frames":[{"schema":{"fields":[{"type":"time"},{"type":"number"}]},
		"data":{"values":[[1],[9]]}}]}}}`}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	c := grafana.NewClient(srv.URL, "t", srv.Client())
	open := testDB(t)
	holder, replica := New(custom.New(dir), c, nil, open), New(custom.New(dir), c, nil, open)
	ctx := context.Background()

	if _, err := replica.States(ctx, "shop"); !errors.Is(err, custom.ErrNotReady) {
		t.Fatalf("before the holder evaluated: %v", err)
	}
	for range 3 {
		holder.Step(ctx)
		time.Sleep(10 * time.Millisecond)
	}
	want, err := holder.States(ctx, "shop")
	if err != nil || want["shop"].State != "Unhealthy" {
		t.Fatalf("holder = %+v, %v", want, err)
	}
	got, err := replica.States(ctx, "shop")
	if err != nil || got["shop"].State != "Unhealthy" || got["web"].State != "Unhealthy" {
		t.Fatalf("replica = %+v, %v", got, err)
	}
	if s := got["web"].Signals["latency"]; s.Value == nil || *s.Value != 9 || !s.ReportedAt.Equal(want["web"].Signals["latency"].ReportedAt) {
		t.Errorf("replica's signal = %+v; holder's %+v", s, want["web"].Signals["latency"])
	}
	if !got["web"].Changed.Equal(want["web"].Changed) {
		t.Errorf("changed = %v, want %v", got["web"].Changed, want["web"].Changed)
	}
	now := time.Now()
	start, tr, end, err := replica.EntityHistory(ctx, "shop", "web", now.Add(-time.Hour), now.Add(time.Minute))
	if err != nil || end != "Unhealthy" || len(tr) != 1 || start != "Unknown" {
		t.Errorf("replica's history = %s %v %s, %v", start, tr, end, err)
	}
	pts, err := replica.SignalHistory(ctx, "shop", "web", "latency", now.Add(-time.Hour), now.Add(time.Minute))
	if err != nil || len(pts) == 0 {
		t.Errorf("replica's signal history = %v, %v", pts, err)
	}
	// The holder stops: its own memory goes, the database still answers
	holder.Reset()
	if st, err := holder.States(ctx, "shop"); err != nil || st["shop"].State != "Unhealthy" {
		t.Errorf("after the holder stopped = %+v, %v", st, err)
	}
	// A model the app doesn't have is an error on a replica as on the holder
	if _, err := replica.States(ctx, "nope"); err == nil || errors.Is(err, custom.ErrNotReady) {
		t.Errorf("unknown model: %v", err)
	}
}
