package settings

import (
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

func TestTimelineRetention(t *testing.T) {
	day := 24 * time.Hour
	for _, c := range []struct {
		in      string
		records time.Duration
		want    time.Duration
		bad     bool
	}{
		{`{}`, 90 * day, 400 * day, false},
		{`{"timelineRetention":"2y"}`, 90 * day, 730 * day, false},
		{`{"timelineRetention":"0"}`, 90 * day, 0, false},
		{`{"timelineRetention":"90d"}`, 90 * day, 90 * day, false},
		{`{"timelineRetention":"30d"}`, 90 * day, 90 * day, true},
		{`{"timelineRetention":"400d"}`, 0, 0, true},
		{`{"timelineRetention":"soon"}`, 90 * day, records.DefaultTimelineRetention, true},
	} {
		got, err := TimelineRetention([]byte(c.in), c.records)
		if got != c.want || (err != nil) != c.bad {
			t.Errorf("%s with records %v: %v, %v; want %v, error %v", c.in, c.records, got, err, c.want, c.bad)
		}
	}
}

func TestParseHistoryRetention(t *testing.T) {
	for in, want := range map[string]time.Duration{
		`{}`: DefaultHistoryRetention, `{"historyRetention":""}`: DefaultHistoryRetention, `{"historyRetention":"-"}`: DefaultHistoryRetention,
		`{"historyRetention":"90d"}`: 90 * 24 * time.Hour, `{"historyRetention":"2w"}`: 14 * 24 * time.Hour, `{"historyRetention":"12M"}`: 360 * 24 * time.Hour,
		`{"historyRetention":"1y"}`: 365 * 24 * time.Hour, `{"historyRetention":"720h"}`: 720 * time.Hour, `{"historyRetention":"0"}`: 0,
	} {
		if got, err := HistoryRetention([]byte(in)); err != nil || got != want {
			t.Errorf("%s: %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{`{"historyRetention":"soon"}`, `{"historyRetention":"-5d"}`, `{"historyRetention":"d"}`} {
		if got, err := HistoryRetention([]byte(in)); err == nil || got != DefaultHistoryRetention {
			t.Errorf("%s: %v, %v; want the default and an error", in, got, err)
		}
	}
}
