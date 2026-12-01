package settings

import "time"

// Retentions are how long the app keeps what it records, as the settings say (0: forever).
type Retentions struct {
	// History is the health history, Records the closed cards, ended mutes and old deliveries, Timeline the alert events
	History, Records, Timeline time.Duration
}

// ReadRetentions reads the three retentions from jsonData and logs each as it is read (a refused one is logged and
// takes its default).
func ReadRetentions(jsonData []byte) Retentions {
	history, err := HistoryRetention(jsonData)
	LogHistoryRetention(history, err)
	records, err := RecordsRetention(jsonData)
	LogRecordsRetention(records, err)
	timeline, err := TimelineRetention(jsonData, records)
	LogTimelineRetention(timeline, err)
	return Retentions{History: history, Records: records, Timeline: timeline}
}
