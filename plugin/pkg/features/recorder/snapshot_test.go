package recorder

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/db/dbtest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

func TestSnapshotResource(t *testing.T) {
	d := dbtest.DB(t)
	mux := http.NewServeMux()
	RegisterSnapshots(mux, func() (*db.DB, error) { return d, nil })
	get := func(q string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/snapshot?"+q, nil))
		return w
	}
	if w := get("kind=model&model=m"); w.Code != http.StatusNotFound {
		t.Errorf("nothing stored: %d, want 404", w.Code)
	}
	if w := get("model=m"); w.Code != http.StatusBadRequest {
		t.Errorf("without a kind: %d, want 400", w.Code)
	}
	_ = d.SaveSnapshot(context.Background(), db.Snapshot{Kind: "model", Model: "m", Body: `{"entities":[]}`, ReadAt: t0})
	var r SnapshotReply
	w := get("kind=model&model=m")
	if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil || w.Code != 200 || string(r.Body) != `{"entities":[]}` || !r.ReadAt.Equal(t0) {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}

// A round stores the source's snapshot of the model and of the list, and forgets the models the list lost.
func TestRoundStoresTheSnapshots(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.src.snapshot = []byte(`{"v":1}`)
	f.src.models = []string{"shop", "old"}
	if err := f.d.SaveSnapshot(ctx, db.Snapshot{Kind: healthmodels.SnapshotModel, Model: "old", Body: "stale", ReadAt: t0.Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	f.round(t)
	got, ok, err := f.d.Snapshot(ctx, healthmodels.SnapshotModel, "shop")
	if err != nil || !ok || got.Body != `{"v":1}` || !got.ReadAt.Equal(t0) {
		t.Fatalf("model snapshot = %+v, %v, %v; want the source's body read at the round's time", got, ok, err)
	}
	if l, ok, _ := f.d.Snapshot(ctx, healthmodels.SnapshotModels, "ds"); !ok || l.Body != `{"v":1}` {
		t.Errorf("list snapshot = %+v, %v", l, ok)
	}
	f.src.models = []string{"shop"}
	f.now = f.now.Add(time.Minute)
	f.round(t)
	if _, ok, _ := f.d.Snapshot(ctx, healthmodels.SnapshotModel, "old"); ok {
		t.Error("a model the list lost keeps its snapshot")
	}
	if got, _, _ := f.d.Snapshot(ctx, healthmodels.SnapshotModel, "shop"); !got.ReadAt.Equal(t0.Add(time.Minute)) {
		t.Errorf("read at = %v; want the second round's", got.ReadAt)
	}
}

// A model that can't be read keeps its last snapshot (it ages) and is reported as a failing read, which is tried
// again every round.
func TestFailedReadKeepsTheSnapshotAndIsTriedEveryRound(t *testing.T) {
	f := newFixture(t)
	f.src.snapshot = []byte(`{"v":1}`)
	f.round(t)
	f.src.fail = errors.New("429")
	for range 8 {
		f.now = f.now.Add(time.Minute)
		f.round(t)
	}
	fail := f.rec.Failing()["shop"]
	if !fail.Read || fail.Rounds != 8 {
		t.Fatalf("failing = %+v; want the read, 8 rounds", fail)
	}
	if f.src.listings != 9 {
		t.Errorf("%d reads; want one every round", f.src.listings)
	}
	if got, ok, _ := f.d.Snapshot(context.Background(), healthmodels.SnapshotModel, "shop"); !ok || !got.ReadAt.Equal(t0) {
		t.Errorf("snapshot = %+v, %v; want the first round's kept", got, ok)
	}
	f.src.fail = nil
	f.now = f.now.Add(time.Minute)
	f.round(t)
	if len(f.rec.Failing()) != 0 {
		t.Errorf("failing after a good read: %+v", f.rec.Failing())
	}
}

// A history copy that fails backs off the copy only: the model is read and its snapshot stored every minute.
func TestFailingHistoryCopyDoesNotBackOffTheSnapshot(t *testing.T) {
	f := newFixture(t)
	f.src.snapshot = []byte(`{"v":1}`)
	f.src.historyFail = errors.New("throttled")
	for i := range 5 {
		f.now = t0.Add(time.Duration(i) * time.Minute)
		f.round(t)
		got, ok, err := f.d.Snapshot(context.Background(), healthmodels.SnapshotModel, "shop")
		if err != nil || !ok || !got.ReadAt.Equal(f.now) {
			t.Fatalf("round %d: snapshot %+v, %v, %v; want one read at %v", i, got, ok, err, f.now)
		}
	}
	if fail := f.rec.Failing()["shop"]; fail.Read || fail.Rounds == 0 {
		t.Errorf("failing = %+v; want the history copy", fail)
	}
	// the history's copy waited out its back-off between failures: fewer tries than rounds
	if tries := len(f.src.entityReads); tries >= 5*2 {
		t.Errorf("%d history reads in 5 rounds; the copy should back off", tries)
	}
}

// A round that lacks a datasource's answer keeps the snapshots of models and datasources the lists don't have.
func TestAnIncompleteListForgetsNothing(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.src.snapshot = []byte(`{"v":1}`)
	f.src.models = []string{"shop"}
	f.src.incomplete = true
	if err := f.d.SaveSnapshot(ctx, db.Snapshot{Kind: healthmodels.SnapshotModel, Model: "other", Body: "kept", ReadAt: t0}); err != nil {
		t.Fatal(err)
	}
	if err := f.d.SaveSnapshot(ctx, db.Snapshot{Kind: healthmodels.SnapshotModels, Model: "failing-ds", Body: "kept", ReadAt: t0}); err != nil {
		t.Fatal(err)
	}
	f.round(t)
	if _, ok, _ := f.d.Snapshot(ctx, healthmodels.SnapshotModel, "other"); !ok {
		t.Error("a model's snapshot was forgotten by a round that lacked a datasource")
	}
	if _, ok, _ := f.d.Snapshot(ctx, healthmodels.SnapshotModels, "failing-ds"); !ok {
		t.Error("a datasource's list was forgotten by a round that lacked it")
	}
}
