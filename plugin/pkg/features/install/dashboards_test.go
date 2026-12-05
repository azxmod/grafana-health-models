package install

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana/grafanatest"
)

func TestInstallDashboards(t *testing.T) {
	fake := grafanatest.NewFake()
	srv := httptest.NewServer(fake)
	defer srv.Close()
	c := grafana.NewClient(srv.URL, "sa-token", srv.Client())
	ctx := context.Background()

	first, err := Dashboards(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 1 || first[0].Action != "created" {
		t.Fatalf("first install = %+v, want it created", first)
	}
	if fake.Writes[0] != "folder "+ids.FolderUID {
		t.Errorf("writes = %v, want the folder first", fake.Writes)
	}
	for name, d := range fake.Dashboards {
		a := d["metadata"].(map[string]any)["annotations"].(map[string]any)
		if a[folderAnnotation] != ids.FolderUID || a[hashAnnotation] == "" {
			t.Errorf("%s annotations = %v", name, a)
		}
	}

	writes := len(fake.Writes)
	again, err := Dashboards(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if again[0].Action != "unchanged" || len(fake.Writes) != writes {
		t.Errorf("second install = %+v with %d new writes, want unchanged and none", again, len(fake.Writes)-writes)
	}

	// A dashboard from an older app version (another hash) is replaced, keeping its metadata
	d := fake.Dashboards[first[0].UID]
	meta := d["metadata"].(map[string]any)
	meta["resourceVersion"] = "42"
	meta["annotations"].(map[string]any)[hashAnnotation] = "old"
	updated, err := Dashboards(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if updated[0].Action != "updated" {
		t.Errorf("after an app update = %+v, want it updated", updated)
	}
	if rv := fake.Dashboards[first[0].UID]["metadata"].(map[string]any)["resourceVersion"]; rv != "42" {
		t.Errorf("update sent resourceVersion %v, want the existing 42", rv)
	}
}

func TestInstallDeletesRetiredDashboards(t *testing.T) {
	fake := grafanatest.NewFake()
	srv := httptest.NewServer(fake)
	defer srv.Close()
	c := grafana.NewClient(srv.URL, "sa-token", srv.Client())
	meta := func(managedBy, id string) map[string]any {
		return map[string]any{"metadata": map[string]any{"name": "health-models-overview",
			"annotations": map[string]any{managerKindAnnotation: managedBy, managerIDAnnotation: id}}}
	}

	// Someone else's dashboard with the retired UID stays
	fake.Dashboards["health-models-overview"] = meta("user", "someone")
	if _, err := Dashboards(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	if _, ok := fake.Dashboards["health-models-overview"]; !ok {
		t.Error("a dashboard the app did not install was deleted")
	}

	// The copy the app installed goes
	fake.Dashboards["health-models-overview"] = meta(managerKind, ids.AppID)
	if _, err := Dashboards(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	if _, ok := fake.Dashboards["health-models-overview"]; ok {
		t.Error("the retired dashboard is still there")
	}
}

// The folder the app had before the one prefix is deleted once nothing is in it, kept while someone's dashboard is, and
// tried again while Grafana refuses (the library panels or the rules are still in it).
func TestRemoveRetiredFolder(t *testing.T) {
	for name, tc := range map[string]struct {
		found   string
		refuse  bool
		missing bool
		deleted bool
		done    bool
	}{
		"no folder":                 {missing: true, done: true},
		"empty":                     {found: "[]", deleted: true, done: true},
		"someone's dashboard in it": {found: `[{"uid":"x"}]`, done: true},
		"rules still in it":         {found: "[]", refuse: true},
	} {
		t.Run(name, func(t *testing.T) {
			deleted := false
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case tc.missing:
					http.Error(w, `{"message":"not found"}`, http.StatusNotFound) // a delete would answer 403
				case r.Method == http.MethodGet && r.URL.Path == "/api/folders/"+retiredFolderUID:
					_, _ = w.Write([]byte(`{"uid":"` + retiredFolderUID + `"}`))
				case r.Method == http.MethodGet && r.URL.Path == "/api/search" && r.URL.Query().Get("folderUIDs") == retiredFolderUID:
					_, _ = w.Write([]byte(tc.found))
				case r.Method == http.MethodDelete && r.URL.Path == "/api/folders/"+retiredFolderUID && tc.refuse:
					http.Error(w, `{"message":"folder contains 2 alert rules"}`, http.StatusBadRequest)
				case r.Method == http.MethodDelete && r.URL.Path == "/api/folders/"+retiredFolderUID:
					deleted = true
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			done := RemoveRetiredFolder(context.Background(), grafana.NewClient(srv.URL, "sa", srv.Client()))
			if deleted != tc.deleted || done != tc.done {
				t.Errorf("deleted = %v, done = %v; want %v, %v", deleted, done, tc.deleted, tc.done)
			}
		})
	}
}

func TestInstallLibraryPanels(t *testing.T) {
	fake := grafanatest.NewFake()
	fake.Folders[ids.FolderUID] = true
	srv := httptest.NewServer(fake)
	defer srv.Close()
	c := grafana.NewClient(srv.URL, "sa-token", srv.Client())
	ctx := context.Background()

	first, err := LibraryPanels(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 3 {
		t.Fatalf("first install = %+v, want the graph, the timeline and the daily status", first)
	}
	for _, p := range first {
		e := fake.Library[p.UID]
		if p.Action != "created" || e["folderUid"] != ids.FolderUID || e["kind"] != 1.0 || e["name"] != p.Name {
			t.Errorf("%s: %s, element %v", p.UID, p.Action, e)
		}
		model, _ := e["model"].(map[string]any)
		if ds, _ := model["datasource"].(map[string]any); ds["uid"] != "${ds}" {
			t.Errorf("%s: datasource %v, want ${ds}", p.UID, model["datasource"])
		}
		if fake.Annotations[libraryHashPrefix+p.UID] == nil {
			t.Errorf("%s: no hash on the folder", p.UID)
		}
	}

	writes := len(fake.Writes)
	again, err := LibraryPanels(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range again {
		if p.Action != "unchanged" {
			t.Errorf("second install: %s %s, want unchanged", p.UID, p.Action)
		}
	}
	if len(fake.Writes) != writes {
		t.Errorf("second install wrote %v", fake.Writes[writes:])
	}

	// An edit in Grafana (a new model and version, the folder's hash untouched) is kept
	graph := fake.Library["azxmod-healthmodels-graph"]
	graph["model"], graph["version"] = map[string]any{"title": "Mine"}, 7.0
	if again, _ = LibraryPanels(ctx, c); again[1].UID != "azxmod-healthmodels-graph" || again[1].Action != "unchanged" {
		t.Errorf("after an edit in Grafana = %+v, want the graph unchanged", again)
	}
	if fake.Library["azxmod-healthmodels-graph"]["model"].(map[string]any)["title"] != "Mine" {
		t.Error("the edit was overwritten")
	}

	// A panel moved out of the folder comes back with its own model and name
	commitments := fake.Library["azxmod-healthmodels-daily-status"]
	commitments["folderUid"], commitments["name"] = "elsewhere", "Our daily status"
	commitments["model"] = map[string]any{"title": "Edited"}
	moved, err := LibraryPanels(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if moved[0].UID != "azxmod-healthmodels-daily-status" || moved[0].Action != "moved" {
		t.Errorf("after a move = %+v, want the daily status moved back", moved)
	}
	commitments = fake.Library["azxmod-healthmodels-daily-status"]
	if commitments["folderUid"] != ids.FolderUID || commitments["name"] != "Our daily status" ||
		commitments["model"].(map[string]any)["title"] != "Edited" {
		t.Errorf("moved back as %v, want the folder with its own name and model", commitments)
	}

	// An app update (another hash) replaces it, sending the element's version
	fake.Annotations[libraryHashPrefix+"azxmod-healthmodels-graph"] = "old"
	updated, err := LibraryPanels(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, p := range updated {
		got[p.UID] = p.Action
	}
	if got["azxmod-healthmodels-graph"] != "updated" || got["azxmod-healthmodels-daily-status"] != "unchanged" || got["azxmod-healthmodels-timeline"] != "unchanged" {
		t.Errorf("after an app update = %v", got)
	}
	if v := fake.Library["azxmod-healthmodels-graph"]["version"]; v != 8.0 {
		t.Errorf("graph version = %v, want 8 (patched from 7)", v)
	}
	if fake.Annotations[libraryHashPrefix+"azxmod-healthmodels-graph"] == "old" {
		t.Error("the new hash wasn't recorded")
	}
}

// The panels under their old UIDs go when the app installed them; someone else's with that UID stays.
func TestRetiredLibraryPanelsAreRemoved(t *testing.T) {
	fake := grafanatest.NewFake()
	srv := httptest.NewServer(fake)
	defer srv.Close()
	c := grafana.NewClient(srv.URL, "sa-token", srv.Client())
	ctx := context.Background()
	if _, err := Dashboards(ctx, c); err != nil {
		t.Fatal(err)
	}
	fake.Library["azure-health-tree"] = map[string]any{"uid": "azure-health-tree"}
	fake.Annotations[libraryHashPrefix+"azure-health-tree"] = "x"
	fake.Library["azure-health-timeline"] = map[string]any{"uid": "azure-health-timeline"}
	if _, err := LibraryPanels(ctx, c); err != nil {
		t.Fatal(err)
	}
	if _, ok := fake.Library["azure-health-tree"]; ok {
		t.Error("the installed retired panel is still there")
	}
	if _, ok := fake.Annotations[libraryHashPrefix+"azure-health-tree"]; ok {
		t.Error("its hash is still on the folder")
	}
	if _, ok := fake.Library["azure-health-timeline"]; !ok {
		t.Error("a panel the app didn't install was deleted")
	}
}

// A failed hash write is an error, so the sync retries instead of rewriting the panels on the next start.
func TestInstallLibraryPanelsReportsHashWriteErrors(t *testing.T) {
	fake := grafanatest.NewFake()
	fake.Folders[ids.FolderUID] = true
	fake.Failing["PATCH /apis/folder.grafana.app/v1/namespaces/default/folders/"+ids.FolderUID] = true
	srv := httptest.NewServer(fake)
	defer srv.Close()
	c := grafana.NewClient(srv.URL, "sa-token", srv.Client())
	panels, err := LibraryPanels(context.Background(), c)
	if err == nil || !strings.Contains(err.Error(), "hashes") || len(panels) != 3 {
		t.Errorf("panels %+v, err = %v, want all three created and the hash write's error", panels, err)
	}
}

func TestInstallDashboardsReportsErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"missing permission"}`))
	}))
	defer srv.Close()
	c := grafana.NewClient(srv.URL, "sa-token", srv.Client())
	if _, err := Dashboards(context.Background(), c); err == nil || !strings.Contains(err.Error(), "missing permission") {
		t.Errorf("err = %v, want Grafana's message", err)
	}
}
