package notify

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
)

// An instance that lost the state (a second Grafana's lease on the database, a deploy's overlap) refuses to post, and
// posts again once it took the state back from the other holder, which stopped renewing.
func TestPostingResumesAfterTheStateIsTakenBack(t *testing.T) {
	file := filepath.Join(t.TempDir(), "state")
	st := state.Open(state.Use(statetest.At(file)))
	statetest.Holding(t, st)
	f := &fakeBot{}
	n := instanceOn(st, f)
	sendAll(t, n, card.Payload{Alerts: []card.Alert{alert("firing", "Degraded")}})

	// The lease is gone (another instance took it and released it); this one finds out on its next write. The takeover
	// of a lease that expires is in the state package's tests
	if _, err := statetest.At(file).SQL().Exec("DELETE FROM hm_lease"); err != nil {
		t.Fatal(err)
	}
	unhealthy := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	if err := n.send(context.Background(), unhealthy, card.GraphImage{}, nil); err == nil {
		t.Fatal("posted without the state")
	}
	if st.Holding() || st.Lost() == "" {
		t.Fatalf("holding %v, lost %q", st.Holding(), st.Lost())
	}
	<-st.Lapsed()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := st.Run(ctx); err != nil {
		t.Fatal(err)
	}
	f.Calls = nil
	sendAll(t, n, unhealthy)
	if len(f.Calls) == 0 || f.Calls[0] != notifytest.PutCard1 || f.Posts != 1 {
		t.Errorf("calls = %v; want the first card updated, no second card", f.Calls)
	}
	st.Release()
}
