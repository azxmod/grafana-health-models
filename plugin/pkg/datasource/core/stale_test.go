package core

import (
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// A frame made from an older read of alerts, or from a list cut to the newest alerts, says so and carries the age.
func TestNoteReadsSaysTheAgeAndTheCut(t *testing.T) {
	f := data.NewFrame("graph")
	f.Meta = &data.FrameMeta{Custom: map[string]any{"modelId": "m"}}
	NoteReads(f, []healthmodels.StaleRead{{Age: 3 * time.Minute, Throttled: true}, {Cut: 50000}})
	if len(f.Meta.Notices) != 2 || f.Meta.Notices[0].Text != "Azure throttled the alert read; showing the list from 3 min ago" ||
		f.Meta.Notices[0].Severity != data.NoticeSeverityInfo || f.Meta.Notices[1].Severity != data.NoticeSeverityWarning || f.Meta.Notices[1].Text != "Azure has more alerts than one read follows; showing the newest 50000 alerts" {
		t.Errorf("notices %+v", f.Meta.Notices)
	}
	if c := f.Meta.Custom.(map[string]any); c["alertsAgeSeconds"] != int64(180) || c["modelId"] != "m" {
		t.Errorf("custom %v", c)
	}
	g := data.NewFrame("x")
	NoteReads(g, nil)
	if g.Meta != nil {
		t.Errorf("a frame of current alerts got meta %+v", g.Meta)
	}
}
