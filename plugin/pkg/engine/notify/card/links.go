package card

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// link is one of the card's links: its title, where it goes and its icon (the Adaptive Cards icon catalog), with
// the links behind it (a split button's dropdown: Grafana's page on the click, Azure's in the menu).
type link struct {
	title, url, icon string
	menu             []link
}

// fromGrafana says whether the plugin raised the alert from health states (label source grafana) rather than Azure
// Monitor: it has no Azure alert, so no Acknowledge and no Azure state.
func (s cardState) fromGrafana() bool { return s.alert.Labels["source"] == "grafana" }

// links are the card's links; base is Grafana's URL.
func (s cardState) links(base string) []link {
	labels := s.alert.Labels
	var links []link
	if modelURL := s.modelPageURL(base); modelURL != "" {
		l := link{title: "Health model", url: modelURL, icon: "HeartPulse"}
		if u := labels["azure_model_url"]; u != "" {
			l.menu = []link{{title: "Health model in Azure", url: u, icon: "Open"}}
		}
		links = append(links, l)
	}
	if labels[LabelTestCard] == "true" {
		return links // a team's test card: nothing that acts on an alert, and no Timeline of one that was never raised
	}
	// Timeline: the Alerts page's drawer for this card, scrolled to what happened to the alert. It is a button of its own on
	// every card, open or closed (the drawer reads the card's record, or the events after it is closed): one opaque key,
	// no encoded slashes, so Teams keeps the link with its one "&"
	if s.muteKey != "" && !s.isError {
		u := base + "/a/" + ids.AppID + "/alerts?handle=" + s.muteKey + "&section=timeline"
		if !s.incident.IsZero() {
			u += "&fired=" + strconv.FormatInt(s.incident.UnixMilli(), 10) // this card's incident, not the newest one of its group
		}
		links = append(links, link{title: "Timeline", url: u, icon: "History"})
	}
	if s.follow != nil {
		return append(links, s.alertLinks(base)...)
	}
	// Mute (Unmute while muted) opens the app's Mute page for this card (src/pages/Mute, the mute resource in
	// pkg/engine/notify): one opaque key, so neither encoded slashes nor "&" (Teams drops links with both)
	mute := link{title: "Mute", url: base + "/a/" + ids.AppID + "/mute?card=" + s.muteKey, icon: "AlertSnooze"}
	if s.muted() {
		mute.title, mute.icon = "Unmute", "Alert"
	}
	if s.firing && !s.isError {
		// Acknowledging happens in Azure (the card shows it once Azure has it)
		inAzure := labels["azure_alert_url"]
		switch {
		case !strings.EqualFold(labels["azure_state"], "Acknowledged") && labels["azure_alert_id"] != "":
			// Acknowledge through Grafana (the app's Acknowledge page on the datasource's acknowledge
			// resource: Editors and Admins, the datasource's identity); the alert in Azure and Mute in the
			// dropdown. Encoded slashes, no "&": Teams keeps the link
			l := link{title: "Acknowledge", url: base + "/a/" + ids.AppID + "/acknowledge?alert=" +
				url.QueryEscape(labels["azure_alert_id"]), icon: "Checkmark", menu: []link{mute}}
			if inAzure != "" {
				l.menu = []link{{title: "Alert in Azure", url: inAzure, icon: "Open"}, mute}
			}
			links = append(links, l)
		case inAzure != "":
			links = append(links, link{title: "Alert in Azure", url: inAzure, icon: "Open", menu: []link{mute}})
		case s.fromGrafana():
			// Raised by the plugin from health states (a custom model, or an Azure model set to Grafana alerts):
			// nothing to acknowledge in Azure; the rule that raised it, with Mute behind it
			links = append(links, link{title: "Alert in Grafana", url: s.alertRuleURL(base),
				icon: "Alert", menu: []link{mute}})
		default:
			links = append(links, mute)
		}
	} else if s.muted() && !s.isError {
		// Resolved while a timed mute still holds: the next incident won't post, so Unmute stays available
		links = append(links, mute)
	}
	if s.isError {
		links = append(links, link{title: "Alert in Grafana", url: base + "/alerting/grafana/" + ids.ErrorsRuleUIDOf(s.alert.Labels["datasource_uid"]) + "/view", icon: "Alert"})
	}
	// Resolve closes a card left open (the app's Resolve page): in the dropdown of the last button, which is then a split
	// button; one opaque token, so neither encoded slashes nor "&"
	if s.resolve != "" {
		r := link{title: "Resolve", url: base + "/a/" + ids.AppID + "/resolve?c=" + s.resolve, icon: "CheckmarkCircle"}
		if n := len(links); n > 0 {
			links[n-1].menu = append(links[n-1].menu, r)
		} else {
			links = append(links, r)
		}
	}
	return links
}

// alertRuleURL is the rule that raised the alert (the alerts rule of its source puts its UID on its alerts: ids.RuleLabel);
// the list of alert rules for an alert without one (a test card).
func (s cardState) alertRuleURL(base string) string {
	if uid := s.alert.Labels[ids.RuleLabel]; uid != "" {
		return base + "/alerting/grafana/" + uid + "/view"
	}
	return base + "/alerting/list"
}

// alertLinks are the links a Following copy has besides the model's and the Timeline: the alert in Azure or in
// Grafana, none of the actions (Acknowledge, Mute, Resolve) of the card the team acts on, and no menu.
func (s cardState) alertLinks(base string) []link {
	labels := s.alert.Labels
	switch {
	case s.isError:
		return []link{{title: "Alert in Grafana", url: base + "/alerting/grafana/" + ids.ErrorsRuleUIDOf(s.alert.Labels["datasource_uid"]) + "/view", icon: "Alert"}}
	case !s.firing:
		return nil
	case labels["azure_alert_url"] != "":
		return []link{{title: "Alert in Azure", url: labels["azure_alert_url"], icon: "Open"}}
	case s.fromGrafana():
		return []link{{title: "Alert in Grafana", url: s.alertRuleURL(base), icon: "Alert"}}
	}
	return nil
}

// modelPageURL is the link of the Health model button: the model's page in the app (its Graph tab, the first), with the
// alert's entity picked unless it is the model itself; "" without a model. The address is the frontend's modelUrl
// (src/models.ts): the model ID is one path segment, its slashes as %2F, and the entity the only parameter, so the links
// keep their one "&"-free form that Teams accepts. base is Grafana's URL.
func (s cardState) modelPageURL(base string) string {
	id := s.alert.Labels["model_id"]
	if id == "" {
		return ""
	}
	u := strings.TrimRight(base, "/") + "/a/" + ids.AppID + "/models/" + escapeComponent(id)
	if e := s.alert.Labels["entity"]; e != "" && !strings.EqualFold(e, healthmodels.ModelName(id)) {
		u += "?entity=" + url.QueryEscape(e)
	}
	return u
}

// escapeComponent is encodeURIComponent for the characters an ID has: a path segment whose slashes are %2F, spaces %20.
func escapeComponent(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

// dashboardURLs are the Health model dashboard's link for the card's model and its link with the card's commitment picked
// (base is Grafana's URL); "" without a model.
func (s cardState) dashboardURLs(base string) (model, entity string) {
	id := s.alert.Labels["model_id"]
	if id == "" {
		return "", ""
	}
	base = strings.TrimRight(base, "/")
	model = base + "/d/azxmod-healthmodels-model/health-model?var-model=" + url.QueryEscape(id)
	// The model's own root entity is the model: no entity picked
	if e := s.alert.Labels["entity"]; e != "" && !strings.EqualFold(e, healthmodels.ModelName(id)) {
		entity = model + "&var-entity=" + url.QueryEscape(e)
	}
	return model, entity
}
