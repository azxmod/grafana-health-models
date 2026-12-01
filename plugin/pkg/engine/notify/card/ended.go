package card

import "github.com/azxmod/grafana-health-models/pkg/engine/notify/endings"

// Why is the reason a card was closed although nobody resolved it and its commitment didn't recover (endings.Why): the
// card says it in its own words, never "recovered".
type Why = endings.Why

const (
	WhyOff     = endings.Off
	WhyPaused  = endings.Paused
	WhyRemoved = endings.Removed
	WhyGone    = endings.Gone
	WhyNoAlert = endings.NoAlert
	WhyAged    = endings.Aged
)

// StateReasonAnnotation is the annotation Grafana puts on an alert it resolves for a reason other than its
// condition: Paused, RuleDeleted, Updated, MissingSeries.
const StateReasonAnnotation = "grafana_state_reason"

// WhyOfPayload is the closing reason of a notification that resolved its group, from the lead alert's
// grafana_state_reason; ok is false for an ordinary resolve and for a group that still fires.
func WhyOfPayload(p Payload) (Why, bool) {
	lead, firing := p.Lead()
	if firing {
		return "", false
	}
	switch lead.Annotations[StateReasonAnnotation] {
	case "Paused":
		return WhyPaused, true
	case "RuleDeleted":
		return WhyRemoved, true
	}
	return "", false
}

// EndedLine is the thread's line for a card closed for a reason.
func EndedLine(title string, w Why) ThreadLine {
	return ThreadLine{Text: threadTitle(title) + w.Capitalized() + "; the card is closed", Icon: "Info", Color: "Accent"}
}

// BackLine is the thread's line for an alert that comes back on a card that was closed for a reason (nothing recovered in
// between): "Checkout  Alert back · Unhealthy (Sev1)", after the reason it was closed for.
func BackLine(p Payload, was Why) ThreadLine {
	lead, _ := p.Lead()
	state := lead.Labels["state"]
	line := StateLine(lead.Labels["commitment"], state, "")
	line.Text = threadTitle(lead.Labels["commitment"]) + "Alert back · " + WithSeverity(state, lead.Labels["severity"]) + " (after: " + was.Phrase() + ")"
	return line
}
