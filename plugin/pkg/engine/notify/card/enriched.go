package card

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
)

// Enriched is a card's content as an alert of Grafana's own (docs/contributing/design/chat-platforms.md, "What stays with
// Grafana"): the labels of the series the enriched alerts' rule reads, which Grafana's contact points then send.
type Enriched struct {
	// Labels hold the identity and the text: Grafana alerting takes a new label value for a new alert, so every
	// label is fixed for as long as the card's state is (the summary says the state, the image's link is
	// stable per card and state, GraphImage.Stable).
	Labels map[string]string
	Firing bool
}

// EnrichedLabel marks the enriched alerts; /notify ignores them, so they never loop into a card.
const EnrichedLabel = ids.EnrichedLabel

// EnrichedAlert is what the notice says as the enriched alert's labels, read from the same cardState as the card.
// No model ID in the identity labels (it is opaque outside the sources); the dashboard links carry it. The source
// is the datasource's own (label source on the firedAlerts frames).
func EnrichedAlert(n Notice) Enriched {
	s := noticeState(n)
	s.follow = n.Follow
	l := s.alert.Labels
	base := n.Payload.ExternalURL
	modelURL, entityURL := s.dashboardURLs(base)
	// A link can't be cut. With the model ID's slashes as they are (valid in a query) it is shorter; the entity's
	// page falls back to the model's overview when it still doesn't fit.
	hadEntity := entityURL != ""
	modelURL, entityURL = fitLink(modelURL), fitLink(entityURL)
	if hadEntity && entityURL == "" {
		entityURL = modelURL
	}
	labels := map[string]string{
		"alertname": "AzX Health Models enriched", EnrichedLabel: "true",
		"model": l["model"], "commitment": s.title, "owner": l["owner"],
		"state": l["state"], "severity": l["severity"], "source": l["source"],
		"summary": s.heading, "model_url": modelURL, "entity_url": entityURL, "image_url": n.Image.Stable,
	}
	if l["test"] == "true" {
		labels["test"] = "true"
	}
	if n.Team != "" {
		// The ID, not the name: a rename or a failed read of the name must not make a new alert (the rule's annotation
		// "team" has the name)
		labels["team_id"] = n.Team
	}
	if s.follow != nil {
		// A copy says so, so it is its own alert next to the team's card of the same commitment
		labels["copy"] = "true"
	}
	for k, v := range labels {
		if v == "" {
			delete(labels, k)
		}
	}
	// Free text is cut to what Grafana's state history can store as a tag (healthmodels.MaxLabelRunes)
	for _, k := range []string{"model", "commitment", "summary", "acting"} {
		if v, ok := labels[k]; ok {
			labels[k] = healthmodels.ClampLabel(v)
		}
	}
	// A link that still doesn't fit is left out rather than stored in part
	for _, k := range []string{"model_url", "entity_url", "image_url"} {
		if utf8.RuneCountInString(labels[k]) > healthmodels.MaxLabelRunes {
			delete(labels, k)
		}
	}
	return Enriched{Labels: labels, Firing: s.firing}
}

// fitLink is the link as it is when it fits an alert label (healthmodels.MaxLabelRunes), else with the encoded
// slashes of the model ID as they are, else "".
func fitLink(link string) string {
	if utf8.RuneCountInString(link) <= healthmodels.MaxLabelRunes {
		return link
	}
	if link = strings.ReplaceAll(link, "%2F", "/"); utf8.RuneCountInString(link) <= healthmodels.MaxLabelRunes {
		return link
	}
	return ""
}

// StableImageName is the name and expiry of the graph image's copy that the enriched alert links: the same
// string for a card in one state however often it is drawn again, because a changed label is a new alert. It is
// made from the group key, the state and when the alert started; the link works for imageLinkDays after that.
func StableImageName(p Payload) (name string, started time.Time) {
	a, _ := p.Lead()
	started = a.StartsAt
	if t, err := time.Parse(time.RFC3339, a.Labels["fired"]); err == nil {
		started = t
	}
	return "enriched/" + MuteKey(GroupKey(p)) + "-" + a.Labels["state"] + "-" + started.UTC().Format("20060102T150405Z") + ".png", started
}
