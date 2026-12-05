package endings

import (
	"testing"
	"time"
)

func TestContinues(t *testing.T) {
	now := time.Now()
	yes, no := true, false
	for _, tc := range []struct {
		name      string
		why       Why
		ago       time.Duration
		recovered *bool
		want      bool
	}{
		{"nothing recovered", Paused, 72 * time.Hour, &no, true},
		{"it recovered in between", Paused, time.Minute, &yes, false},
		{"unknown, soon", Off, time.Hour, nil, true},
		{"unknown, long ago", Removed, 25 * time.Hour, nil, false},
		{"closed by a person", "", time.Minute, &no, false},
		{"aged test card", Aged, time.Minute, &no, false},
	} {
		if got := Continues(tc.why, now.Add(-tc.ago), now, tc.recovered); got != tc.want {
			t.Errorf("%s: Continues = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestGraceIsAtLeastTwoChecks(t *testing.T) {
	if Grace(30*time.Second) != 5*time.Minute || Grace(10*time.Minute) != 20*time.Minute {
		t.Errorf("Grace = %v, %v", Grace(30*time.Second), Grace(10*time.Minute))
	}
}

func TestALookClosesAfterTwoMissesOverTheGrace(t *testing.T) {
	t0 := time.Now()
	grace := 5 * time.Minute
	l, closeNow := Look{}.Next(false, t0, grace)
	if closeNow || l.Misses != 1 || !l.First.Equal(t0) {
		t.Fatalf("first miss: %+v, close %v", l, closeNow)
	}
	// A second miss before the grace has passed: not yet
	if _, c := l.Next(false, t0.Add(time.Minute), grace); c {
		t.Error("closed before the grace")
	}
	// One miss over the grace is not enough after a restart that began the wait: two looks are needed
	if _, c := (Look{First: t0, Misses: 1}).Next(false, t0.Add(6*time.Minute), grace); !c {
		t.Error("two misses over the grace should close")
	}
	if _, c := (Look{First: t0}).Next(false, t0.Add(6*time.Minute), grace); c {
		t.Error("a single miss closed")
	}
	// The alert is back: start over
	if back, c := (Look{First: t0, Misses: 3}).Next(true, t0.Add(time.Hour), grace); c || back != (Look{}) {
		t.Errorf("present: %+v, close %v", back, c)
	}
}
