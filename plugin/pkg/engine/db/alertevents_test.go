package db

import (
	"context"
	"testing"
	"time"
)

func TestImages(t *testing.T) {
	ctx := context.Background()
	d, err := Open(ctx, sqliteConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	old := time.Now().Add(-2 * time.Hour)
	put := func(s string) string {
		id, err := d.PutImage(ctx, Image{Theme: "dark", PNG: []byte(s), Width: 2, Height: 1, Created: old})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	shown, kept, orphan := put("shown"), put("kept"), put("orphan")
	if again := put("shown"); again != shown {
		t.Fatal("the same bytes made another id")
	}
	fired := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	if err := d.AddAlertEvent(ctx, AlertEvent{Model: "m", Entity: "e", Fired: fired, Key: "fired", At: fired, Kind: "fired", Detail: "{}", ImageID: shown}); err != nil {
		t.Fatal(err)
	}
	fresh, _ := d.PutImage(ctx, Image{Theme: "dark", PNG: []byte("fresh"), Created: time.Now()})
	// An image stored again, as a card about to refer to it again does, is as new as that
	renewed := put("renewed")
	if _, err := d.PutImage(ctx, Image{Theme: "dark", PNG: []byte("renewed"), Created: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if n, err := d.PruneImages(ctx, time.Now().Add(-time.Hour), map[string]bool{kept: true}); err != nil || n != 1 {
		t.Fatalf("pruned %d %v", n, err)
	}
	for id, want := range map[string]bool{shown: true, kept: true, orphan: false, fresh: true, renewed: true} {
		if _, ok, _ := d.Image(ctx, id); ok != want {
			t.Errorf("image %s present %v, want %v", id[:6], ok, want)
		}
	}
	if evs, _ := d.AlertEvents(ctx, "m", "e", fired); len(evs) != 1 || evs[0].ImageID != shown {
		t.Fatalf("events %+v", evs)
	}
}

func TestAlertIncidentAt(t *testing.T) {
	ctx := context.Background()
	d, err := Open(ctx, sqliteConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	first := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	second := first.Add(time.Hour)
	add := func(fired time.Time, key string, at time.Time) {
		if err := d.AddAlertEvent(ctx, AlertEvent{Model: "m", Entity: "Checkout", Fired: fired, Key: key, At: at, Kind: "k", Detail: "{}"}); err != nil {
			t.Fatal(err)
		}
	}
	// Events of an alert with no fired time are no incident to join
	_ = d.AddAlertEvent(ctx, AlertEvent{Model: "m", Entity: "Checkout", Key: "z", At: first.Add(-time.Hour), Kind: "k", Detail: "{}"})
	add(first, "a", first)
	add(first, "b", first.Add(10*time.Minute))
	add(second, "a", second)
	add(second, "b", second.Add(5*time.Minute))
	for name, c := range map[string]struct {
		at   time.Time
		want time.Time
		ok   bool
	}{
		"its own fired time":        {first, first, true},
		"raised again in incident":  {first.Add(3 * time.Minute), first, true},
		"second incident re-fired":  {second.Add(time.Minute), second, true},
		"between the two incidents": {first.Add(30 * time.Minute), time.Time{}, false},
		"before any":                {first.Add(-time.Hour), time.Time{}, false},
		"no fired time":             {time.Time{}, time.Time{}, false},
	} {
		got, ok, err := d.AlertIncidentAt(ctx, "m", "checkout", c.at)
		if err != nil || ok != c.ok || !got.Equal(c.want) {
			t.Errorf("%s: %v %v %v, want %v %v", name, got, ok, err, c.want, c.ok)
		}
	}
}

func TestAlertEvents(t *testing.T) {
	ctx := context.Background()
	d, err := Open(ctx, sqliteConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	fired := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	add := func(key, kind string, at time.Time) {
		t.Helper()
		if err := d.AddAlertEvent(ctx, AlertEvent{Model: "m", Entity: "Checkout", Fired: fired, Key: key, At: at, Kind: kind, Actor: "plugin", Detail: "{}"}); err != nil {
			t.Fatal(err)
		}
	}
	add("posted", "posted", fired.Add(time.Minute))
	add("fired", "fired", fired)
	add("fired", "fired", fired.Add(time.Hour)) // a retry: the first stays
	// Another alert of the same entity
	_ = d.AddAlertEvent(ctx, AlertEvent{Model: "m", Entity: "Checkout", Fired: fired.Add(24 * time.Hour), Key: "fired", At: fired.Add(24 * time.Hour), Kind: "fired", Detail: "{}"})

	got, err := d.AlertEvents(ctx, "m", "checkout", fired.Add(500*time.Millisecond))
	if err != nil || len(got) != 2 || got[0].Kind != "fired" || got[1].Kind != "posted" || !got[0].At.Equal(fired) {
		t.Fatalf("events %+v %v", got, err)
	}
	if n, err := d.PruneAlertEvents(ctx, fired.Add(30*time.Second)); err != nil || n != 1 {
		t.Fatalf("pruned %d %v", n, err)
	}
	if got, _ := d.AlertEvents(ctx, "m", "Checkout", fired); len(got) != 1 || got[0].Kind != "posted" {
		t.Fatalf("after prune %+v", got)
	}
	if err := d.AddAlertEvent(ctx, AlertEvent{Model: "m"}); err == nil {
		t.Fatal("an event without kind, key and time was stored")
	}
}
