package state

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/kinds"
)

// gens are the generations in the table, by kind.
func gens(t *testing.T, d *db.DB) map[string]int64 {
	t.Helper()
	out := map[string]int64{}
	rows, err := d.SQL().Query("SELECT kind, gen FROM hm_state_gen")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var g int64
		if err := rows.Scan(&k, &g); err != nil {
			t.Fatal(err)
		}
		out[k] = g
	}
	return out
}

// Every kind of the registry has its table with the key column, and its row in the generations table: what a new
// kind's migration must make.
func TestEveryKindHasItsTableAndItsGeneration(t *testing.T) {
	d := testDB(t)
	g := gens(t, d)
	seen := map[string]bool{}
	for _, k := range kinds.All {
		if seen[k.Name] || seen[k.Table] {
			t.Errorf("kind %s or table %s twice in the registry", k.Name, k.Table)
		}
		seen[k.Name], seen[k.Table] = true, true
		var n int64
		if err := d.SQL().QueryRow("SELECT COUNT("+k.Key+"), COUNT(rev), COUNT(changed_at), COUNT(data) FROM "+k.Table).Scan(&n, &n, &n, &n); err != nil {
			t.Errorf("kind %s: %v", k.Name, err)
		}
		if _, ok := g[k.Name]; !ok {
			t.Errorf("kind %s has no row in hm_state_gen (its migration seeds it)", k.Name)
		}
	}
	if len(g) != len(kinds.All) {
		t.Errorf("hm_state_gen has %d rows for %d kinds", len(g), len(kinds.All))
	}
}

// A write raises the generation of the kinds it wrote by the documents it wrote of each, and no other; a refused
// write raises none.
func TestAWriteRaisesTheGenerationOfItsKindsOnly(t *testing.T) {
	d := testDB(t)
	s := OpenUnlocked(Use(d))
	before := gens(t, d)
	if err := s.Batch(
		Op{Kind: KindCard, Key: "a", Value: note{}},
		Op{Kind: KindCard, Key: "b", Value: note{}},
		Op{Kind: KindIntent, Key: "i", Value: note{}},
	); err != nil {
		t.Fatal(err)
	}
	after := gens(t, d)
	for _, k := range kinds.Names() {
		want := before[k]
		switch k {
		case KindCard:
			want += 2
		case KindIntent:
			want++
		}
		if after[k] != want {
			t.Errorf("%s: generation %d, want %d", k, after[k], want)
		}
	}
	if err := s.Batch(Op{Kind: KindTeam, Key: "7", Value: note{}}, Op{Kind: KindCard, Key: "a", Rev: 5, Value: note{}}); err == nil {
		t.Fatal("a stale revision went through")
	}
	if got := gens(t, d); got[KindTeam] != after[KindTeam] || got[KindCard] != after[KindCard] {
		t.Errorf("a refused write raised generations: %v", got)
	}
	if err := s.Delete(KindCard, "a", Any); err != nil {
		t.Fatal(err)
	}
	if got := gens(t, d); got[KindCard] != after[KindCard]+1 {
		t.Errorf("a delete left the card generation at %d", got[KindCard])
	}
}

// A replica that doesn't hold the lock reads again only the kinds whose generation moved; the version of the others
// stays, so what an owner decoded from them is kept.
func TestAReplicaReloadsOnlyTheKindsThatChanged(t *testing.T) {
	d := testDB(t)
	writer := OpenUnlocked(Use(d))
	reader := Open(Use(d)) // never runs: doesn't hold
	saved := reloadEvery
	reloadEvery = 0
	t.Cleanup(func() { reloadEvery = saved })
	versions := func() map[string]uint64 {
		out := map[string]uint64{}
		for _, k := range kinds.Names() {
			out[k] = reader.Version(k)
		}
		return out
	}
	reader.Refresh()
	start := versions()
	reader.Refresh()
	if got := versions(); !equalVersions(got, start) {
		t.Errorf("a refresh with nothing changed moved versions: %v, was %v", got, start)
	}
	if _, err := writer.Put(KindCard, "a", note{"1"}, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Put(KindTeam, "7", note{"t"}, 0); err != nil {
		t.Fatal(err)
	}
	reader.Refresh()
	got := versions()
	for _, k := range kinds.Names() {
		moved := got[k] != start[k]
		if want := k == KindCard || k == KindTeam; moved != want {
			t.Errorf("%s: moved %v, want %v", k, moved, want)
		}
	}
	if n := len(reader.List(KindCard)); n != 1 {
		t.Errorf("the replica lists %d cards", n)
	}
	// The holder's own writes move its versions, and its refresh does nothing
	before := writer.Version(KindMute)
	if _, err := writer.Put(KindMute, "g", note{}, 0); err != nil {
		t.Fatal(err)
	}
	if writer.Version(KindMute) == before {
		t.Errorf("the holder's version of mutes did not move")
	}
}

func equalVersions(a, b map[string]uint64) bool {
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// A refresh reads the database without the store's mutex: the store answers meanwhile.
func TestARefreshDoesNotHoldTheStoresMutex(t *testing.T) {
	d := testDB(t)
	s := Open(Use(d))
	reloadEvery = 0
	t.Cleanup(func() { reloadEvery = time.Second })
	inside, release := make(chan struct{}), make(chan struct{})
	s.backend = slowRefresh{Backend: s.backend, inside: inside, release: release}
	done := make(chan struct{})
	go func() { s.Refresh(); close(done) }()
	<-inside
	answered := make(chan struct{})
	go func() { _ = s.Holding(); _ = s.ReadError(); close(answered) }()
	select {
	case <-answered:
	case <-time.After(2 * time.Second):
		t.Error("the store's mutex was held across the refresh's reads")
	}
	close(release)
	<-done
}

type slowRefresh struct {
	Backend
	inside  chan struct{}
	release chan struct{}
}

func (s slowRefresh) Refresh() error {
	close(s.inside)
	<-s.release
	return s.Backend.Refresh()
}

func BenchmarkRefreshNothingChanged(b *testing.B) {
	d := testDB(b)
	w := OpenUnlocked(Use(d))
	var ops []Op
	for i := range 2000 {
		ops = append(ops, Op{Kind: KindCard, Key: string(rune('a'+i%26)) + time.Duration(i).String(), Value: note{"x"}})
	}
	if err := w.Batch(ops...); err != nil {
		b.Fatal(err)
	}
	r := Open(Use(d))
	reloadEvery = 0
	b.Cleanup(func() { reloadEvery = time.Second })
	b.Run("refresh", func(b *testing.B) {
		for range b.N {
			r.Refresh()
		}
	})
	b.Run("full load", func(b *testing.B) {
		for range b.N {
			if _, err := r.backend.Load(); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// A replica whose first read failed (the database was still opening) reads everything once it can, also the kinds whose
// generation is still 0, and has no read error until a read has worked.
func TestAReplicaThatCouldNotLoadReadsEverythingOnceItCan(t *testing.T) {
	t.Cleanup(SetReloadEvery(0))
	d := testDB(t)
	// A row written without a generation (a counter that was never raised)
	if _, err := d.SQL().Exec(d.Engine().Bind("INSERT INTO hm_teams (team_id, rev, changed_at, data) VALUES (?, ?, ?, ?)"), "7", 1, 1, `{"text":"t"}`); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	open := false
	reader := Open(Source{Key: "late-replica", DB: func() (*db.DB, error) {
		mu.Lock()
		defer mu.Unlock()
		if !open {
			return nil, errors.New("the database is still opening")
		}
		return d, nil
	}})
	if reader.ReadError() == "" {
		t.Fatal("no read error while the database is closed")
	}
	reader.Refresh()
	if reader.ReadError() == "" {
		t.Error("a refresh that read nothing cleared the read error")
	}
	mu.Lock()
	open = true
	mu.Unlock()
	reader.Refresh()
	if reader.ReadError() != "" {
		t.Errorf("read error %q after a real read", reader.ReadError())
	}
	if n, _, ok := get(t, reader, KindTeam, "7"); !ok || n.Text != "t" {
		t.Errorf("Get reads %v", n)
	}
	if got := reader.List(KindTeam); len(got) != 1 {
		t.Errorf("List reads %d teams, want the one with generation 0", len(got))
	}
}
