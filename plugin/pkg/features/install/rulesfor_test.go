package install

import (
	"testing"
	"time"
)

func TestErrorsRuleWaitsForTheErrorToLast(t *testing.T) {
	for every, want := range map[time.Duration]string{10 * time.Second: "1m0s", time.Minute: "2m0s", 5 * time.Minute: "10m0s"} {
		rules := alertRules(one(every), false, nil)
		if _, has := rules[0].spec["for"]; has {
			t.Error("the alert rule has a pending period")
		}
		if got := rules[1].spec["for"]; got != want {
			t.Errorf("every %v: errors rule for = %v, want %s", every, got, want)
		}
	}
}
