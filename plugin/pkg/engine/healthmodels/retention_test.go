package healthmodels

import (
	"testing"
	"time"
)

type limitedSource struct{ prefixSource }

func (limitedSource) Retention() time.Duration { return 30 * 24 * time.Hour }

type shortSource struct{ prefixSource }

func (shortSource) Retention() time.Duration { return 6 * time.Hour }

const day = 24 * time.Hour

func TestRetentionPerSource(t *testing.T) {
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	srcs := Sources{limitedSource{prefixSource{prefix: "/"}}, prefixSource{prefix: "custom/"}}

	if got := srcs.RetentionFor("/a"); got != 30*day {
		t.Errorf("limited source retention = %v", got)
	}
	if got := srcs.RetentionFor("custom/a"); got != 0 {
		t.Errorf("unlimited source retention = %v", got)
	}
	if _, ok := srcs.HistoryFrom("custom/a", now.Add(-900*day), now, now); ok {
		t.Error("an unlimited source has no cut-off")
	}
	if _, ok := srcs.HistoryFrom("nobody/a", now.Add(-90*day), now, now); ok {
		t.Error("no source, no cut-off")
	}
}

// What is open or firing is looked up 30 days back at most, whatever the source keeps.
func TestLookBack(t *testing.T) {
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	srcs := Sources{limitedSource{prefixSource{prefix: "/"}}, shortSource{prefixSource{prefix: "short/"}}, prefixSource{prefix: "custom/"}}
	for id, want := range map[string]time.Duration{"/a": 30 * day, "custom/a": 30 * day, "short/a": 6 * time.Hour} {
		if got := srcs.LookBackFor(id, now); !got.Equal(now.Add(-want)) {
			t.Errorf("%s look-back = %v, want %v back", id, got, want)
		}
	}
}

// The cut-off is marked when the range starts before it by more than 1% of the range and an hour: "Last 30 days"
// is not (it was resolved a moment before the read), 31 days is.
func TestHistoryFromTolerance(t *testing.T) {
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	srcs := Sources{limitedSource{prefixSource{prefix: "/"}}}
	for _, c := range []struct {
		name string
		from time.Time
		want bool
	}{
		{"exactly 30 days", now.Add(-30 * day), false},
		{"30 days resolved a second earlier", now.Add(-30*day - time.Second), false},
		{"30 days and 5 minutes", now.Add(-30*day - 5*time.Minute), false},
		{"31 days", now.Add(-31 * day), true},
		{"90 days", now.Add(-90 * day), true},
		{"7 days", now.Add(-7 * day), false},
	} {
		cut, ok := srcs.HistoryFrom("/a", c.from, now, now)
		if ok != c.want {
			t.Errorf("%s: marked = %v, want %v", c.name, ok, c.want)
		}
		if ok && !cut.Equal(now.Add(-30*day)) {
			t.Errorf("%s: cut = %v", c.name, cut)
		}
	}
	// Under an hour past the cut-off is not marked, however short the range
	if _, ok := (Sources{shortSource{prefixSource{prefix: "/"}}}).HistoryFrom("/a", now.Add(-6*time.Hour-30*time.Minute), now, now); ok {
		t.Error("30 minutes before the cut-off is not marked")
	}
	if _, ok := (Sources{shortSource{prefixSource{prefix: "/"}}}).HistoryFrom("/a", now.Add(-8*time.Hour), now, now); !ok {
		t.Error("2 hours before the cut-off of an 8 h range is marked")
	}
}
