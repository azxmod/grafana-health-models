package mute

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
)

// twoTeamOps: team 2 acts on checkout, team 1 follows every entity: the alert's card goes to team 2 and a copy to team 1.
func twoTeamOps() notify.Operations {
	m := ownership.Model{Subscriptions: map[string]ownership.Subscription{
		"2": {Kind: ownership.KindAssigned, Entities: []string{"checkout"}},
		"1": {Kind: ownership.KindFollowing, All: true},
	}}
	teams := []notify.Team{{ID: "1", Targets: map[string]string{card.KindTeams: "19:chan@thread.tacv2"}},
		{ID: "2", Targets: map[string]string{card.KindTeams: "19:app-a@thread.tacv2"}},
		{ID: "3", Targets: map[string]string{card.KindTeams: "19:app-b@thread.tacv2"}}}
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

// membersOf: "member" and "teamadmin" are members of team 2 (the Assigned team), "followmember" of team 1 (the Follow
// copy's), org Admins of every team.
func membersOf(_ context.Context, u *backend.User, team string) (bool, error) {
	if u == nil {
		return false, nil
	}
	return u.Role == "Admin" || (team == "2" && (u.Login == "member" || u.Login == "teamadmin")) ||
		(team == "1" && u.Login == "followmember"), nil
}

func alertFixture(t *testing.T) (fixture, *notifytest.FakeBot) {
	t.Helper()
	f := &notifytest.FakeBot{}
	file := filepath.Join(t.TempDir(), "state")
	x := on(state.OpenUnlocked(state.Use(statetest.At(file))), f, twoTeamOps)
	x.m = New(x.n, membersOf)
	x.send(t, notifytest.On("checkout", "firing", "Unhealthy"))
	return x, f
}

func (x fixture) alertPost(login, role string, form url.Values) *httptest.ResponseRecorder {
	form.Set("scope", "alert")
	r := httptest.NewRequest(http.MethodPost, "/mute", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("X-Grafana-Org-Id", "1")
	r = r.WithContext(backend.WithUser(r.Context(), &backend.User{Login: login, Role: role}))
	w := httptest.NewRecorder()
	x.m.HandleMute(w, r)
	return w
}

// A mute of the alert reaches the card of every team that got it, the Following copy's included, and the unmute ends all.
func TestAlertMuteReachesEveryTeamGroup(t *testing.T) {
	x, f := alertFixture(t)
	open := x.n.Records().OpenAlerts()
	if len(open) != 1 || len(open[0].Teams) != 2 {
		t.Fatalf("open alerts: %+v", open)
	}
	a := open[0]
	key := a.Teams[0].MuteKey
	muted := func() map[string]bool {
		out := map[string]bool{}
		for _, tm := range a.Teams {
			_, ok := x.n.Records().MuteOf(tm.Group, time.Now())
			out[tm.Team] = ok
		}
		return out
	}

	before := time.Now()
	w := x.alertPost("teamadmin", "Editor", url.Values{"card": {key}, "action": {"mute"}, "for": {"4h"}, "reason": {" deploying "}})
	if w.Code != http.StatusOK {
		t.Fatalf("mute: %d %s", w.Code, w.Body.String())
	}
	if got := muted(); !got["1"] || !got["2"] {
		t.Errorf("muted = %v, want the Assigned team and the Following copy", got)
	}
	for _, tm := range a.Teams {
		m, _ := x.n.Records().MuteOf(tm.Group, time.Now())
		if m.By != "teamadmin" || m.Reason != "deploying" || m.Commitment != "Checkout" || m.Until.Before(before.Add(4*time.Hour-time.Second)) {
			t.Errorf("team %s's mute: %+v", tm.Team, m)
		}
	}
	// The cards were redrawn saying it
	if !strings.Contains(notifytest.LastUpdate(t, f), mutedText) {
		t.Errorf("the card doesn't say it's muted:\n%s", notifytest.LastUpdate(t, f))
	}
	// The handle-side facts agree
	if open := x.n.Records().OpenAlerts(); len(open) != 1 {
		t.Errorf("the mute closed the card: %+v", open)
	}

	// Unmuting reaches all of them, and a second unmute with nothing muted is harmless
	for range 2 {
		if w := x.alertPost("admin", "Admin", url.Values{"card": {a.Teams[1].MuteKey}, "action": {"unmute"}}); w.Code != http.StatusOK {
			t.Fatalf("unmute: %d %s", w.Code, w.Body.String())
		}
	}
	if got := muted(); got["1"] || got["2"] {
		t.Errorf("muted after the unmute = %v", got)
	}
}

func TestAlertMuteRights(t *testing.T) {
	x, _ := alertFixture(t)
	key := x.n.Records().OpenAlerts()[0].Teams[0].MuteKey
	mute := url.Values{"card": {key}, "action": {"mute"}, "for": {"1h"}}
	clone := func(v url.Values) url.Values {
		c := url.Values{}
		for k, vs := range v {
			c[k] = append([]string(nil), vs...)
		}
		return c
	}
	// A Viewer, and a member of a team that only got the Following copy, are refused
	for _, who := range [][2]string{{"viewer", "Viewer"}, {"followmember", "Editor"}} {
		if w := x.alertPost(who[0], who[1], clone(mute)); w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "needs a member") {
			t.Errorf("%s mutes the alert: %d %s, want 403", who[0], w.Code, w.Body.String())
		}
	}
	for _, tm := range x.n.Records().OpenAlerts()[0].Teams {
		if _, ok := x.n.Records().MuteOf(tm.Group, time.Now()); ok {
			t.Errorf("a refused mute was kept for team %s", tm.Team)
		}
	}
	// A member of the acting team may, for every team that got the card
	if w := x.alertPost("member", "Editor", clone(mute)); w.Code != http.StatusOK {
		t.Fatalf("member mutes: %d %s, want 200", w.Code, w.Body.String())
	}
	for _, tm := range x.n.Records().OpenAlerts()[0].Teams {
		if _, ok := x.n.Records().MuteOf(tm.Group, time.Now()); !ok {
			t.Errorf("team %s is not muted by its member's mute", tm.Team)
		}
	}
	if w := x.alertPost("member", "Editor", url.Values{"card": {key}, "action": {"unmute"}}); w.Code != http.StatusOK {
		t.Errorf("member unmutes: %d %s", w.Code, w.Body.String())
	}
	// An unknown card, a missing duration and an unknown action
	if w := x.alertPost("admin", "Admin", url.Values{"card": {"0000"}, "action": {"mute"}, "for": {"1h"}}); w.Code != http.StatusNotFound {
		t.Errorf("unknown card: %d, want 404", w.Code)
	}
	if w := x.alertPost("admin", "Admin", url.Values{"card": {key}, "action": {"mute"}, "for": {"2h"}}); w.Code != http.StatusBadRequest {
		t.Errorf("unknown duration: %d, want 400", w.Code)
	}
	if w := x.alertPost("admin", "Admin", url.Values{"card": {key}, "action": {"nope"}}); w.Code != http.StatusBadRequest {
		t.Errorf("unknown action: %d, want 400", w.Code)
	}
	// An org Admin may
	if w := x.alertPost("admin", "Admin", clone(mute)); w.Code != http.StatusOK {
		t.Errorf("org Admin mutes: %d %s", w.Code, w.Body.String())
	}
}
