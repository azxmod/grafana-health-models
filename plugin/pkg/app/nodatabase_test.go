package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

// An app with no database settings posts nothing and saves nothing: every resource that writes answers 503 with the
// reason, and the operations reply carries it for the pages' banner. The state is never memory.
func TestWithoutADatabaseNothingIsSavedOrPosted(t *testing.T) {
	inst, err := NewApp(context.Background(), backend.AppInstanceSettings{JSONData: []byte(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	a := inst.(*App)
	defer a.Dispose()

	for name, req := range map[string]*http.Request{
		"notify": httptest.NewRequest(http.MethodPost, "/notify", strings.NewReader(`{}`)),
		"save":   httptest.NewRequest(http.MethodPut, "/model?id=custom/x", strings.NewReader(`{}`)),
	} {
		w := httptest.NewRecorder()
		a.writes(func(http.ResponseWriter, *http.Request) { t.Errorf("%s ran", name) })(w, asAdmin(req))
		if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "No database: none is set up") {
			t.Errorf("%s: %d %s", name, w.Code, w.Body.String())
		}
	}

	w := httptest.NewRecorder()
	a.handleGetOperations(w, httptest.NewRequest(http.MethodGet, "/operations", nil))
	var got operationsReply
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.State.NoDatabase, "none is set up") || got.State.Holding {
		t.Errorf("state status: %+v", got.State)
	}
}

// With no database none can be stored, so the custom models made through the API are known to be none: the datasource
// and the evaluator keep serving the folder's. With a database that is not usable the answer is 503, never an empty list.
func TestWithoutADatabaseTheStoredModelsAreKnownEmpty(t *testing.T) {
	inst, err := NewApp(context.Background(), backend.AppInstanceSettings{JSONData: []byte(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	a := inst.(*App)
	defer a.Dispose()
	if why := a.stateUnreadable(); why != "" {
		t.Errorf("no database set: %q", why)
	}
	var status int
	var body string
	err = a.CallResource(context.Background(), &backend.CallResourceRequest{Method: "GET", Path: "custom/definitions"},
		backend.CallResourceResponseSenderFunc(func(r *backend.CallResourceResponse) error {
			status, body = r.Status, string(r.Body)
			return nil
		}))
	if err != nil || status != http.StatusOK || !strings.Contains(body, `"models":[]`) {
		t.Errorf("definitions: %v %d %s", err, status, body)
	}
}
