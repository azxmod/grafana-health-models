package install

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/platform/dsroute"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana/grafanatest"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

type fakeNotifier struct {
	mu    sync.Mutex
	check time.Duration
}

func (f *fakeNotifier) EndReadErrorsOfGoneDatasources(context.Context, []string) error { return nil }

func (f *fakeNotifier) SetCheck(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.check = d
}

// Library panels that can't be installed don't hold up the alert rules: once the dashboards are in, the loop goes on
// to the rules (it reads the datasource's intervals) and reports the panels' error separately.
func TestLoopGoesOnWithoutLibraryPanels(t *testing.T) {
	fake := grafanatest.NewFake()
	fake.Failing["POST /api/library-elements"] = true
	srv := httptest.NewServer(fake)
	defer srv.Close()
	c := grafana.NewClient(srv.URL, "sa-token", srv.Client())
	l := NewLoop()
	l.Client, l.Notifier, l.Kick = c, &fakeNotifier{}, make(chan struct{})
	l.Teams = func(context.Context) []EnrichedTeam { return nil }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go l.Run(ctx)

	readsIntervals := func() bool {
		fake.Mu.Lock()
		defer fake.Mu.Unlock()
		for _, r := range fake.Requests {
			if r == "GET /api/datasources/uid/"+ids.DatasourceUID {
				return true
			}
		}
		return false
	}
	for deadline := time.Now().Add(5 * time.Second); !readsIntervals(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the loop never went on to the alert rules")
		}
	}
	s := l.Status()
	if s.State != "ok" || len(s.Dashboards) != 1 || !strings.Contains(s.LibraryPanelsError, "refused") {
		t.Errorf("status = %+v, want the dashboards ok and the library panels' error", s)
	}
}

// A datasource whose settings can't be read keeps the interval its rules last had and doesn't hold up the others; the
// watcher looks as often as the slowest rule checks.
func TestOneUnreadableDatasourceKeepsItsLastInterval(t *testing.T) {
	failing := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/datasources":
			_, _ = w.Write([]byte(`[{"uid":"` + ids.DatasourceUID + `","name":"A","type":"` + ids.DatasourceType + `"},{"uid":"b","name":"B","type":"` + ids.DatasourceType + `"}]`))
		case strings.HasSuffix(r.URL.Path, "/b") && failing:
			http.Error(w, "boom", http.StatusInternalServerError)
		case strings.HasSuffix(r.URL.Path, "/b"):
			_, _ = w.Write([]byte(`{"jsonData":{"checkInterval":"5m"}}`))
		default:
			_, _ = w.Write([]byte(`{"jsonData":{"checkInterval":"10s"}}`))
		}
	}))
	defer srv.Close()
	c := grafana.NewClient(srv.URL, "sa", srv.Client())
	l := &Loop{Client: c, Datasources: dsroute.New(c).Datasources}
	ctx := context.Background()

	first, err := l.RuleDatasources(ctx, nil)
	if err != nil || len(first) != 2 || first[0].Every != 10*time.Second || first[1].Every != 5*time.Minute {
		t.Fatalf("first = %v, %v", first, err)
	}
	if got := Slowest(first); got != 5*time.Minute {
		t.Errorf("slowest = %v", got)
	}
	failing = true
	again, err := l.RuleDatasources(ctx, first)
	if err != nil || len(again) != 2 || again[1].Every != 5*time.Minute {
		t.Errorf("a datasource that can't be read: %v, %v; want it kept at 5m, the round not failed", again, err)
	}
	fresh, _ := l.RuleDatasources(ctx, []Datasource{first[0]})
	if len(fresh) != 2 || fresh[1].Every != grafana.DefaultIntervals().Check {
		t.Errorf("a datasource with no rules yet takes the default: %v", fresh)
	}
}

// With no router the loop makes the rules of the provisioned datasource.
func TestRuleDatasourcesWithoutARouterIsTheProvisionedOne(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"jsonData":{"checkInterval":"1m"}}`))
	}))
	defer srv.Close()
	l := &Loop{Client: grafana.NewClient(srv.URL, "sa", srv.Client())}
	got, err := l.RuleDatasources(context.Background(), nil)
	if err != nil || len(got) != 1 || got[0].UID != ids.DatasourceUID || got[0].Every != time.Minute {
		t.Fatalf("got %v, %v", got, err)
	}
}

// A team whose contact point Grafana no longer has gets no enriched rule; the others come in ID order, named.
func TestEnrichedTeamsLeavesOutAMissingContactPoint(t *testing.T) {
	teams := map[string]operations.Team{"2": {ContactPoint: "gone"}, "10": {ContactPoint: "here"}, "3": {}}
	reads := 0
	missing := func(context.Context) func(string) bool {
		reads++
		return func(cp string) bool { return cp == "gone" }
	}
	got := EnrichedTeams(context.Background(), teams, missing, func(_ context.Context, id string) string { return "team " + id })
	if len(got) != 1 || got[0].ID != "10" || got[0].Name != "team 10" || got[0].ContactPoint != "here" || reads != 1 {
		t.Fatalf("got %+v, read %d times", got, reads)
	}
	if got := EnrichedTeams(context.Background(), map[string]operations.Team{"1": {}}, missing, nil); len(got) != 0 || reads != 1 {
		t.Fatalf("no contact point, no read: %+v, %d", got, reads)
	}
}
