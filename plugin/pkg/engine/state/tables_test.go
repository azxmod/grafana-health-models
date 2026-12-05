package state

import (
	"errors"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
)

func scalar(t *testing.T, d *db.DB, q string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := d.SQL().QueryRow(d.Engine().Bind(q), args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Each kind is in a table of its own.
func TestTheKindsAreInTablesOfTheirOwn(t *testing.T) {
	d := testDB(t)
	s := OpenUnlocked(Use(d))
	if err := s.Batch(
		Op{Kind: KindModel, Key: "m1", Value: note{}},
		Op{Kind: KindWindow, Key: "w1", Value: note{}},
		Op{Kind: KindTeam, Key: "7", Value: note{}},
		Op{Kind: KindCatalog, Key: "azure", Value: note{}},
		Op{Kind: KindIntent, Key: "i", Value: note{}},
		Op{Kind: KindDelivery, Key: "7/teams", Value: note{}},
	); err != nil {
		t.Fatal(err)
	}
	for _, tb := range []string{"hm_models", "hm_maintenance"} {
		if n := scalar(t, d, "SELECT COUNT(*) FROM "+tb); n != 1 {
			t.Errorf("%s has %d rows", tb, n)
		}
	}
	for _, tb := range []string{"hm_teams", "hm_resource_types", "hm_intents", "hm_deliveries"} {
		if n := scalar(t, d, "SELECT COUNT(*) FROM "+tb); n != 1 {
			t.Errorf("%s has %d rows", tb, n)
		}
	}
	// A new store reads them all back
	s2 := OpenUnlocked(Use(d))
	if got := len(s2.List(KindModel)) + len(s2.List(KindWindow)) + len(s2.List(KindTeam)) + len(s2.List(KindCatalog)); got != 4 {
		t.Errorf("read back %d documents", got)
	}
	if _, err := s.Put("nothing", "k", note{}, 0); err == nil {
		t.Error("a kind without a table was written")
	}
}

// A revision is the kind's generation at the write: it never repeats, so a save made against a document that was deleted
// and made again conflicts instead of overwriting the new one.
func TestARevisionIsNeverUsedTwice(t *testing.T) {
	d := testDB(t)
	s := OpenUnlocked(Use(d))
	first, err := s.Put(KindTeam, "7", note{"a"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(KindTeam, "7", first); err != nil {
		t.Fatal(err)
	}
	second, err := s.Put(KindTeam, "7", note{"b"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if second <= first {
		t.Fatalf("the document made again has revision %d, after %d", second, first)
	}
	if _, err := s.Put(KindTeam, "7", note{"stale"}, first); !errors.Is(err, ErrConflict) {
		t.Errorf("a save at the first revision = %v, want a conflict", err)
	}
	// Every kind counts its own writes: the generation is the latest revision
	if g, rev := scalar(t, d, "SELECT gen FROM hm_state_gen WHERE kind = 'team'"), second; g != rev {
		t.Errorf("team generation %d, latest revision %d", g, rev)
	}
	// A batch gives each of its writes a revision of its own, in order
	revs, err := s.apply([]Op{{Kind: KindTeam, Key: "8", Rev: 0, Value: note{"c"}}, {Kind: KindTeam, Key: "9", Rev: 0, Value: note{"d"}}})
	if err != nil || revs[0] != second+1 || revs[1] != second+2 {
		t.Errorf("batch revisions %v (%v), want %d and %d", revs, err, second+1, second+2)
	}
}
