package db

import (
	"context"
	"testing"
	"time"
)

func TestAlertEventsFiredIn(t *testing.T) {
	ctx := context.Background()
	d, err := Open(ctx, sqliteConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	t0 := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	add := func(model string, fired time.Time, key string) {
		t.Helper()
		if err := d.AddAlertEvent(ctx, AlertEvent{Model: model, Entity: "Checkout", Fired: fired, Key: key, At: fired.Add(time.Minute), Kind: "k", Detail: "{}"}); err != nil {
			t.Fatal(err)
		}
	}
	add("m", t0, "a")
	add("m", t0.Add(30*time.Minute), "b")
	add("m", t0.Add(48*time.Hour), "c") // after the range
	add("other", t0, "d")               // another model
	add("m", time.Time{}, "e")          // no fired time
	got, err := d.AlertEventsFiredIn(ctx, "m", t0.Add(-time.Hour), t0.Add(time.Hour))
	if err != nil || len(got) != 2 || !got[0].Fired.Equal(t0) {
		t.Errorf("got %d events, %v", len(got), err)
	}
}
