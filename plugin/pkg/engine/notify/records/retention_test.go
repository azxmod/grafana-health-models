package records

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
)

func cardRows(t *testing.T, dir string) string { return statetest.Text(t, dir, "card") }

// Records is the one place that forgets: a card closed past the records' retention is dropped from memory and its
// document deleted with the next save, and it is not written again by a later one.
func TestACardPastTheRecordsRetentionIsDeletedAndNotWrittenAgain(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	r := newRecords(dir)
	old := time.Now().Add(-100 * 24 * time.Hour)
	if err := r.Put("old", Card{Resolved: true, At: old}); err != nil {
		t.Fatal(err)
	}
	if err := r.Put("open", Card{At: old}); err != nil {
		t.Fatal(err)
	}
	if err := r.Put("new", Card{Resolved: true, At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if got := cardRows(t, dir); strings.Contains(got, "|old|") || !strings.Contains(got, "|open|") || !strings.Contains(got, "|new|") {
		t.Fatalf("cards after the saves:\n%s", got)
	}
	// Later saves, and a restart, don't bring it back
	if err := r.Put("another", Card{At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	again := newRecords(dir)
	if _, ok := again.cards["old"]; ok || len(again.cards) != 3 {
		t.Errorf("cards after a restart: %v", again.cards)
	}
	if got := cardRows(t, dir); strings.Contains(got, "|old|") {
		t.Errorf("the old card is back:\n%s", got)
	}
}

// A records retention longer than 30 days keeps the closed cards that long; 0 keeps them forever.
func TestTheRecordsRetentionDecidesHowLongAClosedCardIsKept(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	r := newRecords(dir)
	r.SetRetention(120*24*time.Hour, DefaultHistoryRetention)
	if err := r.Put("c", Card{Resolved: true, At: time.Now().Add(-100 * 24 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if got := cardRows(t, dir); !strings.Contains(got, "|c|") {
		t.Fatalf("a card closed 100 days ago with a 120 day retention is gone:\n%s", got)
	}
	r.SetRetention(60*24*time.Hour, DefaultHistoryRetention)
	if err := r.Put("d", Card{At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if got := cardRows(t, dir); strings.Contains(got, "|c|") {
		t.Errorf("a card closed 100 days ago with a 60 day retention is kept:\n%s", got)
	}
	r.SetRetention(0, 0)
	if err := r.Put("e", Card{Resolved: true, At: time.Now().Add(-1000 * 24 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if got := cardRows(t, dir); !strings.Contains(got, "|e|") {
		t.Errorf("forever deleted a card:\n%s", got)
	}
}

// Ended windows go with the history's retention, ended mutes and old deliveries with the records'.
func TestWindowsMutesAndDeliveriesAreForgottenByTheirRetentions(t *testing.T) {
	r := newRecords(filepath.Join(t.TempDir(), "state"))
	now := time.Now()
	r.mu.Lock()
	r.windows["old"] = func() Window { w := Window{}; w.End = now.Add(-500 * 24 * time.Hour); return w }()
	r.windows["recent"] = func() Window { w := Window{}; w.End = now.Add(-100 * 24 * time.Hour); return w }()
	r.mutes["gone"] = Mute{Ended: true, Muted: card.Muted{Until: now.Add(-100 * 24 * time.Hour)}}
	r.mutes["early"] = Mute{Ended: true}
	r.deliveries = map[string]map[string]Delivery{"1": {"teams": {At: now.Add(-100 * 24 * time.Hour)}}, "2": {"teams": {At: now}}}
	r.forgetOver(now)
	left := len(r.windows) == 1 && len(r.mutes) == 1 && len(r.deliveries) == 1
	_, recent := r.windows["recent"]
	_, early := r.mutes["early"]
	_, two := r.deliveries["2"]
	r.mu.Unlock()
	if !left || !recent || !early || !two {
		t.Errorf("windows %v, mutes %v, deliveries %v", r.windows, r.mutes, r.deliveries)
	}
}
