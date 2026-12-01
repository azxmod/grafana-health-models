package azurehm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

func TestAcknowledgeable(t *testing.T) {
	visible := []healthmodels.Model{{ID: "/subscriptions/0/resourceGroups/rg/providers/Microsoft.CloudHealth/healthmodels/shop"}}
	ok := healthmodels.AlertDetails{MonitorService: "Health Model", ModelID: "/subscriptions/0/resourcegroups/RG/providers/microsoft.cloudhealth/healthmodels/shop", State: "New"}
	if err := acknowledgeable(ok, visible); err != nil {
		t.Errorf("a visible model's alert: %v", err)
	}
	for name, a := range map[string]healthmodels.AlertDetails{
		"other service": {MonitorService: "Platform", ModelID: ok.ModelID, State: "New"},
		"unknown model": {MonitorService: "Health Model", ModelID: "/subscriptions/0/resourceGroups/rg/providers/Microsoft.CloudHealth/healthmodels/other", State: "New"},
		"closed":        {MonitorService: "Health Model", ModelID: ok.ModelID, State: "Closed"},
	} {
		if acknowledgeable(a, visible) == nil {
			t.Errorf("%s: want refused", name)
		}
	}
}

const testAlertPath = "/subscriptions/00000000-0000-0000-0000-000000000000/providers/Microsoft.AlertsManagement/alerts/11111111-1111-1111-1111-111111111111"

// Acknowledge reads the alert, then posts the one state change; an alert that is acknowledged, closed or from
// another service sends no change. Against a fake server: nothing here reaches Azure.
func TestAcknowledgeFlow(t *testing.T) {
	model := "/subscriptions/0/resourceGroups/rg/providers/Microsoft.CloudHealth/healthmodels/shop"
	visible := []healthmodels.Model{{ID: model}}
	run := func(state, service string) []string {
		var calls []string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls = append(calls, r.Method+" "+r.URL.RequestURI())
			_, _ = w.Write([]byte(`{"id":"` + testAlertPath + `","properties":{"essentials":{"targetResource":"` + model + `","monitorService":"` + service + `","alertState":"` + state + `"}}}`))
		}))
		defer srv.Close()
		svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))
		_, _ = svc.alertReads.read("k", svc.now(), func() ([]healthmodels.Alert, error) { return nil, nil })
		got, err := svc.Acknowledge(context.Background(), testAlertPath, visible)
		// acknowledging empties the alerts' reuse, so the next read shows the new state
		if cleared := len(svc.alertReads.entries) == 0; cleared != (service == "Health Model" && state == "New") {
			t.Errorf("%s/%s: alert cache cleared = %v", service, state, cleared)
		}
		if service == "Health Model" && state != "Closed" && (err != nil || got.State != "Acknowledged") {
			t.Errorf("%s: %+v, %v", state, got, err)
		}
		return calls
	}
	got := run("New", "Health Model")
	want := []string{"GET " + testAlertPath + "?api-version=2019-03-01", "POST " + testAlertPath + "/changestate?api-version=2019-03-01&newState=Acknowledged"}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("calls = %v, want %v", got, want)
	}
	for name, calls := range map[string][]string{"acknowledged": run("Acknowledged", "Health Model"), "closed": run("Closed", "Health Model"), "other service": run("New", "Platform")} {
		if len(calls) != 1 || !strings.HasPrefix(calls[0], "GET ") {
			t.Errorf("%s: calls = %v, want the GET only", name, calls)
		}
	}
}
