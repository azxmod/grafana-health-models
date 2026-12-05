package records

import "testing"

// An alert that only Following copies got is not one the Alerts page's drawer handles.
func TestOpenAlertActing(t *testing.T) {
	for _, c := range []struct {
		name  string
		teams []OpenAlertTeam
		want  bool
	}{
		{"none", nil, false},
		{"only a copy", []OpenAlertTeam{{Team: "1", Follow: true}}, false},
		{"an acting team", []OpenAlertTeam{{Team: "2"}}, true},
		{"both", []OpenAlertTeam{{Team: "1", Follow: true}, {Team: "2"}}, true},
	} {
		if got := (OpenAlert{Teams: c.teams}).Acting(); got != c.want {
			t.Errorf("%s: Acting = %v, want %v", c.name, got, c.want)
		}
	}
}
