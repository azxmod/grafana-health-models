package history

import (
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	azurehm "github.com/azxmod/grafana-health-models/pkg/engine/sources/azure"
)

func TestMarkRetention(t *testing.T) {
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	d := New(&core.Env{Sources: healthmodels.Sources{azurehm.Unavailable(nil)}})
	frames := func() data.Frames {
		return data.Frames{data.NewFrame("a"), data.NewFrame("b")}
	}

	out := frames()
	d.markRetention(out, "/subscriptions/x", now.Add(-90*24*time.Hour), now, now)
	custom, _ := out[1].Meta.Custom.(map[string]any)
	if custom["historyFrom"] != "2026-10-02T12:00:00Z" {
		t.Errorf("historyFrom = %v", custom["historyFrom"])
	}
	if n := out[0].Meta.Notices; len(n) != 1 || n[0].Text != "History goes back 30 days: nothing before 2 Oct" {
		t.Errorf("notices = %+v", n)
	}
	if len(out[1].Meta.Notices) != 0 {
		t.Error("only the first frame has the notice")
	}

	within := frames()
	d.markRetention(within, "/subscriptions/x", now.Add(-7*24*time.Hour), now, now)
	if within[0].Meta != nil {
		t.Error("a range within the retention adds nothing")
	}
}

func TestMarkRetentionLast30Days(t *testing.T) {
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	d := New(&core.Env{Sources: healthmodels.Sources{azurehm.Unavailable(nil)}})
	for name, from := range map[string]time.Time{
		"exactly 30 days": now.Add(-30 * 24 * time.Hour), "30 days resolved earlier": now.Add(-30*24*time.Hour - time.Minute)} {
		f := data.Frames{data.NewFrame("a")}
		d.markRetention(f, "/subscriptions/x", from, now, now)
		if f[0].Meta != nil {
			t.Errorf("%s: marked", name)
		}
	}
	f := data.Frames{data.NewFrame("a")}
	d.markRetention(f, "/subscriptions/x", now.Add(-31*24*time.Hour), now, now)
	if f[0].Meta == nil || len(f[0].Meta.Notices) != 1 {
		t.Error("31 days: not marked")
	}
}

func TestRetentionNotice(t *testing.T) {
	cut := time.Date(2026, 10, 2, 14, 5, 0, 0, time.UTC)
	if got, want := retentionNotice(30*24*time.Hour, cut), "History goes back 30 days: nothing before 2 Oct"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := retentionNotice(6*time.Hour, cut), "History: nothing before 2 Oct 14:05 UTC"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
