package azurehm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

const snapModel = "/subscriptions/00000000-0000-0000-0000-000000000001/resourceGroups/rg-test/providers/Microsoft.CloudHealth/healthmodels/shop"

type fakeSnapshots struct {
	stored map[string]healthmodels.StoredSnapshot // kind + "|" + model
	err    error
	asked  []string
}

func (f *fakeSnapshots) Snapshot(_ context.Context, kind, model string) (healthmodels.StoredSnapshot, bool, error) {
	f.asked = append(f.asked, kind+"|"+model)
	s, ok := f.stored[kind+"|"+model]
	return s, ok, f.err
}

func (f *fakeSnapshots) put(t *testing.T, kind, model string, v any, at time.Time) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if f.stored == nil {
		f.stored = map[string]healthmodels.StoredSnapshot{}
	}
	f.stored[kind+"|"+model] = healthmodels.StoredSnapshot{Body: b, ReadAt: at}
}

func snapshotFixture(t *testing.T, now time.Time) (*Service, *fakeSnapshots, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, "the viewer asked Azure", http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	svc.now = func() time.Time { return now }
	snaps := &fakeSnapshots{}
	snaps.put(t, healthmodels.SnapshotModels, "", []healthmodels.Model{{ID: snapModel}}, now) // the datasource's own list has the model
	svc.SetSnapshots(snaps)
	return svc, snaps, &calls
}

func snapshotOfShop() healthmodels.ModelSnapshot {
	var web healthmodels.Entity
	web.Name = "web"
	web.Properties.HealthState = "Degraded"
	web.Properties.SignalGroups.AzureResource = &struct {
		AzureResourceID string                       `json:"azureResourceId"`
		Signals         []healthmodels.Signal        `json:"signals"`
		ResourceHealth  *healthmodels.ResourceHealth `json:"resourceHealth"`
	}{Signals: []healthmodels.Signal{{Name: "latency", SignalDefinitionName: "def"}}}
	web.Properties.SignalGroups.AzureResource.Signals[0].Status.HealthState = "Degraded"
	var rel healthmodels.Relationship
	rel.Name = "r1"
	rel.Properties.ParentEntityName, rel.Properties.ChildEntityName = "shop", "web"
	return healthmodels.ModelSnapshot{Entities: []healthmodels.Entity{web}, Relationships: []healthmodels.Relationship{rel}}
}

// The reads answer from the poll's snapshot: no request reaches Azure, a viewer's signal definitions aren't read, and
// the entity, the relationships and the model list come from the same store.
func TestReadsAnswerFromTheSnapshot(t *testing.T) {
	now := time.Date(2026, 11, 21, 9, 0, 30, 0, time.UTC)
	svc, snaps, calls := snapshotFixture(t, now)
	snaps.put(t, healthmodels.SnapshotModel, snapModel, snapshotOfShop(), now.Add(-20*time.Second))
	snaps.put(t, healthmodels.SnapshotModels, "", []healthmodels.Model{{ID: snapModel, Name: "shop"}}, now.Add(-20*time.Second))
	ctx := context.Background()

	es, err := svc.Entities(ctx, snapModel)
	if err != nil || len(es) != 1 || es[0].Properties.HealthState != "Degraded" {
		t.Fatalf("entities = %+v, %v; want the snapshot's", es, err)
	}
	e, err := svc.Entity(ctx, snapModel, "web")
	if err != nil || e.Properties.SignalGroups.AzureResource.Signals[0].Status.HealthState != "Degraded" {
		t.Fatalf("entity = %+v, %v", e, err)
	}
	if err := svc.WithDefinitions(ctx, snapModel, e); err != nil {
		t.Errorf("definitions: %v; want none read for a snapshot's entity", err)
	}
	rels, err := svc.Relationships(ctx, snapModel)
	if err != nil || len(rels) != 1 || rels[0].Properties.ChildEntityName != "web" {
		t.Fatalf("relationships = %+v, %v", rels, err)
	}
	models, err := svc.Models(ctx)
	if err != nil || len(models) != 1 || models[0].Name != "shop" {
		t.Fatalf("models = %+v, %v", models, err)
	}
	if at, ok := svc.ReadAt(ctx, snapModel); !ok || !at.Equal(now.Add(-20*time.Second)) {
		t.Errorf("read at = %v, %v; want the poll's time", at, ok)
	}
	if n := calls.Load(); n != 0 {
		t.Errorf("%d requests reached Azure", n)
	}
	// Reads do not change what the next one sees
	es[0].Properties.HealthState = "Healthy"
	if again, _ := svc.Entities(ctx, snapModel); again[0].Properties.HealthState != "Degraded" {
		t.Error("a reader's change leaked into the next read")
	}
}

// A model's states are Unknown once the poll hasn't renewed its snapshot for SnapshotStaleAfter, signals included.
func TestStaleSnapshotIsUnknown(t *testing.T) {
	now := time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC)
	svc, snaps, _ := snapshotFixture(t, now)
	snaps.put(t, healthmodels.SnapshotModel, snapModel, snapshotOfShop(), now.Add(-healthmodels.SnapshotStaleAfter-time.Second))
	es, err := svc.Entities(context.Background(), snapModel)
	if err != nil || es[0].Properties.HealthState != "Unknown" || es[0].Properties.SignalGroups.AzureResource.Signals[0].Status.HealthState != "Unknown" {
		t.Fatalf("entities = %+v, %v; want every state Unknown", es, err)
	}
	snaps.put(t, healthmodels.SnapshotModel, snapModel, snapshotOfShop(), now.Add(-healthmodels.SnapshotStaleAfter+time.Second))
	if es, _ = svc.Entities(context.Background(), snapModel); es[0].Properties.HealthState != "Degraded" {
		t.Error("a snapshot within the limit shows its states")
	}
}

// The ID may be spelled otherwise than the list's (ARM IDs ignore case).
func TestSnapshotFoundWhateverTheCaseOfTheID(t *testing.T) {
	now := time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC)
	svc, snaps, _ := snapshotFixture(t, now)
	lower := "/subscriptions/00000000-0000-0000-0000-000000000001/resourcegroups/rg-test/providers/microsoft.cloudhealth/healthmodels/shop"
	snaps.put(t, healthmodels.SnapshotModel, lower, snapshotOfShop(), now)
	snaps.put(t, healthmodels.SnapshotModels, "", []healthmodels.Model{{ID: lower, Name: "shop"}}, now)
	if es, err := svc.Entities(context.Background(), snapModel); err != nil || len(es) != 1 {
		t.Fatalf("entities = %+v, %v; want the lower-case ID's snapshot", es, err)
	}
}

// Without a snapshot (not polled yet, or the app can't answer) Azure is asked.
func TestWithoutASnapshotAzureIsAsked(t *testing.T) {
	now := time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC)
	svc, snaps, calls := snapshotFixture(t, now)
	if _, err := svc.Entities(context.Background(), snapModel); err == nil {
		t.Error("the fake Azure answers 500: want its error")
	}
	if calls.Load() == 0 {
		t.Error("a model the poll hasn't seen should be read from Azure")
	}
	before := calls.Load()
	snaps.err = errors.New("no database")
	_, _ = svc.Entities(context.Background(), snapModel)
	if calls.Load() == before {
		t.Error("with the app failing, Azure should be asked")
	}
}

// When the model falls back to Azure (its snapshot gone, or an entity the poll hasn't seen), the entities read from
// Azure get their signal definitions again: the model is no longer one served from a snapshot.
func TestFallbackToAzureReadsDefinitionsAgain(t *testing.T) {
	now := time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC)
	svc, snaps, _ := snapshotFixture(t, now)
	snaps.put(t, healthmodels.SnapshotModel, snapModel, snapshotOfShop(), now)
	e, err := svc.Entity(context.Background(), snapModel, "web")
	if err != nil || svc.WithDefinitions(context.Background(), snapModel, e) != nil {
		t.Fatalf("entity from the snapshot: %v", err)
	}
	if _, ok := svc.snaps.served[snapModel]; !ok {
		t.Fatal("a snapshot's model should be marked served")
	}
	// the entity the poll hasn't seen: read from Azure (which fails here), and the model is no longer served
	_, _ = svc.Entity(context.Background(), snapModel, "new-entity")
	if _, ok := svc.snaps.served[snapModel]; ok {
		t.Error("still served after reading an entity from Azure; its definitions would not be filled in")
	}
	// the snapshot gone
	_, _ = svc.Entities(context.Background(), snapModel)
	delete(snaps.stored, healthmodels.SnapshotModel+"|"+snapModel)
	_, _ = svc.Entities(context.Background(), snapModel)
	if _, ok := svc.snaps.served[snapModel]; ok {
		t.Error("still served without a snapshot")
	}
}

// A model that this datasource's own list (its snapshot) lacks is not answered from the model's snapshot, which
// another datasource's identity read: the datasource asks Azure with its own.
func TestAModelNotInTheDatasourcesOwnListIsReadLive(t *testing.T) {
	now := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	svc, snaps, calls := snapshotFixture(t, now)
	const other = "/subscriptions/00000000-0000-0000-0000-000000000002/resourceGroups/rg-test/providers/Microsoft.CloudHealth/healthmodels/other"
	snaps.put(t, healthmodels.SnapshotModel, other, snapshotOfShop(), now)
	if _, err := svc.Entities(context.Background(), other); err == nil {
		t.Error("answered from a snapshot the datasource's list doesn't cover")
	}
	if calls.Load() == 0 {
		t.Error("Azure wasn't asked")
	}
	for _, a := range snaps.asked {
		if a == healthmodels.SnapshotModel+"|"+other {
			t.Errorf("the model's snapshot was read: %v", snaps.asked)
		}
	}
}
