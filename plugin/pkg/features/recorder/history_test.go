package recorder

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/db/dbtest"
)

func TestRecordedHistoryIsTheWindowPlusTheLastBefore(t *testing.T) {
	d := dbtest.DB(t)
	ctx := context.Background()
	t0 := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	_ = d.RecordTransitions(ctx, []db.Transition{
		{Model: "m", Entity: "web", At: t0.Add(-48 * time.Hour), New: "Healthy"},
		{Model: "m", Entity: "web", At: t0.Add(-2 * time.Hour), Previous: "Healthy", New: "Degraded", Reason: "Latency"},
		{Model: "m", Entity: "web", At: t0.Add(-time.Hour), Previous: "Degraded", New: "Unhealthy"},
	})
	_ = d.SeenEntities(ctx, []db.Entity{{Model: "m", ID: "web", FirstSeen: t0.Add(-48 * time.Hour), LastSeen: t0}})
	now := t0.Add(time.Minute)

	r, err := recordedHistory(ctx, d, "m", "web", t0.Add(-90*time.Minute), t0, now)
	if err != nil || !r.Covered || r.Start != "Degraded" || len(r.Transitions) != 1 || r.Transitions[0].NewState != "Unhealthy" || r.End != "Unhealthy" {
		t.Fatalf("%+v %v", r, err)
	}
	// the reply says up to when the record is confirmed, for the reader to add the source's tail after it
	if !r.Through.Equal(t0) || !r.First.Equal(t0.Add(-48*time.Hour)) {
		t.Errorf("first %v through %v", r.First, r.Through)
	}
	// a window without a transition holds the state before it
	r, _ = recordedHistory(ctx, d, "m", "web", t0.Add(-30*time.Minute), t0, now)
	if !r.Covered || r.Start != "Unhealthy" || r.End != "Unhealthy" || len(r.Transitions) != 0 {
		t.Fatalf("%+v", r)
	}
	// from before the record starts, an entity that isn't recorded, a recorder that stopped: not covered
	if r, _ := recordedHistory(ctx, d, "m", "web", t0.Add(-72*time.Hour), t0, now); r.Covered {
		t.Error("covered from before first_seen")
	}
	if r, _ := recordedHistory(ctx, d, "m", "nobody", t0.Add(-time.Hour), t0, now); r.Covered {
		t.Error("covered for an entity never seen")
	}
	if r, _ := recordedHistory(ctx, d, "m", "web", t0.Add(-time.Hour), t0.Add(time.Hour), t0.Add(time.Hour)); r.Covered {
		t.Error("covered up to now although the recorder last saw it an hour ago")
	}
	// a range in the past needs the record only to there
	if r, _ := recordedHistory(ctx, d, "m", "web", t0.Add(-3*time.Hour), t0.Add(-2*time.Hour), t0.Add(24*time.Hour)); !r.Covered {
		t.Error("a range that ended before last_seen is covered however long ago the recorder stopped")
	}
}

func TestHistoryResource(t *testing.T) {
	d := dbtest.DB(t)
	mux := http.NewServeMux()
	RegisterHistory(mux, func() (*db.DB, error) { return d, nil })
	now := time.Now().UTC()
	_ = d.RecordTransitions(context.Background(), []db.Transition{{Model: "m", Entity: "web", At: now.Add(-time.Hour), New: "Healthy"}})
	_ = d.SeenEntities(context.Background(), []db.Entity{{Model: "m", ID: "web", FirstSeen: now.Add(-time.Hour), LastSeen: now}})
	q := url.Values{"model": {"m"}, "entity": {"web"}, "from": {now.Add(-time.Hour).Format(time.RFC3339Nano)}, "to": {now.Format(time.RFC3339Nano)}}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/history/entity?"+q.Encode(), nil))
	var r RecordedHistoryReply
	if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil || w.Code != 200 || !r.Covered || r.Start != "Healthy" {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/history/entity?model=m", nil))
	if w.Code != http.StatusBadRequest {
		t.Errorf("without the rest: %d", w.Code)
	}
}
