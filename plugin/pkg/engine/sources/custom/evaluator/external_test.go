package evaluator

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// fakeRemote answers with the reads the test sets, by the nested model's name. A closed block holds every read.
type fakeRemote struct {
	mu    sync.Mutex
	reads map[string]RootRead
	calls int
	block chan struct{}
}

func (f *fakeRemote) RootStates(ctx context.Context, refs []healthmodels.Nesting) map[healthmodels.Nesting]RootRead {
	if f.block != nil {
		select {
		case <-f.block:
		case <-ctx.Done():
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	out := map[healthmodels.Nesting]RootRead{}
	for _, n := range refs {
		if r, ok := f.reads[n.Name]; ok {
			out[n] = r
		}
	}
	return out
}

func (f *fakeRemote) set(name string, r RootRead) {
	f.mu.Lock()
	f.reads[name] = r
	f.mu.Unlock()
}

func externalSetup(t *testing.T, remote Remote) (*Evaluator, *time.Time) {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, "outer.yaml", "apiVersion: healthmodels.azxmod.github.io/v1\nkind: HealthModel\nname: outer\nentities:\n  - name: outer\n"+
		"  - name: azure-shop\n    displayName: Azure shop\n    nests: { source: azure, model: example-shop }\n  - name: lost\n    nests: { source: azure, model: nowhere }\n"+
		"  - name: broken\n    nests: { source: azure, model: hm-broken }\n"+
		"relationships:\n  - { parent: outer, child: azure-shop }\n  - { parent: outer, child: lost }\n  - { parent: outer, child: broken }\n")
	src, _ := newSource(dir)
	now := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	ev := NewEvaluator(src, func(context.Context, healthmodels.DatasourceRef, json.RawMessage, time.Time, time.Time) ([]float64, error) {
		return nil, nil
	}, &fakeStore{})
	ev.now = func() time.Time { return now }
	if remote != nil {
		ev.SetRemote(remote)
	}
	return ev, &now
}

// step is one evaluation and the read it started, then the evaluation that uses it.
func step(ev *Evaluator) {
	ctx := context.Background()
	ev.Step(ctx)
	ev.extWG.Wait()
	ev.Step(ctx)
}

func TestNestedModelOfAnotherSource(t *testing.T) {
	remote := &fakeRemote{reads: map[string]RootRead{
		"example-shop":   {ModelID: "/azure/example-shop", State: "Degraded", Source: "Azure Monitor"},
		"hm-broken": {ModelID: "/azure/hm-broken", Err: "the health model hm-broken (Azure Monitor) can't be read: 403 Forbidden"},
		"nowhere":   {Err: "the health model nowhere isn't in the source"},
	}}
	ev, now := externalSetup(t, remote)
	ctx := context.Background()
	step(ev)
	st, err := ev.States(ctx, "outer")
	if err != nil {
		t.Fatal(err)
	}
	if st["azure-shop"].State != "Degraded" || st["outer"].State != "Degraded" || st["azure-shop"].NestedModel != "/azure/example-shop" {
		t.Errorf("states: shop %+v, outer %s", st["azure-shop"], st["outer"].State)
	}
	if s := st["azure-shop"].Signals["nestedhealthmodel-azure-shop"]; s.HealthState != "Degraded" || s.Error != "" {
		t.Errorf("nested signal = %+v", s)
	}
	// A first failed read has no good state to keep: Unknown at once, with the reason
	for _, name := range []string{"lost", "broken"} {
		if st[name].State != "Unknown" || st[name].Signals["nestedhealthmodel-"+name].Error == "" || st[name].NestedSince != *now {
			t.Errorf("%s = %+v, want Unknown with the reason, since now", name, st[name])
		}
	}
	probs := ev.NestingProblems(ctx)
	if len(probs) != 2 || probs[0].ModelID != "custom/outer" || probs[0].Since != *now || probs[0].Reason == "" || probs[0].Nests == "" {
		t.Fatalf("problems = %+v", probs)
	}

	// Reads are kept for externalEvery; after it the model changes state and the broken one recovers
	step(ev)
	if remote.calls != 1 {
		t.Errorf("read %d times within %s, want once", remote.calls, externalEvery)
	}
	remote.set("example-shop", RootRead{ModelID: "/azure/example-shop", State: "Unhealthy"})
	remote.set("hm-broken", RootRead{ModelID: "/azure/hm-broken", State: "Healthy"})
	*now = now.Add(externalEvery + time.Second)
	step(ev)
	st, _ = ev.States(ctx, "outer")
	if st["azure-shop"].State != "Unhealthy" || st["broken"].State != "Healthy" || !st["broken"].NestedSince.IsZero() {
		t.Errorf("after the change: shop %s, broken %+v", st["azure-shop"].State, st["broken"])
	}
	if probs := ev.NestingProblems(ctx); len(probs) != 1 || probs[0].Entity != "lost" || probs[0].Label != "lost" {
		t.Errorf("problems = %+v", probs)
	}
	// The entity's own history records the change
	_, tr, _, _ := ev.EntityHistory(ctx, "outer", "azure-shop", now.Add(-time.Hour), *now)
	if len(tr) == 0 || tr[len(tr)-1].NewState != "Unhealthy" || tr[len(tr)-1].Reason != "example-shop" {
		t.Errorf("history = %+v", tr)
	}
}

// One failed read keeps the last good state: no change to Unknown and back, no card. The second one in a row goes Unknown.
func TestFailedReadsKeepTheLastGoodStateForAWhile(t *testing.T) {
	remote := &fakeRemote{reads: map[string]RootRead{"example-shop": {ModelID: "/azure/example-shop", State: "Healthy"}}}
	ev, now := externalSetup(t, remote)
	ctx := context.Background()
	step(ev)
	remote.set("example-shop", RootRead{ModelID: "/azure/example-shop", Err: "throttled"})
	*now = now.Add(externalEvery + time.Second)
	step(ev)
	st, _ := ev.States(ctx, "outer")
	if st["azure-shop"].State != "Healthy" || !st["azure-shop"].NestedSince.IsZero() {
		t.Errorf("after one failed read: %+v", st["azure-shop"])
	}
	for _, p := range ev.NestingProblems(ctx) {
		if p.Entity == "azure-shop" {
			t.Errorf("a problem after one failed read: %+v", p)
		}
	}
	*now = now.Add(externalEvery + time.Second)
	step(ev)
	st, _ = ev.States(ctx, "outer")
	if st["azure-shop"].State != "Unknown" || st["azure-shop"].NestedSince.IsZero() {
		t.Errorf("after two: %+v", st["azure-shop"])
	}
	// and back
	remote.set("example-shop", RootRead{ModelID: "/azure/example-shop", State: "Healthy"})
	*now = now.Add(externalEvery + time.Second)
	step(ev)
	if st, _ := ev.States(ctx, "outer"); st["azure-shop"].State != "Healthy" || !st["azure-shop"].NestedSince.IsZero() {
		t.Errorf("recovered: %+v", st["azure-shop"])
	}
}

// A source that doesn't answer holds nothing: the evaluation goes on, the model waits for its first read (not
// Unknown written meanwhile) and a read that runs out is the reason.
func TestASlowSourceDoesNotHoldTheEvaluation(t *testing.T) {
	remote := &fakeRemote{reads: map[string]RootRead{}, block: make(chan struct{})}
	ev, _ := externalSetup(t, remote)
	ctx := context.Background()
	done := make(chan struct{})
	go func() { ev.Step(ctx); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Step waits for the source")
	}
	// Not read yet: no states for the model, no change to Unknown stored
	if _, err := ev.States(ctx, "outer"); err == nil {
		t.Error("the model is ready before its nested models were read")
	}
	ev.Step(ctx) // still running: no second read
	close(remote.block)
	ev.extWG.Wait()
	ev.Step(ctx)
	if remote.calls != 1 {
		t.Errorf("read %d times", remote.calls)
	}
	if st, err := ev.States(ctx, "outer"); err != nil || st["azure-shop"].State != "Unknown" {
		t.Errorf("after the read: %+v %v", st["azure-shop"], err)
	}
}

func TestNestedModelOfAnotherSourceWithoutAReader(t *testing.T) {
	ev, _ := externalSetup(t, nil)
	step(ev)
	ctx := context.Background()
	st, err := ev.States(ctx, "outer")
	if err != nil || st["azure-shop"].State != "Unknown" || st["azure-shop"].Signals["nestedhealthmodel-azure-shop"].Error == "" {
		t.Errorf("states = %+v, %v", st["azure-shop"], err)
	}
	if len(ev.NestingProblems(ctx)) != 3 {
		t.Errorf("problems = %+v", ev.NestingProblems(ctx))
	}
}
