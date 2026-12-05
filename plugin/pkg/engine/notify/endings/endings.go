// Package endings holds the pure decisions about a card that ends without its commitment recovering: why it ended
// (Why, in the card's and the timeline's words), whether a later alert continues it (Continues), and when the watcher may
// call its alert gone (Look, Grace). It imports nothing of the plugin, so each rule is tested on its own; the notifier
// does the reading and writing (notify/ending.go).
package endings

import (
	"strings"
	"time"
)

// Why is the reason a card was closed although nobody resolved it and its commitment didn't recover: its alert
// stopped for another reason. The card says it in its own words, never "recovered", because the commitment may still
// be Degraded or Unhealthy.
type Why string

const (
	// Off: the model's Notifications (or the app's) were turned off, so its alerts stopped
	Off Why = "off"
	// Paused: Grafana's alert rule was paused (Grafana sends the alerts as resolved with the reason Paused)
	Paused Why = "paused"
	// Removed: Grafana's alert rule was deleted (the reason RuleDeleted)
	Removed Why = "removed"
	// Gone: Grafana's Alertmanager has no such alert any more and no resolve came (the watcher found out)
	Gone Why = "gone"
	// NoAlert: the entity no longer has an alert for the state it is in (its alerts were removed, or it moved to a
	// state it has none for, such as Unhealthy to Degraded with an alert for Unhealthy only) while it still fails: the
	// alert stopped, the entity didn't recover
	NoAlert Why = "noalert"
	// Aged: a test card (tools/card) that was never resolved, closed after its age limit
	Aged Why = "aged"
)

// Phrase is the reason in a sentence's words ("alert rule paused"), also the timeline's.
func (w Why) Phrase() string {
	switch w {
	case Off:
		return "notifications turned off"
	case Paused:
		return "alert rule paused"
	case Removed:
		return "alert rule removed"
	case Gone:
		return "alert no longer active"
	case NoAlert:
		return "no alert for its state"
	case Aged:
		return "test card expired"
	}
	return string(w)
}

// Explain is what the closed card says under its heading.
func (w Why) Explain() string {
	switch w {
	case Off:
		return "Notifications for this model were turned off, so its alerts stopped. The commitment may still be failing."
	case Paused:
		return "Grafana paused the alert rule. The commitment may still be failing."
	case Removed:
		return "Grafana removed the alert rule. The commitment may still be failing."
	case Gone:
		return "Grafana no longer has this alert and sent no resolve. The commitment may still be failing."
	case NoAlert:
		return "The entity has no alert for the state it is in (its alert was removed, or it moved to a state it has none for), so its alert stopped. It may still be failing."
	case Aged:
		return "A test card nobody resolved."
	}
	return ""
}

// Capitalized is the phrase as a title ("Alert rule paused").
func (w Why) Capitalized() string {
	p := w.Phrase()
	if p == "" {
		return p
	}
	return strings.ToUpper(p[:1]) + p[1:]
}

// ContinueUnknown is how long after a card was closed for a reason a later alert still continues it when the entity's
// history can't be read to tell whether it recovered in between.
const ContinueUnknown = 24 * time.Hour

// Continues says whether an alert that comes after a card was closed for the reason, at closedAt, is the same incident:
// nothing recovered in between. recovered is what the entity's history says (nil: it couldn't be read, so the card
// continues only within ContinueUnknown). An aged test card and a card closed by a person never continue.
func Continues(why Why, closedAt, now time.Time, recovered *bool) bool {
	if why == "" || why == Aged {
		return false
	}
	if recovered != nil {
		return !*recovered
	}
	return now.Sub(closedAt) < ContinueUnknown
}

// MinGrace is the shortest time a card's alert may be missing before the watcher closes the card.
const MinGrace = 5 * time.Minute

// Grace is how long an alert must be missing: MinGrace, or two check intervals when the rules run slowly (after a
// restart an alert needs one evaluation to be back).
func Grace(checkEvery time.Duration) time.Duration {
	return max(MinGrace, 2*checkEvery)
}

// MinMisses is how many watcher looks in a row must find the alert missing.
const MinMisses = 2

// Look is what the watcher has seen of a card's missing alert: when it was first missed and in how many looks in a row.
// The zero Look is "it is there".
type Look struct {
	First  time.Time
	Misses int
}

// Next is the Look after one more look at Grafana's Alertmanager, and whether the card is to be closed now: the alert has
// been missed in MinMisses looks in a row over at least grace. An alert that is there starts over.
func (l Look) Next(present bool, now time.Time, grace time.Duration) (next Look, closeNow bool) {
	if present {
		return Look{}, false
	}
	if l.First.IsZero() {
		l.First = now
	}
	l.Misses++
	return l, l.Misses >= MinMisses && now.Sub(l.First) >= grace
}
