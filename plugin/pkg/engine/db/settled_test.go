package db

import (
	"context"
	"strings"
	"testing"
	"time"
)

// settledTest is the settled reads' store on every engine: windows are written whole, read by start, keyed by every part of
// the key (case-insensitively for the model, entity and signal), cut by the retention and taken with a model that is gone.
func settledTest(t *testing.T, d *DB) {
	ctx := context.Background()
	k := SettledKey{Source: "azure", Model: "/Subs/M-Settled", Entity: "Web", Signal: "Latency", Kind: "signal-history", Version: "v1"}
	day := func(n int) time.Time { return t0.Truncate(24 * time.Hour).Add(time.Duration(n) * 24 * time.Hour) }
	win := func(n int, body string) SettledWindow {
		return SettledWindow{Start: day(n), End: day(n + 1), Body: body}
	}

	if err := d.SaveSettled(ctx, k, []SettledWindow{win(0, `[1]`), win(1, `[2]`), win(2, `[]`)}, t0); err != nil {
		t.Fatal(err)
	}
	got, err := d.SettledWindows(ctx, k, day(0), day(2))
	if err != nil || len(got) != 2 || got[0].Body != `[1]` || got[1].Body != `[2]` || !got[1].End.Equal(day(2)) {
		t.Fatalf("windows starting in [d0, d2) = %+v, %v", got, err)
	}
	// The first body stays; the key is compared as the model key, the lower-cased entity and signal
	same := k
	same.Model, same.Entity, same.Signal = "/subs/m-settled ", "WEB", "latency"
	if err := d.SaveSettled(ctx, same, []SettledWindow{win(0, `[9]`)}, t0); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.SettledWindows(ctx, same, day(0), day(1)); len(got) != 1 || got[0].Body != `[1]` {
		t.Errorf("a window stored twice = %+v, want the first", got)
	}
	// Every part of the key is its own series
	for name, other := range map[string]SettledKey{
		"version": {k.Source, k.Model, k.Entity, k.Signal, k.Kind, "v2"}, "kind": {k.Source, k.Model, k.Entity, k.Signal, "annotations", k.Version},
		"signal": {k.Source, k.Model, k.Entity, "other", k.Kind, k.Version}, "source": {"custom", k.Model, k.Entity, k.Signal, k.Kind, k.Version},
		"entity": {k.Source, k.Model, "db", k.Signal, k.Kind, k.Version}, "model": {k.Source, "/subs/other", k.Entity, k.Signal, k.Kind, k.Version}} {
		if got, err := d.SettledWindows(ctx, other, day(0), day(3)); err != nil || len(got) != 0 {
			t.Errorf("another %s sees %+v, %v", name, got, err)
		}
	}
	// Limits are refused, and a window that ends before it starts
	long := k
	long.Signal = strings.Repeat("s", MaxSignalLen+1)
	if d.SaveSettled(ctx, long, []SettledWindow{win(0, `[]`)}, t0) == nil {
		t.Error("a signal name over the limit should be refused")
	}
	if d.SaveSettled(ctx, k, []SettledWindow{{Start: day(5), End: day(5), Body: `[]`}}, t0) == nil {
		t.Error("an empty window should be refused")
	}
	// A Resource Health series has a resource ID for its entity and no model
	rh := SettledKey{Source: "azure", Entity: "/subscriptions/x/resourceGroups/rg/providers/p/t/" + strings.Repeat("n", 300), Kind: "resource-health"}
	if err := d.SaveSettled(ctx, rh, []SettledWindow{win(2, `[]`)}, t0); err != nil {
		t.Fatal(err)
	}

	// The retention cuts by the window's end; a model that is gone takes its windows, a series without a model stays
	if n, err := d.PruneSettled(ctx, day(1).Add(time.Hour)); err != nil || n < 1 {
		t.Fatalf("prune before d1 = %d, %v", n, err)
	}
	if got, _ := d.SettledWindows(ctx, k, day(0), day(3)); len(got) != 2 {
		t.Errorf("after the prune = %+v, want the two windows that end after the cut", got)
	}
	if err := d.ForgetSettled(ctx, []string{"/SUBS/m-settled"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.SettledWindows(ctx, k, day(0), day(3)); len(got) != 0 {
		t.Errorf("a model that is gone left %+v", got)
	}
	if got, _ := d.SettledWindows(ctx, rh, day(0), day(3)); len(got) != 1 {
		t.Errorf("the resource's window = %+v, want it kept", got)
	}

	// The model's snapshot going takes its windows with it
	if err := d.SaveSettled(ctx, k, []SettledWindow{win(1, `[3]`)}, t0); err != nil {
		t.Fatal(err)
	}
	if err := d.SaveSnapshot(ctx, Snapshot{Kind: "model", Model: k.Model, Body: "{}", ReadAt: t0}); err != nil {
		t.Fatal(err)
	}
	if err := d.ForgetSettledOfGone(ctx, "model", nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.SettledWindows(ctx, k, day(0), day(3)); len(got) != 0 {
		t.Errorf("a model no longer listed left %+v", got)
	}
}
