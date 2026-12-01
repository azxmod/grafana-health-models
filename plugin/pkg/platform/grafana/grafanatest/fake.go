package grafanatest

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
)

// Fake keeps folders (with their annotations), v2 dashboards and library elements in memory and records
// the writes.
type Fake struct {
	Mu      sync.Mutex
	Folders map[string]bool
	// FolderTitles is the title of each folder; one the test made without a title has the app's current one
	FolderTitles map[string]string
	Annotations  map[string]any
	Dashboards   map[string]map[string]any
	Library      map[string]map[string]any
	Writes       []string
	Requests     []string
	// Failing answers these "METHOD path" requests with 400
	Failing map[string]bool
}

func (f *Fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer sa-token" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	const coll = "/apis/dashboard.grafana.app/v2/namespaces/default/dashboards"
	const folder = "/apis/folder.grafana.app/v1/namespaces/default/folders/" + ids.FolderUID
	const lib = "/api/library-elements"
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	f.Requests = append(f.Requests, r.Method+" "+r.URL.Path)
	if f.Failing[r.Method+" "+r.URL.Path] {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"refused"}`))
		return
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == folder:
		if !f.Folders[ids.FolderUID] {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"metadata": map[string]any{"annotations": f.Annotations}})
	case r.Method == http.MethodPatch && r.URL.Path == folder:
		if r.Header.Get("Content-Type") != "application/merge-patch+json" {
			w.WriteHeader(http.StatusUnsupportedMediaType)
			return
		}
		for k, v := range body["metadata"].(map[string]any)["annotations"].(map[string]any) {
			if v == nil {
				delete(f.Annotations, k)
			} else {
				f.Annotations[k] = v
			}
		}
		f.Writes = append(f.Writes, "folder annotations")
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, lib+"/"):
		e, ok := f.Library[strings.TrimPrefix(r.URL.Path, lib+"/")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"result": e})
	case r.Method == http.MethodPost && r.URL.Path == lib:
		body["version"] = 1.0
		f.Library[body["uid"].(string)] = body
		f.Writes = append(f.Writes, "POST "+body["uid"].(string))
	case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, lib+"/"):
		uid := strings.TrimPrefix(r.URL.Path, lib+"/")
		e := f.Library[uid]
		if body["version"] != e["version"] {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		body["uid"], body["version"] = uid, e["version"].(float64)+1
		f.Library[uid] = body
		f.Writes = append(f.Writes, "PATCH "+uid)
	case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, lib+"/"):
		uid := strings.TrimPrefix(r.URL.Path, lib+"/")
		if _, ok := f.Library[uid]; !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		delete(f.Library, uid)
		f.Writes = append(f.Writes, "DELETE library "+uid)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/folders/"):
		uid := strings.TrimPrefix(r.URL.Path, "/api/folders/")
		if !f.Folders[uid] {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		title, ok := f.FolderTitles[uid]
		if !ok {
			title = ids.FolderTitle
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"uid": uid, "title": title})
	case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/api/folders/"):
		uid := strings.TrimPrefix(r.URL.Path, "/api/folders/")
		f.FolderTitles[uid] = body["title"].(string)
		f.Writes = append(f.Writes, "folder title "+uid)
	case r.Method == http.MethodPost && r.URL.Path == "/api/folders":
		f.Folders[body["uid"].(string)] = true
		f.FolderTitles[body["uid"].(string)] = body["title"].(string)
		f.Writes = append(f.Writes, "folder "+body["uid"].(string))
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, coll+"/"):
		d, ok := f.Dashboards[strings.TrimPrefix(r.URL.Path, coll+"/")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(d)
	case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, coll+"/"):
		name := strings.TrimPrefix(r.URL.Path, coll+"/")
		delete(f.Dashboards, name)
		f.Writes = append(f.Writes, "DELETE "+name)
	case (r.Method == http.MethodPost && r.URL.Path == coll) || (r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, coll+"/")):
		name := body["metadata"].(map[string]any)["name"].(string)
		f.Dashboards[name] = body
		f.Writes = append(f.Writes, r.Method+" "+name)
	default:
		w.WriteHeader(http.StatusTeapot)
	}
}

// NewFake is an empty Grafana that accepts the service account token "sa-token".
func NewFake() *Fake {
	return &Fake{Folders: map[string]bool{}, FolderTitles: map[string]string{}, Annotations: map[string]any{},
		Dashboards: map[string]map[string]any{}, Library: map[string]map[string]any{}, Failing: map[string]bool{}}
}
