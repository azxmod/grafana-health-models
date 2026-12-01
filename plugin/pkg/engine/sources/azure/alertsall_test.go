package azurehm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

const shopModels = 33

func shopModel(i int) string {
	return fmt.Sprintf("/subscriptions/00000000-0000-0000-0000-000000000001/resourcegroups/rg/providers/microsoft.cloudhealth/healthmodels/hm-%02d", i)
}

// graphARM is a Resource Graph with one alert for each of shopModels models, that answers 429 above 15 requests within
// 5 s (Azure's default quota) and counts what it was asked and what it queried.
type graphARM struct {
	requests, throttled atomic.Int32
	down                atomic.Bool
	// unlimited leaves the quota out; slow holds the reads of every model's alerts for that long; endless answers every page
	// with a skip token
	unlimited, endless atomic.Bool
	slow               atomic.Int64
	// status, when set, is what every read answers with
	status atomic.Int32

	mu      sync.Mutex
	times   []time.Time
	queries []string
}

func (g *graphARM) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.requests.Add(1)
	var body struct{ Query string }
	_ = json.NewDecoder(r.Body).Decode(&body)
	g.mu.Lock()
	g.queries = append(g.queries, body.Query)
	now := time.Now()
	kept := g.times[:0]
	for _, t := range g.times {
		if now.Sub(t) < 5*time.Second {
			kept = append(kept, t)
		}
	}
	g.times = append(kept, now)
	over := len(g.times) > 15 && !g.unlimited.Load()
	g.mu.Unlock()
	if d := time.Duration(g.slow.Load()); d > 0 && !strings.Contains(body.Query, "tolower(tostring(e.targetResource))") {
		time.Sleep(d)
	}
	if g.endless.Load() {
		_, _ = w.Write([]byte(`{"data":[{"id":"a","fired":"` + now.Add(-time.Minute).Format(time.RFC3339) + `","modelId":"` + shopModel(0) + `","condition":"Fired"}],"$skipToken":"more"}`))
		return
	}
	if over {
		g.throttled.Add(1)
		w.Header().Set("Retry-After", "1")
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	if c := int(g.status.Load()); c != 0 {
		w.WriteHeader(c)
		return
	}
	if g.down.Load() {
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	var rows []map[string]any
	for i := range shopModels {
		rows = append(rows, map[string]any{"id": fmt.Sprintf("alert-%02d", i), "fired": now.Add(-30 * time.Minute).Format(time.RFC3339),
			"entityName": "web", "condition": "Fired", "modelId": strings.ToUpper(shopModel(i))})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": rows})
}

func graphService(t *testing.T) (*Service, *graphARM) {
	g := &graphARM{}
	srv := httptest.NewServer(g)
	t.Cleanup(srv.Close)
	s := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	s.listed = func(context.Context) ([]healthmodels.Model, error) {
		var ms []healthmodels.Model
		for i := range shopModels {
			ms = append(ms, healthmodels.Model{ID: shopModel(i)})
		}
		return ms, nil
	}
	return s, g
}

// The History view of 33 models, each asked on its own, is one Resource Graph request, and every model gets its own
// alerts.
func TestAlertsOfManyModelsAreOneResourceGraphRead(t *testing.T) {
	s, g := graphService(t)
	now := time.Now()
	var wg sync.WaitGroup
	for i := range shopModels {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := s.Alerts(t.Context(), shopModel(i), "", now.Add(-24*time.Hour), now)
			if err != nil || len(got) != 1 || got[0].ID != fmt.Sprintf("alert-%02d", i) {
				t.Errorf("model %d: %v, %v", i, got, err)
			}
		}()
	}
	wg.Wait()
	if n := g.requests.Load(); n != 1 || g.throttled.Load() != 0 {
		t.Errorf("%d requests, %d throttled; want 1 and none", n, g.throttled.Load())
	}
	if q := g.queries[0]; strings.Contains(q, "targetResource) ==") {
		t.Errorf("the read was for one model: %s", q)
	}
}

// A model's tab, a panel with another range and the Firing view are answered from the read the page made.
func TestSingleModelAlertsAreAnsweredFromTheSharedRead(t *testing.T) {
	s, g := graphService(t)
	now := time.Now()
	if _, err := s.Alerts(t.Context(), shopModel(0), "", now.Add(-30*24*time.Hour), now); err != nil {
		t.Fatal(err)
	}
	for _, from := range []time.Duration{24 * time.Hour, time.Hour, 6 * time.Hour} {
		got, err := s.Alerts(t.Context(), shopModel(5), "web", now.Add(-from), now)
		if err != nil || len(got) != 1 {
			t.Fatalf("%s: %v, %v", from, got, err)
		}
	}
	if got, _ := s.Alerts(t.Context(), shopModel(5), "other", now.Add(-time.Hour), now); len(got) != 0 {
		t.Errorf("another entity: %v", got)
	}
	if n := g.requests.Load(); n != 1 {
		t.Errorf("%d requests, want 1", n)
	}
}

// An alert rule's read of a model goes to Azure each time, and is not answered from what a page read.
func TestRuleReadOfAModelIsNotAnsweredFromThePageRead(t *testing.T) {
	s, g := graphService(t)
	now := time.Now()
	_, _ = s.Alerts(t.Context(), shopModel(0), "", now.Add(-time.Hour), now)
	rule := healthmodels.AsRuleRead(context.Background())
	_, _ = s.Alerts(rule, shopModel(0), "", now.Add(-time.Hour), now)
	if n := g.requests.Load(); n != 2 {
		t.Errorf("%d requests, want 2 (the page's and the rule's)", n)
	}
	if q := g.queries[1]; !strings.Contains(q, "targetResource") {
		t.Errorf("the rule asked for %s", q)
	}
}

// A page read Azure throttles is answered with the last list, and says so: the read of every model is one notice's worth.
func TestThrottledPageReadSaysItShowsTheLastList(t *testing.T) {
	s, g := graphService(t)
	now := time.Now()
	clock := now
	s.now = func() time.Time { return clock }
	if _, err := s.Alerts(t.Context(), shopModel(0), "", now.Add(-time.Hour), now); err != nil {
		t.Fatal(err)
	}
	g.down.Store(true)
	clock = clock.Add(2 * time.Minute)
	tctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	ctx, stale := healthmodels.WithStaleNotes(tctx)
	var wg sync.WaitGroup
	for i := range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if got, err := s.Alerts(ctx, shopModel(i), "", now.Add(-time.Hour), now); err != nil || len(got) != 1 {
				t.Errorf("model %d: %v, %v", i, got, err)
			}
		}()
	}
	wg.Wait()
	notes := stale()
	if len(notes) == 0 || notes[0].Age < time.Minute {
		t.Errorf("stale notes %+v", notes)
	}
}

// 1000 reads over simulated hours leave the cache as many entries as one: the shared list is replaced, expired entries go.
func TestAlertCacheStaysTheSizeOfOneReadOverHours(t *testing.T) {
	s, g := graphService(t)
	g.unlimited.Store(true)
	clock := time.Now()
	s.now = func() time.Time { return clock }
	for i := range 1000 {
		clock = clock.Add(20 * time.Second) // each read is after the last one's reuse ended
		if _, err := s.Alerts(t.Context(), shopModel(i%shopModels), "", clock.Add(-24*time.Hour), clock); err != nil {
			t.Fatal(err)
		}
		if _, err := s.FiredAlerts(t.Context(), clock.Add(-time.Duration(i%3)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	s.alertReads.mu.Lock()
	entries, good := len(s.alertReads.entries), len(s.alertReads.good)
	s.alertReads.mu.Unlock()
	if entries > 3 || good > 3 || s.shared.size() != shopModels {
		t.Errorf("%d entries, %d last good reads, %d alerts shared after 5 hours of reads", entries, good, s.shared.size())
	}
}

// The shared read runs on a context of its own: a page that gives up doesn't stop it, the next one is answered by it, and
// the page that gave up got its own model's alerts.
func TestSharedReadOutlastsAPageAndThePageAsksForItsModel(t *testing.T) {
	s, g := graphService(t)
	g.slow.Store(int64(600 * time.Millisecond))
	now := time.Now()
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	got, err := s.Alerts(ctx, shopModel(3), "", now.Add(-time.Hour), now)
	if err != nil || len(got) == 0 {
		t.Fatalf("the page that couldn't wait: %d alerts, %v", len(got), err)
	}
	if q := g.queries[len(g.queries)-1]; !strings.Contains(q, "tolower(tostring(e.targetResource))") {
		t.Errorf("the page's fallback was not its model's read: %s", q)
	}
	before := g.requests.Load()
	waitFor(t, func() bool { return s.shared.size() > 0 }) // the read that went on has ended
	got, err = s.Alerts(t.Context(), shopModel(4), "", now.Add(-time.Hour), now)
	if err != nil || len(got) != 1 || g.requests.Load() != before {
		t.Errorf("the next page: %v, %v, %d new requests; want the read that went on", got, err, g.requests.Load()-before)
	}
}

// The read reaches back as far as the widest recent asker: a longer range grows it, a shorter one doesn't shrink it, and the
// firing-only read is the fired alerts' own.
func TestSharedReadReachesBackAsFarAsTheWidestRecentAsker(t *testing.T) {
	s, g := graphService(t)
	clock := time.Now()
	s.now = func() time.Time { return clock }
	ask := func(back time.Duration) {
		t.Helper()
		if _, err := s.Alerts(t.Context(), shopModel(0), "", clock.Add(-back), clock); err != nil {
			t.Fatal(err)
		}
	}
	ask(24 * time.Hour)
	ask(6 * time.Hour) // served from it
	if g.requests.Load() != 1 {
		t.Fatalf("%d requests for two asks inside one range", g.requests.Load())
	}
	ask(7 * 24 * time.Hour) // longer: read again, reaching back
	if g.requests.Load() != 2 || !strings.Contains(g.queries[1], clock.Add(-7*24*time.Hour).UTC().Truncate(time.Minute).Format(time.RFC3339)) {
		t.Fatalf("%d requests; the second: %s", g.requests.Load(), g.queries[len(g.queries)-1])
	}
	clock = clock.Add(alertTTL + time.Second)
	ask(24 * time.Hour) // the week is still the widest asked: the read again keeps it
	if q := g.queries[len(g.queries)-1]; !strings.Contains(q, clock.Add(-alertTTL-time.Second-7*24*time.Hour).UTC().Truncate(time.Minute).Format(time.RFC3339)) {
		t.Errorf("the re-read shrank to the narrower ask: %s", q)
	}
	fired := healthmodels.AsFiringOnly(t.Context())
	n := g.requests.Load()
	if got, err := s.Alerts(fired, shopModel(1), "", clock.Add(-30*24*time.Hour), clock); err != nil || len(got) != 1 {
		t.Fatalf("firing only: %v, %v", got, err)
	}
	if q := g.queries[n]; !strings.Contains(q, "monitorCondition) == 'Fired'") {
		t.Errorf("firing-only read was not the fired alerts': %s", q)
	}
}

// An answer cut at the page cap says so: the list says it is the newest alerts and Diagnostics counts the cut.
func TestAnswerCutAtThePageCapIsSaidNotSilent(t *testing.T) {
	s, g := graphService(t)
	g.endless.Store(true)
	g.unlimited.Store(true)
	ctx, stale := healthmodels.WithStaleNotes(t.Context())
	now := time.Now()
	got, err := s.Alerts(ctx, shopModel(0), "", now.Add(-time.Hour), now)
	if err != nil || len(got) == 0 {
		t.Fatalf("%v, %v", got, err)
	}
	cut := 0
	for _, n := range stale() {
		cut = max(cut, n.Cut)
	}
	if cut == 0 {
		t.Errorf("no note of the cut: %+v", stale())
	}
	found := false
	for _, r := range s.ReadStats() {
		found = found || (strings.Contains(r.Kind, "cut") && r.Failed > 0)
	}
	if !found {
		t.Errorf("the cut is not in the read counts: %+v", s.ReadStats())
	}
}

// What the caller's own time made (its deadline, a wait in the gate's queue) is never kept as the answer for the next.
func TestCallerLimitedErrorsAreNotCached(t *testing.T) {
	var c alertCache
	now := time.Now()
	for _, err := range []error{azure.ErrQueued, context.DeadlineExceeded, context.Canceled} {
		calls := 0
		for range 2 {
			_, _ = c.read("k", now, func() ([]healthmodels.Alert, error) { calls++; return nil, err })
		}
		if calls != 2 {
			t.Errorf("%v was kept: %d reads", err, calls)
		}
	}
}

type failingTransport struct {
	calls atomic.Int32
	err   error
}

func (f *failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	f.calls.Add(1)
	return nil, f.err
}

// A failed sign-in is the shared read's failure with its own reason: kept for the next askers like any failure of
// Azure's, told unchanged, and not a throttle of the quota (nothing waits for a quota that was never asked).
func TestSharedReadCarriesTheSignInReason(t *testing.T) {
	const reason = "no token within 3 s (managed identity)"
	ft := &failingTransport{err: azure.Remote(&azure.SignInError{Reason: reason})}
	s := NewService(azure.NewTestClient("https://management.azure.example", &http.Client{Transport: ft}))
	from := time.Now().Add(-time.Hour)
	for i := range 2 {
		_, err := s.sinceAll(context.Background(), from)
		if err == nil || !strings.Contains(err.Error(), "Azure sign-in is not available: "+reason) {
			t.Fatalf("read %d: %v", i, err)
		}
		var armErr *azure.Error
		if errors.As(err, &armErr) {
			t.Errorf("read %d: the sign-in failure is taken for an ARM answer: %v", i, armErr)
		}
	}
	if n := ft.calls.Load(); n != 1 {
		t.Errorf("%d token attempts, want the failure kept after the first", n)
	}
}
