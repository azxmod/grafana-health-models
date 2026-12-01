package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/features/teamsettings"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// putFollow is PUT teams/{id}/follow as the login.
func (m modelApi) putFollow(login, role, team, body string) (int, teamsettings.Reply) {
	r := as(httptest.NewRequest(http.MethodPut, "/teams/"+team+"/follow", strings.NewReader(body)), login, role)
	r.SetPathValue("id", team)
	w := httptest.NewRecorder()
	m.a.teams.HandlePutFollow(w, r)
	var rep teamsettings.Reply
	_ = json.Unmarshal(w.Body.Bytes(), &rep)
	return w.Code, rep
}

// A team's admin makes the team follow any model from the team settings, no approval; the owner's admins see it and end it;
// an Assigned subscription is theirs alone; a team without a channel can't follow; each change is on the model's record.
func TestATeamFollowsAModelFromItsOwnPage(t *testing.T) {
	m := newModelApi(t)
	m.a.posters = map[string]card.Poster{card.KindTeams: nil} // the bot is set up: a channel for a model needs it
	m.owner("alice", "Viewer", "custom/shop", `{"action":"take","team":"1"}`)
	m.put("alice", "Viewer", "custom/shop", `{"notifications":true,"subscription":{"team":"1","value":{"kind":"assigned","entities":["web"]}}}`)
	body := `{"modelId":"custom/shop","subscription":{"all":true,"filter":"unhealthy","channel":"19:o@thread.tacv2"}}`
	// Platform (2): a member can't, its admin can
	if code, _ := m.putFollow("erin", "Viewer", "2", body); code != http.StatusForbidden {
		t.Errorf("a member made the team follow: %d", code)
	}
	code, rep := m.putFollow("dana", "Viewer", "2", body)
	if code != http.StatusOK || len(rep.Subscriptions) != 1 || rep.Subscriptions[0].Kind != "following" || !rep.Subscriptions[0].All ||
		rep.Subscriptions[0].Filter != "unhealthy" || rep.Subscriptions[0].Channel != "19:o@thread.tacv2" {
		t.Fatalf("follow: %d %+v", code, rep.Subscriptions)
	}
	// The owner's Assigned subscription and the model's cards are untouched; the copy goes to Platform's override channel
	ops := now(m)
	if sub := ops.ModelOf("custom/shop").Subscriptions["1"]; sub.Kind != "assigned" {
		t.Errorf("the owner's subscription: %+v", sub)
	}
	if got := strings.Join(ops.ForNotifier().Route("custom/shop", "web"), ","); got != "1" {
		t.Errorf("web is routed to %s; Following must not change it", got)
	}
	if c := ops.ForNotifier().Copies("custom/shop", "cache"); len(c) != 1 || c[0].Team != "2" || c[0].Targets["teams"] != "19:o@thread.tacv2" {
		t.Errorf("copies: %+v", c)
	}
	if lc := ops.ModelOf("custom/shop").LastChange; lc == nil || lc.By != "dana" || !strings.Contains(lc.What, "Platform team follows") {
		t.Errorf("last change: %+v", lc)
	}
	// The same team again changes nothing; a team's admin can't touch an Assigned subscription; no channel, no follow
	if code, _ := m.putFollow("alice", "Viewer", "1", `{"modelId":"custom/shop","subscription":{"all":true}}`); code != http.StatusForbidden {
		t.Errorf("the owner's Assigned team followed: %d", code)
	}
	if code, _ := m.putFollow("admin", "Admin", "3", body); code != http.StatusBadRequest {
		t.Errorf("a team without a channel followed: %d", code)
	}
	if code, _ := m.putFollow("dana", "Viewer", "2", `{"modelId":"custom/shop","subscription":{"filter":"all"}}`); code != http.StatusBadRequest {
		t.Errorf("nothing to follow: %d", code)
	}
	if code, _ := m.putFollow("dana", "Viewer", "2", `{"modelId":"custom/shop","subscription":{"all":true,"channel":"general"}}`); code != http.StatusBadRequest {
		t.Errorf("a channel that is no ID: %d", code)
	}
	// The owner's admin sees it in the model's settings and ends it
	if got := m.get("alice", "Viewer", "custom/shop").Subscriptions["2"]; got.Kind != "following" || !got.All {
		t.Errorf("the model page: %+v", got)
	}
	if code, rep := m.put("alice", "Viewer", "custom/shop", `{"subscription":{"team":"2","value":null}}`); code != http.StatusOK || len(rep.Subscriptions) != 1 {
		t.Errorf("the owner ended it: %d %+v", code, rep.Subscriptions)
	}
	// Either side: the team ends its own too
	m.putFollow("dana", "Viewer", "2", body)
	code, rep = m.putFollow("dana", "Viewer", "2", `{"modelId":"custom/shop","subscription":null}`)
	if code != http.StatusOK || len(rep.Subscriptions) != 0 {
		t.Errorf("the team ended it: %d %+v", code, rep.Subscriptions)
	}
}

// A channel for a model needs the Teams bot; without it the save is refused with a message that says so.
func TestAChannelOverrideNeedsTheBot(t *testing.T) {
	m := newModelApi(t)
	m.owner("alice", "Viewer", "custom/shop", `{"action":"take","team":"1"}`)
	code, _ := m.putFollow("dana", "Viewer", "2", `{"modelId":"custom/shop","subscription":{"all":true,"channel":"19:o@thread.tacv2"}}`)
	if code != http.StatusBadRequest {
		t.Errorf("an override without the bot: %d", code)
	}
	if code, _ := m.put("alice", "Viewer", "custom/shop", `{"subscription":{"team":"2","value":{"kind":"assigned","entities":["web"],"channel":"19:o@thread.tacv2"}}}`); code != http.StatusBadRequest {
		t.Errorf("an Assigned override without the bot: %d", code)
	}
	if code, _ := m.putFollow("dana", "Viewer", "2", `{"modelId":"custom/shop","subscription":{"all":true}}`); code != http.StatusOK {
		t.Errorf("a follow without an override: %d", code)
	}
}
