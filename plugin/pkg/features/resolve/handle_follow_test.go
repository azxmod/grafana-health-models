package resolve

import (
	"context"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
)

// twoTeamOps: a model without an owner; team 2 acts on checkout, team 1 follows every entity, so the alert's card goes to team 2 and a copy to
// team 1.
func twoTeamOps() notify.Operations {
	m := ownership.Model{Subscriptions: map[string]ownership.Subscription{
		"2": {Kind: ownership.KindAssigned, Entities: []string{"checkout"}},
		"1": {Kind: ownership.KindFollowing, All: true},
	}}
	teams := []notify.Team{{ID: "1", Targets: map[string]string{card.KindTeams: "19:chan@thread.tacv2"}},
		{ID: "2", Targets: map[string]string{card.KindTeams: "19:app-b@thread.tacv2"}},
		{ID: "3", Targets: map[string]string{card.KindTeams: "19:chan@thread.tacv2"}}}
	d := ownership.Destinations{}
	for _, t := range teams {
		d[t.ID] = t.Targets
	}
	return notify.Operations{Notifications: true, Teams: teams,
		Route: func(model, entity string) []string {
			var ids []string
			if strings.EqualFold(model, notifytest.ShopID) {
				for _, r := range ownership.Route(m, d, entity) {
					ids = append(ids, r.Team)
				}
			}
			return ids
		},
		Copies: func(model, entity string) []ownership.Copy {
			if !strings.EqualFold(model, notifytest.ShopID) {
				return nil
			}
			return ownership.Copies(m, d, entity)
		},
		Owners: func() []string { return ownership.Owners(map[string]ownership.Model{"shop": m}) }}
}

// twoTeamFixture is the fixture with the alert's card at team 2 and a copy at team 1.
func twoTeamFixture(t *testing.T) fixture {
	t.Helper()
	am, bot := notifytest.NewAlertmanager(), &notifytest.FakeBot{}
	n := notify.New(notify.Options{Channels: map[string]card.Poster{card.KindTeams: bot},
		State: state.OpenUnlocked(state.Use(statetest.At(filepath.Join(t.TempDir(), "state")))), FiringNow: am.Read,
		Operations: twoTeamOps, ResolveSecret: secret})
	admins := func(_ context.Context, u *backend.User, team string) (bool, error) {
		return u != nil && (u.Role == "Admin" || (u.Login == "teamadmin" && team == "2") || (u.Login == "followadmin" && team == "1")), nil
	}
	// "member" and "teamadmin" are in team 2 (acts), "followmember" and "followadmin" in team 1 (the copy's)
	members := func(_ context.Context, u *backend.User, team string) (bool, error) {
		return u != nil && (u.Role == "Admin" || (team == "2" && (u.Login == "member" || u.Login == "teamadmin")) ||
			(team == "1" && (u.Login == "followmember" || u.Login == "followadmin"))), nil
	}
	x := fixture{n: n, r: New(n, members, admins, am.Fired), am: am, bot: bot}
	x.send(t, firing)
	return x
}

func TestHandleResolveTellsTheCopiesThreadsToo(t *testing.T) {
	x := twoTeamFixture(t)
	key := x.n.Records().OpenAlerts()[0].Teams[0].MuteKey
	if code, _, body := x.handle("Editor", "teamadmin", http.MethodPost, "", url.Values{"card": {key}, "action": {"resolve"}, "reason": {"fixed"}}); code != http.StatusOK {
		t.Fatalf("resolve: %d %s", code, body)
	}
	if open := x.n.Records().OpenAlerts(); len(open) != 0 {
		t.Errorf("open after the resolve: %+v", open)
	}
	// The card and its copy each have the line, with the reason
	lines := 0
	for _, r := range x.bot.Replies {
		if strings.Contains(string(mustJSON(t, r)), "Resolved manually by teamadmin: fixed") {
			lines++
		}
	}
	if lines != 2 {
		t.Errorf("threads with the resolve line = %d (replies %d), want the card's and the copy's", lines, len(x.bot.Replies))
	}
}

// A member of the acting team may mute the alert but not resolve it (403); a team admin of it, and an org Admin, may
// both; a member or admin of a team that only got a Following copy may do neither.
func TestHandleRightsOfTheActingAndTheFollowingTeam(t *testing.T) {
	x := twoTeamFixture(t)
	key := x.n.Records().OpenAlerts()[0].Teams[0].MuteKey
	for _, c := range []struct {
		login, role         string
		canMute, canResolve bool
	}{
		{"member", "Editor", true, false},
		{"teamadmin", "Editor", true, true},
		{"admin", "Admin", true, true},
		{"followmember", "Editor", false, false},
		{"followadmin", "Editor", false, false},
	} {
		code, s, body := x.handle(c.role, c.login, http.MethodGet, "?card="+key, nil)
		if code != http.StatusOK || len(s.Teams) != 2 || s.CanMute != c.canMute || s.CanResolve != c.canResolve {
			t.Errorf("%s: %d canMute %v canResolve %v, want %v and %v\n%s", c.login, code, s.CanMute, s.CanResolve, c.canMute, c.canResolve, body)
		}
	}
	for _, login := range []string{"member", "followmember", "followadmin"} {
		if code, _, body := x.handle("Editor", login, http.MethodPost, "", url.Values{"card": {key}, "action": {"resolve"}}); code != http.StatusForbidden {
			t.Errorf("%s resolves: %d %s, want 403", login, code, body)
		}
	}
	if len(x.n.Records().OpenAlerts()) != 1 {
		t.Error("a refused resolve closed the card")
	}
}

// The alert is muted only when every team that got it is; some of them is "muted for X of Y".
func TestHandleReportsAPartlyMutedAlert(t *testing.T) {
	x := twoTeamFixture(t)
	a := x.n.Records().OpenAlerts()[0]
	key := a.Teams[0].MuteKey
	mute := func(group string) {
		t.Helper()
		m := records.Mute{Muted: card.Muted{By: "someone", Until: time.Now().Add(time.Hour)}, At: time.Now()}
		if err := x.n.Records().SetMute(group, m); err != nil {
			t.Fatal(err)
		}
	}
	_, s, _ := x.handle("Admin", "admin", http.MethodGet, "?card="+key, nil)
	if s.Mute != nil || s.MutedTeams != 0 {
		t.Errorf("nothing muted: %+v", s)
	}
	mute(a.Teams[0].Group)
	if _, s, _ = x.handle("Admin", "admin", http.MethodGet, "?card="+key, nil); s.Mute != nil || s.MutedTeams != 1 {
		t.Errorf("one of two muted: mute %v, mutedTeams %d, want none and 1", s.Mute, s.MutedTeams)
	}
	mute(a.Teams[1].Group)
	if _, s, _ = x.handle("Admin", "admin", http.MethodGet, "?card="+key, nil); s.Mute == nil || s.MutedTeams != 2 {
		t.Errorf("both muted: mute %v, mutedTeams %d", s.Mute, s.MutedTeams)
	}
}
