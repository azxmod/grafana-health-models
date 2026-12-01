package card

import (
	"strconv"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// cardState is what a card says, read from the notification: the lead alert, the state with its color and icon,
// the heading, Azure's description and the time.
type cardState struct {
	alert          Alert
	firing         bool
	isError        bool   // the errors rule (DatasourceError): Grafana can't read Azure
	state          string // Degraded, Unhealthy, Resolved, …
	style, icon    string // the state's container style (attention, warning, good) and catalog icon
	title, heading string // the commitment; the sentence led by it ("Checkout is unhealthy")
	text           string // Azure's description while firing, or the plain cause of the read error
	detail         string // the read error as Grafana gave it (ReadErrorDetail), for the Details
	// mute is the commitment's mute (nil: not muted); muteKey the card's key in the Mute link
	mute    *Muted
	muteKey string
	// incident is Notice.Incident
	incident time.Time
	// number is Notice.IncidentNumber
	number int64
	// flapped is Notice.Flapped
	flapped int
	// follow is set for a Following copy: it has no Acknowledge, Mute or Resolve
	follow    *Following
	ownerCard bool
	// notify are the tags the card mentions, mention their line (mentionParts) at the right end of its meta line
	notify  []Tag
	mention map[string]any
	// resolve is the Resolve link's token ("": none); closed is set once the card was closed with Resolve
	resolve string
	closed  *Closed
	// raw: the channel shows text as typed, without Markdown escapes (email)
	raw bool
	// esc, when set, is the channel's own escape of what people typed (Slack's mrkdwn), in place of Markdown's
	esc func(string) string
}

// incidentText is the incident's number as people say it: "#123".
func (s cardState) incidentText() string { return "#" + strconv.FormatInt(s.number, 10) }

// escape makes what people typed (names, logins, reasons) plain text in the channel's format: Markdown escapes for
// Teams, as typed for email (cardState.raw).
func (s cardState) escape(text string) string {
	if s.esc != nil {
		return s.esc(text)
	}
	if s.raw {
		return text
	}
	return healthmodels.EscapeMarkdown(text)
}

// The words of a team's part in a model: the open cards list and Diagnostics say them; a card says only CopyLabel.
const (
	ModeOwner     = "Owner"
	ModeAssigned  = "Acts on"
	ModeFollowing = "Follows"
)

// mode is what the channel does with the card: Following (a read-only copy), Owner (the model's owner gets it, not acting on the entity) or Assigned (a team assigned gets it). A card that is not about a
// model's entity (the errors rule, or no model_id) has no mode: "".
func (s cardState) mode() string {
	switch {
	case s.isError || s.alert.Labels["model_id"] == "":
		return ""
	case s.follow != nil:
		return ModeFollowing
	case s.ownerCard:
		return ModeOwner
	}
	return ModeAssigned
}

// CopyLabel is what a copy's header says; the cards of the responsible team (the owner, or a team that takes the
// entity over) say nothing.
const CopyLabel = "Following \u00b7 read-only"

// shownMode is the mode a card says: CopyLabel for a copy, else none (the responsible team's card has nothing to tell
// apart, and neither does a card without a mode).
func (s cardState) shownMode() string {
	if s.mode() == ModeFollowing {
		return CopyLabel
	}
	return ""
}

// modeIcon is the mode's catalog icon: the eye of a copy.
func (s cardState) modeIcon() string {
	switch s.mode() {
	case ModeOwner:
		return "Person"
	case ModeFollowing:
		return "Eye"
	}
	return "PersonAvailable"
}

// close makes the state a closed card's: resolved, headed "<commitment> closed by <login>", with the time it was
// closed, and without a Resolve link.
func (s *cardState) close(c Closed) {
	prefix := ""
	if s.alert.Labels["test"] == "true" {
		prefix = "TEST · "
	}
	s.closed, s.firing, s.resolve = &c, false, ""
	s.state, s.style, s.icon = "Closed", "good", "CheckmarkCircle"
	if c.Why != "" {
		s.style, s.icon = "accent", "Info"
		s.heading = prefix + s.title + ": " + c.Why.Phrase()
		s.text = c.Why.Explain()
		return
	}
	s.heading = prefix + s.title + " closed by " + c.By
	s.text = s.escape(c.Reason)
}

func newCardState(p Payload) cardState {
	c, firing := p.Lead()
	s := cardState{alert: c, firing: firing, isError: c.Labels["alertname"] == "DatasourceError"}

	// Style and icon from the Adaptive Cards icon catalog (themed SVG, read out by screen readers)
	s.state, s.style, s.icon = "Resolved", "good", "CheckmarkCircle"
	switch {
	case s.isError && firing:
		s.state, s.style, s.icon = "Can't read Azure", "attention", "ErrorCircle"
	case s.isError:
		s.state = "Reading Azure again"
	case firing:
		s.state, s.style, s.icon = c.Labels["state"], "warning", "Warning"
		if s.state == "Unhealthy" {
			s.style, s.icon = "attention", "ErrorCircle"
		}
	}
	s.title = c.Labels["commitment"]
	if s.title == "" {
		s.title = "AzX Health Models"
	}
	// The heading is a sentence, so the state doesn't read like part of the commitment's name
	s.heading = s.title + " recovered"
	switch {
	case s.isError && firing:
		s.heading = ReadErrorHeading + datasourceNote(c)
	case s.isError:
		s.heading = "Grafana reads Azure again" + datasourceNote(c)
	case firing:
		s.heading = s.title + " is " + strings.ToLower(s.state)
	}
	if c.Labels["test"] == "true" {
		s.heading = "TEST · " + s.heading // tools/card
	}
	// Azure's description says what's wrong, so only while it fires
	if firing {
		s.text = c.Labels["description"]
	}
	if s.isError && firing {
		// The cause in a sentence (not again the heading), the error itself behind Details
		raw := c.Annotations["Error"]
		if cause := ReadErrorCause(raw); cause != ReadErrorHeading {
			s.text = cause
		} else {
			s.text = ""
		}
		s.detail = ReadErrorDetail(raw)
	}
	return s
}

// datasourceNote names the datasource a read error is about, when there are several (the errors rule's annotation
// datasource is set only then): " (Tenant B)".
func datasourceNote(a Alert) string {
	if name := strings.TrimSpace(a.Annotations["datasource"]); name != "" {
		return " (" + name + ")"
	}
	return ""
}

// muted is whether the commitment is muted (a maintenance window is no mute: nothing to unmute).
func (s cardState) muted() bool { return s.mute != nil && !s.mute.Maintenance }

// holdText is the line saying the commitment is muted ("Muted until <time> by <login>: <reason>") or in maintenance
// ("Maintenance: <reason>, until <time>", "Maintenance (Storage account): <reason>, until <time>"), with the icon from the
// catalog; at renders a time in the channel's way. The login, the reason and the entities are what people typed: plain
// text, not Markdown. Empty without a mute.
func (s cardState) holdText(at func(time.Time) string) (text, icon string) {
	m := s.mute
	if m == nil {
		return "", ""
	}
	plain := s.escape
	if m.Maintenance {
		text = "Maintenance" + prefixed(" ", plain(m.Name))
		if m.Via != "" {
			text += " (" + plain(m.Via) + ")"
		}
		return text + prefixed(": ", plain(m.Reason)) + ", until " + at(m.Until), "CalendarClock"
	}
	text = "Muted until it recovers"
	if !m.Until.IsZero() {
		text = "Muted until " + at(m.Until)
	}
	return text + prefixed(" by ", plain(m.By)) + prefixed(": ", plain(m.Reason)), "AlertSnooze"
}

// noticeState is the notification's card state: newCardState with the cause (GraphImage.Cause) in place of the alert's
// description. The signal Azure and custom models add to an entity that nests a model
// (nestedhealthmodel-<id>) is an internal name, not a description: a card without a cause leaves it out.
func noticeState(n Notice) cardState {
	s := newCardState(n.Payload)
	if s.firing && !s.isError {
		switch {
		case n.Image.Cause != "":
			s.text = n.Image.Cause
		case strings.HasPrefix(strings.ToLower(s.text), "nestedhealthmodel-"):
			s.text = ""
		}
	}
	if !s.firing && !s.isError {
		s.text = n.Cause // what the card said while it fired
	}
	return s
}

// CauseOf is the text a firing notice's card shows (the cause, else Azure's description), "" for one that doesn't
// fire. The notifier keeps it in Timeline.Cause for the card's resolved version (Notice.Cause).
func CauseOf(n Notice) string {
	if s := noticeState(n); s.firing && !s.isError {
		return s.text
	}
	return ""
}
