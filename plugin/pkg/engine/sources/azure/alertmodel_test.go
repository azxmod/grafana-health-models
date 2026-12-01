package azurehm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

const (
	subA   = "/subscriptions/00000000-0000-0000-0000-000000000001"
	subB   = "/subscriptions/00000000-0000-0000-0000-000000000002"
	newRG  = subA + "/resourceGroups/rg-new/providers/Microsoft.CloudHealth/healthmodels/orders-hm"
	oldRG  = subA + "/resourcegroups/rg-old/providers/microsoft.cloudhealth/healthmodels/orders-hm"
	alertN = oldRG + "/providers/Microsoft.AlertsManagement/alerts/00000000-0000-0000-0000-000000000000"
)

func models(ids ...string) []healthmodels.Model {
	var out []healthmodels.Model
	for _, id := range ids {
		out = append(out, healthmodels.Model{ID: id})
	}
	return out
}

func TestResolveAlertTarget(t *testing.T) {
	other := subA + "/resourceGroups/rg-other/providers/Microsoft.CloudHealth/healthmodels/orders-hm"
	elsewhere := subB + "/resourceGroups/rg-new/providers/Microsoft.CloudHealth/healthmodels/orders-hm"
	for name, tc := range map[string]struct {
		listed []string
		target string
		want   string
		ok     bool
	}{
		"exact":                {[]string{newRG}, newRG, newRG, true},
		"name in other case":   {[]string{newRG}, oldRG[:len(oldRG)-len("orders-hm")] + "ORDERS-HM", newRG, true},
		"moved group":          {[]string{newRG}, oldRG, newRG, true},
		"exact beats the name": {[]string{newRG, other}, other, other, true},
		"ambiguous name":       {[]string{newRG, other}, oldRG, "", false},
		"other subscription":   {[]string{elsewhere}, oldRG, "", false},
		"not listed":           {nil, oldRG, "", false},
		"not a model":          {[]string{newRG}, subA + "/resourceGroups/rg-old/providers/Microsoft.Storage/storageAccounts/orders-hm", "", false},
	} {
		got, ok := newModelRefs(models(tc.listed...)).resolve(tc.target)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s: got %q %v, want %q %v", name, got, ok, tc.want, tc.ok)
		}
	}
}

func TestAttachSetsTheCurrentID(t *testing.T) {
	list := []healthmodels.Alert{{ID: alertN, ModelID: oldRG}, {ID: "x", ModelID: subB + "/resourcegroups/g/providers/microsoft.cloudhealth/healthmodels/gone"}}
	got := newModelRefs(models(newRG)).attach(list)
	if got[0].ModelID != newRG || got[0].ID != alertN {
		t.Errorf("a moved model's alert: %+v", got[0])
	}
	if got[1].ModelID == newRG {
		t.Errorf("an alert of no listed model: %+v", got[1])
	}
}

func TestAcknowledgeableMatchesMovedModel(t *testing.T) {
	a := healthmodels.AlertDetails{MonitorService: healthModelService, ModelID: oldRG, State: "New"}
	if err := acknowledgeable(a, models(newRG)); err != nil {
		t.Errorf("moved model: %v", err)
	}
	if err := acknowledgeable(a, models(subB+"/resourceGroups/g/providers/Microsoft.CloudHealth/healthmodels/orders-hm")); err == nil {
		t.Error("another subscription's model was accepted")
	}
}

// movedService answers every Resource Graph read with one firing alert that names the model under its old resource group.
func movedService(t *testing.T, listed ...string) *Service {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		row := map[string]any{"id": alertN, "fired": time.Now().Add(-time.Hour).Format(time.RFC3339), "entityName": "email-cleanup",
			"entity": "Email clean-up", "condition": "Fired", "modelId": oldRG}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{row}})
	}))
	t.Cleanup(srv.Close)
	s := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	s.listed = func(context.Context) ([]healthmodels.Model, error) { return models(listed...), nil }
	return s
}

// An alert that names the model's old resource group is the model's, with its own ID as Azure returns it, whether it is
// read for a page (the shared read), the Firing view, or an alert rule (the model's own query).
func TestAlertsOfAMovedModel(t *testing.T) {
	now := time.Now()
	s := movedService(t, newRG)
	reads := map[string]func() ([]healthmodels.Alert, error){
		"page": func() ([]healthmodels.Alert, error) {
			return s.Alerts(t.Context(), newRG, "", now.Add(-24*time.Hour), now)
		},
		"firing": func() ([]healthmodels.Alert, error) { return s.FiredAlerts(t.Context(), now.Add(-24*time.Hour)) },
		"rule": func() ([]healthmodels.Alert, error) {
			return s.Alerts(healthmodels.AsRuleRead(t.Context()), newRG, "", now.Add(-24*time.Hour), now)
		},
	}
	for name, read := range reads {
		got, err := read()
		if err != nil || len(got) != 1 || got[0].ModelID != newRG || got[0].ID != alertN {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
	if u, err := s.UnmatchedAlerts(t.Context(), now.Add(-24*time.Hour)); err != nil || len(u) != 0 {
		t.Errorf("unmatched: %+v, %v", u, err)
	}
}

// Two models of the name in the subscription: the alert is neither's, and it is reported as unmatched.
func TestAlertsOfAnAmbiguousNameAreUnmatched(t *testing.T) {
	now := time.Now()
	other := subA + "/resourceGroups/rg-other/providers/Microsoft.CloudHealth/healthmodels/orders-hm"
	s := movedService(t, newRG, other)
	for _, id := range []string{newRG, other} {
		if got, err := s.Alerts(t.Context(), id, "", now.Add(-24*time.Hour), now); err != nil || len(got) != 0 {
			t.Errorf("%s: %+v, %v", id, got, err)
		}
	}
	u, err := s.UnmatchedAlerts(t.Context(), now.Add(-24*time.Hour))
	if err != nil || len(u) != 1 || u[0].EntityName != "email-cleanup" || u[0].ID != alertN {
		t.Errorf("unmatched: %+v, %v", u, err)
	}
}

// A model list that can't be read, or is empty, says nothing about names: the alerts match by the full ID alone, so a model of
// the same name in another group gets none of another's, and a failing list reports nothing as unmatched.
func TestAlertsWhenTheModelListFails(t *testing.T) {
	now := time.Now()
	for name, list := range map[string]func(context.Context) ([]healthmodels.Model, error){
		"error": func(context.Context) ([]healthmodels.Model, error) { return nil, errors.New("Azure is down") },
		"empty": func(context.Context) ([]healthmodels.Model, error) { return nil, nil },
	} {
		s := movedService(t, newRG)
		s.listed = list
		if got, err := s.Alerts(t.Context(), newRG, "", now.Add(-24*time.Hour), now); err != nil || len(got) != 0 {
			t.Errorf("%s: the same-name model got %+v, %v", name, got, err)
		}
		if got, err := s.Alerts(healthmodels.AsRuleRead(t.Context()), newRG, "", now.Add(-24*time.Hour), now); err != nil || len(got) != 0 {
			t.Errorf("%s: a rule's read gave %+v, %v", name, got, err)
		}
		// the model the alert names in full still gets it
		if got, err := s.Alerts(healthmodels.AsRuleRead(t.Context()), oldRG, "", now.Add(-24*time.Hour), now); err != nil || len(got) != 1 {
			t.Errorf("%s: the named model got %+v, %v", name, got, err)
		}
	}
	s := movedService(t)
	s.listed = func(context.Context) ([]healthmodels.Model, error) { return nil, errors.New("Azure is down") }
	if u, err := s.UnmatchedAlerts(t.Context(), now.Add(-24*time.Hour)); err == nil {
		t.Errorf("a failed list reported %+v", u)
	}
}

// An alert whose path under the old group is not found says so in one plain message; one that reads is resolved to the
// listed model.
func TestAlertByIDOfAMovedModel(t *testing.T) {
	path := "/subscriptions/00000000-0000-0000-0000-000000000001/resourcegroups/rg-old/providers/microsoft.cloudhealth/healthmodels/orders-hm/providers/Microsoft.AlertsManagement/alerts/00000000-0000-0000-0000-000000000000"
	missing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":"ResourceNotFound","message":"model not found under rg-old"}}`))
	}))
	t.Cleanup(missing.Close)
	s := NewService(azure.NewTestClient(missing.URL, missing.Client()))
	if _, err := s.AlertByID(t.Context(), path); err == nil || !strings.Contains(err.Error(), "old resource group") || strings.Contains(err.Error(), "rg-old") {
		t.Errorf("AlertByID: %v", err)
	}
	if _, err := s.Acknowledge(t.Context(), path, models(newRG)); err == nil || !strings.Contains(err.Error(), "Acknowledge it in Azure") {
		t.Errorf("Acknowledge: %v", err)
	}

	found := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"id":"` + path + `","properties":{"essentials":{"targetResource":"` + oldRG + `","monitorService":"Health Model","alertState":"New"}}}`))
	}))
	t.Cleanup(found.Close)
	s = NewService(azure.NewTestClient(found.URL, found.Client()))
	s.listed = func(context.Context) ([]healthmodels.Model, error) { return models(newRG), nil }
	if a, err := s.AlertByID(t.Context(), path); err != nil || a.ModelID != newRG || a.ID != path {
		t.Errorf("AlertByID of a readable alert: %+v, %v", a, err)
	}
}
