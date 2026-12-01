package custommodels

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/format"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
	"github.com/azxmod/grafana-health-models/pkg/platform/routes"
)

// API serves the custom models API; pkg/app fills it and calls Routes.
type API struct {
	Ops *operations.Store
	// Folder is the models the folder's files define, by name, each with its file (nil: no folder)
	Folder func(ctx context.Context) map[string]string
	// Loaded is every model that is served now, the folder's and the stored ones (nil: only the one a PUT makes), for the
	// check that a model doesn't make a ring of nesting
	Loaded func(ctx context.Context) []*format.Model
	// Unavailable is why the state can't be read now, "" when it can (nil: always): the models are not answered then,
	// since an empty answer would make the datasource and the evaluator drop them
	Unavailable func() string
	// SaveFailed answers a save of the operations that failed
	SaveFailed func(w http.ResponseWriter, err error)
	// FolderFile is the text of the file that defines a folder model (nil: not offered)
	FolderFile func(ctx context.Context, name string) (text []byte, ok bool, err error)
	// Now is the time of a change (nil: now)
	Now func() time.Time
}

// Source says where a model is from.
const (
	FromFolder = "folder"
	FromAPI    = "api"
)

// Listed is one model of GET custom-models.
type Listed struct {
	Name       string            `json:"name"`
	Source     string            `json:"source"`
	File       string            `json:"file,omitempty"`
	Rev        int64             `json:"rev,omitempty"`
	LastChange *ownership.Change `json:"lastChange,omitempty"`
}

// current is a stored model as a 409 shows it.
type current struct {
	Listed
	Definition json.RawMessage `json:"definition"`
}

// Routes mounts the resources: w.Reads wraps the GETs, w.Writes the PUTs and DELETEs.
func (a *API) Routes(mux *http.ServeMux, w routes.Wrap) {
	mux.HandleFunc("GET /custom-models", w.Reads(a.admin(a.list)))
	mux.HandleFunc("GET /custom-models/{name}", w.Reads(a.admin(a.get)))
	mux.HandleFunc("PUT /custom-models/{name}", w.Writes(a.admin(a.putModel)))
	mux.HandleFunc("DELETE /custom-models/{name}", w.Writes(a.admin(a.deleteModel)))
	mux.HandleFunc("GET /custom/definitions", w.Reads(a.definitions))
}

// admin lets Grafana Admins through and refuses everyone else.
func (a *API) admin(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !access.IsAdmin(backend.UserFromContext(r.Context())) {
			reply.Fail(w, http.StatusForbidden, "The custom models API is for Grafana Admins: call it with a service account token whose role is Admin.")
			return
		}
		h(w, r)
	}
}

func (a *API) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

func (a *API) folder(ctx context.Context) map[string]string {
	if a.Folder == nil {
		return nil
	}
	return a.Folder(ctx)
}

// provisioned refuses a name a file of the folder defines (423) and says whether it did.
func (a *API) provisioned(w http.ResponseWriter, r *http.Request, name string) bool {
	file, ok := a.folder(r.Context())[name]
	if ok {
		reply.Fail(w, http.StatusLocked, fmt.Sprintf("The model %q is provisioned by the file %s in the models folder, so the API can't change it. Change the file, or delete it first.", name, file))
	}
	return ok
}

func revOf(r *http.Request) *int64 {
	if v, err := strconv.ParseInt(r.URL.Query().Get("rev"), 10, 64); err == nil {
		return &v
	}
	return nil
}

func (a *API) list(w http.ResponseWriter, r *http.Request) {
	ops := a.Ops.Get()
	out := []Listed{}
	for name, file := range a.folder(r.Context()) {
		out = append(out, Listed{Name: name, Source: FromFolder, File: file})
	}
	for name, m := range ops.CustomModels {
		out = append(out, Listed{Name: name, Source: FromAPI, Rev: ops.Rev(state.KindCustomModel, name), LastChange: m.LastChange})
	}
	slices.SortFunc(out, func(x, y Listed) int {
		if x.Name != y.Name {
			return strings.Compare(x.Name, y.Name)
		}
		return strings.Compare(x.Source, y.Source)
	})
	reply.SendJSON(w, http.StatusOK, map[string]any{"models": out})
}

// send answers with the model as stored, its revision as the ETag.
func (a *API) send(w http.ResponseWriter, name string) {
	ops := a.Ops.Get()
	m, ok := ops.CustomModels[name]
	if !ok {
		reply.Fail(w, http.StatusNotFound, "No model named "+name+" was made through the API.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("ETag", `"`+strconv.FormatInt(ops.Rev(state.KindCustomModel, name), 10)+`"`)
	_, _ = w.Write(m.Definition)
}

func (a *API) get(w http.ResponseWriter, r *http.Request) {
	name, asYAML := strings.CutSuffix(r.PathValue("name"), ".yaml")
	if asYAML {
		a.download(w, r, name)
		return
	}
	if _, stored := a.Ops.Get().CustomModels[name]; !stored {
		if file, ok := a.folder(r.Context())[name]; ok {
			reply.Fail(w, http.StatusNotFound, fmt.Sprintf("The model %q is provisioned by the file %s, not made through the API.", name, file))
			return
		}
	}
	a.send(w, name)
}

// download is GET custom-models/{name}.yaml: the model as a YAML file. A folder model is its file as it is (the file wins a
// name a stored model has too); a stored model is written from its definition.
func (a *API) download(w http.ResponseWriter, r *http.Request, name string) {
	ops := a.Ops.Get()
	var text []byte
	// The folder's file is the model that is served (it wins a name), so it is the download
	if _, inFolder := a.folder(r.Context())[name]; inFolder && a.FolderFile != nil {
		var ok bool
		var err error
		if text, ok, err = a.FolderFile(r.Context(), name); err != nil || !ok {
			reply.Fail(w, http.StatusNotFound, "The file of the model "+name+" can't be read.")
			return
		}
	} else if m, stored := ops.CustomModels[name]; stored {
		var err error
		if text, err = toYAML(m.Definition); err != nil {
			reply.Fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.Header().Set("ETag", `"`+strconv.FormatInt(ops.Rev(state.KindCustomModel, name), 10)+`"`)
	} else {
		reply.Fail(w, http.StatusNotFound, "No model named "+name+".")
		return
	}
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name+".yaml"))
	_, _ = w.Write(text)
}

// conflict answers a stale save with the model as it is now.
func (a *API) conflict(w http.ResponseWriter, name string, stl operations.StaleError) {
	ops := a.Ops.Get()
	m := ops.CustomModels[name]
	cur := current{Listed: Listed{Name: name, Source: FromAPI, Rev: ops.Rev(state.KindCustomModel, name), LastChange: m.LastChange}, Definition: m.Definition}
	reply.SendConflict(w, "the model "+name, cur.Rev, stl.Last, cur, a.now())
}

func (a *API) putModel(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !format.ValidName(name) {
		reply.Fail(w, http.StatusBadRequest, fmt.Sprintf("%q is not a model name: letters, digits, - and _, starting and ending with a letter or digit, at most 64.", name))
		return
	}
	if a.provisioned(w, r, name) {
		return
	}
	var def json.RawMessage
	var errs []format.Error
	var err error
	if yamlBody(r.Header.Get("Content-Type")) {
		def, errs, err = canonicalYAML(r.Body, name)
	} else {
		def, err = canonical(r.Body, name)
	}
	if err != nil {
		reply.Fail(w, http.StatusBadRequest, err.Error())
		return
	}
	var m *format.Model
	if len(errs) == 0 {
		m, errs = custom.ParseStored(name, def)
	}
	if len(errs) == 0 {
		if ring := a.ring(r.Context(), m); ring != "" {
			errs = []format.Error{{File: custom.StoredFile(name), Path: "entities", Msg: "the models nest each other in a ring (" + ring + ")"}}
		}
	}
	if len(errs) > 0 {
		texts := make([]string, len(errs))
		msg := ""
		for i, e := range errs {
			texts[i] = e.Error()
			msg += "\n" + texts[i]
		}
		reply.SendJSON(w, http.StatusBadRequest, map[string]any{"message": "The model doesn't validate:" + msg, "errors": texts})
		return
	}
	au := audit.Of(backend.UserFromContext(r.Context()))
	au.Now = a.now()
	what, err := a.put(name, def, revOf(r), r.Header.Get("If-None-Match") == "*", au)
	var stl operations.StaleError
	switch {
	case errors.Is(err, errExists):
		reply.Fail(w, http.StatusPreconditionFailed, "A model named "+name+" is stored already: read it, and send its revision as ?rev= to replace it.")
		return
	case errors.As(err, &stl):
		a.conflict(w, name, stl)
		return
	case err != nil:
		a.SaveFailed(w, err)
		return
	}
	audit.LogChange(au, "custom model", name, what)
	a.send(w, name)
}

func (a *API) deleteModel(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, stored := a.Ops.Get().CustomModels[name]; !stored && a.provisioned(w, r, name) {
		return
	}
	au := audit.Of(backend.UserFromContext(r.Context()))
	au.Now = a.now()
	found, err := a.remove(name, revOf(r))
	var stl operations.StaleError
	switch {
	case errors.As(err, &stl):
		a.conflict(w, name, stl)
		return
	case err != nil:
		a.SaveFailed(w, err)
		return
	case !found:
		reply.Fail(w, http.StatusNotFound, "No model named "+name+" was made through the API.")
		return
	}
	audit.LogChange(au, "custom model", name, "deleted")
	w.WriteHeader(http.StatusNoContent)
}

// StoredModels are the models made through the API as the source reads them (custom.StoredModels).
func (a *API) StoredModels(context.Context) ([]custom.Stored, error) {
	if why := a.unavailable(); why != "" {
		return nil, errors.New("No database: " + why)
	}
	ops := a.Ops.Get()
	out := make([]custom.Stored, 0, len(ops.CustomModels))
	for name, m := range ops.CustomModels {
		out = append(out, custom.Stored{Name: name, Rev: ops.Rev(state.KindCustomModel, name), Definition: m.Definition})
	}
	return out, nil
}

// definitions is GET custom/definitions: what the datasource's source reads. Anyone who can use the app reads it.
func (a *API) definitions(w http.ResponseWriter, r *http.Request) {
	list, err := a.StoredModels(r.Context())
	if err != nil {
		w.Header().Set("Retry-After", "5")
		reply.Fail(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	reply.SendJSON(w, http.StatusOK, map[string]any{"models": list})
}

func (a *API) unavailable() string {
	if a.Unavailable == nil {
		return ""
	}
	return a.Unavailable()
}

// ring is the ring of nesting the model would make with the models served now ("" when none): the model replaces the one of
// its name, and only a ring it is in counts (the others are the source's, at load).
func (a *API) ring(ctx context.Context, m *format.Model) string {
	var all []*format.Model
	if a.Loaded != nil {
		for _, o := range a.Loaded(ctx) {
			if o.Model.Name != m.Model.Name {
				all = append(all, o)
			}
		}
	}
	return format.NestingCycles(append(all, m))[m.Model.Name]
}
