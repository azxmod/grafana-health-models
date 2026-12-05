package card

import "testing"

func TestStateChangeShowsTheSeverity(t *testing.T) {
	for _, c := range []struct{ from, fromSev, to, toSev, want string }{
		{"Degraded", "Sev2", "Unhealthy", "Sev1", "Degraded (Sev2) → Unhealthy (Sev1)"},
		{"Unhealthy", "Sev1", "Degraded", "Sev2", "Unhealthy (Sev1) → Degraded (Sev2)"},
		{"Degraded", "Sev2", "Unhealthy", "Sev2", "Degraded → Unhealthy (Sev2)"},
		{"Degraded", "", "Unhealthy", "", "Degraded → Unhealthy"},
		{"", "", "Unhealthy", "Sev1", "Unhealthy (Sev1)"},
	} {
		if got := StateChange(c.from, c.fromSev, c.to, c.toSev); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}
