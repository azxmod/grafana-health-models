package access

import (
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

func TestNameOf(t *testing.T) {
	for name, c := range map[string]struct {
		u    *backend.User
		want string
	}{
		"nil":   {nil, ""},
		"login": {&backend.User{Login: "ann", Email: "ann@example.com", Name: "Ann"}, "ann"},
		"email": {&backend.User{Email: "ann@example.com", Name: "Ann"}, "ann@example.com"},
		"name":  {&backend.User{Name: "Ann"}, "Ann"},
	} {
		if got := NameOf(c.u); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
