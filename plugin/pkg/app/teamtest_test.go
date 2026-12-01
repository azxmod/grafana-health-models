package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/features/teamsettings"

	"github.com/azxmod/grafana-health-models/pkg/engine/channels/teams/teamsfake"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/platform/access/accesstest"
)

// A test card goes through the team's channel, for its admins only, and its result is the team's delivery.
func TestTeamTestCard(t *testing.T) {
	fake := teamsfake.New()
	srv := httptest.NewServer(fake)
	defer srv.Close()
	t.Setenv(fakeServiceEnv, srv.URL+"/teams/")
	t.Setenv(testStateEnv, filepath.Join(t.TempDir(), "state"))
	a := newInstanceWith(t, map[string]string{"stateEncryptionKey": testKey})
	defer a.Dispose()
	waitHolding(t, a)
	a.access = accesstest.Access()
	a.models.Access = a.access
	a.teams.Access = a.access
	call := func(method, path, login, role, id, body string, h http.HandlerFunc) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.SetPathValue("id", id)
		w := httptest.NewRecorder()
		h(w, as(r, login, role))
		return w
	}
	test := func(login, role, id string) *httptest.ResponseRecorder {
		return call(http.MethodPost, "/teams/"+id+"/test", login, role, id, "", a.teams.HandleTest)
	}
	if w := test("alice", "Viewer", "1"); w.Code != http.StatusBadRequest {
		t.Errorf("no channel yet: %d %s", w.Code, w.Body)
	}
	if w := call(http.MethodPut, "/teams/1", "alice", "Viewer", "1", `{"channel":"19:a@thread.tacv2"}`, a.teams.HandlePut); w.Code != http.StatusOK {
		t.Fatalf("saving the channel: %d %s", w.Code, w.Body)
	}
	if w := test("bob", "Editor", "1"); w.Code != http.StatusForbidden || len(fake.Records()) != 0 {
		t.Errorf("a member sent a test card: %d, %d posts", w.Code, len(fake.Records()))
	}
	w := test("alice", "Viewer", "1")
	var rep teamsettings.Reply
	_ = json.Unmarshal(w.Body.Bytes(), &rep)
	recs := fake.Records()
	if w.Code != http.StatusOK || len(recs) != 1 || recs[0].Channel != "19:a@thread.tacv2" || !strings.Contains(string(recs[0].Activity), "TEST · Test card") {
		t.Fatalf("the admin's test card: %d %s, records %+v", w.Code, w.Body, recs)
	}
	if d, ok := rep.Deliveries[card.KindTeams]; !ok || !d.OK {
		t.Errorf("deliveries: %+v; want the bot's working", rep.Deliveries)
	}
}
