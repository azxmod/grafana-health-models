package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

// The open cards (GET open-cards) are for Editors, Admins and the datasource's service account; the posting status
// (GET notifications) shows who muted what, so Editors and Admins only.
func TestEditorsAndTheDatasourceAccount(t *testing.T) {
	ok := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }
	for name, tc := range map[string]struct {
		u                    *backend.User
		openCards, statusToo bool
	}{
		"admin": {&backend.User{Role: "Admin"}, true, true}, "editor": {&backend.User{Role: "Editor"}, true, true},
		"datasource account":      {&backend.User{Login: "sa-1-extsvc-azxmod-healthmodels-datasource", Email: "sa-1-extsvc-azxmod-healthmodels-datasource", Role: "None"}, true, false},
		"the app's own account":   {&backend.User{Login: "sa-1-extsvc-azxmod-healthmodels-app", Role: "None"}, false, false},
		"viewer":                  {&backend.User{Role: "Viewer"}, false, false},
		"anonymous":               {nil, false, false},
		"a user named like it":    {&backend.User{Login: "sa-1-extsvc-azxmod-healthmodels-datasource-x", Role: "Viewer"}, false, false},
		"a person with its login": {&backend.User{Login: "sa-1-extsvc-azxmod-healthmodels-datasource", Email: "x@example.com", Role: "Viewer"}, false, false},
		"another organization's":  {&backend.User{Login: "sa-2-extsvc-azxmod-healthmodels-datasource", Role: "None"}, false, false},
	} {
		for _, c := range []struct {
			datasource, want bool
		}{{true, tc.openCards}, {false, tc.statusToo}} {
			w := httptest.NewRecorder()
			editors(ok, c.datasource)(w, httptest.NewRequest(http.MethodGet, "/", nil).WithContext(backend.WithUser(context.Background(), tc.u)))
			if got := w.Code == http.StatusOK; got != c.want {
				t.Errorf("%s (datasource account allowed: %v): %d", name, c.datasource, w.Code)
			}
		}
	}
}
