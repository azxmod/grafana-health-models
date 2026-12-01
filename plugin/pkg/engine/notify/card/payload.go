package card

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
)

// Payload is the part of Grafana's webhook notification the card uses: one notification per group
// (the alert rule groups by model and entity, so one commitment).
type Payload struct {
	Status      string  `json:"status"`
	ExternalURL string  `json:"externalURL"`
	Alerts      []Alert `json:"alerts"`
}

// Alert is one alert of a notification: its status, labels (the firedAlerts frame's), annotations and times.
type Alert struct {
	Status      string            `json:"status"` // firing, resolved
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
	StartsAt    time.Time         `json:"startsAt"`
	EndsAt      time.Time         `json:"endsAt"`
}

// LabelTestCard marks the card of a team's test (the team settings' Send test card): an alert-looking card that was
// never raised, so it has no Timeline, Mute, Acknowledge or Resolve (the other test cards, tools/card's, are real
// cards of a test group and keep them).
const LabelTestCard = "team_test"

// Lead is the alert the card is about: the firing one at the worst state (Unhealthy before Degraded), else the
// first one (a resolved group). firing reports whether any alert in the group still fires.
func (p Payload) Lead() (a Alert, firing bool) {
	for _, x := range p.Alerts {
		if x.Status != "firing" {
			continue
		}
		if !firing || (x.Labels["state"] == "Unhealthy" && a.Labels["state"] != "Unhealthy") {
			a, firing = x, true
		}
	}
	if !firing && len(p.Alerts) > 0 {
		a = p.Alerts[0]
	}
	return a, firing
}

// GroupKey is the notification group, as the rule groups them: the model and entity (one commitment), or the
// read error of a datasource (the provisioned datasource's is plain "DatasourceError", another's carries its UID).
func GroupKey(p Payload) string {
	a, _ := p.Lead()
	prefix := ""
	if a.Labels["test"] == "true" {
		prefix = "test|" // tools/card: never touches a real alert's card
	} else if run := a.Labels["demo"]; run != "" {
		prefix = "demo|" + run + "|" // tools/card demo: new cards each run, titled like real ones
	}
	if a.Labels["alertname"] == "DatasourceError" {
		return prefix + ReadErrorGroup(a.Labels["datasource_uid"])
	}
	return prefix + a.Labels["model_id"] + "|" + a.Labels["entity"]
}

// ReadErrorGroup is the group of a datasource's "can't read" card, from the datasource_uid label Grafana puts on
// DatasourceError alerts.
func ReadErrorGroup(datasourceUID string) string {
	if datasourceUID == "" || datasourceUID == ids.DatasourceUID {
		return "DatasourceError"
	}
	return "DatasourceError" + readErrorSep + datasourceUID
}

const readErrorSep = "|"

// DatasourceOfGroup is the datasource UID of a read error's group ("" for the provisioned datasource's, and for any
// other group).
func DatasourceOfGroup(base string) string {
	uid, ok := strings.CutPrefix(base, "DatasourceError"+readErrorSep)
	if !ok {
		return ""
	}
	return uid
}

// IsTestGroup says whether a group (GroupKey's, or a TeamGroup's) is a test or demo card's (tools/card), not a real alert's.
func IsTestGroup(group string) bool {
	_, base := SplitTeamGroup(group)
	return strings.HasPrefix(base, "test|") || strings.HasPrefix(base, "demo|")
}

// ModelOfGroup is the model ID in a group: GroupKey's, or a TeamGroup's (the team part and the test and demo
// prefixes are left out).
func ModelOfGroup(group string) string {
	_, base := SplitTeamGroup(group)
	if rest, ok := strings.CutPrefix(base, "test|"); ok {
		base = rest
	} else if rest, ok := strings.CutPrefix(base, "demo|"); ok {
		_, base, _ = strings.Cut(rest, "|")
	}
	id, _, _ := strings.Cut(base, "|")
	return id
}

// teamPrefix starts a team's group (TeamGroup).
const teamPrefix = "team:"

// TeamGroup is the notification group as one team's cards keep it: the team's Grafana ID before the group, so each
// team's card, mute and held notification are apart. Team "" (the enriched alerts' channel) is the group itself.
func TeamGroup(team, group string) string {
	if team == "" {
		return group
	}
	return teamPrefix + team + "|" + group
}

// SplitTeamGroup is TeamGroup's team and group.
func SplitTeamGroup(g string) (team, group string) {
	if rest, ok := strings.CutPrefix(g, teamPrefix); ok {
		if team, group, ok := strings.Cut(rest, "|"); ok {
			return team, group
		}
	}
	return "", g
}

// followPrefix starts the "team" of a Following copy (FollowTeam): the copy's group is TeamGroup(FollowTeam(id), group),
// so its record, mute and held notification are its own, apart from the team's cards of the group.
const followPrefix = "follow:"

// FollowTeam is the team part of the group of the Following copies the Grafana team gets.
func FollowTeam(team string) string { return followPrefix + team }

// FollowOf is the Grafana team behind a group's team part when it is a Following copy's.
func FollowOf(team string) (id string, ok bool) { return strings.CutPrefix(team, followPrefix) }

// MuteKey is the card's key in the Mute link (mute?card=<key>) of a team's group (TeamGroup): opaque, the same in every channel,
// without the model's ID (a link with encoded slashes and "&" is dropped by Teams).
func MuteKey(group string) string {
	h := sha256.Sum256([]byte(group))
	return hex.EncodeToString(h[:16])
}

// GraphImage is the rendered health graph, in Grafana's dark and light themes (either may be empty).
type GraphImage struct {
	Dark, Light string
	// Stable is the light image's copy under a name made from the card's group, state and start (StableImageName),
	// so its link doesn't change when the card is drawn again; the enriched alert shows it ("" without enriched
	// alerts)
	Stable string
	// Cause is the card's text line: the deepest failing entity the card's entity depends on, or its failing signal
	// (graph.Failing), "" when nothing fails. It replaces the alert's description.
	Cause string
	// Problem is why neither could be made ("rendering failed (timeout)"); the card shows it in a status line
	Problem string
	// LinkProblem is why the image has no storage link although it was drawn (NoStorage, or the upload failed): what a card
	// that shows links says under it (imageProblem)
	LinkProblem string
	// Key is what the graphs were drawn from (notify's graphKey): a later notification of the same graph reuses the images
	Key string
	// PNG is the image itself (the light one, else the dark), kept in memory while a notification is delivered, for
	// the channels that attach it (email); never stored. "": none, as for an image reused from storage; a string so a GraphImage stays comparable
	PNG string `json:"-"`
	// DarkPNG and LightPNG are the images as drawn, for a Teams card that embeds them (Notice.EmbedImages); kept in the
	// card's record, since a card is redrawn from it
	DarkPNG, LightPNG string `json:"-"`
	// MomentPNG is the image the timeline keeps for this drawing (the first theme's, else the other); MomentID the id of
	// an image already stored that the timeline shows when none was drawn now (a reused drawing)
	MomentPNG, MomentID string `json:"-"`
}

// Muted is a commitment's mute as its card shows it: until when (zero: until it recovers), by whom and why.
type Muted struct {
	Until  time.Time `json:"until,omitzero"`
	By     string    `json:"by"`
	Reason string    `json:"reason,omitempty"`
	// Name, for a maintenance window: what it is called
	Name string `json:"name,omitempty"`
	// Maintenance: not a mute but a maintenance window covering the commitment (until its end); the card says "In
	// maintenance" and has no Unmute
	Maintenance bool `json:"maintenance,omitempty"`
	// Via, for a maintenance window: the entities below the commitment that fail and are in windows, when the
	// commitment itself isn't ("Storage account"); empty when a window covers the commitment
	Via string `json:"via,omitempty"`
}
