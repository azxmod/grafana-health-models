package core

import (
	"fmt"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// AddNotice adds a warning to the frame's notices.
func AddNotice(f *data.Frame, text string) {
	if f.Meta == nil {
		f.Meta = &data.FrameMeta{}
	}
	f.Meta.Notices = append(f.Meta.Notices, data.Notice{Severity: data.NoticeSeverityWarning, Text: text})
}

// AddNoticeOf adds a notice of the severity to the frame's notices.
func AddNoticeOf(f *data.Frame, severity data.NoticeSeverity, text string) {
	if f.Meta == nil {
		f.Meta = &data.FrameMeta{}
	}
	f.Meta.Notices = append(f.Meta.Notices, data.Notice{Severity: severity, Text: text})
}

// ageOf is the age of the oldest list the reads answered with, and whether one was throttled and how far one was cut.
func ageOf(reads []healthmodels.StaleRead) (age time.Duration, throttled bool, cut int) {
	for _, r := range reads {
		age, throttled, cut = max(age, r.Age), throttled || r.Throttled, max(cut, r.Cut)
	}
	return
}

// NoteAge puts in the frames' meta.custom.alertsAgeSeconds how old the list of alerts they were made from is (the reads
// answered with the last good one, healthmodels.WithStaleNotes), for the panels that show how old what they show is. It
// adds no notice: Grafana shows a notice as a warning on every panel that uses the frame.
func NoteAge(frames []*data.Frame, reads []healthmodels.StaleRead) {
	age, _, _ := ageOf(reads)
	if age <= 0 {
		return
	}
	for _, f := range frames {
		if f.Meta == nil {
			f.Meta = &data.FrameMeta{}
		}
		switch c := f.Meta.Custom.(type) {
		case nil:
			f.Meta.Custom = map[string]any{"alertsAgeSeconds": int64(age.Seconds())}
		case map[string]any:
			c["alertsAgeSeconds"] = int64(age.Seconds())
		}
	}
}

// NoteReads is NoteAge for the alerts table itself, which also says it in its notices: an info for a list that is an older
// read (how old and why), a warning for one cut to the newest alerts.
func NoteReads(f *data.Frame, reads []healthmodels.StaleRead) {
	if f == nil || len(reads) == 0 {
		return
	}
	NoteAge([]*data.Frame{f}, reads)
	age, throttled, cut := ageOf(reads)
	if age > 0 {
		why := "Azure's alerts could not be read"
		if throttled {
			why = "Azure throttled the alert read"
		}
		AddNoticeOf(f, data.NoticeSeverityInfo, fmt.Sprintf("%s; showing the list from %s ago", why, AgeText(age)))
	}
	if cut > 0 {
		AddNotice(f, fmt.Sprintf("Azure has more alerts than one read follows; showing the newest %d alerts", cut))
	}
}

// AgeText is an age in words: "under a minute", "3 min".
func AgeText(d time.Duration) string {
	if d < time.Minute {
		return "under a minute"
	}
	return fmt.Sprintf("%d min", int(d.Minutes()))
}
