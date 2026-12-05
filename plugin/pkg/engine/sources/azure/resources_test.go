package azurehm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

func TestArmType(t *testing.T) {
	sub := "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/rg/providers/"
	for id, want := range map[string]string{
		sub + "Microsoft.Web/sites/shop":                                                   "Microsoft.Web/sites",
		sub + "Microsoft.Sql/servers/s/databases/orders":                                   "Microsoft.Sql/servers/databases",
		sub + "Microsoft.Web/sites/shop/":                                                  "Microsoft.Web/sites",
		sub + "Microsoft.Web/sites/shop/providers/Microsoft.Insights/diagnosticSettings/d": "Microsoft.Insights/diagnosticSettings",
		sub + "Microsoft.Web/sites":                                                        "", // a type, not a resource
		"/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/rg":            "",
		"": "",
	} {
		if got := armType(id); got != want {
			t.Errorf("armType(%q) = %q, want %q", id, got, want)
		}
	}
}

func TestEntityResource(t *testing.T) {
	s := &Service{}
	if id, typ := s.EntityResource(healthmodels.Entity{}); id != "" || typ != "" {
		t.Errorf("no resource: %q, %q; want none", id, typ)
	}
	id := "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/rg/providers/Microsoft.Web/sites/shop"
	var e healthmodels.Entity
	if err := json.Unmarshal([]byte(`{"properties":{"signalGroups":{"azureResource":{"azureResourceId":"`+id+`"}}}}`), &e); err != nil {
		t.Fatal(err)
	}
	if gotID, typ := s.EntityResource(e); gotID != id || typ != "Microsoft.Web/sites" {
		t.Errorf("resource: %q, %q", gotID, typ)
	}
}

const nestedModelID = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/rg-shop/providers/Microsoft.CloudHealth/healthmodels/shop-payments"

func TestNestedModel(t *testing.T) {
	s := &Service{}
	for _, c := range []struct{ id, model, entity string }{
		{nestedModelID, nestedModelID, ""},
		{nestedModelID + "/entities/gateway", nestedModelID, "gateway"},
		{"/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/rg-shop/providers/Microsoft.Storage/storageAccounts/shop", "", ""},
		{nestedModelID + "/entities/../x", "", ""},
		{"", "", ""},
	} {
		var e healthmodels.Entity
		b, _ := json.Marshal(map[string]any{"properties": map[string]any{"signalGroups": map[string]any{
			"azureResource": map[string]string{"azureResourceId": c.id}}}})
		if err := json.Unmarshal(b, &e); err != nil {
			t.Fatal(err)
		}
		if m, en := s.NestedModel(e); m != c.model || en != c.entity {
			t.Errorf("NestedModel(%q) = %q, %q; want %q, %q", c.id, m, en, c.model, c.entity)
		}
	}
	if m, _ := s.NestedModel(healthmodels.Entity{}); m != "" {
		t.Errorf("an entity without an Azure resource nests %q", m)
	}
}

func TestModelName(t *testing.T) {
	s := &Service{}
	for id, want := range map[string]string{
		nestedModelID:                       "shop-payments",
		nestedModelID + "/entities/gateway": "", // an entity, not a model
		"/subscriptions/x/healthmodels/x":   "",
		"custom/shop":                       "",
	} {
		if got := s.ModelName(id); got != want {
			t.Errorf("ModelName(%q) = %q, want %q", id, got, want)
		}
	}
}

func TestResourceHealthEvents(t *testing.T) {
	const resource = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/rg/providers/Microsoft.Sql/servers/s/databases/orders"
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(`{"value": [
			{"properties": {"availabilityState": "Available", "title": "Available", "occuredTime": "2026-10-10T08:00:00Z"}},
			{"properties": {"title": "Upgrade", "reasonType": "Unplanned", "occuredTime": "2026-10-15T05:37:43Z"}},
			{"properties": {"availabilityState": "Unavailable", "title": "Down", "occuredTime": "2026-10-15T05:30:00Z"}}
		]}`))
	}))
	defer srv.Close()
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))

	from, to := time.Date(2026, 10, 14, 0, 0, 0, 0, time.UTC), time.Date(2026, 10, 16, 0, 0, 0, 0, time.UTC)
	events, err := svc.ResourceHealthEvents(context.Background(), resource, from, to)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(gotPath, "/databases/orders/providers/Microsoft.ResourceHealth/availabilityStatuses") {
		t.Errorf("path = %s", gotPath)
	}
	if len(events) != 2 || events[0].Properties.Title != "Upgrade" || events[1].Properties.Title != "Down" {
		t.Errorf("events = %+v, want the two in range, newest first", events)
	}

	for _, bad := range []string{resource + "?api-version=1", resource + "/../../x", "/providers/Microsoft.Web/sites/x", resource + "#x"} {
		if _, err := svc.ResourceHealthEvents(context.Background(), bad, from, to); err == nil {
			t.Errorf("resource ID %q was accepted", bad)
		}
	}
}
