package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

const appAccount = "sa-1-extsvc-azxmod-healthmodels-app"

func callNotify(a *App, u *backend.User) int {
	h := a.notifyCaller(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	r := httptest.NewRequest(http.MethodPost, "/notify", nil)
	if u != nil {
		r = r.WithContext(backend.WithUser(r.Context(), u))
	}
	w := httptest.NewRecorder()
	h(w, r)
	return w.Code
}

// The webhook is let in by who Grafana says the app is, asked when it is needed: not after the sync loop, and while
// Grafana can't say, a caller that isn't an Admin is asked to try again (503), not refused.
func TestNotifyCallerAsksGrafanaWhoTheAppIsAndRetriesIt(t *testing.T) {
	failing := true
	asked := 0
	a := &App{whoami: func(context.Context) (grafana.Identity, error) {
		asked++
		if failing {
			return grafana.Identity{}, errors.New("Grafana is starting")
		}
		return grafana.Identity{Login: appAccount, UID: "service-account:2"}, nil
	}}
	account := &backend.User{Login: appAccount, Email: appAccount, Role: "None"}
	viewer := &backend.User{Login: "bob", Role: "Viewer"}
	admin := &backend.User{Login: "admin", Role: "Admin"}

	if code := callNotify(a, account); code != http.StatusServiceUnavailable {
		t.Errorf("the app's account while Grafana can't say who it is: %d, want 503", code)
	}
	if code := callNotify(a, viewer); code != http.StatusServiceUnavailable {
		t.Errorf("a Viewer meanwhile: %d, want 503", code)
	}
	if code := callNotify(a, admin); code != http.StatusNoContent {
		t.Errorf("an Admin meanwhile: %d, want it let in", code)
	}
	failing = false
	if code := callNotify(a, account); code != http.StatusNoContent {
		t.Errorf("the app's account once known: %d, want 204", code)
	}
	for name, u := range map[string]*backend.User{"a Viewer": viewer, "anonymous": nil,
		"a person with its login": {Login: appAccount, Email: "x@example.org", Role: "Viewer"}} {
		if code := callNotify(a, u); code != http.StatusForbidden {
			t.Errorf("%s: %d, want 403", name, code)
		}
	}
	before := asked
	callNotify(a, account)
	if asked != before {
		t.Error("the login was asked of Grafana again after it was known")
	}
}

func TestNotifyCallerRefusesATokenThatIsNotAServiceAccount(t *testing.T) {
	a := &App{whoami: func(context.Context) (grafana.Identity, error) {
		return grafana.Identity{Login: "bob", UID: "u1abc"}, nil
	}}
	if code := callNotify(a, &backend.User{Login: "bob", Role: "Viewer"}); code != http.StatusServiceUnavailable {
		t.Errorf("a person's token: %d, want it never trusted (503)", code)
	}
}
