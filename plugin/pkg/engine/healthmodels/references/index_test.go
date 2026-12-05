package references

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// fake is a source of models by ID prefix; nests maps "model/entity" to the model ID it nests ("id#entity" for an
// entity of it).
type fake struct {
	healthmodels.Source
	prefix string
	models []string
	nests  map[string]string
	broken map[string]bool
	stamp  string
}

func (f *fake) Owns(id string) bool { return strings.HasPrefix(id, f.prefix) }
func (f *fake) ModelName(id string) string {
	return strings.TrimPrefix(id, f.prefix)
}
func (f *fake) Models(context.Context) ([]healthmodels.Model, error) {
	var out []healthmodels.Model
	for _, m := range f.models {
		out = append(out, healthmodels.Model{ID: f.prefix + m, Name: m})
	}
	return out, nil
}
func (f *fake) Entities(_ context.Context, id string) ([]healthmodels.Entity, error) {
	if f.broken[id] {
		return nil, context.DeadlineExceeded
	}
	var out []healthmodels.Entity
	for k := range f.nests {
		if strings.HasPrefix(k, id+"/") {
			var e healthmodels.Entity
			e.Name = strings.TrimPrefix(k, id+"/")
			out = append(out, e)
		}
	}
	// a stable order
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j].Name < out[i].Name {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out, nil
}
func (f *fake) NestedModel(e healthmodels.Entity) (string, string) {
	// entity names are "<model>/<entity>" keys' tails; the fake keys carry the model, so look it up
	for k, v := range f.nests {
		if strings.HasSuffix(k, "/"+e.Name) {
			id, ent, _ := strings.Cut(v, "#")
			return id, ent
		}
	}
	return "", ""
}
func (f *fake) Stamp(context.Context) string { return f.stamp }

func shop(nests map[string]string, models ...string) *fake {
	return &fake{prefix: "c/", models: models, nests: nests}
}

func ids(r []Referrer) string {
	var s []string
	for _, x := range r {
		s = append(s, x.Model)
	}
	return strings.Join(s, ",")
}

// A model nobody references is main, one model references is nested in 1, two models make it shared, and a model
// that references another through two entities, or itself, counts once or not at all.
func TestMainSharedUsedBy(t *testing.T) {
	src := shop(map[string]string{
		"c/a/ax":     "c/lib",
		"c/a/ay":     "c/lib#core", // a second entity of a nests the same model
		"c/b/bx":     "c/lib",
		"c/b/bz":     "c/leaf",
		"c/lib/self": "c/lib", // itself
	}, "a", "b", "lib", "leaf", "alone")
	x := Build(context.Background(), healthmodels.Sources{src})
	if !x.Complete() {
		t.Fatal("index should be complete")
	}
	for id, want := range map[string]struct {
		count        int
		main, shared bool
	}{
		"c/a":     {0, true, false},
		"c/b":     {0, true, false},
		"c/alone": {0, true, false},
		"c/lib":   {2, false, true},
		"c/leaf":  {1, false, false},
	} {
		if x.Count(id) != want.count || x.Main(id) != want.main || x.Shared(id) != want.shared {
			t.Errorf("%s: count %d main %v shared %v, want %+v", id, x.Count(id), x.Main(id), x.Shared(id), want)
		}
	}
	if got := ids(x.Referrers("c/lib")); got != "c/a,c/b" {
		t.Errorf("lib is nested in %q", got)
	}
	if r := x.Referrers("c/lib")[0]; len(r.Entities) != 2 || r.Name != "a" {
		t.Errorf("a references lib through %+v", r)
	}
	if ref := x.UsedBy("C/LIB"); len(ref) != 3 || ref[1].Into != "core" {
		t.Errorf("by lower case ID: %+v", ref)
	}
}

// Models that nest each other in a ring each reference the other: neither is main.
func TestCycle(t *testing.T) {
	src := shop(map[string]string{"c/a/ax": "c/b", "c/b/by": "c/a"}, "a", "b")
	x := Build(context.Background(), healthmodels.Sources{src})
	if x.Main("c/a") || x.Main("c/b") || x.Count("c/a") != 1 {
		t.Errorf("a ring has no main model: %d %v", x.Count("c/a"), x.Main("c/a"))
	}
}

// A reference across sources counts: a model of one source nests a model of the other.
func TestCrossSource(t *testing.T) {
	custom := shop(map[string]string{"c/front/fx": "/sub/back"}, "front")
	azure := &fake{prefix: "/", models: []string{"sub/back"}, nests: map[string]string{}}
	x := Build(context.Background(), healthmodels.Sources{custom, azure})
	if x.Count("/sub/back") != 1 || x.Main("/sub/back") || !x.Main("c/front") {
		t.Errorf("cross-source: count %d", x.Count("/sub/back"))
	}
}

// polled is a source whose poll has read only some models.
type polled struct {
	*fake
	read map[string]bool
}

func (polled) PollModels(context.Context) ([]healthmodels.Model, error) { return nil, nil }
func (polled) PollModel(context.Context, string) (healthmodels.ModelSnapshot, error) {
	return healthmodels.ModelSnapshot{}, nil
}
func (p polled) ReadAt(_ context.Context, id string) (time.Time, bool) {
	return time.Unix(1, 0), p.read[id]
}

// A model the poll hasn't read, or one that can't be read, makes the index incomplete: nothing is claimed to be
// main, but what was found still counts.
func TestUnknownIsNotMain(t *testing.T) {
	src := polled{fake: shop(map[string]string{"c/a/ax": "c/lib"}, "a", "b", "lib"), read: map[string]bool{"c/a": true, "c/lib": true}}
	x := Build(context.Background(), healthmodels.Sources{src})
	if x.Complete() || x.Main("c/lib") || x.Main("c/a") {
		t.Error("b has no snapshot: no model may be claimed main")
	}
	if x.Count("c/lib") != 1 {
		t.Errorf("the reference found counts: %d", x.Count("c/lib"))
	}
	src.read["c/b"] = true
	if x := Build(context.Background(), healthmodels.Sources{src}); !x.Complete() || !x.Main("c/a") {
		t.Error("after the poll read every model the index is complete")
	}
	src.broken = map[string]bool{"c/b": true}
	if x := Build(context.Background(), healthmodels.Sources{src}); x.Complete() {
		t.Error("a model that can't be read makes it incomplete")
	}
	var none *Index
	if none.Main("c/a") || none.Count("c/a") != 0 || none.Complete() {
		t.Error("no index knows nothing")
	}
}

// The cache builds again when the source's stamp or a poll's read changes, and not otherwise.
func TestCache(t *testing.T) {
	src := shop(map[string]string{"c/a/ax": "c/lib"}, "a", "lib")
	src.stamp = "1"
	c := &Cache{}
	first := c.Get(context.Background(), healthmodels.Sources{src}, nil)
	if c.Get(context.Background(), healthmodels.Sources{src}, nil) != first {
		t.Error("same stamp: the index is kept")
	}
	src.stamp = "2"
	src.nests["c/b/bx"] = "c/lib"
	src.models = append(src.models, "b")
	if x := c.Get(context.Background(), healthmodels.Sources{src}, nil); x == first || x.Count("c/lib") != 2 {
		t.Error("a changed stamp builds the index again")
	}
}

// off is a source that can't list (Azure without credentials, or unreachable): it has no models in the list, so the
// custom models' index is still complete.
type off struct{ healthmodels.Source }

func (off) Owns(id string) bool { return strings.HasPrefix(id, "/") }
func (off) Models(context.Context) ([]healthmodels.Model, error) {
	return nil, context.DeadlineExceeded
}
func (off) Unavailable() error { return context.DeadlineExceeded }

func TestSourceThatCannotListLeavesTheOthersKnown(t *testing.T) {
	custom := shop(map[string]string{"c/a/ax": "c/lib"}, "a", "lib")
	if x := Build(context.Background(), healthmodels.Sources{custom, off{}}); !x.Complete() || !x.Main("c/a") {
		t.Error("a source that cannot list leaves nothing unknown")
	}
}

// nester is a source that can nest the models of other sources (like the custom source), with a listing that can fail or
// leave definitions out.
type nester struct {
	*fake
	err     error
	invalid int
}

func (n nester) Models(ctx context.Context) ([]healthmodels.Model, error) {
	if n.err != nil {
		return nil, n.err
	}
	return n.fake.Models(ctx)
}
func (n nester) InvalidDefinitions(context.Context) []healthmodels.InvalidDefinition {
	out := make([]healthmodels.InvalidDefinition, n.invalid)
	return out
}
func (nester) NestsOtherSources() {}

// A source that can nest other sources' models and failed to list, or left a definition out, leaves its references
// unknown: the models they point at are not main. A source that nests only its own models (the fake azure) failing
// to list leaves nothing unknown among the models there are.
func TestAFailedOrPartialListingIsNotComplete(t *testing.T) {
	azure := &fake{prefix: "/", models: []string{"hm"}, nests: map[string]string{}}
	ctx := context.Background()
	custom := func(err error, invalid int) healthmodels.Sources {
		return healthmodels.Sources{nester{fake: shop(map[string]string{"c/a/ax": "/hm"}, "a"), err: err, invalid: invalid}, azure}
	}
	if x := Build(ctx, custom(nil, 0)); !x.Complete() || x.Main("/hm") || x.Count("/hm") != 1 {
		t.Errorf("a clean listing: complete %v, nested in %d", x.Complete(), x.Count("/hm"))
	}
	if x := Build(ctx, custom(context.DeadlineExceeded, 0)); x.Complete() || x.Main("/hm") {
		t.Errorf("the nesting source failed to list: complete %v, hm main %v", x.Complete(), x.Main("/hm"))
	}
	if x := Build(ctx, custom(nil, 1)); x.Complete() || x.Main("/hm") {
		t.Errorf("a definition was left out: complete %v, hm main %v", x.Complete(), x.Main("/hm"))
	}
	// the other way round: the source that only nests its own models fails to list
	failing := healthmodels.Sources{shop(map[string]string{"c/a/ax": "c/lib"}, "a", "lib"), off{}}
	if x := Build(ctx, failing); !x.Complete() || !x.Main("c/a") {
		t.Errorf("a source that cannot nest others failed: complete %v", x.Complete())
	}
}
