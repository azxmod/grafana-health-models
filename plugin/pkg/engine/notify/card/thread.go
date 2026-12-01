package card

import (
	"cmp"
	"fmt"
	"strings"
	"time"
)

// Severity orders states: Unhealthy, Degraded, Unknown, Healthy.
func Severity(state string) int {
	return map[string]int{"Unhealthy": 3, "Degraded": 2, "Unknown": 1}[state]
}

// stateLook is a state's icon and color, as on the card's header.
func stateLook(state string) (icon, color string) {
	switch state {
	case "Unhealthy":
		return "ErrorCircle", "Attention"
	case "Degraded":
		return "Warning", "Warning"
	case "Healthy":
		return "CheckmarkCircle", "Good"
	}
	return "QuestionCircle", "Default"
}

// Phase is what a card shows, as far as its thread cares: the lead alert's state and Azure's alert state while it
// fires ("Unhealthy|new"), "error|" for the read error, "resolved" once resolved.
func Phase(p Payload) string {
	c, firing := p.Lead()
	if !firing {
		return "resolved"
	}
	state := c.Labels["state"]
	if c.Labels["alertname"] == "DatasourceError" {
		state = "error"
	}
	return state + "|" + strings.ToLower(c.Labels["azure_state"])
}

// PhaseLine is the line posted in an open card's thread when its phase changed from prev, and when it changed: the
// card's entity and its new state ("Chat  Degraded"), on recovery with how long the card was open ("Chat  Healthy ·
// 26 min", counted from since, the card's opening; zero: from Azure's start). Text only: the card shows the graphs as
// they are now, the thread is the log. ok is false when nothing changed, or prev is unknown. The channel renders it
// (Teams: AdaptiveThread).
func PhaseLine(p Payload, prev, prevSeverity string, since time.Time, now time.Time) (line ThreadLine, at time.Time, ok bool) {
	cur := Phase(p)
	if prev == "" || prev == cur {
		return ThreadLine{}, now, false
	}
	c, firing := p.Lead()
	isError := c.Labels["alertname"] == "DatasourceError"
	title := cmp.Or(c.Labels["commitment"], "AzX Health Models")
	prevState, prevAzure, _ := strings.Cut(prev, "|")
	state, azureState, _ := strings.Cut(cur, "|")
	at = now
	switch {
	case !firing && isError:
		// The rule holds the alert for a while after the last failed read (keepFiringFor), so this is the end of the
		// outage, not of one good check: the line says how long it lasted, counted as the healthy line is
		if !c.EndsAt.IsZero() {
			at = c.EndsAt
		}
		if since.IsZero() {
			since = c.StartsAt
		}
		text := "Grafana reads Azure again"
		if d := at.Sub(since); !since.IsZero() && d > 0 {
			text += " after " + duration(d)
		}
		line = ThreadLine{Text: text, Icon: "CheckmarkCircle", Color: "Good"}
	case !firing:
		if !c.EndsAt.IsZero() {
			at = c.EndsAt
		}
		if since.IsZero() {
			since = c.StartsAt
			if t, err := time.Parse(time.RFC3339, c.Labels["fired"]); err == nil {
				since = t
			}
		}
		rest := ""
		if d := at.Sub(since); !since.IsZero() && d > 0 {
			rest = duration(d)
		}
		line = StateLine(title, "Healthy", rest)
	case isError:
		// (on a card that resolved, notify says "again" when the cause is the same: AgainLine)
		line = ThreadLine{Text: ReadErrorCause(c.Annotations["Error"]), Icon: "ErrorCircle", Color: "Attention"}
	case state != prevState:
		line = StateLine(title, state, "")
		line.Text = title + "  " + StateChange(prevState, prevSeverity, state, c.Labels["severity"])
	case azureState != prevAzure && c.Labels["source"] != "grafana":
		// (an alert raised from health states has no Azure state: switching the alerts source is no change to report)
		line = ThreadLine{Text: title + "  Acknowledged", Icon: "Checkmark", Color: "Default"}
		if azureState != "acknowledged" {
			line.Text = title + "  Azure alert " + cmp.Or(c.Labels["azure_state"], "unknown")
		}
		line.Quiet = true
	default:
		return ThreadLine{}, now, false
	}
	line.Own = true
	return line, at, true
}

// StateChange is a state change as a line says it: "Degraded (Sev2) → Unhealthy (Sev1)". A severity shows beside its
// state when it is known (an alert from before the severity was kept has none); a severity that stayed the same shows once,
// on the new state ("Degraded → Unhealthy (Sev1)").
func StateChange(from, fromSeverity, to, toSeverity string) string {
	if from == "" {
		return WithSeverity(to, toSeverity)
	}
	if fromSeverity == toSeverity {
		fromSeverity = ""
	}
	return WithSeverity(from, fromSeverity) + " → " + WithSeverity(to, toSeverity)
}

// WithSeverity is "Unhealthy (Sev1)", or the state alone without a severity.
func WithSeverity(state, severity string) string {
	if severity == "" {
		return state
	}
	return state + " (" + severity + ")"
}

// ThreadLine is one change in a thread reply.
type ThreadLine struct {
	Text, Icon, Color string
	// Quiet is a line about what a person did (acknowledged), which never mentions anyone
	Quiet bool `json:",omitempty"`
	// Entity is the entity a state line is about, Rest what follows its state ("11 min": the time a card was open), and
	// Own marks the card's own entity's line (PhaseLine), which an email shows as its title, the others as its cause
	Entity, Rest string `json:",omitempty"`
	Own          bool   `json:",omitempty"`
}

// ThreadSummary is the plain text of a reply's lines in one line ("Payment gateway Unhealthy · Checkout Unhealthy"):
// what a chat shows in its notifications and previews instead of the card.
func ThreadSummary(lines []ThreadLine) string {
	texts := make([]string, 0, len(lines))
	for _, l := range lines {
		if t := strings.Join(strings.Fields(l.Text), " "); t != "" {
			texts = append(texts, t)
		}
	}
	return strings.Join(texts, " · ")
}

// duration is a short "45 min", "2 h 5 min", "3 d 4 h".
func duration(d time.Duration) string {
	m := int(d.Round(time.Minute) / time.Minute)
	switch {
	case m < 1:
		return "less than a minute"
	case m < 60:
		return fmt.Sprintf("%d min", m)
	case m < 24*60:
		if m%60 == 0 {
			return fmt.Sprintf("%d h", m/60)
		}
		return fmt.Sprintf("%d h %d min", m/60, m%60)
	}
	return fmt.Sprintf("%d d %d h", m/(24*60), m%(24*60)/60)
}
