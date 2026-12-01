package dsroute

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

const main = "azxmod-healthmodels-datasource"

func TestOrderPutsTheProvisionedDatasourceFirstThenByUID(t *testing.T) {
	got := Order([]string{"zeta", "alpha", main, "beta"})
	if want := []string{main, "alpha", "beta", "zeta"}; !slices.Equal(got, want) {
		t.Errorf("Order = %v, want %v", got, want)
	}
	if got := Order([]string{"b", "a"}); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("without the provisioned one: %v", got)
	}
}

// The route depends on the lists and the UIDs only: the same lists give the same routes in any order they are given
// in, which is what makes it stable across restarts.
func TestRoutesAreDeterministic(t *testing.T) {
	lists := map[string][]string{
		main: {"/m/Shop", "custom/demo"},
		"b":  {"/m/shop", "/m/other", "custom/demo"},
		"a":  {"/m/third", "/m/other"},
	}
	want := map[string]string{"/m/shop": main, "custom/demo": main, "/m/other": "a", "/m/third": "a"}
	for range 20 { // map order is random
		r := NewRoutes(lists)
		for id, uid := range want {
			if got, ok := r.Owner(id); !ok || got != uid {
				t.Fatalf("Owner(%s) = %q, %v; want %q", id, got, ok, uid)
			}
		}
	}
	if _, ok := NewRoutes(lists).Owner("/m/none"); ok {
		t.Error("a model no datasource lists has an owner")
	}
	if uid, _ := NewRoutes(lists).Owner(" /M/OTHER "); uid != "a" {
		t.Errorf("the ID is matched without case and spaces: %q", uid)
	}
}

// fakeGrafana serves the datasources list and each datasource's modelList; its fields may be changed between reads.
type fakeGrafana struct {
	mu      sync.Mutex
	lists   map[string][]string
	failing map[string]bool // answers 400
	partial map[string]bool // answers its list with meta.custom.partial
	hidden  map[string]bool // not in /api/datasources
	asked   []string        // the datasource of each query
}

func (f *fakeGrafana) set(change func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change()
}

func (f *fakeGrafana) router(t *testing.T) (*Router, *grafana.Client) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.URL.Path == "/api/datasources" {
			out := []map[string]string{{"uid": "prom", "type": "prometheus"}}
			for uid := range f.lists {
				if !f.hidden[uid] {
					out = append(out, map[string]string{"uid": uid, "name": "DS " + uid, "type": "azxmod-healthmodels-datasource"})
				}
			}
			_ = json.NewEncoder(w).Encode(out)
			return
		}
		b, _ := io.ReadAll(r.Body)
		var body struct {
			Queries []struct {
				Datasource struct{ UID string } `json:"datasource"`
			} `json:"queries"`
		}
		_ = json.Unmarshal(b, &body)
		uid := body.Queries[0].Datasource.UID
		f.asked = append(f.asked, uid)
		if f.failing[uid] {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"message":"bad request"}`))
			return
		}
		v, _ := json.Marshal(append([]string{}, f.lists[uid]...))
		meta := ""
		if f.partial[uid] {
			meta = `"meta":{"custom":{"partial":true}},`
		}
		_, _ = w.Write([]byte(`{"results":{"A":{"frames":[{"schema":{` + meta + `"fields":[{"name":"value"}]},"data":{"values":[` + string(v) + `]}}]}}}`))
	}))
	t.Cleanup(srv.Close)
	c := grafana.NewClient(srv.URL, "sa", srv.Client())
	return New(c), c
}

// refresh makes the router read the model lists again and waits for it.
func refresh(r *Router) {
	r.mu.Lock()
	r.at = time.Now().Add(-2 * routesTTL)
	r.mu.Unlock()
	r.ensure(context.Background())
	for {
		r.mu.Lock()
		f := r.flight
		r.mu.Unlock()
		if f == nil {
			return
		}
		<-f
	}
}

var q = map[string]any{"queryType": "modelList"}

func TestModelListsIsTheUnionOfEveryDatasource(t *testing.T) {
	f := &fakeGrafana{lists: map[string][]string{main: {"/m/a"}, "b": {"/m/b", "/m/a"}}}
	r, _ := f.router(t)
	fs, err := r.ModelLists(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, fr := range fs {
		if fr.Partial {
			t.Error("a complete union is marked partial")
		}
		for i := range fr.Cols["value"] {
			ids = append(ids, fr.Str("value", i))
		}
	}
	slices.Sort(ids)
	if want := []string{"/m/a", "/m/a", "/m/b"}; !slices.Equal(ids, want) {
		t.Errorf("ids = %v, want %v", ids, want)
	}
}

func TestAFailingOrEmptyDatasourceMakesTheUnionPartial(t *testing.T) {
	for name, f := range map[string]*fakeGrafana{
		"fails": {lists: map[string][]string{main: {"/m/a"}, "b": nil}, failing: map[string]bool{"b": true}},
		"empty": {lists: map[string][]string{main: {"/m/a"}, "b": nil}},
	} {
		r, _ := f.router(t)
		fs, err := r.ModelLists(context.Background(), q)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(fs) == 0 || !fs[len(fs)-1].Partial {
			t.Errorf("%s: the union is not marked partial: %+v", name, fs)
		}
	}
	// the empty answer is an answer for the reader that allows it
	f := &fakeGrafana{lists: map[string][]string{main: nil}}
	r, _ := f.router(t)
	if fs, err := r.ModelListsAllowEmpty(context.Background(), q); err != nil || len(fs) != 1 || fs[0].Partial {
		t.Errorf("allow empty: %+v, %v", fs, err)
	}
	// every datasource failing is an error, not an empty list
	f = &fakeGrafana{lists: map[string][]string{main: nil, "b": nil}, failing: map[string]bool{main: true, "b": true}}
	r, _ = f.router(t)
	if _, err := r.ModelLists(context.Background(), q); err == nil {
		t.Error("no datasource answered: want an error")
	}
}

// A query about a model goes to the datasource that owns it; the routes are read once for the queries that follow.
func TestAQueryAboutAModelGoesToItsOwner(t *testing.T) {
	f := &fakeGrafana{lists: map[string][]string{main: {"/m/a"}, "b": {"/m/a", "/m/b"}}}
	r, c := f.router(t)
	ctx := context.Background()
	for id, want := range map[string]string{"/m/b": "b", "/m/a": main, "/m/unknown": main} {
		if got := r.Route(ctx, id); got != want {
			t.Errorf("Route(%s) = %q, want %q", id, got, want)
		}
	}
	n := len(f.asked)
	_ = r.Route(ctx, "/m/b")
	if len(f.asked) != n {
		t.Error("the routes are read again at every question")
	}
	f.set(func() { f.asked = nil })
	if _, err := c.QueryFrames(ctx, map[string]any{"queryType": "graph", "modelId": "/m/b"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.QueryFrames(ctx, map[string]any{"queryType": "firedAlerts"}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.asked, []string{"b", main}) {
		t.Errorf("queries went to %v; want b (the model's owner), then the provisioned one", f.asked)
	}
}

// A datasource that fails, or says its list is partial, keeps the models it listed: a blip doesn't move a model.
func TestABlipDoesNotMoveAModel(t *testing.T) {
	f := &fakeGrafana{lists: map[string][]string{main: {"/m/a"}, "b": {"/m/a", "/m/b"}}}
	r, _ := f.router(t)
	ctx := context.Background()
	if r.Route(ctx, "/m/a") != main {
		t.Fatal("setup")
	}
	f.set(func() { f.failing = map[string]bool{main: true} })
	refresh(r)
	if got := r.Route(ctx, "/m/a"); got != main {
		t.Errorf("after the provisioned datasource failed once, /m/a routes to %q", got)
	}
	f.set(func() { f.failing, f.partial, f.lists[main] = nil, map[string]bool{main: true}, nil })
	refresh(r)
	if got := r.Route(ctx, "/m/a"); got != main {
		t.Errorf("after a partial answer without it, /m/a routes to %q", got)
	}
	var reasons []string
	for _, p := range r.Problems(ctx) {
		reasons = append(reasons, p.Datasource.UID+" "+p.Reason)
	}
	if len(reasons) != 1 || !strings.Contains(reasons[0], "partial") {
		t.Errorf("problems = %v", reasons)
	}
	// a complete answer replaces the list
	f.set(func() { f.partial, f.lists[main] = nil, []string{"/m/other"} })
	refresh(r)
	if got := r.Route(ctx, "/m/a"); got != "b" {
		t.Errorf("after the provisioned datasource answered without /m/a, it routes to %q", got)
	}
}

// A datasource missing from Grafana's list for a read or two keeps its models; one that stays missing loses them.
func TestAMissingDatasourceIsKeptForAFewReads(t *testing.T) {
	f := &fakeGrafana{lists: map[string][]string{main: {"/m/a"}, "b": {"/m/b"}}}
	r, _ := f.router(t)
	ctx := context.Background()
	if r.Route(ctx, "/m/b") != "b" {
		t.Fatal("setup")
	}
	f.set(func() { f.hidden = map[string]bool{"b": true} })
	refresh(r)
	refresh(r)
	if got := r.Route(ctx, "/m/b"); got != "b" {
		t.Errorf("a datasource missing twice lost /m/b: %q", got)
	}
	refresh(r)
	if got := r.Route(ctx, "/m/b"); got != main {
		t.Errorf("a datasource missing for good still owns /m/b: %q", got)
	}
}

// After a restart the routes start from what the poll stored: a datasource that can't answer the first read keeps its models.
func TestTheFirstReadIsSeededFromTheStoredLists(t *testing.T) {
	f := &fakeGrafana{lists: map[string][]string{main: nil, "b": {"/m/a"}}, failing: map[string]bool{main: true}}
	r, _ := f.router(t)
	r.Seed = func(_ context.Context, uid string) []string {
		if uid == main {
			return []string{"/m/a"}
		}
		return nil
	}
	if got := r.Route(context.Background(), "/m/a"); got != main {
		t.Errorf("a model of the failing provisioned datasource routes to %q after a restart", got)
	}
}

// Without the datasources list the first read leaves the routes empty and waits the interval, instead of asking again at every question.
func TestAFailedFirstReadIsNotRepeatedAtEveryQuestion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }))
	defer srv.Close()
	var asked int
	c := grafana.NewClient(srv.URL, "sa", &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		asked++
		return http.DefaultTransport.RoundTrip(req)
	})})
	r := New(c)
	for range 5 {
		if got := r.Route(context.Background(), "/m/a"); got != main {
			t.Fatalf("Route = %q", got)
		}
	}
	if asked != 1 {
		t.Errorf("the datasources were asked for %d times", asked)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
