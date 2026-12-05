package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/features/teamsettings"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/platform/access/accesstest"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

func as(r *http.Request, login, role string) *http.Request {
	return r.WithContext(backend.WithUser(r.Context(), &backend.User{Login: login, Role: role}))
}

// A team with a Workflow link posts through it, one with only a channel through the bot, one with neither can't
// receive; the link never shows outside the state.
func TestTeamsPostThroughTheirChannelAndHideTheirLink(t *testing.T) {
	ops := operations.Ops{Teams: map[string]operations.Team{
		"1": {Channel: "19:a@thread.tacv2"},
		"2": {Channel: "19:p@thread.tacv2", Workflow: "https://prod-1.uksouth.logic.azure.com/workflows/x"},
		"3": {DefaultModels: []string{"custom/shop"}}}}
	n := ops.ForNotifier()
	if len(n.Teams) != 2 || n.Teams[0].Targets[card.KindTeams] != "19:a@thread.tacv2" ||
		n.Teams[1].Targets[card.KindWorkflow] == "" || n.Teams[1].Targets[card.KindTeams] != "" {
		t.Errorf("notifier's teams: %+v", n)
	}
	b, _ := json.Marshal(ops.Shown())
	if strings.Contains(string(b), "workflows") || !strings.Contains(string(b), `"workflowSet":true`) {
		t.Errorf("shown: %s", b)
	}
}

// A team's admins and org Admins change its channel and default model; a member doesn't. A save keeps the Workflow
// link unless it's changed or removed.
func TestOnlyTeamAdminsChangeTheirSettings(t *testing.T) {
	t.Setenv(testStateEnv, filepath.Join(t.TempDir(), "state"))
	a := newInstanceWith(t, map[string]string{"stateEncryptionKey": testKey})
	defer a.Dispose()
	waitHolding(t, a)
	a.access = accesstest.Access()
	a.models.Access = a.access
	a.teams.Access = a.access
	put := func(login, role, id, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPut, "/teams/"+id, strings.NewReader(body))
		r.SetPathValue("id", id)
		w := httptest.NewRecorder()
		a.teams.HandlePut(w, as(r, login, role))
		return w
	}
	if w := put("bob", "Editor", "1", `{"channel":"19:b@thread.tacv2"}`); w.Code != http.StatusForbidden {
		t.Errorf("a member saved: %d %s", w.Code, w.Body)
	}
	w := put("alice", "Viewer", "1", `{"defaultModels":["custom/shop"],"channel":"19:a@thread.tacv2","workflowUrl":"https://prod-1.uksouth.logic.azure.com/workflows/a"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("the team admin: %d %s", w.Code, w.Body)
	}
	var rep teamsettings.Reply
	_ = json.Unmarshal(w.Body.Bytes(), &rep)
	if rep.Settings == nil || strings.Join(rep.Settings.DefaultModels, ",") != "custom/shop" || !rep.Settings.WorkflowSet || !rep.CanEdit || strings.Contains(w.Body.String(), "workflows/a") || !strings.Contains(w.Body.String(), `"workflowHint":"prod-1.uksouth.logic.azure.com/workflows"`) { // the hint is the host and the first path segment, nothing of the rest
		t.Errorf("reply: %s", w.Body)
	}
	if w := put("alice", "Viewer", "1", `{"channel":"19:a2@thread.tacv2"}`); w.Code != http.StatusOK || a.ops.Get().Teams["1"].Workflow == "" {
		t.Errorf("a save without the link lost it: %d %+v", w.Code, a.ops.Get().Teams["1"])
	}
	if w := put("alice", "Viewer", "2", `{}`); w.Code != http.StatusForbidden {
		t.Errorf("another team's settings: %d", w.Code)
	}
	if w := put("root", "Admin", "2", `{"channel":"general"}`); w.Code != http.StatusBadRequest {
		t.Errorf("a channel that isn't one: %d %s", w.Code, w.Body)
	}
	if w := put("root", "Admin", "2", `{"removeWorkflow":true}`); w.Code != http.StatusOK {
		t.Errorf("an Admin: %d", w.Code)
	}
	if w := put("root", "Admin", "9", `{}`); w.Code != http.StatusNotFound {
		t.Errorf("no such team: %d", w.Code)
	}
	ok, _ := a.access.MayMute(context.Background(), &backend.User{Login: "bob", Role: "Viewer"}, "1")
	no, _ := a.access.MayMute(context.Background(), &backend.User{Login: "bob", Role: "Editor"}, "2")
	if !ok || no {
		t.Errorf("bob mutes app-a's cards %v, platform's %v", ok, no)
	}
}
