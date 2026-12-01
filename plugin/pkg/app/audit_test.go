package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/features/teamsettings"
)

// Every settings change records who made it, and what, on the model entry; the next one overwrites it. The owner
// actions write ownerChange only, and the settings changes never touch it.
func TestEveryChangeRecordsTheLastChange(t *testing.T) {
	m := newModelApi(t)
	_, rep := m.owner("alice", "Viewer", "custom/shop", `{"action":"take","team":"1"}`)
	if rep.OwnerChange == nil || rep.OwnerChange.By != "alice" || !strings.HasPrefix(rep.OwnerChange.What, "taken for ") || rep.OwnerChange.At.IsZero() || rep.LastChange != nil {
		t.Fatalf("take: %+v %+v", rep.OwnerChange, rep.LastChange)
	}
	taken := rep.OwnerChange
	_, rep = m.put("alice", "Viewer", "custom/shop", `{"notifications":true,"subscription":{"team":"2","value":{"kind":"assigned","entities":["cache"]}}}`)
	if rep.LastChange == nil || rep.LastChange.What != "notifications on, subscriptions" {
		t.Errorf("put: %+v", rep.LastChange)
	}
	if rep.OwnerChange == nil || !rep.OwnerChange.At.Equal(taken.At) || rep.OwnerChange.What != taken.What {
		t.Errorf("put changed ownerChange: %+v", rep.OwnerChange)
	}
	// A save that changes nothing keeps the last change
	_, rep = m.put("alice", "Viewer", "custom/shop", `{"notifications":true}`)
	if rep.LastChange == nil || rep.LastChange.What != "notifications on, subscriptions" {
		t.Errorf("no change: %+v", rep.LastChange)
	}
	_, rep = m.put("alice", "Viewer", "custom/shop", `{"notifications":false}`)
	if rep.LastChange.What != "notifications off" {
		t.Errorf("overwritten: %+v", rep.LastChange)
	}
	_, rep = m.owner("admin", "Admin", "custom/shop", `{"action":"set","team":"2"}`)
	if rep.OwnerChange.By != "admin" || !strings.HasPrefix(rep.OwnerChange.What, "owner set to ") || rep.LastChange.What != "notifications off" {
		t.Errorf("set: %+v %+v", rep.OwnerChange, rep.LastChange)
	}
	_, rep = m.owner("dana", "Viewer", "custom/shop", `{"action":"release"}`)
	if rep.OwnerChange.What != "owner removed" || rep.OwnerChange.By != "dana" {
		t.Errorf("release: %+v", rep.OwnerChange)
	}
}

func TestATeamSaveRecordsTheLastChange(t *testing.T) {
	m := newModelApi(t)
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPut, "/teams/1", strings.NewReader(`{"channel":"19:z@thread.tacv2"}`))
	r.SetPathValue("id", "1")
	m.a.teams.HandlePut(w, as(r, "alice", "Viewer"))
	var rep teamsettings.Reply
	_ = json.Unmarshal(w.Body.Bytes(), &rep)
	if w.Code != http.StatusOK || rep.Settings == nil || rep.Settings.LastChange == nil || rep.Settings.LastChange.What != "channel" || rep.Settings.LastChange.By != "alice" {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}

// Setting the owner that is already the owner, or taking it again, changes nothing: no new last change.
func TestANoOpOwnerActionKeepsTheLastChange(t *testing.T) {
	m := newModelApi(t)
	_, rep := m.owner("alice", "Viewer", "custom/shop", `{"action":"take","team":"1"}`)
	first := rep.OwnerChange
	_, rep = m.owner("admin", "Admin", "custom/shop", `{"action":"set","team":"1"}`)
	if rep.OwnerChange == nil || !rep.OwnerChange.At.Equal(first.At) || rep.OwnerChange.By != "alice" {
		t.Errorf("set to the same team: %+v, was %+v", rep.OwnerChange, first)
	}
}
