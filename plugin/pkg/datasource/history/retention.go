package history

import (
	"fmt"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"
)

// markRetention tells the viewer that the range starts before the model's source keeps history: meta.custom
// historyFrom (RFC 3339, the oldest time with data) on every frame, which the timeline panel draws as a "no history"
// band, and an info notice on the first. A source without a limit, or a range within it, adds nothing.
func (d *Views) markRetention(frames data.Frames, modelID string, from, to, now time.Time) {
	cut, ok := d.Sources.HistoryFrom(modelID, from, to, now)
	if !ok || len(frames) == 0 {
		return
	}
	for _, f := range frames {
		if f.Meta == nil {
			f.Meta = &data.FrameMeta{}
		}
		custom, _ := f.Meta.Custom.(map[string]any)
		if custom == nil {
			custom = map[string]any{}
		}
		custom["historyFrom"] = cut.UTC().Format(time.RFC3339)
		f.Meta.Custom = custom
	}
	frames[0].Meta.Notices = append(frames[0].Meta.Notices, data.Notice{Severity: data.NoticeSeverityInfo,
		Text: retentionNotice(d.Sources.RetentionFor(modelID), cut)})
}

// retentionNotice says how far back the history goes and where it starts: "History goes back 30 days: nothing before
// 2 Oct", below a day just "nothing before 2 Oct 14:05" (UTC).
func retentionNotice(retention time.Duration, cut time.Time) string {
	if retention < 24*time.Hour {
		return fmt.Sprintf("History: nothing before %s UTC", cut.UTC().Format("2 Jan 15:04"))
	}
	return fmt.Sprintf("History goes back %d days: nothing before %s", int(retention/(24*time.Hour)), cut.UTC().Format("2 Jan"))
}
