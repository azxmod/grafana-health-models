package evaluator

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
)

// stateStore is a fakeStore that also keeps the current states.
type stateStore struct {
	*fakeStore
	states map[string]custom.EntityStatus
	at     time.Time
	saves  int
	kept   [][]string
}

func (s *stateStore) SaveStates(_ context.Context, _ string, at time.Time, st map[string]custom.EntityStatus) error {
	s.states, s.at = st, at
	s.saves++
	return nil
}

func (s *stateStore) LoadStates(context.Context, string) (map[string]custom.EntityStatus, time.Time, bool, error) {
	return s.states, s.at, s.states != nil, nil
}

func (s *stateStore) KeepStates(_ context.Context, models []string) error {
	s.kept = append(s.kept, models)
	return nil
}

func newStateFixture(t *testing.T) (*evalFixture, *stateStore) {
	t.Helper()
	store := &stateStore{fakeStore: &fakeStore{}}
	f := newEvalFixture(t, store.fakeStore)
	f.ev.store = store
	return f, store
}

// An evaluator that doesn't run serves the states the one that does saved, until they are older than StatesStaleAfter.
func TestStatesFromTheStoreWhileFresh(t *testing.T) {
	holder, store := newStateFixture(t)
	holder.value = 2
	holder.step()
	if store.states["shop"].State != "Unhealthy" {
		t.Fatalf("saved = %+v", store.states)
	}

	replica, _ := newStateFixture(t)
	replica.ev.store = store
	replica.now = holder.now.Add(StatesStaleAfter)
	if st, err := replica.ev.States(context.Background(), "shop"); err != nil || st["web"].State != "Unhealthy" {
		t.Errorf("fresh = %+v, %v", st, err)
	}
	replica.now = holder.now.Add(StatesStaleAfter + time.Second)
	if _, err := replica.ev.States(context.Background(), "shop"); !errors.Is(err, custom.ErrNotReady) {
		t.Errorf("stale: %v", err)
	}
	// The Configuration page's last evaluation on an instance that doesn't evaluate is the saved states' time
	replica.now = holder.now.Add(time.Minute)
	st := replica.ev.Status(context.Background())
	if st.LastEvaluation == nil || !st.LastEvaluation.Equal(holder.now) || len(st.Models) != 1 || !st.Models[0].Ready {
		t.Errorf("status = %+v", st)
	}
}

// Unchanged states are saved again only every statesRefresh; changed ones at once.
func TestStatesAreSavedWhenChangedAndEveryRefresh(t *testing.T) {
	f, store := newStateFixture(t)
	f.value = 2
	f.step()
	first := store.saves
	if first == 0 {
		t.Fatal("not saved")
	}
	f.now = f.now.Add(5 * time.Second) // nothing ran, nothing changed
	f.step()
	if store.saves != first {
		t.Errorf("saved again after 5 s without a change: %d → %d", first, store.saves)
	}
	f.now = f.now.Add(statesRefresh)
	f.step()
	if store.saves == first {
		t.Error("not saved again after the refresh time")
	}
	before := store.saves
	f.value = 0
	f.now = f.now.Add(time.Minute) // the signal is due and changes the state
	f.step()
	if store.saves == before || store.states["web"].State != "Healthy" {
		t.Errorf("a change was not saved: %d → %d, %+v", before, store.saves, store.states["web"])
	}
}

// The saved states of models the evaluator doesn't load are forgotten once, when the set is first known.
func TestSavedStatesOfRemovedModelsAreKept(t *testing.T) {
	f, store := newStateFixture(t)
	f.value = 2
	f.step()
	f.now = f.now.Add(time.Minute)
	f.step()
	if len(store.kept) != 1 || len(store.kept[0]) != 1 || store.kept[0][0] != "shop" {
		t.Errorf("KeepStates calls = %v", store.kept)
	}
}

// The first round after a start has no ready model, and the latest result of a signal still shows in its history.
func TestSignalHistoryHasTheLatestResultBeforeTheModelIsReady(t *testing.T) {
	f, _ := newStateFixture(t)
	f.value = 2
	f.ev.store.(*stateStore).fakeStore.unreadable = true // the previous states can't be read: the model isn't ready
	f.step()
	if _, err := f.ev.States(context.Background(), "shop"); err == nil {
		t.Fatal("the model is ready")
	}
	f.ev.store.(*stateStore).fakeStore.unreadable = false // the history can be read; the model is still in its first round
	pts, err := f.ev.SignalHistory(context.Background(), "shop", "web", "latency", f.now.Add(-time.Hour), f.now.Add(time.Minute))
	if err != nil || len(pts) == 0 || pts[len(pts)-1].Value == nil || *pts[len(pts)-1].Value != 2 {
		t.Errorf("points = %+v, %v", pts, err)
	}
}
