package db

import (
	"context"
	"testing"
	"time"
)

func TestGroupSyncReplacesAndKeeps(t *testing.T) {
	ctx := context.Background()
	d := openFacts(t)
	at := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	if _, ok, err := d.GroupSyncOf(ctx, "7"); ok || err != nil {
		t.Fatalf("empty = %v, %v; want none", ok, err)
	}
	for _, team := range []string{"7", "8"} {
		if err := d.PutGroupSync(ctx, team, GroupSync{At: at, Group: "g", Added: 2}); err != nil {
			t.Fatal(err)
		}
	}
	want := GroupSync{At: at.Add(time.Minute), Group: "g", Kept: []string{"ann"}, Err: "boom"}
	if err := d.PutGroupSync(ctx, "7", want); err != nil {
		t.Fatal(err)
	}
	got, ok, err := d.GroupSyncOf(ctx, "7")
	if err != nil || !ok || !got.At.Equal(want.At) || got.Err != "boom" || len(got.Kept) != 1 || got.Kept[0] != "ann" || got.Added != 0 {
		t.Fatalf("7 = %+v, %v, %v; want the second put", got, ok, err)
	}
	if err := d.KeepGroupSyncs(ctx, []string{"7"}); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := d.GroupSyncOf(ctx, "8"); ok {
		t.Error("8 no longer syncs: its result should be gone")
	}
	if _, ok, _ := d.GroupSyncOf(ctx, "7"); !ok {
		t.Error("7 stays")
	}
}
