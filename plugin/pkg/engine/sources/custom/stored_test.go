package custom

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
)

// fakeStored is the stored models as the app has them.
type fakeStored struct {
	list []Stored
	err  error
}

func (f *fakeStored) StoredModels(context.Context) ([]Stored, error) { return f.list, f.err }

// storedModel is a model(name) as the API keeps it: the YAML file's structure in JSON.
func storedModel(t *testing.T, name string, rev int64) Stored {
	t.Helper()
	var v any
	if err := yaml.Unmarshal([]byte(model(name)), &v); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return Stored{Name: name, Rev: rev, Definition: b}
}

func names(t *testing.T, s *Source) []string {
	t.Helper()
	list, err := s.Models(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range list {
		out = append(out, m.ID)
	}
	return out
}

func TestStoredModelsAreServedWithoutAFolder(t *testing.T) {
	s, now := newSource("")
	f := &fakeStored{list: []Stored{storedModel(t, "shop", 1)}}
	s.stored = f
	if got := names(t, s); len(got) != 1 || got[0] != "custom/shop" {
		t.Fatalf("models = %v", got)
	}
	if _, err := s.Entities(context.Background(), "custom/shop"); err != nil {
		t.Errorf("entities: %v", err)
	}
	// A saved model shows with the next look, a deleted one goes
	f.list = append(f.list, storedModel(t, "orders", 2))
	if got := names(t, s); len(got) != 1 {
		t.Errorf("before the rescan: %v", got)
	}
	*now = now.Add(11 * time.Second)
	if got := names(t, s); len(got) != 2 {
		t.Errorf("after the rescan: %v", got)
	}
	f.list = f.list[1:]
	*now = now.Add(11 * time.Second)
	if got := names(t, s); len(got) != 1 || got[0] != "custom/orders" {
		t.Errorf("after the delete: %v", got)
	}
}

func TestStoredModelWithProblemsIsAnInvalidDefinition(t *testing.T) {
	s, _ := newSource("")
	bad := Stored{Name: "broken", Rev: 1, Definition: json.RawMessage(`{"apiVersion":"healthmodels.azxmod.github.io/v1","kind":"HealthModel","name":"broken","entities":[{"name":"a","bogus":1}]}`)}
	s.stored = &fakeStored{list: []Stored{bad}}
	if got := names(t, s); len(got) != 0 {
		t.Errorf("models = %v", got)
	}
	inv := s.InvalidDefinitions(context.Background())
	if len(inv) != 1 || inv[0].Name != "api/broken" || !strings.Contains(strings.Join(inv[0].Errors, "\n"), "bogus") {
		t.Errorf("invalid = %+v", inv)
	}
}

// The ID is custom/<name> whatever the store: a model that moves from the folder to the API, and back, is the same ID, and
// while a file defines the name the file wins and the API's model is an invalid definition.
func TestTheIDStaysWhenAModelMovesBetweenTheFolderAndTheAPI(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "shop.yaml", model("shop"))
	s, now := newSource(dir)
	f := &fakeStored{}
	s.stored = f
	if got := names(t, s); len(got) != 1 || got[0] != "custom/shop" {
		t.Fatalf("from the folder: %v", got)
	}
	if files := s.FolderFiles(context.Background()); files["shop"] != "shop.yaml" {
		t.Errorf("FolderFiles = %v", files)
	}
	// The API gets the model too: the file wins, the API's is flagged
	f.list = []Stored{storedModel(t, "shop", 1)}
	*now = now.Add(11 * time.Second)
	if got := names(t, s); len(got) != 1 {
		t.Errorf("both: %v", got)
	}
	inv := s.InvalidDefinitions(context.Background())
	if len(inv) != 1 || inv[0].Name != "api/shop" || !strings.Contains(inv[0].Errors[0], "shop.yaml") {
		t.Errorf("invalid = %+v", inv)
	}
	if m, err := s.model(context.Background(), "custom/shop"); err != nil || m.API {
		t.Errorf("served from the API while the file defines it: %v %v", m, err)
	}
	// The file goes: the API's model is served, under the same ID
	if err := os.Remove(filepath.Join(dir, "shop.yaml")); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(11 * time.Second)
	if got := names(t, s); len(got) != 1 || got[0] != "custom/shop" {
		t.Fatalf("from the API: %v", got)
	}
	if m, err := s.model(context.Background(), "custom/shop"); err != nil || !m.API {
		t.Errorf("not served from the API: %v %v", m, err)
	}
	if len(s.InvalidDefinitions(context.Background())) != 0 || len(s.FolderFiles(context.Background())) != 0 {
		t.Error("problems or folder models left")
	}
	// Back to the folder
	write(t, dir, "shop.yaml", model("shop"))
	f.list = nil
	*now = now.Add(11 * time.Second)
	if got := names(t, s); len(got) != 1 || got[0] != "custom/shop" {
		t.Errorf("back in the folder: %v", got)
	}
}

func TestAFailedReadKeepsTheLastStoredModels(t *testing.T) {
	s, now := newSource("")
	f := &fakeStored{list: []Stored{storedModel(t, "shop", 1)}}
	s.stored = f
	names(t, s)
	f.err = errors.New("the app is down")
	*now = now.Add(11 * time.Second)
	if got := names(t, s); len(got) != 1 {
		t.Errorf("while the app is down: %v", got)
	}
}

func TestStoredNameMustBeTheDefinitions(t *testing.T) {
	_, errs := ParseStored("other", storedModel(t, "shop", 1).Definition)
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), `"shop"`) {
		t.Errorf("errors = %v", errs)
	}
}

type ctxKey struct{}

// readerFunc is a StoredModels as a function.
type readerFunc func(ctx context.Context) ([]Stored, error)

func (f readerFunc) StoredModels(ctx context.Context) ([]Stored, error) { return f(ctx) }

// alertingModel is a folder model whose web entity raises an alert when Unhealthy.
func alertingModel(name string) string {
	return strings.Replace(model(name), "  - name: web\n", "  - name: web\n    alerts: { unhealthy: { severity: Sev1 } }\n", 1)
}

// Until the stored models have been read once they are unknown, not none, but only they: the folder's models are listed,
// read and alerting meanwhile, the model that may be stored is ErrStoredUnknown, Diagnostics carries the note, and the
// fired alerts are held back (the rules keep their state) for storedGrace, then the folder's are served.
func TestFolderModelsServeWhileTheStoredModelsAreUnknown(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	write(t, dir, "shop.yaml", alertingModel("shop"))
	s, now := newSource(dir)
	f := &fakeStored{err: errors.New("the app is down")}
	s.stored = f
	at := now.Add(-time.Minute)
	s.SetEvaluations(fakeEvals{states: map[string]EntityStatus{"web": {State: "Unhealthy", Changed: at}}})
	if got := names(t, s); len(got) != 1 || got[0] != "custom/shop" {
		t.Errorf("Models = %v", got)
	}
	if _, err := s.Entities(ctx, "custom/shop"); err != nil {
		t.Errorf("a folder model: %v", err)
	}
	if _, err := s.Entities(ctx, "custom/stored"); !errors.Is(err, ErrStoredUnknown) {
		t.Errorf("a model that is not in the folder: %v", err)
	}
	inv := s.InvalidDefinitions(ctx)
	if len(inv) != 1 || !strings.Contains(inv[0].Errors[0], "not read yet: the app is down") {
		t.Errorf("the note = %+v", inv)
	}
	if _, err := s.FiredAlerts(ctx, time.Time{}); !errors.Is(err, ErrStoredUnknown) {
		t.Errorf("FiredAlerts within the grace = %v", err)
	}
	*now = now.Add(storedGrace + time.Second)
	fired, err := s.FiredAlerts(ctx, time.Time{})
	if err != nil || len(fired) == 0 || fired[0].EntityName != "web" {
		t.Errorf("FiredAlerts after the grace = %v, %v", fired, err)
	}
	// A read that works gives the stored models, and the note goes
	f.err, f.list = nil, []Stored{storedModel(t, "orders", 1)}
	*now = now.Add(11 * time.Second)
	if got := names(t, s); len(got) != 2 {
		t.Errorf("after the first read: %v", got)
	}
	if inv := s.InvalidDefinitions(ctx); len(inv) != 0 {
		t.Errorf("the note stays: %+v", inv)
	}
}

// No models are stored and no reader is set (the app has no database): the list is known, empty.
func TestKnownEmptyStoredModelsAreNoNote(t *testing.T) {
	s, _ := newSource("")
	s.stored = &fakeStored{}
	if got := names(t, s); len(got) != 0 {
		t.Errorf("models = %v", got)
	}
	if inv := s.InvalidDefinitions(context.Background()); len(inv) != 0 {
		t.Errorf("note = %+v", inv)
	}
	if err := s.Known(context.Background()); err != nil {
		t.Errorf("Known = %v", err)
	}
}

// The caller's context reaches the reader, whichever read asks (the datasource's token and address are in it).
func TestTheCallersContextReachesTheStoredReader(t *testing.T) {
	var seen []any
	s, now := newSource("")
	s.stored = readerFunc(func(ctx context.Context) ([]Stored, error) {
		seen = append(seen, ctx.Value(ctxKey{}))
		return nil, nil
	})
	ctx := context.WithValue(context.Background(), ctxKey{}, "grafana config")
	for _, read := range []func(){
		func() { s.FolderFiles(ctx) }, func() { s.Loaded(ctx) }, func() { _ = s.Known(ctx) },
	} {
		*now = now.Add(11 * time.Second)
		read()
	}
	if len(seen) != 3 || seen[0] != "grafana config" || seen[1] != "grafana config" || seen[2] != "grafana config" {
		t.Errorf("the reader saw %v", seen)
	}
}

// The read of the stored models is made outside the source's lock, by one caller at a time.
func TestTheStoredReadHoldsNoLockAndIsOneAtATime(t *testing.T) {
	var calls atomic.Int32
	enter, release := make(chan struct{}, 4), make(chan struct{})
	s, _ := newSource("")
	s.stored = readerFunc(func(context.Context) ([]Stored, error) {
		calls.Add(1)
		enter <- struct{}{}
		<-release
		return nil, nil
	})
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() { defer wg.Done(); _ = s.Known(context.Background()) }()
	}
	<-enter // one read is running; the others wait for it
	done := make(chan struct{})
	go func() { s.SetEvaluations(nil); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the source's lock is held during the read")
	}
	close(release)
	wg.Wait()
	if n := calls.Load(); n != 1 {
		t.Errorf("the reader was called %d times", n)
	}
}
