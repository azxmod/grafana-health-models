package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/resourcetypes"
)

// ctReq calls a resource-types handler as the user with the path values a mux would set.
func ctReq(h http.HandlerFunc, method, target, body, login, role string, vals map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	for k, v := range vals {
		r.SetPathValue(k, v)
	}
	w := httptest.NewRecorder()
	h(w, as(r, login, role))
	return w
}

type catalogGot struct {
	Name       string
	Shipped    []resourcetypes.Type
	Changes    []resourcetypes.Type
	Effective  []resourcetypes.Type
	LastChange *struct{ By, What string }
}

func TestGetResourceTypesListsEveryCatalog(t *testing.T) {
	m := newModelApi(t)
	w := ctReq(m.a.catalogs.HandleList, http.MethodGet, "/resource-types", "", "bob", "Viewer", nil)
	var got struct {
		Catalogs []catalogGot
		Icons    []string
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || len(got.Catalogs) != 4 || len(got.Icons) < 28 {
		t.Fatalf("%d %s, %v", w.Code, w.Body, err)
	}
	if c := got.Catalogs[0]; c.Name != "azure" || len(c.Shipped) < 30 || len(c.Effective) != len(c.Shipped) || len(c.Changes) != 0 {
		t.Errorf("azure = %+v", c)
	}
	if c := got.Catalogs[3]; c.Name != "custom" || len(c.Shipped) != 0 {
		t.Errorf("custom = %+v", c)
	}
}

func TestWritingResourceTypesIsForAdminsOnly(t *testing.T) {
	m := newModelApi(t)
	vals := map[string]string{"name": "azure"}
	body := `{"types":[{"type":"Microsoft.Web/sites","name":"Web app","icon":"cloud"}]}`
	for name, h := range map[string]http.HandlerFunc{"PUT": m.a.catalogs.HandlePut, "POST": m.a.catalogs.HandleUpload, "DELETE": m.a.catalogs.HandleReset} {
		if w := ctReq(h, name, "/resource-types/azure", body, "bob", "Editor", vals); w.Code != http.StatusForbidden {
			t.Errorf("%s as an Editor = %d", name, w.Code)
		}
	}
	if w := ctReq(m.a.catalogs.HandlePut, http.MethodPut, "/resource-types/oracle", body, "admin", "Admin", map[string]string{"name": "oracle"}); w.Code != http.StatusNotFound {
		t.Errorf("an unknown catalog = %d", w.Code)
	}
}

// A save keeps the difference from the shipped rows, records who and how many, and a save of the same rows keeps the
// last change; Reset drops the rows and records that.
func TestSavingACatalogStoresTheDifference(t *testing.T) {
	m := newModelApi(t)
	vals := map[string]string{"name": "azure"}
	body := `{"types":[
		{"type":"Microsoft.Web/sites","name":"Web app","icon":"cloud"},
		{"type":"Microsoft.Storage/storageAccounts","name":"Storage account","icon":"database"},
		{"type":"Microsoft.Cache/redis","hidden":true},
		{"type":"Datadog.Observability/monitors","name":"Datadog monitor","icon":"chart-line"}]}`
	w := ctReq(m.a.catalogs.HandlePut, http.MethodPut, "/resource-types/azure", body, "admin", "Admin", vals)
	if w.Code != http.StatusOK {
		t.Fatalf("PUT = %d %s", w.Code, w.Body)
	}
	doc := m.a.ops.Get().Catalogs["azure"]
	if len(doc.Types) != 3 || doc.LastChange == nil || doc.LastChange.By != "admin" || doc.LastChange.What != "3 rows" {
		t.Fatalf("stored = %+v %+v", doc, doc.LastChange)
	}
	at := doc.LastChange.At
	ctReq(m.a.catalogs.HandlePut, http.MethodPut, "/resource-types/azure", body, "carol", "Admin", vals)
	if got := m.a.ops.Get().Catalogs["azure"].LastChange; !got.At.Equal(at) || got.By != "admin" {
		t.Errorf("a save of the same rows changed the last change: %+v", got)
	}
	var got struct{ Catalogs []catalogGot }
	_ = json.Unmarshal(ctReq(m.a.catalogs.HandleList, http.MethodGet, "/resource-types", "", "bob", "Viewer", nil).Body.Bytes(), &got)
	v := got.Catalogs[0]
	if len(v.Changes) != 3 || len(v.Effective) != len(v.Shipped)+1 {
		t.Errorf("changes %d, effective %d, shipped %d", len(v.Changes), len(v.Effective), len(v.Shipped))
	}
	// The datasource's lookup sees the effective rows
	set := resourcetypes.Build(map[string][]resourcetypes.Type{"azure": doc.Types})
	if name, icon := resourcetypes.Lookup("Microsoft.Web/sites", set); name != "Web app" || icon != "cloud" {
		t.Errorf("lookup = %q %q", name, icon)
	}

	w = ctReq(m.a.catalogs.HandleReset, http.MethodDelete, "/resource-types/azure", "", "admin", "Admin", vals)
	if doc = m.a.ops.Get().Catalogs["azure"]; w.Code != http.StatusOK || len(doc.Types) != 0 || doc.LastChange.What != "reset" {
		t.Errorf("reset = %d %+v %+v", w.Code, doc, doc.LastChange)
	}
}

func TestACatalogSaveRefusesWhatDoesNotValidate(t *testing.T) {
	m := newModelApi(t)
	for name, c := range map[string]struct{ cat, body, want string }{
		"another tab":  {"azure", `{"types":[{"type":"AWS::S3::Bucket","name":"Bucket"}]}`, "an AWS type: edit it on the AWS tab"},
		"unshipped":    {"azure", `{"types":[{"type":"Microsoft.Never/shipped","hidden":true}]}`, "nothing shipped to hide"},
		"unknown icon": {"azure", `{"types":[{"type":"Microsoft.Web/sites","name":"X","icon":"nope"}]}`, "unknown icon"},
		"no name":      {"custom", `{"types":[{"type":"shop/x"}]}`, "name is required"},
		"hidden":       {"custom", `{"types":[{"type":"shop/x","hidden":true}]}`, "can't be hidden"},
		"twice":        {"custom", `{"types":[{"type":"shop/x","name":"A"},{"type":"SHOP/x","name":"B"}]}`, "listed twice"},
	} {
		w := ctReq(m.a.catalogs.HandlePut, http.MethodPut, "/resource-types/"+c.cat, c.body, "admin", "Admin", map[string]string{"name": c.cat})
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), c.want) {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if len(m.a.ops.Get().Catalogs) != 0 {
		t.Errorf("something was stored: %+v", m.a.ops.Get().Catalogs)
	}
}

func TestCustomKeepsAllItsRowsAndHasNoReset(t *testing.T) {
	m := newModelApi(t)
	vals := map[string]string{"name": "custom"}
	body := `{"types":[{"type":"shop/queue-worker","name":"Queue worker","icon":"envelope"},{"type":"basket","name":"Basket"}]}`
	if w := ctReq(m.a.catalogs.HandlePut, http.MethodPut, "/resource-types/custom", body, "admin", "Admin", vals); w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if n := len(m.a.ops.Get().Catalogs["custom"].Types); n != 2 {
		t.Errorf("rows = %d", n)
	}
	if w := ctReq(m.a.catalogs.HandleReset, http.MethodDelete, "/resource-types/custom", "", "admin", "Admin", vals); w.Code != http.StatusBadRequest {
		t.Errorf("reset of custom = %d", w.Code)
	}
}

func TestUploadPreviewCountsAndReplace(t *testing.T) {
	m := newModelApi(t)
	vals := map[string]string{"name": "azure"}
	file := "apiVersion: healthmodels.azxmod.github.io/v1\nkind: ResourceTypes\nname: azure\ntypes:\n" +
		"  - {type: Microsoft.Web/sites, name: App Service, icon: globe}\n" + // equal to the shipped row
		"  - {type: Microsoft.Cache/redis, name: Cache, icon: bolt}\n" + // renamed
		"  - {type: Microsoft.Sql/servers, hidden: true}\n" + // hidden
		"  - {type: Datadog.Observability/monitors, name: Monitor, icon: chart-line}\n" // added
	w := ctReq(m.a.catalogs.HandleUpload, http.MethodPost, "/resource-types/azure/upload?preview=1", file, "admin", "Admin", vals)
	var prev struct {
		Counts  resourcetypes.Counts
		Changes int
	}
	if err := json.Unmarshal(w.Body.Bytes(), &prev); err != nil || w.Code != http.StatusOK ||
		prev.Counts != (resourcetypes.Counts{Renamed: 1, Added: 1, Hidden: 1, Equal: 1}) || prev.Changes != 3 {
		t.Fatalf("preview = %d %s", w.Code, w.Body)
	}
	if len(m.a.ops.Get().Catalogs) != 0 {
		t.Fatal("a preview stored something")
	}
	w = ctReq(m.a.catalogs.HandleUpload, http.MethodPost, "/resource-types/azure/upload", file, "admin", "Admin", vals)
	if doc := m.a.ops.Get().Catalogs["azure"]; w.Code != http.StatusOK || len(doc.Types) != 3 || doc.LastChange.What != "uploaded" {
		t.Errorf("upload = %d %+v", w.Code, doc)
	}
	// A file for another tab and an invalid file change nothing and say why
	for name, bad := range map[string]string{
		"tab":   strings.Replace(file, "name: azure", "name: aws", 1),
		"icon":  strings.Replace(file, "icon: bolt", "icon: nope", 1),
		"yaml":  "not: [valid",
		"extra": strings.Replace(file, "icon: bolt}", "icon: bolt, color: red}", 1),
	} {
		w = ctReq(m.a.catalogs.HandleUpload, http.MethodPost, "/resource-types/azure/upload", bad, "admin", "Admin", vals)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "message") {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if len(m.a.ops.Get().Catalogs["azure"].Types) != 3 {
		t.Error("an invalid upload changed the stored rows")
	}
}

func TestDownloadsAreAttachments(t *testing.T) {
	m := newModelApi(t)
	body := `{"types":[{"type":"Microsoft.Web/sites","name":"Web app","icon":"rocket"},{"type":"Microsoft.Cache/redis","hidden":true}]}`
	ctReq(m.a.catalogs.HandlePut, http.MethodPut, "/resource-types/azure", body, "admin", "Admin", map[string]string{"name": "azure"})
	get := func(target, file string) *httptest.ResponseRecorder {
		return ctReq(m.a.catalogs.HandleFile, http.MethodGet, target, "", "bob", "Viewer", map[string]string{"file": file})
	}
	w := get("/resource-types/azure.yaml", "azure.yaml")
	cat, err := resourcetypes.Parse(w.Body)
	if err != nil || w.Header().Get("Content-Disposition") != `attachment; filename="azure.yaml"` || len(cat.Types) < 30 {
		t.Fatalf("effective: %v %v %d", err, w.Header(), len(cat.Types))
	}
	if cat.Types[0].Name != "Web app" {
		t.Errorf("first row = %+v", cat.Types[0])
	}
	w = get("/resource-types/azure.yaml?changes=1", "azure.yaml")
	cat, err = resourcetypes.Parse(w.Body)
	if err != nil || w.Header().Get("Content-Disposition") != `attachment; filename="azure-changes.yaml"` || len(cat.Types) != 2 {
		t.Fatalf("changes: %v %v %+v", err, w.Header(), cat)
	}
	if cat.Types[1].Type != "Microsoft.Cache/redis" || !cat.Types[1].Hidden {
		t.Errorf("tombstone = %+v", cat.Types[1])
	}
	if w = get("/resource-types/nope.yaml", "nope.yaml"); w.Code != http.StatusNotFound {
		t.Errorf("unknown file = %d", w.Code)
	}
}

// The changes are kept across a restart, .
func TestCatalogsAreKeptAcrossARestart(t *testing.T) {
	t.Setenv(testStateEnv, filepath.Join(t.TempDir(), "state"))
	a := newInstance(t)
	waitHolding(t, a)
	body := `{"types":[{"type":"shop/x","name":"X"}]}`
	if w := ctReq(a.writes(a.catalogs.HandlePut), http.MethodPut, "/resource-types/custom", body, "admin", "Admin", map[string]string{"name": "custom"}); w.Code != http.StatusOK {
		t.Fatalf("PUT = %d %s", w.Code, w.Body)
	}
	a.Dispose()
	b := newInstance(t)
	defer b.Dispose()
	waitHolding(t, b)
	w := httptest.NewRecorder()
	b.handleGetOperations(w, httptest.NewRequest(http.MethodGet, "/operations", nil))
	var got operationsReply
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if c := got.Operations.Catalogs["custom"]; len(c.Types) != 1 || c.LastChange == nil || got.State.NoDatabase != "" {
		t.Errorf("after a restart: %+v", got)
	}
}

// A reset with nothing to drop and an upload of the rows already stored change nothing: no new last change.
func TestWritesThatChangeNothingLeaveTheLastChange(t *testing.T) {
	m := newModelApi(t)
	vals := map[string]string{"name": "azure"}
	if w := ctReq(m.a.catalogs.HandleReset, http.MethodDelete, "/resource-types/azure", "", "admin", "Admin", vals); w.Code != http.StatusOK {
		t.Fatalf("reset = %d %s", w.Code, w.Body)
	}
	if _, ok := m.a.ops.Get().Catalogs["azure"]; ok {
		t.Error("a reset of an untouched catalog wrote a document")
	}
	file := "apiVersion: healthmodels.azxmod.github.io/v1\nkind: ResourceTypes\nname: azure\ntypes:\n  - {type: Microsoft.Cache/redis, name: Cache, icon: bolt}\n"
	ctReq(m.a.catalogs.HandleUpload, http.MethodPost, "/resource-types/azure/upload", file, "admin", "Admin", vals)
	at := m.a.ops.Get().Catalogs["azure"].LastChange.At
	ctReq(m.a.catalogs.HandleUpload, http.MethodPost, "/resource-types/azure/upload", file, "carol", "Admin", vals)
	if got := m.a.ops.Get().Catalogs["azure"].LastChange; !got.At.Equal(at) || got.By != "admin" {
		t.Errorf("an upload of the same rows changed the last change: %+v", got)
	}
}
