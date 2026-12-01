package alerts

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// ackSource is a dstest.Source whose model raised the alert /shop/alerts/a1; acknowledging /shop/alerts/closed fails.
type ackSource struct{ dstest.Source }

var _ healthmodels.Acknowledger = ackSource{}

func (a ackSource) AlertByID(_ context.Context, id string) (healthmodels.AlertDetails, error) {
	switch id {
	case "/shop/alerts/a1", "/shop/alerts/closed":
		return healthmodels.AlertDetails{ID: id, ModelID: "/shop", State: "New", Condition: "Fired", Severity: "Sev1",
			Description: "Checkout is unhealthy"}, nil
	}
	return healthmodels.AlertDetails{}, errors.New("alert not found")
}

func (a ackSource) Acknowledge(ctx context.Context, id string, _ []healthmodels.Model) (healthmodels.AlertDetails, error) {
	d, err := a.AlertByID(ctx, id)
	if err == nil && id == "/shop/alerts/closed" {
		return d, errors.New("the alert is closed")
	}
	d.State = "Acknowledged"
	return d, err
}

// callAck calls the acknowledge resource as a user with that role, with the Accept header given (none: the
// frontend's fetch).
func callAck(t *testing.T, d *Views, role, method, query, body, accept string) *backend.CallResourceResponse {
	t.Helper()
	req := &backend.CallResourceRequest{Path: "acknowledge", Method: method, URL: "acknowledge" + query, Body: []byte(body),
		Headers:       map[string][]string{"X-Grafana-Org-Id": {"1"}},
		PluginContext: backend.PluginContext{User: &backend.User{Login: "editor", Role: role}}}
	if accept != "" {
		req.Headers["Accept"] = []string{accept}
	}
	var res *backend.CallResourceResponse
	if err := d.Acknowledge(context.Background(), req, backend.CallResourceResponseSenderFunc(func(r *backend.CallResourceResponse) error {
		res = r
		return nil
	})); err != nil {
		t.Fatal(err)
	}
	return res
}

func ackBody(t *testing.T, r *backend.CallResourceResponse) ackResult {
	t.Helper()
	var a ackResult
	if r.Headers["Content-Type"][0] != "application/json" || json.Unmarshal(r.Body, &a) != nil {
		t.Fatalf("not JSON: %d %s", r.Status, r.Body)
	}
	return a
}

func TestAcknowledgeRefusesAPostWithoutTheFrontendsHeader(t *testing.T) {
	d := ds(core.Env{Sources: healthmodels.Sources{ackSource{dstest.Source{Prefix: "/", Model: "shop"}}}})
	req := &backend.CallResourceRequest{Path: "acknowledge", Method: http.MethodPost, URL: "acknowledge",
		Body:          []byte("alert=" + url.QueryEscape("/shop/alerts/a1")),
		Headers:       map[string][]string{"Content-Type": {"application/x-www-form-urlencoded"}},
		PluginContext: backend.PluginContext{User: &backend.User{Login: "editor", Role: "Editor"}}}
	var res *backend.CallResourceResponse
	if err := d.Acknowledge(context.Background(), req, backend.CallResourceResponseSenderFunc(func(r *backend.CallResourceResponse) error {
		res = r
		return nil
	})); err != nil || res.Status != http.StatusForbidden {
		t.Errorf("cross-site form: %v %+v, want 403", err, res)
	}
}

func TestAcknowledgeResource(t *testing.T) {
	d := ds(core.Env{Sources: healthmodels.Sources{ackSource{dstest.Source{Prefix: "/", Model: "shop"}}}})
	q := "?" + url.Values{"alert": {"/shop/alerts/a1"}}.Encode()

	if r := callAck(t, d, "Viewer", http.MethodGet, q, "", ""); r.Status != http.StatusForbidden || ackBody(t, r).Message == "" {
		t.Errorf("Viewer: %d %s, want 403 with a message", r.Status, r.Body)
	}
	r := callAck(t, d, "Editor", http.MethodGet, q, "", "application/json, text/plain, */*")
	if a := ackBody(t, r); r.Status != http.StatusOK || a.Alert == nil || a.Alert.ID != "/shop/alerts/a1" ||
		a.Alert.State != "New" || a.Alert.Severity != "Sev1" || a.Model != "shop" {
		t.Errorf("details: %d %s", r.Status, r.Body)
	}
	r = callAck(t, d, "Editor", http.MethodGet, "?alert=%2Fshop%2Falerts%2Fnone", "", "")
	if a := ackBody(t, r); r.Status != http.StatusBadRequest || a.Alert != nil || a.Message != "Can't read the alert: alert not found" {
		t.Errorf("unknown alert: %d %s", r.Status, r.Body)
	}
	r = callAck(t, d, "Admin", http.MethodPost, "", url.Values{"alert": {"/shop/alerts/a1"}}.Encode(), "")
	if a := ackBody(t, r); r.Status != http.StatusOK || a.Alert == nil || a.Alert.State != "Acknowledged" || a.Message == "" {
		t.Errorf("acknowledge: %d %s", r.Status, r.Body)
	}
	r = callAck(t, d, "Admin", http.MethodPost, "", url.Values{"alert": {"/shop/alerts/closed"}}.Encode(), "")
	if a := ackBody(t, r); r.Status != http.StatusBadRequest || a.Alert == nil || a.Message != "Not acknowledged: the alert is closed" {
		t.Errorf("refused: %d %s", r.Status, r.Body)
	}
	if r := callAck(t, d, "Viewer", http.MethodPost, "", url.Values{"alert": {"/shop/alerts/a1"}}.Encode(), ""); r.Status != http.StatusForbidden {
		t.Errorf("Viewer POST: %d, want 403", r.Status)
	}
}
