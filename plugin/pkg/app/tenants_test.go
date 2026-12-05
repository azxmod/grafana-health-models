package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

func putTenant(m modelApi, key, name string, rev int64, role string) (int, reply.ConflictBody) {
	w := ctReq(m.a.tenants.HandlePut, http.MethodPut, fmt.Sprintf("/tenants?key=%s&rev=%d", key, rev), fmt.Sprintf(`{"name":%q}`, name), "admin", role, nil)
	var c reply.ConflictBody
	_ = json.Unmarshal(w.Body.Bytes(), &c)
	return w.Code, c
}

func TestTenantNamesSaveRemoveAndRefuseAStaleOne(t *testing.T) {
	m := newModelApi(t)
	if code, _ := putTenant(m, "aws-prod", "AWS production", 0, "Editor"); code != http.StatusForbidden {
		t.Fatalf("an Editor names a tenant: %d", code)
	}
	if code, _ := putTenant(m, "aws-prod", "AWS production", 0, "Admin"); code != http.StatusOK {
		t.Fatalf("first name: %d", code)
	}
	rev := m.a.ops.Get().Rev(state.KindTenant, "aws-prod")
	if got := m.a.ops.Get().Tenants["aws-prod"]; got.Name != "AWS production" || got.LastChange == nil || got.LastChange.By != "admin" {
		t.Fatalf("stored = %+v", got)
	}
	// A page that read before the first save is refused, with the current names and who changed them
	code, c := putTenant(m, "aws-prod", "Stale", 0, "Admin")
	if code != http.StatusConflict || c.Conflict.Rev != rev || c.Conflict.LastChange == nil {
		t.Errorf("stale save: %d %+v", code, c)
	}
	// A stale save that already sets the stored name passes, and changes nothing
	if code, _ := putTenant(m, "aws-prod", "AWS production", 0, "Admin"); code != http.StatusOK {
		t.Errorf("stale save of the stored name: %d", code)
	}
	// The same name again changes nothing: the last change stays
	before := m.a.ops.Get().Tenants["aws-prod"].LastChange
	if code, _ := putTenant(m, "aws-prod", "AWS production", rev, "Admin"); code != http.StatusOK || m.a.ops.Get().Tenants["aws-prod"].LastChange != before {
		t.Errorf("same name: %d", code)
	}
	// An empty name removes it
	if code, _ := putTenant(m, "aws-prod", "", rev, "Admin"); code != http.StatusOK {
		t.Fatalf("remove: %d", code)
	}
	if _, ok := m.a.ops.Get().Tenants["aws-prod"]; ok {
		t.Error("the name is still stored")
	}
	if code, _ := putTenant(m, "bad%0Akey", "x", 0, "Admin"); code != http.StatusBadRequest {
		t.Errorf("a key with a line break: %d", code)
	}
}

func TestGetTenantsListsTheNamesToEveryone(t *testing.T) {
	m := newModelApi(t)
	putTenant(m, "default", "Shop", 0, "Admin")
	w := ctReq(m.a.tenants.HandleList, http.MethodGet, "/tenants", "", "bob", "Viewer", nil)
	var got struct {
		Tenants map[string]struct {
			Name string
			Rev  int64
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || got.Tenants["default"].Name != "Shop" || got.Tenants["default"].Rev != 1 {
		t.Errorf("%d %s", w.Code, w.Body.String())
	}
}
