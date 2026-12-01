package dsroute

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

// An answer with no models (a lost permission, or a blip) keeps the datasource's models for a few reads; one that stays
// empty gives them up.
func TestAnEmptyAnswerKeepsTheModelsForAFewReads(t *testing.T) {
	f := &fakeGrafana{lists: map[string][]string{main: {"/m/a"}, "b": {"/m/a", "/m/b"}}}
	r, _ := f.router(t)
	ctx := context.Background()
	if r.Route(ctx, "/m/a") != main {
		t.Fatal("setup")
	}
	f.set(func() { f.lists[main] = nil })
	refresh(r)
	refresh(r)
	if got := r.Route(ctx, "/m/a"); got != main {
		t.Errorf("after two empty answers /m/a routes to %q", got)
	}
	refresh(r)
	if got := r.Route(ctx, "/m/a"); got != "b" {
		t.Errorf("after three empty answers /m/a routes to %q", got)
	}
	f.set(func() { f.lists[main] = []string{"/m/a"} })
	refresh(r)
	if got := r.Route(ctx, "/m/a"); got != main {
		t.Errorf("the models answered again, /m/a routes to %q", got)
	}
}

// GET routes says which models a datasource owns: what its alert rules ask for, so two datasources that list the same
// model don't both raise its alerts.
func TestTheRoutesResourceListsTheModelsADatasourceOwns(t *testing.T) {
	f := &fakeGrafana{lists: map[string][]string{main: {"/m/a"}, "b": {"/m/A", "/m/b"}}}
	r, _ := f.router(t)
	mux := http.NewServeMux()
	Register(mux, r)
	get := func(query string) (int, []string) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/routes"+query, nil))
		var out struct {
			Models []string `json:"models"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out.Models
	}
	if code, got := get("?datasource=b"); code != 200 || !slices.Equal(got, []string{"/m/b"}) {
		t.Errorf("b owns %v (%d); want only /m/b, the other is the provisioned datasource's", got, code)
	}
	if _, got := get("?datasource=" + main); !slices.Equal(got, []string{"/m/a"}) {
		t.Errorf("the provisioned datasource owns %v", got)
	}
	if code, got := get("?datasource=nobody"); code != 200 || got == nil || len(got) != 0 {
		t.Errorf("an unknown datasource owns %v (%d); want an empty list", got, code)
	}
	if code, _ := get(""); code != http.StatusBadRequest {
		t.Errorf("a question without a datasource: %d", code)
	}
}
