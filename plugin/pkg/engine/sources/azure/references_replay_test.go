package azurehm

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/references"
)

// storedFrom is a snapshot store holding what the poll would store from the recordings: PollModels and PollModel of
// every model, as the app stores them.
func storedFrom(t *testing.T, svc *Service) *fakeSnapshots {
	t.Helper()
	ctx := context.Background()
	models, err := svc.PollModels(ctx)
	if err != nil {
		t.Fatal(err)
	}
	snaps := &fakeSnapshots{}
	snaps.put(t, healthmodels.SnapshotModels, "", models, svc.now())
	for _, m := range models {
		snap, err := svc.PollModel(ctx, m.ID)
		if err != nil {
			t.Fatal(err)
		}
		snaps.put(t, healthmodels.SnapshotModel, m.ID, snap, svc.now())
	}
	return snaps
}

// The reference index over the real Service and the poll's snapshots (the recorded test model nests its payments
// model): the nested model is used by one and not main, the nesting one is main.
func TestReferencesOverTheRecordedService(t *testing.T) {
	svc, m := newReplayService(t)
	svc.SetSnapshots(storedFrom(t, svc))
	x := references.Build(context.Background(), healthmodels.Sources{svc})
	var nested string
	for _, mod := range svc.mustModels(t) {
		if strings.HasSuffix(mod.ID, "/healthmodels/example-shop-payments") {
			nested = mod.ID
		}
	}
	if nested == "" {
		t.Fatal("the recorded list has no nested model")
	}
	if !x.Complete() {
		t.Fatal("the index is not complete")
	}
	if got := x.Count(nested); got != 1 {
		b, _ := json.Marshal(x.UsedBy(nested))
		t.Fatalf("%s used by %d (%s), want 1", nested, got, b)
	}
	if x.Main(nested) {
		t.Errorf("the nested model is main")
	}
	if !x.Main(modelOf(m)) {
		t.Errorf("the nesting model is not main")
	}
}

func (s *Service) mustModels(t *testing.T) []healthmodels.Model {
	t.Helper()
	ms, err := s.Models(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return ms
}
