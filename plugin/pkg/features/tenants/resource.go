package tenants

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/changes"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// HandleList is GET tenants: the names people gave, with the revision each document is at. Everyone signed in reads.
func (a *API) HandleList(w http.ResponseWriter, _ *http.Request) {
	reply.SendJSON(w, http.StatusOK, view(a.Ops.Get()))
}

// HandlePut is PUT tenants?key=&rev=: the Tenants tab's save of one tenant's name. An empty name removes it. The
// revision is the one the page read (none: no check). Grafana Admins only.
func (a *API) HandlePut(w http.ResponseWriter, r *http.Request) {
	if u := backend.UserFromContext(r.Context()); !access.IsAdmin(u) {
		reply.Fail(w, http.StatusForbidden, "Only org Admins can name the tenants.")
		return
	}
	key := healthmodels.TenantKey(r.URL.Query().Get("key"))
	if err := (changes.TenantChange{Key: key}).CheckKey(); err != nil {
		a.SaveFailed(w, err)
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if !reply.Decode(w, r, 1<<16, &body) {
		return
	}
	change := changes.TenantChange{Key: key, Name: body.Name}
	if err := change.Check(); err != nil {
		a.SaveFailed(w, err)
		return
	}
	var read *int64
	if v, err := strconv.ParseInt(r.URL.Query().Get("rev"), 10, 64); err == nil {
		read = &v
	}
	au := audit.Of(backend.UserFromContext(r.Context()))
	var what string
	_, err := a.Ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		t, text, err := changes.ApplyTenant(cur.Rev(state.KindTenant, key), read, cur.Tenants[key], change, au)
		what = text
		if err != nil || text == "" {
			return cur, err
		}
		if t.Name == "" {
			delete(cur.Tenants, key)
			return cur, nil
		}
		if cur.Tenants == nil {
			cur.Tenants = map[string]operations.Tenant{}
		}
		cur.Tenants[key] = t
		return cur, nil
	})
	var stl operations.StaleError
	if errors.As(err, &stl) {
		v := view(a.Ops.Get())
		reply.SendConflict(w, "the name of this tenant", v.Tenants[key].Rev, stl.Last, v, time.Now())
		return
	}
	if err != nil {
		a.SaveFailed(w, err)
		return
	}
	if what != "" {
		audit.LogChange(au, "tenant", key, what)
	}
	reply.SendJSON(w, http.StatusOK, view(a.Ops.Get()))
}
