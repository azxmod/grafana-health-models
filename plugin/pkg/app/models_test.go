package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/features/models"
	"github.com/azxmod/grafana-health-models/pkg/platform/access/accesstest"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

func TestAModelPostsUnlessSwitchedOff(t *testing.T) {
	off := false
	o := operations.Ops{Models: map[string]operations.Model{"custom/shop": {AlertsSource: "grafana"}}}
	if o.OffModel("custom/pay") || o.OffModel("custom/shop") || o.ModelOf("custom/pay").AlertsSource != "" {
		t.Error("the defaults: notifications on, owner or not, Azure alerts")
	}
	s := operations.Model{AlertsSource: "grafana", Owner: "1", Notifications: &off}
	o.Models["custom/shop"] = s
	if !o.OffModel("custom/Shop") {
		t.Error("an owner with notifications switched off posts")
	}
	if (operations.Model{AlertsSource: "Grafana"}).Clean().AlertsSource != "grafana" || (operations.Model{AlertsSource: "x"}).Clean().AlertsSource != "" {
		t.Error("an alerts source other than grafana is Azure's")
	}
}

type modelApi struct {
	t *testing.T
	a *App
}

func newModelApi(t *testing.T) modelApi {
	t.Setenv(testStateEnv, filepath.Join(t.TempDir(), "state"))
	a := newInstance(t)
	t.Cleanup(func() { disposeAndWait(t, a) })
	waitHolding(t, a)
	a.access = accesstest.Access()
	a.models.Access = a.access
	a.teams.Access = a.access
	// Every model but custom/ghost is in the model list
	a.models.Listed = func(_ context.Context, id string) (string, error) {
		if id == "custom/ghost" {
			return "", models.ErrUnlisted
		}
		return id, nil
	}
	// Application (1) and Platform (2) have a channel, Payments (3) has none
	if _, err := a.ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		cur.Teams = map[string]operations.Team{"1": {Channel: "19:a@thread.tacv2"}, "2": {Channel: "19:p@thread.tacv2"}}
		return cur, nil
	}); err != nil {
		t.Fatal(err)
	}
	return modelApi{t, a}
}

func TestTakingAModelNoSourceListsIsRefused(t *testing.T) {
	m := newModelApi(t)
	if code, _ := m.owner("alice", "Viewer", "custom/ghost", `{"action":"take","team":"1"}`); code != http.StatusNotFound {
		t.Errorf("take of an unlisted model: %d, want 404", code)
	}
	if _, ok := m.a.ops.Get().Models["custom/ghost"]; ok {
		t.Error("an entry was made for the unlisted model")
	}
	if code, _ := m.owner("alice", "Viewer", "custom/shop", `{"action":"take","team":"1"}`); code != http.StatusOK {
		t.Errorf("take of a listed model: %d, want 200", code)
	}
}

func (m modelApi) put(login, role, id, body string) (int, models.Reply) {
	w := httptest.NewRecorder()
	m.a.models.HandlePut(w, as(httptest.NewRequest(http.MethodPut, "/model?id="+url.QueryEscape(id), strings.NewReader(body)), login, role))
	var rep models.Reply
	_ = json.Unmarshal(w.Body.Bytes(), &rep)
	return w.Code, rep
}

func (m modelApi) owner(login, role, id, body string) (int, models.Reply) {
	w := httptest.NewRecorder()
	m.a.models.HandleOwner(w, as(httptest.NewRequest(http.MethodPost, "/model/owner?id="+url.QueryEscape(id), strings.NewReader(body)), login, role))
	var rep models.Reply
	_ = json.Unmarshal(w.Body.Bytes(), &rep)
	return w.Code, rep
}

func (m modelApi) get(login, role, id string) models.Reply {
	w := httptest.NewRecorder()
	m.a.models.HandleGet(w, as(httptest.NewRequest(http.MethodGet, "/model?id="+url.QueryEscape(id), nil), login, role))
	var rep models.Reply
	_ = json.Unmarshal(w.Body.Bytes(), &rep)
	return rep
}

// An unowned model is taken by a team's admin for the team, first come; its settings are the owner's team admins'.
func TestTakeSetUpAndReleaseAModel(t *testing.T) {
	m := newModelApi(t)
	if code, _ := m.owner("bob", "Viewer", "custom/shop", `{"action":"take","team":"1"}`); code != http.StatusForbidden {
		t.Errorf("a member took it: %d", code)
	}
	if code, _ := m.owner("alice", "Viewer", "custom/shop", `{"action":"take","team":"2"}`); code != http.StatusForbidden {
		t.Errorf("an admin of another team: %d", code)
	}
	if code, _ := m.put("alice", "Viewer", "custom/shop", `{"notifications":true}`); code != http.StatusForbidden {
		t.Errorf("settings of a model without an owner: %d", code)
	}
	code, rep := m.owner("alice", "Viewer", "custom/shop", `{"action":"take","team":"1"}`)
	if code != http.StatusOK || rep.Owner != "1" || !rep.CanEdit || rep.CanSet || now(m).OffModel("custom/shop") {
		t.Fatalf("take: %d %+v", code, rep)
	}
	if code, _ := m.owner("dana", "Viewer", "custom/shop", `{"action":"take","team":"2"}`); code != http.StatusConflict {
		t.Errorf("a second take: %d", code)
	}
	// Only the owner's admins set it up
	if code, _ := m.put("dana", "Viewer", "custom/shop", `{"notifications":true}`); code != http.StatusForbidden {
		t.Errorf("another team's admin: %d", code)
	}
	if code, _ := m.put("bob", "Editor", "custom/shop", `{"notifications":true}`); code != http.StatusForbidden {
		t.Errorf("an owner's member: %d", code)
	}
	code, rep = m.put("alice", "Viewer", "custom/shop", `{"alertsSource":"grafana","notifications":true,"subscription":{"team":"2","value":{"kind":"assigned","entities":["storage","cache"]}}}`)
	if code != http.StatusOK || now(m).OffModel("custom/shop") || strings.Join(rep.Subscriptions["2"].Entities, ",") != "cache,storage" || rep.Settings.AlertsSource != "grafana" {
		t.Fatalf("set up: %d %+v", code, rep)
	}
	// A team without a channel can't be subscribed; a save of another box leaves the subscriptions
	if code, _ := m.put("alice", "Viewer", "custom/shop", `{"subscription":{"team":"3","value":{"kind":"assigned","entities":["web"]}}}`); code != http.StatusBadRequest {
		t.Errorf("a team without a channel: %d", code)
	}
	if code, rep = m.put("alice", "Viewer", "custom/shop", `{"notifications":true}`); code != http.StatusOK || len(rep.Subscriptions["2"].Entities) != 2 || rep.Settings.AlertsSource != "grafana" {
		t.Errorf("a save of the settings box: %d %+v", code, rep)
	}
	// The cards: storage to the owner and Platform, the rest to the owner
	n := now(m).ForNotifier()
	if got := strings.Join(n.Route("custom/shop", "storage"), ","); got != "1,2" {
		t.Errorf("storage goes to %s", got)
	}
	if got := strings.Join(n.Route("custom/shop", "web"), ","); got != "1" {
		t.Errorf("web goes to %s", got)
	}
	// Release keeps the notifications switch and the responsibility; the owner can't be released by others
	if code, _ := m.owner("dana", "Viewer", "custom/shop", `{"action":"release"}`); code != http.StatusForbidden {
		t.Errorf("release by another team: %d", code)
	}
	code, rep = m.owner("alice", "Viewer", "custom/shop", `{"action":"release"}`)
	if code != http.StatusOK || rep.Owner != "" || now(m).OffModel("custom/shop") || len(rep.Subscriptions["2"].Entities) != 2 || rep.Settings.Notifications == nil || !*rep.Settings.Notifications {
		t.Errorf("release: %d %+v", code, rep)
	}
}

func now(m modelApi) operations.Ops { return m.a.ops.Get() }

// Only Admins set an owner directly, or reset it; neither touches the notifications switch.
func TestAdminsSetAndResetTheOwner(t *testing.T) {
	m := newModelApi(t)
	if code, _ := m.owner("alice", "Editor", "custom/shop", `{"action":"set","team":"1"}`); code != http.StatusForbidden {
		t.Errorf("an Editor set an owner: %d", code)
	}
	if code, _ := m.owner("root", "Admin", "custom/shop", `{"action":"set","team":"9"}`); code != http.StatusNotFound {
		t.Errorf("a team Grafana lacks: %d", code)
	}
	code, rep := m.owner("root", "Admin", "custom/shop", `{"action":"set","team":"2"}`)
	if code != http.StatusOK || rep.Owner != "2" || !rep.CanSet || !rep.CanEdit {
		t.Fatalf("set: %d %+v", code, rep)
	}
	if code, _ = m.put("root", "Admin", "custom/shop", `{"notifications":true}`); code != http.StatusOK {
		t.Fatalf("notifications on: %d", code)
	}
	code, rep = m.owner("root", "Admin", "custom/shop", `{"action":"set","team":"1"}`)
	if code != http.StatusOK || rep.Owner != "1" || now(m).OffModel("custom/shop") {
		t.Errorf("a new owner leaves the cards on: %d %+v", code, rep)
	}
	if code, rep = m.owner("root", "Admin", "custom/shop", `{"action":"set"}`); code != http.StatusOK || rep.Owner != "" {
		t.Errorf("reset: %d %+v", code, rep)
	}
	if code, _ = m.put("root", "Admin", "custom/shop", `{"notifications":false}`); code != http.StatusOK || !now(m).OffModel("custom/shop") {
		t.Errorf("an Admin switching a model without an owner: %d", code)
	}
	if code, _ = m.put("alice", "Viewer", "custom/shop", `{"notifications":true}`); code != http.StatusForbidden {
		t.Errorf("a team admin switching a model without an owner: %d", code)
	}
	if code, _ := m.owner("root", "Admin", "custom/shop", `{"action":"x"}`); code != http.StatusBadRequest {
		t.Errorf("an unknown action: %d", code)
	}
}

// A deleted team is forgotten and its model released.
func TestDeletedTeamsAreForgotten(t *testing.T) {
	m := newModelApi(t)
	if _, err := m.a.ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		on := true
		cur.Models = map[string]operations.Model{"custom/shop": {}, "custom/pay": {}}
		s := cur.Models["custom/shop"]
		s.Owner, s.Notifications, s.Subscriptions = "1", &on, ownership.Assigned(map[string][]string{"3": {"web"}, "2": {"storage"}})
		cur.Models["custom/shop"] = s
		p := cur.Models["custom/pay"]
		p.Owner, p.Notifications = "7", &on // a team Grafana no longer has
		p.Subscriptions = ownership.Assigned(map[string][]string{"8": {"x"}})
		cur.Models["custom/pay"] = p
		return cur, nil
	}); err != nil {
		t.Fatal(err)
	}
	rep := m.get("eve", "Viewer", "custom/shop")
	if rep.CanEdit {
		t.Errorf("shop: %+v", rep)
	}
	m.a.teams.Prune(t.Context())
	pay := m.a.ops.Get().ModelOf("custom/pay")
	if pay.Owner != "" || pay.Subscriptions != nil || m.a.ops.Get().OffModel("custom/pay") {
		t.Errorf("pay after its owner team was deleted: %+v", pay)
	}
	if shop := m.a.ops.Get().ModelOf("custom/shop"); shop.Owner != "1" || len(shop.Subscriptions) != 2 {
		t.Errorf("shop changed: %+v", shop)
	}
}
