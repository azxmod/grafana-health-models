package groupsync

import (
	"context"
	"errors"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/db/dbtest"
	"github.com/azxmod/grafana-health-models/pkg/engine/directory"
	"github.com/azxmod/grafana-health-models/pkg/engine/directory/graphfake"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

const group = "11111111-2222-3333-4444-555555555555"

// fixture is a Grafana with users and one team (ID 7), a fake Graph and the sync between them.
type fixture struct {
	t       *testing.T
	graph   *graphfake.Fake
	sync    *Sync
	users   []grafana.OrgUser
	members map[int64]bool
	// admins are the members that are team admins
	admins  map[int64]bool
	added   []int64
	removed []int64
	failAdd error
	// usersErr fails the read of Grafana's users
	usersErr error
	now      time.Time
}

func newFixture(t *testing.T) *fixture {
	x := &fixture{t: t, graph: graphfake.New(), members: map[int64]bool{}, admins: map[int64]bool{}, now: time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)}
	x.users = []grafana.OrgUser{{ID: 1, Login: "ann", Email: "Ann@Example.com"}, {ID: 2, Login: "bob@example.com", Email: ""}, {ID: 3, Login: "cy", Email: "cy@example.com"}}
	srv := httptest.NewServer(x.graph)
	t.Cleanup(srv.Close)
	c := &directory.Client{Base: srv.URL + "/graph/v1.0", HTTP: srv.Client(), Token: func(context.Context) (string, error) { return "t", nil },
		Sleep: func(context.Context, time.Duration) error { return nil }}
	ops := operations.New(state.OpenUnlocked(state.Use(dbtest.DB(t))), nil)
	x.sync = New(Deps{Ops: ops, Configured: true, Members: c.Members, Exists: c.Exists,
		Users: func(context.Context) ([]grafana.OrgUser, error) { return x.users, x.usersErr },
		TeamMembers: func(context.Context, int64) ([]grafana.TeamMember, error) {
			var out []grafana.TeamMember
			for id := range x.members {
				out = append(out, grafana.TeamMember{UserID: id, Login: x.login(id), Email: x.email(id), Admin: x.admins[id]})
			}
			return out, nil
		},
		Add: func(_ context.Context, _, u int64) error {
			if x.failAdd != nil {
				return x.failAdd
			}
			x.members[u] = true
			x.added = append(x.added, u)
			return nil
		},
		Remove: func(_ context.Context, _, u int64) error {
			delete(x.members, u)
			x.removed = append(x.removed, u)
			return nil
		},
		TeamName: func(context.Context, string) string { return "Engineers" },
		Now:      func() time.Time { return x.now }})
	return x
}

func (x *fixture) login(id int64) string {
	for _, u := range x.users {
		if u.ID == id {
			return u.Login
		}
	}
	return "u"
}

func (x *fixture) email(id int64) string {
	for _, u := range x.users {
		if u.ID == id {
			return u.Email
		}
	}
	return ""
}

// declare sets the team's group as the settings file manages it ("": none).
func (x *fixture) declare(g string, managed bool) {
	x.t.Helper()
	_, err := x.sync.Ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		cur.Teams = map[string]operations.Team{"7": {Group: g}}
		if managed {
			t := cur.Teams["7"]
			t.Managed = []string{operations.FieldGroup}
			cur.Teams["7"] = t
		}
		return cur, nil
	})
	if err != nil {
		x.t.Fatal(err)
	}
}

func (x *fixture) setGroup(ms ...graphfake.Member) {
	_ = x.graph.Set(map[string][]graphfake.Member{group: ms})
}

func (x *fixture) result() Result {
	x.sync.mu.Lock()
	defer x.sync.mu.Unlock()
	return x.sync.results["7"]
}

// Members are matched by email (case ignored), else by login; the others are added later; non-members are removed.
func TestRoundAddsRemovesAndCounts(t *testing.T) {
	x := newFixture(t)
	x.declare(group, true)
	x.members[3] = true // not in the group
	x.setGroup(
		graphfake.Member{ID: "a", Mail: "ann@example.com", Login: "ann@corp"},        // by email, case ignored
		graphfake.Member{ID: "b", Mail: "", Login: "Bob@Example.com"},                // by login = UPN
		graphfake.Member{ID: "c", Mail: "dee@example.com", Login: "dee@example.com"}, // no Grafana user yet
	)
	x.sync.Round(context.Background())
	r := x.result()
	if r.Err != "" || r.Added != 2 || r.Removed != 1 || r.NotSignedIn != 1 {
		t.Fatalf("result %+v", r)
	}
	if !x.members[1] || !x.members[2] || x.members[3] {
		t.Errorf("members %v", x.members)
	}
	// Again: nothing to do
	x.sync.Round(context.Background())
	if r := x.result(); r.Added != 0 || r.Removed != 0 || r.NotSignedIn != 1 {
		t.Errorf("second round %+v", r)
	}
	// Dee signs in: added by the next sync
	x.users = append(x.users, grafana.OrgUser{ID: 4, Login: "dee", Email: "dee@example.com"})
	x.sync.Round(context.Background())
	if r := x.result(); r.Added != 1 || r.NotSignedIn != 0 || !x.members[4] {
		t.Errorf("after sign-in %+v %v", r, x.members)
	}
}

func TestRoundPagesAndRetries(t *testing.T) {
	x := newFixture(t)
	x.declare(group, true)
	x.setGroup(graphfake.Member{ID: "a", Mail: "ann@example.com"}, graphfake.Member{ID: "c", Mail: "cy@example.com"}, graphfake.Member{ID: "d", Mail: "x@example.com"})
	x.graph.SetMode(1, 2, 0)
	x.sync.Round(context.Background())
	if r := x.result(); r.Err != "" || r.Added != 2 || r.NotSignedIn != 1 {
		t.Errorf("result %+v", r)
	}
}

// A Graph refusal changes nothing and is the result Diagnostics shows.
func TestRoundGraphErrorChangesNothing(t *testing.T) {
	x := newFixture(t)
	x.declare(group, true)
	x.members[3] = true
	x.setGroup(graphfake.Member{ID: "a", Mail: "ann@example.com"})
	x.graph.SetMode(0, 0, 403)
	x.sync.Round(context.Background())
	r := x.result()
	if !strings.Contains(r.Err, "GroupMember.Read.All") || !x.members[3] || len(x.added)+len(x.removed) != 0 {
		t.Errorf("result %+v, members %v", r, x.members)
	}
	notes := x.sync.Notes(context.Background())
	if len(notes) != 1 || notes[0].Severity != "error" || !strings.Contains(notes[0].What, "Engineers") {
		t.Errorf("notes %+v", notes)
	}
}

func TestRoundGrafanaChangeFails(t *testing.T) {
	x := newFixture(t)
	x.declare(group, true)
	x.setGroup(graphfake.Member{ID: "a", Mail: "ann@example.com"})
	x.failAdd = errors.New("403 forbidden")
	x.sync.Round(context.Background())
	if r := x.result(); !strings.Contains(r.Err, "forbidden") {
		t.Errorf("result %+v", r)
	}
}

// A team whose group is no longer declared is left alone: no sync, no result.
func TestUndeclaredGroupIsNotSynced(t *testing.T) {
	x := newFixture(t)
	x.declare(group, false)
	x.members[3] = true
	x.setGroup()
	x.sync.Round(context.Background())
	if x.graph.Requests != 0 || !x.members[3] {
		t.Errorf("requests %d, members %v", x.graph.Requests, x.members)
	}
	if n := x.sync.Notes(context.Background()); len(n) != 0 {
		t.Errorf("notes %+v", n)
	}
}

func TestNotesCriticalWithoutDirectory(t *testing.T) {
	x := newFixture(t)
	x.declare(group, true)
	x.sync.Configured = false
	n := x.sync.Notes(context.Background())
	if len(n) != 1 || n[0].Severity != "critical" || !strings.Contains(n[0].What, "isn't set up") {
		t.Errorf("notes %+v", n)
	}
	x.sync.Configured, x.sync.Problem = true, "the directory needs its tenant ID"
	if n := x.sync.Notes(context.Background()); len(n) != 1 || !strings.Contains(n[0].What, "tenant ID") {
		t.Errorf("notes %+v", n)
	}
}

// A round is due at start, every 5 minutes and when the declared groups change.
func TestTickDue(t *testing.T) {
	x := newFixture(t)
	x.declare(group, true)
	x.setGroup(graphfake.Member{ID: "a", Mail: "ann@example.com"})
	ctx := context.Background()
	x.sync.Tick(ctx)
	if x.result().Added != 1 {
		t.Fatalf("first tick: %+v", x.result())
	}
	n := x.graph.Requests
	x.now = x.now.Add(time.Minute)
	x.sync.Tick(ctx)
	if x.graph.Requests != n {
		t.Error("a round within the interval and without a change")
	}
	x.declare("66666666-2222-3333-4444-555555555555", true)
	x.sync.Tick(ctx)
	if x.graph.Requests == n {
		t.Error("no round after the group changed")
	}
	n = x.graph.Requests
	x.now = x.now.Add(interval)
	x.sync.Tick(ctx)
	if x.graph.Requests == n {
		t.Error("no round after the interval")
	}
}

// A team admin who isn't in the group is kept while the tenant still has them (looked up by mail, else sign-in name,
// case ignored); plain members and admins the tenant lost are removed.
func TestTeamAdminsAreKeptWhileTheTenantHasThem(t *testing.T) {
	x := newFixture(t)
	x.declare(group, true)
	x.members[1], x.members[2], x.members[3] = true, true, true
	x.admins[2], x.admins[3] = true, true // bob and cy are admins, neither is in the group
	x.setGroup(graphfake.Member{ID: "a", Mail: "ann@example.com"})
	x.graph.SetUsers([]graphfake.Member{{ID: "2", Login: "BOB@example.com"}}, 0) // the tenant has bob (by sign-in name), not cy
	x.sync.Round(context.Background())
	r := x.result()
	if r.Err != "" || r.Warn != "" || r.Kept != 1 || r.Removed != 1 || r.Added != 0 {
		t.Fatalf("result %+v", r)
	}
	if !x.members[1] || !x.members[2] || x.members[3] {
		t.Errorf("members %v", x.members)
	}
	notes := x.sync.Notes(context.Background())
	if len(notes) != 1 || !strings.Contains(notes[0].What, "1 kept as team admin") {
		t.Errorf("notes %+v", notes)
	}
}

// A lookup that is refused (no User.Read.All) removes no admin, and Diagnostics says which permission is missing.
func TestAdminLookupErrorKeepsTheAdmin(t *testing.T) {
	x := newFixture(t)
	x.declare(group, true)
	x.members[1], x.members[3] = true, true
	x.admins[3] = true
	x.setGroup(graphfake.Member{ID: "a", Mail: "ann@example.com"})
	x.graph.SetUsers(nil, 403)
	x.sync.Round(context.Background())
	r := x.result()
	if r.Err != "" || r.Kept != 1 || r.Removed != 0 || !x.members[3] || !strings.Contains(r.Warn, "User.Read.All") {
		t.Fatalf("result %+v, members %v", r, x.members)
	}
	var warned bool
	for _, n := range x.sync.Notes(context.Background()) {
		warned = warned || (n.Severity == "warning" && strings.Contains(n.What, "User.Read.All"))
	}
	if !warned {
		t.Error("no warning about User.Read.All")
	}
}

// A round with a failed team is made again after a minute, not after five.
func TestFailedRoundIsRetriedSoon(t *testing.T) {
	x := newFixture(t)
	x.declare(group, true)
	x.setGroup(graphfake.Member{ID: "a", Mail: "ann@example.com"})
	x.graph.SetMode(0, 0, 403)
	ctx := context.Background()
	x.sync.Tick(ctx)
	n := x.graph.Requests
	x.graph.SetMode(0, 0, 0)
	x.now = x.now.Add(30 * time.Second)
	x.sync.Tick(ctx)
	if x.graph.Requests != n {
		t.Error("retried within the minute")
	}
	x.now = x.now.Add(time.Minute)
	x.sync.Tick(ctx)
	if x.graph.Requests == n || x.result().Err != "" || x.result().Added != 1 {
		t.Errorf("not retried: %+v", x.result())
	}
}

// A failed read of Grafana's users changes nothing, and neither does an error on the group's second page: a partial
// group is never taken for the whole one.
func TestFailedReadsChangeNothing(t *testing.T) {
	x := newFixture(t)
	x.declare(group, true)
	x.members[3] = true
	x.setGroup(graphfake.Member{ID: "a", Mail: "ann@example.com"}, graphfake.Member{ID: "b", Mail: "cy@example.com"})
	x.usersErr = errors.New("500 users")
	x.sync.Round(context.Background())
	if r := x.result(); !strings.Contains(r.Err, "500 users") || len(x.added)+len(x.removed) != 0 || !x.members[3] {
		t.Errorf("users read failed: %+v, members %v", r, x.members)
	}
	x.usersErr = nil
	x.graph.SetMode(1, 0, 0)
	x.graph.SetLaterPagesStatus(500)
	x.sync.Round(context.Background())
	if r := x.result(); !strings.Contains(r.Err, "500") || len(x.added)+len(x.removed) != 0 || !x.members[3] {
		t.Errorf("page 2 failed: %+v, members %v", r, x.members)
	}
}

// The result of each round is stored for the pages: the kept admins' logins, the error, and a team that stops syncing
// loses its row.
func TestRoundStoresTheResult(t *testing.T) {
	x := newFixture(t)
	saved := map[string]db.GroupSync{}
	x.sync.Save = func(_ context.Context, team string, r db.GroupSync) error { saved[team] = r; return nil }
	x.sync.Keep = func(_ context.Context, teams []string) error {
		for id := range saved {
			if !slices.Contains(teams, id) {
				delete(saved, id)
			}
		}
		return nil
	}
	x.declare(group, true)
	x.members[1], x.members[2], x.members[3] = true, true, true
	x.admins[2], x.admins[3] = true, true
	x.setGroup(graphfake.Member{ID: "a", Mail: "ann@example.com"})
	x.graph.SetUsers([]graphfake.Member{{ID: "2", Login: "BOB@example.com"}}, 0)
	x.sync.Round(context.Background())
	got := saved["7"]
	if !got.At.Equal(x.now) || got.Group != group || got.Removed != 1 || !slices.Equal(got.Kept, []string{"bob@example.com"}) || got.Err != "" {
		t.Fatalf("stored %+v", got)
	}
	x.graph.SetMode(0, 0, 403)
	x.sync.Round(context.Background())
	if saved["7"].Err == "" {
		t.Errorf("a failed round should store its error: %+v", saved["7"])
	}
}
