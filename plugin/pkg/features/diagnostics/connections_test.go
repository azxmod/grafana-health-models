package diagnostics

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/platform/settings"
)

func TestRenderStatsNeedEditor(t *testing.T) {
	a := New(Deps{})
	get := func(role string) int {
		r := httptest.NewRequest(http.MethodGet, "/rendering/stats", nil)
		r = r.WithContext(backend.WithUser(r.Context(), &backend.User{Role: role}))
		w := httptest.NewRecorder()
		a.HandleRenderStats(w, r)
		return w.Code
	}
	if c := get("Viewer"); c != http.StatusForbidden {
		t.Fatalf("a Viewer got %d", c)
	}
	if c := get("Editor"); c != http.StatusOK {
		t.Fatalf("an Editor got %d", c)
	}
}

func TestConnectionsReportsTheSecretsThisInstanceHas(t *testing.T) {
	a := New(Deps{Conn: settings.Connections{BotSecret: "s", Images: notify.ImagesStorage{Account: "acct"}}})
	get := func(role string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/connections", nil)
		r = r.WithContext(backend.WithUser(r.Context(), &backend.User{Role: role}))
		w := httptest.NewRecorder()
		a.HandleConnections(w, r)
		return w
	}
	if w := get("Viewer"); w.Code != http.StatusForbidden {
		t.Fatalf("a Viewer got %d", w.Code)
	}
	var s connectionStatus
	if err := json.Unmarshal(get("Editor").Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"teamsBotAppSecret": true, "imagesAccountKey": false}
	for k, v := range want {
		if s.Secrets[k] != v {
			t.Errorf("secret %s = %v, want %v", k, s.Secrets[k], v)
		}
	}
	if s.Bot != nil {
		t.Errorf("no bot set up, but a bot check: %+v", s.Bot)
	}
}

func TestEntraReasonKeepsTheAADSTSLine(t *testing.T) {
	err := errors.New("ClientSecretCredential: authentication failed\nPOST https://login.microsoftonline.com/x/oauth2/v2.0/token\n--------\nRESPONSE 401\nAADSTS7000222: The provided client secret keys for app 'x' are expired. Visit the Azure portal to create new keys. Trace ID: 1\n")
	if got := entraReason(err); got != "AADSTS7000222: The provided client secret keys for app 'x' are expired." {
		t.Errorf("reason = %q", got)
	}
	if got := entraReason(errors.New("timeout")); got != "timeout" {
		t.Errorf("reason = %q", got)
	}
}
