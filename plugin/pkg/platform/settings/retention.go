package settings

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// DefaultHistoryRetention is how long the health history is kept when the app's historyRetention setting says nothing.
const DefaultHistoryRetention = 400 * 24 * time.Hour

// HistoryRetention reads jsonData.historyRetention, Grafana's duration form: a number with the unit d (days), w
// (weeks), M (months of 30 days) or y (years of 365 days), or a Go duration such as 720h. Empty is the default; 0 keeps
// the history forever. The error says what is wrong with the setting, which is then the default.
func HistoryRetention(jsonData []byte) (time.Duration, error) {
	return parseRetention(jsonData, "historyRetention", DefaultHistoryRetention)
}

// RecordsRetention reads jsonData.recordsRetention, in the form of historyRetention; 0 keeps the records forever.
func RecordsRetention(jsonData []byte) (time.Duration, error) {
	return parseRetention(jsonData, "recordsRetention", records.DefaultRecordsRetention)
}

// TimelineRetention reads jsonData.timelineRetention, in the form of historyRetention; 0 keeps the alert timeline
// forever. The timeline is evidence for the records, so it is kept at least as long as them: a shorter setting (or a
// finite one while the records are kept forever) is refused with an error and the longer of the two is used.
func TimelineRetention(jsonData []byte, recordsRetention time.Duration) (time.Duration, error) {
	d, err := parseRetention(jsonData, "timelineRetention", records.DefaultTimelineRetention)
	if err != nil {
		return d, err
	}
	switch {
	case d == 0 || (recordsRetention != 0 && d >= recordsRetention):
		return d, nil
	case recordsRetention == 0:
		return 0, fmt.Errorf("the timelineRetention %s is shorter than the records' retention, which is forever", d)
	}
	return recordsRetention, fmt.Errorf("the timelineRetention %s is shorter than the recordsRetention %s", d, recordsRetention)
}

// parseRetention is HistoryRetention for the setting named key, with def as its default.
func parseRetention(jsonData []byte, key string, def time.Duration) (time.Duration, error) {
	var s map[string]any
	_ = json.Unmarshal(jsonData, &s)
	str, _ := s[key].(string)
	v := Unset(str)
	if v == "" {
		return def, nil
	}
	if v == "0" {
		return 0, nil
	}
	if n := len(v); n > 1 {
		unit := map[byte]time.Duration{'d': 24 * time.Hour, 'w': 7 * 24 * time.Hour, 'M': 30 * 24 * time.Hour, 'y': 365 * 24 * time.Hour}[v[n-1]]
		if unit > 0 {
			if k, err := strconv.Atoi(v[:n-1]); err == nil && k > 0 {
				return time.Duration(k) * unit, nil
			}
			return def, fmt.Errorf("the %s %q is not a duration such as 400d, 2w, 12M or 8760h", key, v)
		}
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return def, fmt.Errorf("the %s %q is not a duration such as 400d, 2w, 12M or 8760h", key, v)
	}
	return d, nil
}

// LogHistoryRetention says how long the history is kept, once, at the app's start.
func LogHistoryRetention(d time.Duration, err error) {
	if err != nil {
		log.DefaultLogger.Warn("The history retention setting is ignored", "error", err)
	}
	log.DefaultLogger.Info("The health history is kept", "for", strings.TrimSpace(d.String()))
}

// LogRecordsRetention says how long the records that are over are kept, once, at the app's start.
func LogRecordsRetention(d time.Duration, err error) {
	if err != nil {
		log.DefaultLogger.Warn("The records retention setting is ignored", "error", err)
	}
	log.DefaultLogger.Info("Records that are over are kept", "for", strings.TrimSpace(d.String()))
}

// LogTimelineRetention says how long the alert timeline is kept, once, at the app's start.
func LogTimelineRetention(d time.Duration, err error) {
	if err != nil {
		log.DefaultLogger.Warn("The timeline retention setting is ignored", "error", err)
	}
	log.DefaultLogger.Info("The alert timeline is kept", "for", strings.TrimSpace(d.String()))
}
