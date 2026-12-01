package settingsapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/settingsfile"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// Reading, listing and ending the models the API manages.

func (a *API) sendModel(w http.ResponseWriter, r *http.Request, in settingsfile.Inputs, key string) {
	ops := a.Ops.Get()
	if ops.Models[key].API == nil {
		reply.Fail(w, http.StatusNotFound, "The settings API doesn't manage model "+r.PathValue("name")+".")
		return
	}
	obj, err := a.modelView(r, ops, in, key)
	if err != nil {
		reply.Fail(w, http.StatusBadGateway, err.Error())
		return
	}
	reply.SendJSON(w, http.StatusOK, obj)
}

// modelView is what GET answers for a model.
func (a *API) modelView(r *http.Request, ops operations.Ops, in settingsfile.Inputs, key string) (map[string]json.RawMessage, error) {
	cur, err := a.modelObject(a.live(r, in), ops, in, key)
	if err != nil {
		return nil, err
	}
	return shape(asMap(cur), ops.Models[key].API, modelKeys), nil
}

// declaredModels are the keys of the models the API manages that the name and narrowing mean, by what their PUT named:
// stored, so ending the management needs no source to answer.
func declaredModels(ops operations.Ops, name string, n settingsfile.Narrow) []string {
	same := func(want, have string) bool { return want == "" || strings.EqualFold(strings.TrimSpace(want), have) }
	var out []string
	for key, m := range ops.Models {
		ref := m.APIRef
		if m.API == nil || ref == nil || !strings.EqualFold(strings.TrimSpace(name), ref.Name) {
			continue
		}
		if same(n.Tenant, ref.Tenant) && same(n.Subscription, ref.Subscription) && same(n.ResourceGroup, ref.ResourceGroup) && same(n.Source, ref.Source) {
			out = append(out, key)
		}
	}
	slices.Sort(out)
	return out
}

// describeRef is a declared model as it was named: its name and narrowing.
func describeRef(ref *operations.ModelRef) string {
	parts := []string{ref.Name}
	for _, f := range [][2]string{{"tenant", ref.Tenant}, {"subscription", ref.Subscription}, {"resourceGroup", ref.ResourceGroup}, {"source", ref.Source}} {
		if f[1] != "" {
			parts = append(parts, f[0]+" "+f[1])
		}
	}
	return strings.Join(parts, ", ")
}

func (a *API) deleteModel(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	found := declaredModels(a.Ops.Get(), name, narrow(r))
	switch len(found) {
	case 0:
		reply.Fail(w, http.StatusNotFound, "The settings API doesn't manage a model named "+name+".")
		return
	case 1:
	default:
		var which []string
		for _, k := range found {
			which = append(which, describeRef(a.Ops.Get().Models[k].APIRef))
		}
		reply.Fail(w, http.StatusBadRequest, fmt.Sprintf("The name %q matches %d models the API manages (%s): add tenant, subscription, resourceGroup or source to say which.", name, len(found), strings.Join(which, "; ")))
		return
	}
	key := found[0]
	// Stop managing: the values stay, and the pages can change them again
	_, err := a.Ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		mm := cur.Models[key]
		mm.API, mm.APIRef = nil, nil
		kept := map[string]operations.APIRow{}
		for team, row := range mm.APIRows {
			if row.Via == operations.ViaTeam {
				kept[team] = row
			}
		}
		mm.APIRows = nil
		if len(kept) > 0 {
			mm.APIRows = kept
		}
		cur.Models[key] = mm
		return cur, nil
	})
	if err != nil {
		a.SaveFailed(w, err)
		return
	}
	audit.LogChange(a.who(r), "model", key, "no longer managed through the settings API")
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) listModels(w http.ResponseWriter, r *http.Request) {
	in, ok := a.read(w, r)
	if !ok {
		return
	}
	ops := a.Ops.Get()
	out := []map[string]json.RawMessage{}
	for key, m := range ops.Models {
		if m.API == nil || m.APIRef == nil {
			continue
		}
		obj, err := a.modelView(r, ops, in, key)
		if err != nil {
			reply.Fail(w, http.StatusBadGateway, err.Error())
			return
		}
		ref := m.APIRef
		for k, v := range map[string]string{"name": ref.Name, "tenant": ref.Tenant, "subscription": ref.Subscription, "resourceGroup": ref.ResourceGroup, "source": ref.Source} {
			if v != "" {
				obj[k], _ = json.Marshal(v)
			}
		}
		out = append(out, obj)
	}
	slices.SortFunc(out, func(x, y map[string]json.RawMessage) int {
		return strings.Compare(strings.ToLower(string(x["name"])), strings.ToLower(string(y["name"])))
	})
	reply.SendJSON(w, http.StatusOK, out)
}
