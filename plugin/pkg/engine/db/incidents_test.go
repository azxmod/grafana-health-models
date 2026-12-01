package db

import (
	"context"
	"testing"
	"time"
)

// incidentNumbersTest is the suite's test of the incident numbers (every engine runs it).
func incidentNumbersTest(t *testing.T, d *DB) {
	ctx := context.Background()
	a, err := d.IncidentNumber(ctx, "m1", "Checkout", t0)
	if err != nil || a == 0 {
		t.Fatalf("%d %v", a, err)
	}
	if again, _ := d.IncidentNumber(ctx, "m1", "checkout", t0); again != a {
		t.Errorf("the same incident got %d then %d", a, again)
	}
	b, _ := d.IncidentNumber(ctx, "m2", "Checkout", t0)
	c, _ := d.IncidentNumber(ctx, "m1", "Checkout", t0.Add(time.Hour))
	if b != a+1 || c != b+1 {
		t.Errorf("one running number across models and times: %d %d %d", a, b, c)
	}
	if n, _ := d.IncidentNumberOf(ctx, "m1", "CHECKOUT", t0); n != a {
		t.Errorf("lookup: %d", n)
	}
	if n, _ := d.IncidentNumberOf(ctx, "m1", "Search", t0); n != 0 {
		t.Errorf("an incident never numbered: %d", n)
	}
	in, ok, err := d.IncidentByNumber(ctx, c)
	if err != nil || !ok || in.Model != "m1" || in.Entity != "checkout" || !in.Fired.Equal(t0.Add(time.Hour)) {
		t.Errorf("by number: %+v %v %v", in, ok, err)
	}
	if _, ok, _ := d.IncidentByNumber(ctx, 99); ok {
		t.Error("found a number never made")
	}
	list, _ := d.IncidentsFiredIn(ctx, "m1", t0.Add(-time.Minute), t0.Add(2*time.Hour))
	if len(list) != 2 {
		t.Errorf("listed %d", len(list))
	}
	if n, _ := d.PruneIncidents(ctx, t0.Add(30*time.Minute)); n != 2 {
		t.Errorf("pruned %d", n)
	}
	// The key is whole seconds, the model's ID has no case, and a later alert finds the incident that began just before it
	s0 := t0.Add(24 * time.Hour)
	s, _ := d.IncidentNumber(ctx, "/Subs/M", "Search", s0.Add(250*time.Millisecond))
	if again, _ := d.IncidentNumber(ctx, "/subs/m", "search", s0.Add(900*time.Millisecond)); again != s {
		t.Errorf("a sub-second time or another case of the model made %d, want %d", again, s)
	}
	if start, ok, err := d.IncidentStartNear(ctx, "/SUBS/m", "search", s0.Add(time.Minute), 2*time.Minute); err != nil || !ok || !start.Equal(s0) {
		t.Errorf("start near: %v %v %v", start, ok, err)
	}
	if _, ok, _ := d.IncidentStartNear(ctx, "/subs/m", "search", s0.Add(5*time.Minute), 2*time.Minute); ok {
		t.Error("an incident beyond the gap was found")
	}
	// A number handed out is never made again after its row is forgotten
	if next, _ := d.IncidentNumber(ctx, "m3", "x", t0); next <= c {
		t.Errorf("number %d made again after %d", next, c)
	}
	// An incident that ended is joined by an alert that starts within the gap of its end, however long after its start
	e0 := t0.Add(48 * time.Hour)
	first, _ := d.IncidentNumber(ctx, "/Subs/M", "Orders", e0)
	if err := d.EndIncident(ctx, "/subs/m", "ORDERS", e0, e0.Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.IncidentNumber(ctx, "/subs/m", "orders", e0.Add(11*time.Minute)); got != first {
		t.Errorf("an alert 1 minute after the end made %d, want %d", got, first)
	}
	if start, ok, _ := d.IncidentStartNear(ctx, "/subs/m", "orders", e0.Add(11*time.Minute), IncidentGap); !ok || !start.Equal(e0) {
		t.Errorf("start near the end: %v %v", start, ok)
	}
	if later, _ := d.IncidentNumber(ctx, "/subs/m", "orders", e0.Add(13*time.Minute)); later == first {
		t.Error("an alert 3 minutes after the end joined the incident")
	}
	// An opening that is older than the end (the events came out of order) leaves it; a later one clears it, and then only
	// the incident's start counts
	if err := d.ReopenIncident(ctx, "/subs/m", "orders", e0, e0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := d.IncidentStartNear(ctx, "/subs/m", "orders", e0.Add(11*time.Minute), IncidentGap); !ok {
		t.Error("an opening older than the end cleared it")
	}
	if err := d.ReopenIncident(ctx, "/subs/m", "orders", e0, e0.Add(12*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := d.IncidentStartNear(ctx, "/subs/m", "orders", e0.Add(11*time.Minute), IncidentGap); ok {
		t.Error("a reopened incident was joined by the end it no longer has")
	}
	if list, _ := d.IncidentsFiredIn(ctx, "/subs/m", e0, e0); len(list) != 1 || !list[0].Ended.IsZero() {
		t.Errorf("listed %+v", list)
	}
}

// openIncidentsTest: OpenIncidents are the incidents with no end that opened within a month (every engine runs it; the month is not tested here, the prune test counts every row).
func openIncidentsTest(t *testing.T, d *DB) {
	ctx := context.Background()
	now := t0
	for _, in := range []struct {
		entity string
		fired  time.Time
	}{{"a", now.Add(-time.Hour)}, {"b", now.Add(-time.Hour)}} {
		if _, err := d.IncidentNumber(ctx, "/subs/open", in.entity, in.fired); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.EndIncident(ctx, "/subs/open", "b", now.Add(-time.Hour), now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	list, err := d.OpenIncidents(ctx, "/subs/open", now)
	if err != nil || len(list) != 1 || list[0].Entity != "a" {
		t.Errorf("open incidents %+v, %v: want a only", list, err)
	}
}

// timelineChunksTest prunes more events, images and incidents than one chunk covers (every engine runs it).
func timelineChunksTest(t *testing.T, d *DB) {
	ctx := context.Background()
	n := pruneChunk*2 + 5
	base := t0.Add(-1000 * time.Hour)
	for i := 0; i < n; i++ {
		at := base.Add(time.Duration(i) * time.Second)
		if err := d.AddAlertEvent(ctx, AlertEvent{Model: "m-chunks", Entity: "E", Fired: base, Key: at.String(), At: at, Kind: "k", Detail: "{}"}); err != nil {
			t.Fatal(err)
		}
		if _, err := d.IncidentNumber(ctx, "m-chunks", "e", base.Add(time.Duration(i)*time.Hour)); err != nil {
			t.Fatal(err)
		}
		if _, err := d.PutImage(ctx, Image{Theme: "dark", PNG: []byte(at.String()), Created: at}); err != nil {
			t.Fatal(err)
		}
	}
	cut := base.Add(time.Hour)
	if got, err := d.PruneAlertEvents(ctx, cut); err != nil || got != int64(n) {
		t.Errorf("events pruned %d of %d, %v", got, n, err)
	}
	if got, err := d.PruneImages(ctx, cut, nil); err != nil || got != int64(n) {
		t.Errorf("images pruned %d of %d, %v", got, n, err)
	}
	if got, err := d.PruneIncidents(ctx, base.Add(time.Duration(n)*time.Hour)); err != nil || got != int64(n) {
		t.Errorf("incidents pruned %d of %d, %v", got, n, err)
	}
}
