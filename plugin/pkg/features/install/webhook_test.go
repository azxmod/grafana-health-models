package install

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

// fakeAlerting is the part of Grafana the webhook uses: who the token is and the contact points.
type fakeAlerting struct {
	serviceAccount bool
	points         []grafana.ContactPoint
	writes         []string
}

// uid is what Grafana's /api/user says: "service-account:<id>" for a service account.
func (f *fakeAlerting) uid() string {
	if f.serviceAccount {
		return "service-account:2"
	}
	return "u1abc"
}

func (f *fakeAlerting) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.Method + " " + r.URL.Path {
	case "GET /api/user":
		_ = json.NewEncoder(w).Encode(map[string]any{"login": "sa-1-extsvc-app", "uid": f.uid()})
	case "GET /api/v1/provisioning/contact-points":
		_ = json.NewEncoder(w).Encode(f.points)
	case "POST /api/v1/provisioning/contact-points", "PUT /api/v1/provisioning/contact-points/" + CardContactPointUID:
		var cp grafana.ContactPoint
		_ = json.NewDecoder(r.Body).Decode(&cp)
		f.writes = append(f.writes, r.Method)
		f.points = []grafana.ContactPoint{cp}
	default:
		http.NotFound(w, r)
	}
}

func TestWebhookMakesTheContactPointOnceAndAgainWhenTheTokenChanges(t *testing.T) {
	f := &fakeAlerting{serviceAccount: true}
	srv := httptest.NewServer(f)
	defer srv.Close()
	ctx := context.Background()

	c := grafana.NewClient(srv.URL, "token-1", srv.Client())
	login, err := Webhook(ctx, c)
	if err != nil || login != "sa-1-extsvc-app" {
		t.Fatalf("Webhook = %q, %v", login, err)
	}
	cp := f.points[0]
	if cp.UID != CardContactPointUID || cp.Name != ids.CardContactPoint || cp.Type != "webhook" ||
		cp.Settings["authorization_scheme"] != "Bearer" || cp.Settings["authorization_credentials"] != "token-1" ||
		!strings.HasPrefix(cp.Settings["url"].(string), srv.URL+"/api/plugins/azxmod-healthmodels-app/resources/notify?k=") {
		t.Errorf("contact point = %+v", cp)
	}
	// What Grafana returns hides the secret: the same fingerprint in the URL is enough
	f.points[0].Settings = map[string]any{"url": cp.Settings["url"], "authorization_scheme": "Bearer"}
	if _, err := Webhook(ctx, c); err != nil || len(f.writes) != 1 {
		t.Fatalf("a second call: %v, writes %v; want nothing written", err, f.writes)
	}
	// The token changed (a new instance of the app): written again, over the same contact point
	if _, err := Webhook(ctx, grafana.NewClient(srv.URL, "token-2", srv.Client())); err != nil || len(f.writes) != 2 || f.writes[1] != "PUT" ||
		f.points[0].Settings["authorization_credentials"] != "token-2" {
		t.Fatalf("a new token: %v, writes %v, %+v", err, f.writes, f.points)
	}
}

func TestWebhookRefusesWhatItCannotTrust(t *testing.T) {
	f := &fakeAlerting{}
	srv := httptest.NewServer(f)
	defer srv.Close()
	c := grafana.NewClient(srv.URL, "token-1", srv.Client())
	if _, err := Webhook(context.Background(), c); err == nil {
		t.Error("a token that isn't a service account's is accepted")
	}
	f.serviceAccount = true
	f.points = []grafana.ContactPoint{{UID: "someone-elses", Name: ids.CardContactPoint, Type: "webhook"}}
	if _, err := Webhook(context.Background(), c); err == nil || len(f.writes) != 0 {
		t.Errorf("a contact point of that name that the app didn't make: %v, writes %v", err, f.writes)
	}
}
