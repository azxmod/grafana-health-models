package catalogs

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"go.yaml.in/yaml/v3"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/resourcetypes"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/changes"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// API serves the Resource types page's resources. pkg/app fills it and mounts the handlers.
type API struct {
	Ops *operations.Store
	// SaveFailed answers a save of the operations that failed
	SaveFailed func(w http.ResponseWriter, err error)
}

// The Resource types page's resources (docs/contributing/design/resource-types.md). Everyone signed in reads; Grafana Admins
// write. The state keeps the organization's changes only, one document per catalog (operations.catalogs);
// the shipped rows are the plugin's.

// catalogReply is one catalog as GET resource-types answers it.
type catalogReply struct {
	Name string `json:"name"`
	// Rev is the revision of the catalog's document (0: no changes stored): a save sends it back as ?rev=
	Rev int64 `json:"rev"`
	// Shipped are the plugin's rows (none for custom), Changes the stored changes tidied against them, Effective the
	// rows the cards use (hidden rows are there as {type, hidden})
	Shipped    []resourcetypes.Type `json:"shipped"`
	Changes    []resourcetypes.Type `json:"changes"`
	Effective  []resourcetypes.Type `json:"effective"`
	LastChange *ownership.Change    `json:"lastChange,omitempty"`
}

// viewCatalog is the catalog as the page shows it.
func viewCatalog(ops operations.Ops, name string) catalogReply {
	doc := ops.Catalogs[name]
	shipped := resourcetypes.ShippedTypes(name)
	changes := doc.Types
	if name != resourcetypes.Custom {
		changes = resourcetypes.Changes(shipped, doc.Types)
	}
	return catalogReply{
		Name:       name,
		Rev:        ops.Rev(state.KindCatalog, name),
		Shipped:    nonNil(shipped),
		Changes:    nonNil(changes),
		Effective:  nonNil(resourcetypes.Effective(shipped, changes)),
		LastChange: doc.LastChange,
	}
}

func nonNil(t []resourcetypes.Type) []resourcetypes.Type {
	if t == nil {
		return []resourcetypes.Type{}
	}
	return t
}

// HandleList is GET resource-types: every catalog with its shipped rows, your changes and the effective
// rows, and the icons a row may name.
func (a *API) HandleList(w http.ResponseWriter, _ *http.Request) {
	ops := a.Ops.Get()
	out := make([]catalogReply, 0, len(resourcetypes.Names))
	for _, name := range resourcetypes.Names {
		out = append(out, viewCatalog(ops, name))
	}
	reply.SendJSON(w, http.StatusOK, map[string]any{"catalogs": out, "icons": resourcetypes.Icons})
}

// catalogRequest checks the writer and the catalog name of a request; ok false: the answer is sent.
func catalogRequest(w http.ResponseWriter, r *http.Request) (name string, ok bool) {
	if u := backend.UserFromContext(r.Context()); !access.IsAdmin(u) {
		reply.Fail(w, http.StatusForbidden, "Only org Admins can change the resource types.")
		return "", false
	}
	name = r.PathValue("name")
	if !slices.Contains(resourcetypes.Names, name) {
		reply.Fail(w, http.StatusNotFound, fmt.Sprintf("No catalog %q: want one of %s.", name, strings.Join(resourcetypes.Names, ", ")))
		return "", false
	}
	return name, true
}

// problems answers a file or save that does not validate (400, every problem named with its row).
func problems(w http.ResponseWriter, ps []string) {
	reply.SendJSON(w, http.StatusBadRequest, map[string]any{"message": strings.Join(ps, "\n"), "errors": ps})
}

// HandlePut is PUT resource-types/{name}: the page's save of the catalog's rows (the effective ones for a
// provider, stored as the difference from the shipped rows; all rows for custom).
func (a *API) HandlePut(w http.ResponseWriter, r *http.Request) {
	name, ok := catalogRequest(w, r)
	if !ok {
		return
	}
	var body struct {
		Types []resourcetypes.Type `json:"types"`
		// Base are the changes as the page read them (GET resource-types, changes); absent: the save replaces them all
		Base *[]resourcetypes.Type `json:"base"`
	}
	if !reply.Decode(w, r, 1<<20, &body) {
		return
	}
	file := resourcetypes.Catalog{APIVersion: resourcetypes.APIVersion, Kind: resourcetypes.Kind, Name: name, Types: body.Types}
	if ps := append(file.Problems(), resourcetypes.NothingToHide(name, body.Types)...); len(ps) > 0 {
		problems(w, ps)
		return
	}
	rows, _ := changes.CatalogRows(name, body.Types)
	var base []resourcetypes.Type
	if body.Base != nil {
		base = nonNil(*body.Base)
	}
	a.storeCatalog(w, r, name, rows, base, func(n int) string { return rowCount(n) })
}

// HandleUpload is POST resource-types/{name}/upload: a catalog file in the body. With preview=1 it answers
// the counts only; without, it replaces your changes with the file's differences from the shipped rows (custom: all
// its rows).
func (a *API) HandleUpload(w http.ResponseWriter, r *http.Request) {
	name, ok := catalogRequest(w, r)
	if !ok {
		return
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20+1))
	if err != nil || len(b) > 1<<20 {
		reply.Fail(w, http.StatusBadRequest, "The file can't be read or is over 1 MB.")
		return
	}
	file, err := resourcetypes.Parse(strings.NewReader(string(b)))
	if err != nil {
		problems(w, strings.Split(err.Error(), "\n"))
		return
	}
	if ps := resourcetypes.NothingToHide(name, file.Types); len(ps) > 0 {
		problems(w, ps)
		return
	}
	if file.Name != name {
		problems(w, []string{fmt.Sprintf("name %q: this is the %s tab; upload a %s file here", file.Name, name, name)})
		return
	}
	rows, counts := changes.CatalogRows(name, file.Types)
	if r.URL.Query().Get("preview") == "1" {
		reply.SendJSON(w, http.StatusOK, map[string]any{"counts": counts, "changes": len(rows)})
		return
	}
	a.storeCatalog(w, r, name, rows, nil, func(int) string { return "uploaded" })
}

// HandleReset is DELETE resource-types/{name}: back to the shipped rows (not for custom).
func (a *API) HandleReset(w http.ResponseWriter, r *http.Request) {
	name, ok := catalogRequest(w, r)
	if !ok {
		return
	}
	if name == resourcetypes.Custom {
		reply.Fail(w, http.StatusBadRequest, "Custom has no shipped rows to go back to; delete its rows instead.")
		return
	}
	a.storeCatalog(w, r, name, nil, nil, func(int) string { return "reset" })
}

// storeCatalog saves the catalog's changes with who and what; rows equal to the stored ones (a reset with none, an
// upload of the same differences) change nothing and leave the last change as it was.
//
// base is the changes as the page read them (nil: the save replaces them all, an upload or a reset). The revision the
// page read is the request's rev.
func (a *API) storeCatalog(w http.ResponseWriter, r *http.Request, name string, rows, base []resourcetypes.Type, what func(n int) string) {
	au := audit.Of(backend.UserFromContext(r.Context()))
	var read *int64
	if v, err := strconv.ParseInt(r.URL.Query().Get("rev"), 10, 64); err == nil {
		read = &v
	}
	var text string
	_, err := a.Ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		doc, t, err := changes.ApplyCatalog(cur.Rev(state.KindCatalog, name), read, cur.Catalogs[name], changes.CatalogChange{Rows: rows, Base: base, What: what}, au)
		text = t
		if err != nil || t == "" {
			return cur, err
		}
		if cur.Catalogs == nil {
			cur.Catalogs = map[string]operations.Catalog{}
		}
		cur.Catalogs[name] = doc
		return cur, nil
	})
	var stl operations.StaleError
	if errors.As(err, &stl) {
		v := viewCatalog(a.Ops.Get(), name)
		reply.SendConflict(w, "the "+name+" catalog", v.Rev, stl.Last, v, time.Now())
		return
	}
	if err != nil {
		a.SaveFailed(w, err)
		return
	}
	if text != "" {
		audit.LogChange(au, "resource types", name, text)
	}
	reply.SendJSON(w, http.StatusOK, viewCatalog(a.Ops.Get(), name))
}

func rowCount(n int) string {
	if n == 1 {
		return "1 row"
	}
	return fmt.Sprintf("%d rows", n)
}

// HandleFile is GET resource-types/{name}.yaml: the effective catalog as a file, or with changes=1 only
// your rows, ready for a pull request against the shipped file. Both are attachments.
func (a *API) HandleFile(w http.ResponseWriter, r *http.Request) {
	name, ok := strings.CutSuffix(r.PathValue("file"), ".yaml")
	if !ok || !slices.Contains(resourcetypes.Names, name) {
		reply.Fail(w, http.StatusNotFound, "No such catalog file.")
		return
	}
	v := viewCatalog(a.Ops.Get(), name)
	rows, file := v.Effective, name+".yaml"
	if r.URL.Query().Get("changes") == "1" {
		rows, file = v.Changes, name+"-changes.yaml"
	}
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	err := enc.Encode(resourcetypes.Catalog{APIVersion: resourcetypes.APIVersion, Kind: resourcetypes.Kind, Name: name, Types: rows})
	if err == nil {
		err = enc.Close()
	}
	if err != nil {
		reply.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", file))
	_, _ = w.Write(out.Bytes())
}
