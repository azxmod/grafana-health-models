package teammembers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/db/dbtest"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/routes"
)

const group = "11111111-2222-3333-4444-555555555555"

type dir struct{ err error }

func (d dir) Teams(context.Context) ([]grafana.Team, error) {
	return []grafana.Team{{ID: 7, Name: "Engineers"}, {ID: 8, Name: "Empty"}}, d.err
}

func (dir) TeamMembers(_ context.Context, id int64) ([]grafana.TeamMember, error) {
	if id != 7 {
		return nil, nil
	}
	return []grafana.TeamMember{
		{UserID: 2, Login: "bob", Name: "Bob B", Email: "bob@example.com", Admin: true},
		{UserID: 1, Login: "ann", Name: "Ann A", Email: "ann@example.com"},
	}, nil
}

func setup(t *testing.T, d dir, declared bool) (*API, *db.DB) {
	t.Helper()
	database := dbtest.DB(t)
	ops := operations.New(state.OpenUnlocked(state.Use(database)), nil)
	if declared {
		_, err := ops.Change(func(cur operations.Ops) (operations.Ops, error) {
			cur.Teams = map[string]operations.Team{"7": {Group: group, Managed: []string{operations.FieldGroup}}}
			return cur, nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return &API{Ops: ops, Access: access.NewFrom(d), H: func() (*db.DB, error) { return database, nil }}, database
}

func get(t *testing.T, a *API, id string, u *backend.User) (int, Reply) {
	t.Helper()
	mux := http.NewServeMux()
	a.Routes(mux, routes.Plain)
	req := httptest.NewRequest(http.MethodGet, "/teams/"+id+"/members", nil)
	req = req.WithContext(backend.WithUser(req.Context(), u))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var out Reply
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

var (
	admin  = &backend.User{Login: "root", Role: "Admin"}
	ann    = &backend.User{Login: "ann", Role: "Viewer"}
	nobody = &backend.User{Login: "zed", Role: "Viewer"}
)

func TestMembersListedForMembersAndAdmins(t *testing.T) {
	a, _ := setup(t, dir{}, false)
	for _, u := range []*backend.User{admin, ann} {
		code, r := get(t, a, "7", u)
		if code != 200 || r.Count != 2 || r.Hidden || len(r.Members) != 2 || r.Members[0].Login != "ann" || r.Members[0].Email != "ann@example.com" || r.Sync != nil {
			t.Errorf("%s: %d %+v", u.Login, code, r)
		}
	}
	if _, r := get(t, a, "8", admin); r.Count != 0 || len(r.Members) != 0 || r.Hidden {
		t.Errorf("empty team: %+v", r)
	}
}

func TestMembersHiddenFromOthers(t *testing.T) {
	a, _ := setup(t, dir{}, false)
	b, database := setup(t, dir{}, true)
	if _, r := get(t, a, "7", nobody); r.Count != 2 || !r.Hidden || len(r.Members) != 0 {
		t.Errorf("%+v", r)
	}
	// What the sync said, which can quote Graph, is for members and Admins only
	if err := database.PutGroupSync(context.Background(), "7", db.GroupSync{At: time.Now(), Group: group, Err: "Graph said no", Warn: "w"}); err != nil {
		t.Fatal(err)
	}
	if _, r := get(t, b, "7", nobody); r.Sync == nil || r.Sync.Group != group || r.Sync.Error != "" || r.Sync.Warn != "" || r.Sync.At == nil {
		t.Errorf("%+v", r.Sync)
	}
	if _, r := get(t, b, "7", admin); r.Sync.Error != "Graph said no" {
		t.Errorf("%+v", r.Sync)
	}
	if code, _ := get(t, a, "99", admin); code != http.StatusNotFound {
		t.Errorf("unknown team: %d", code)
	}
}

func TestSyncedTeamShowsTheLastSyncAndKeptAdmins(t *testing.T) {
	a, database := setup(t, dir{}, true)
	_, r := get(t, a, "7", admin)
	if r.Sync == nil || r.Sync.Group != group || r.Sync.At != nil {
		t.Fatalf("before any sync: %+v", r.Sync)
	}
	at := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	if err := database.PutGroupSync(context.Background(), "7", db.GroupSync{At: at, Group: group, Added: 1, Kept: []string{"BOB"}}); err != nil {
		t.Fatal(err)
	}
	_, r = get(t, a, "7", admin)
	if r.Sync.At == nil || !r.Sync.At.Equal(at) || r.Sync.Added != 1 || !r.Members[1].Kept || r.Members[0].Kept {
		t.Errorf("%+v %+v", r.Sync, r.Members)
	}
	// A result of another group says nothing about this one
	if err := database.PutGroupSync(context.Background(), "7", db.GroupSync{At: at, Group: "other", Err: "x"}); err != nil {
		t.Fatal(err)
	}
	if _, r = get(t, a, "7", admin); r.Sync.At != nil || r.Sync.Error != "" {
		t.Errorf("%+v", r.Sync)
	}
	if err := database.PutGroupSync(context.Background(), "7", db.GroupSync{At: at, Group: group, Err: "Graph said no"}); err != nil {
		t.Fatal(err)
	}
	if _, r = get(t, a, "7", admin); r.Sync.Error != "Graph said no" {
		t.Errorf("%+v", r.Sync)
	}
}

func TestReadFailureStillAnswers(t *testing.T) {
	a, _ := setup(t, dir{err: errors.New("grafana down")}, true)
	code, r := get(t, a, "7", admin)
	if code != 200 || r.Error == "" || r.Sync == nil || len(r.Members) != 0 {
		t.Errorf("%d %+v", code, r)
	}
}
