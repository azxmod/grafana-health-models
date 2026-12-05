package alerts

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
)

const (
	sub     = "00000000-0000-0000-0000-000000000000"
	guid    = "11111111-1111-1111-1111-111111111111"
	wantURL = "/subscriptions/" + sub + "/providers/Microsoft.AlertsManagement/alerts/" + guid
)

func TestPath(t *testing.T) {
	scoped := "/subscriptions/" + sub + "/resourcegroups/rg/providers/microsoft.cloudhealth/healthmodels/shop/providers/Microsoft.AlertsManagement/alerts/" + guid
	for id, want := range map[string]string{
		wantURL: wantURL,
		// as Resource Graph returns it: under the alert's target resource, where the identity's roles are
		scoped: scoped,
	} {
		if got, ok := Path(id); !ok || got != want {
			t.Errorf("Path(%s) = %q, %v", id, got, ok)
		}
	}
	for _, id := range []string{
		"/subscriptions/" + sub + "/providers/Microsoft.AlertsManagement/alerts/x/../../other",
		"/subscriptions/" + sub + "/resourcegroups/../providers/Microsoft.AlertsManagement/alerts/" + guid,
		"/subscriptions/" + sub + "/resourcegroups/r g/providers/Microsoft.AlertsManagement/alerts/" + guid,
		wantURL + "/changestate",
		wantURL + "?x=1",
		"https://example.com" + wantURL,
	} {
		if _, ok := Path(id); ok {
			t.Errorf("Path accepts %s", id)
		}
	}
}

type seen struct{ method, uri, body string }

func fakeAzure(t *testing.T, handler func(w http.ResponseWriter, r *http.Request)) (*Client, *[]seen) {
	t.Helper()
	var mu sync.Mutex
	var requests []seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		requests = append(requests, seen{r.Method, r.URL.RequestURI(), string(body)})
		mu.Unlock()
		handler(w, r)
	}))
	t.Cleanup(srv.Close)
	return New(azure.NewTestClient(srv.URL, srv.Client())), &requests
}

func TestGet(t *testing.T) {
	c, requests := fakeAzure(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"` + wantURL + `","name":"` + guid + `","properties":{"essentials":{"targetResource":"/subscriptions/0/resourceGroups/rg/providers/Microsoft.CloudHealth/healthmodels/shop",
			"monitorService":"Health Model","alertState":"New","monitorCondition":"Fired","severity":"Sev1","description":"d"}}}`))
	})
	scoped := "/subscriptions/" + sub + "/resourcegroups/rg/providers/x/y/shop/providers/Microsoft.AlertsManagement/alerts/" + guid
	d, err := c.Get(context.Background(), scoped)
	if err != nil {
		t.Fatal(err)
	}
	if d.MonitorService != "Health Model" || d.State != "New" || d.Condition != "Fired" || d.Severity != "Sev1" || !strings.HasSuffix(d.TargetResource, "/healthmodels/shop") {
		t.Errorf("details = %+v", d)
	}
	if got := (*requests)[0]; got.method != http.MethodGet || got.uri != scoped+"?api-version=2019-03-01" || got.body != "" {
		t.Errorf("request = %+v", got)
	}
	if _, err := c.Get(context.Background(), "/subscriptions/x"); err == nil {
		t.Error("an ID that isn't an alert's was sent")
	}
}

// ChangeState is the one write: POST …/changestate with the version and newState in the query and no body.
func TestChangeStateRequest(t *testing.T) {
	c, requests := fakeAzure(t, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{}`)) })
	if err := c.ChangeState(context.Background(), wantURL, StateAcknowledged); err != nil {
		t.Fatal(err)
	}
	want := seen{http.MethodPost, wantURL + "/changestate?api-version=2019-03-01&newState=Acknowledged", ""}
	if len(*requests) != 1 || (*requests)[0] != want {
		t.Errorf("requests = %+v, want [%+v]", *requests, want)
	}
	for _, bad := range []string{"", "Resolved", "New&x=1"} {
		if c.ChangeState(context.Background(), wantURL, bad) == nil {
			t.Errorf("state %q was sent", bad)
		}
	}
	if len(*requests) != 1 {
		t.Errorf("a refused change reached Azure: %+v", *requests)
	}
}

func TestChangeStateError(t *testing.T) {
	c, _ := fakeAzure(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":"AuthorizationFailed","message":"no"}}`))
	})
	err := c.ChangeState(context.Background(), wantURL, StateAcknowledged)
	if err == nil || !strings.Contains(err.Error(), "AuthorizationFailed") {
		t.Errorf("err = %v", err)
	}
}

// A health model's target also matches the alerts raised on a model of its name in its subscription, whatever the resource
// group (Azure names a moved model by its old one); anything else matches by the whole ID.
func TestTargetFilter(t *testing.T) {
	id := "/subscriptions/00000000-0000-0000-0000-000000000001/resourceGroups/rg-new/providers/Microsoft.CloudHealth/healthmodels/Orders-HM"
	got := targetFilter(id)
	for _, want := range []string{
		"== '/subscriptions/00000000-0000-0000-0000-000000000001/resourcegroups/rg-new/providers/microsoft.cloudhealth/healthmodels/orders-hm'",
		"startswith '/subscriptions/00000000-0000-0000-0000-000000000001/'",
		"endswith '/providers/microsoft.cloudhealth/healthmodels/orders-hm'",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("filter lacks %q: %s", want, got)
		}
	}
	if got := targetFilter("/Subscriptions/0/rg/M"); strings.Contains(got, "endswith") {
		t.Errorf("a target that isn't a model's matched by name: %s", got)
	}
}

func TestQueries(t *testing.T) {
	c, requests := fakeAzure(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"id":"a","fired":"2026-10-31T10:00:00Z","resolved":null,"entityName":"web","modelId":"m"}]}`))
	})
	ctx := context.Background()
	at := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	fired, err := c.Fired(ctx, "Health Model", at)
	if err != nil || len(fired) != 1 || fired[0].TargetResource != "m" || fired[0].EntityName != "web" {
		t.Fatalf("Fired = %+v, %v", fired, err)
	}
	if _, err := c.ForTarget(ctx, "/Subscriptions/0/rg/M", "web", at, at.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{
		"tostring(e.monitorService) == 'Health Model' and tostring(e.monitorCondition) == 'Fired'",
		"tolower(tostring(e.targetResource)) == '/subscriptions/0/rg/m'",
	} {
		if !strings.Contains((*requests)[i].body, want) {
			t.Errorf("query %d lacks %q: %s", i, want, (*requests)[i].body)
		}
	}
	n := len(*requests)
	if _, err := c.Fired(ctx, "x' or 1==1 //", at); err == nil {
		t.Error("a monitor service that ends the string was placed in the query")
	}
	if _, err := c.ForTarget(ctx, "ok", "e'", at, at); err == nil {
		t.Error("an entity name that ends the string was placed in the query")
	}
	if len(*requests) != n {
		t.Error("a refused query reached Azure")
	}
}
