package db

import (
	"context"
	"testing"
	"time"
)

func TestSnapshotsReplaceAndKeep(t *testing.T) {
	ctx := context.Background()
	d := openFacts(t)
	at := time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC)
	if _, ok, err := d.Snapshot(ctx, "model", "m1"); ok || err != nil {
		t.Fatalf("empty = %v, %v; want none", ok, err)
	}
	for _, s := range []Snapshot{
		{Kind: "models", Body: "[1]", ReadAt: at},
		{Kind: "model", Model: "m1", Body: "one", ReadAt: at},
		{Kind: "model", Model: "m2", Body: "two", ReadAt: at},
		{Kind: "model", Model: "m1", Body: "one again", ReadAt: at.Add(time.Minute)},
	} {
		if err := d.SaveSnapshot(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	got, ok, err := d.Snapshot(ctx, "model", "m1")
	if err != nil || !ok || got.Body != "one again" || !got.ReadAt.Equal(at.Add(time.Minute)) {
		t.Fatalf("m1 = %+v, %v, %v; want the second save", got, ok, err)
	}
	if err := d.KeepSnapshots(ctx, "model", []string{"m1"}); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := d.Snapshot(ctx, "model", "m2"); ok {
		t.Error("m2 is not listed any more: its snapshot should be gone")
	}
	if _, ok, _ := d.Snapshot(ctx, "models", ""); !ok {
		t.Error("the list is another kind and stays")
	}
	if err := d.SaveSnapshot(ctx, Snapshot{Model: "m"}); err == nil {
		t.Error("a snapshot without kind or time should be refused")
	}
}
