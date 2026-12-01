package models

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/platform/dsroute"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"

	"github.com/azxmod/grafana-health-models/pkg/engine/db/dbtest"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

func frame(partial bool, rows ...[2]string) frames.Frame {
	f := frames.Frame{Partial: partial, Cols: map[string][]any{}}
	for _, r := range rows {
		f.Cols["value"] = append(f.Cols["value"], r[0])
	}
	return f
}

// pruneFixture is the operations of two models, custom/shop and custom/gone, and the keys Forget was called with.
func pruneFixture(t *testing.T) (*API, *[]string) {
	forgotten := &[]string{}
	a := &API{Ops: operations.New(state.OpenUnlocked(state.Use(dbtest.DB(t))), nil), Kick: func() {}, Forget: func(key string) { *forgotten = append(*forgotten, key) }}
	on := true
	if _, err := a.Ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		cur.Models = map[string]operations.Model{"custom/shop": {}, "custom/gone": {}}
		for k, s := range cur.Models {
			s.Owner, s.Notifications = "1", &on
			s.Subscriptions = ownership.Assigned(map[string][]string{"2": {"web"}})
			cur.Models[k] = s
		}
		return cur, nil
	}); err != nil {
		t.Fatal(err)
	}
	return a, forgotten
}

func TestAPartialModelListStampsNothing(t *testing.T) {
	m, _ := pruneFixture(t)
	m.ApplyPruning([]frames.Frame{frame(true, [2]string{"custom/shop", ""})}, time.Now())
	for k, s := range m.Ops.Get().Models {
		if s.MissingSince != nil {
			t.Errorf("%s stamped from a partial list", k)
		}
	}
	m.ApplyPruning([]frames.Frame{frame(false)}, time.Now())
	if m.Ops.Get().Models["custom/gone"].MissingSince != nil {
		t.Error("an empty list stamped a model")
	}
}

func TestAModelThatIsBackIsUnstamped(t *testing.T) {
	m, _ := pruneFixture(t)
	now := time.Now()
	list := []frames.Frame{frame(false, [2]string{"custom/shop", ""})}
	m.ApplyPruning(list, now)
	got := m.Ops.Get().Models
	if got["custom/gone"].MissingSince == nil || got["custom/shop"].MissingSince != nil {
		t.Fatalf("stamps: %+v", got)
	}
	m.ApplyPruning([]frames.Frame{frame(false, [2]string{"custom/shop", ""}, [2]string{"custom/Gone", ""})}, now.Add(24*time.Hour))
	if m.Ops.Get().Models["custom/gone"].MissingSince != nil {
		t.Error("the stamp stayed after the model came back")
	}
}

func TestAModelMissingFor30DaysIsRemovedAndForgotten(t *testing.T) {
	m, forgotten := pruneFixture(t)
	now := time.Now()
	list := []frames.Frame{frame(false, [2]string{"custom/shop", ""})}
	m.ApplyPruning(list, now)
	m.ApplyPruning(list, now.Add(29*24*time.Hour))
	if _, ok := m.Ops.Get().Models["custom/gone"]; !ok || len(*forgotten) != 0 {
		t.Fatalf("removed before 30 days: forgotten %v", *forgotten)
	}
	m.ApplyPruning(list, now.Add(30*24*time.Hour))
	ops := m.Ops.Get()
	if _, ok := ops.Models["custom/gone"]; ok || len(ops.Models) != 1 {
		t.Errorf("models = %v, want only shop's", ops.Models)
	}
	if len(*forgotten) != 1 || (*forgotten)[0] != "custom/gone" {
		t.Errorf("forgotten = %v, want custom/gone", *forgotten)
	}
	// Back later: no owner and the defaults, as a new model
	if ops.OffModel("custom/gone") || ops.ModelOf("custom/gone").Owner != "" {
		t.Error("a model that came back has the defaults")
	}
}

// Two datasources: a model only the second lists is not gone, and while the second can't be queried the union is
// partial, so nothing is stamped (not the first's missing model, not the second's).
func TestPruneReadsEveryDatasourceAndAFailingOneStampsNothing(t *testing.T) {
	second := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/datasources" {
			_, _ = w.Write([]byte(`[{"uid":"azxmod-healthmodels-datasource","type":"azxmod-healthmodels-datasource"},{"uid":"b","type":"azxmod-healthmodels-datasource"}]`))
			return
		}
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), `"uid":"b"`) {
			w.WriteHeader(second)
			if second == http.StatusOK {
				_, _ = w.Write([]byte(`{"results":{"A":{"frames":[{"schema":{"fields":[{"name":"value"}]},"data":{"values":[["custom/gone"]]}}]}}}`))
			}
			return
		}
		_, _ = w.Write([]byte(`{"results":{"A":{"frames":[{"schema":{"fields":[{"name":"value"}]},"data":{"values":[["custom/shop"]]}}]}}}`))
	}))
	defer srv.Close()
	stamped := func(m *API) (n int) {
		for _, s := range m.Ops.Get().Models {
			if s.MissingSince != nil {
				n++
			}
		}
		return n
	}

	m, _ := pruneFixture(t)
	m.Lists = dsroute.New(grafana.NewClient(srv.URL, "t", srv.Client()))
	second = http.StatusBadRequest
	m.Prune(context.Background())
	if stamped(m) != 0 {
		t.Error("a datasource that can't be queried didn't make the list partial: a model was stamped")
	}
	second = http.StatusOK
	m.pruned = time.Time{}
	m.Prune(context.Background())
	if stamped(m) != 0 {
		t.Errorf("a model only the second datasource lists was stamped: %+v", m.Ops.Get().Models)
	}
}
