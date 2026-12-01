package status

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

func TestPickerOrder(t *testing.T) {
	list := []healthmodels.Model{{ID: "/m/a", Name: "a"}, {ID: "/m/b", Name: "b"}, {ID: "/m/c", Name: "c"}, {ID: "/m/d", Name: "d"}}
	names := func(ms []healthmodels.Model) (s string) {
		for _, m := range ms {
			s += m.Name
		}
		return s
	}
	for _, c := range []struct {
		first []string
		want  string
	}{
		{[]string{"/M/C"}, "cabd"},
		{[]string{"/m/missing"}, "abcd"},
		{nil, "abcd"},
		// own default, then the teams' models, then the favorites; a model once, the order of the lists kept
		{[]string{"/m/d", "/m/b", "/m/d", "/m/a", "/m/b"}, "dbac"},
		{[]string{"", "/m/c"}, "cabd"},
	} {
		if got := names(pickerOrder(list, c.first)); got != c.want {
			t.Errorf("first %v: order %s, want %s", c.first, got, c.want)
		}
	}
}
