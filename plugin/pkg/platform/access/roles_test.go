package access

import (
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

func TestNotifyAccount(t *testing.T) {
	for _, c := range []struct {
		name string
		u    *backend.User
		want bool
	}{
		{"anonymous", nil, false},
		{"viewer", &backend.User{Login: "bob", Role: "Viewer"}, false},
		{"editor", &backend.User{Login: "eve", Role: "Editor"}, false},
		{"admin", &backend.User{Login: "admin", Role: "Admin"}, true},
		{"the service account", &backend.User{Login: "sa-1-extsvc-azxmod-healthmodels-app", Email: "sa-1-extsvc-azxmod-healthmodels-app", Role: "Viewer"}, true},
		{"a person with its login", &backend.User{Login: "sa-1-extsvc-azxmod-healthmodels-app", Email: "x@example.org", Role: "Viewer"}, false},
	} {
		if got := NotifyAccount(c.u, "sa-1-extsvc-azxmod-healthmodels-app"); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
