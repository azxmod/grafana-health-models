package healthmodels

import (
	"sort"
	"strings"
	"time"
)

// Alert is an Azure Monitor alert raised by a health model.
type Alert struct {
	// ID is the alert's ARM ID (Microsoft.AlertsManagement/alerts), for portal links.
	ID string `json:"id"`
	// SourceCreatedID is the health model's key for the state change that raised the alert:
	// "<model>-<key>_<entity>_<new state>_<time of the change in epoch ms>".
	SourceCreatedID string     `json:"sourceCreatedId"`
	Fired           time.Time  `json:"fired"`
	Resolved        *time.Time `json:"resolved"`
	EntityName      string     `json:"entityName"`
	Entity          string     `json:"entity"`
	Severity        string     `json:"severity"`
	Condition       string     `json:"condition"`
	State           string     `json:"state"`
	Name            string     `json:"name"`
	Description     string     `json:"description"`
	// ModelID is the health model that raised the alert (FiredAlerts; Alerts leaves it empty).
	ModelID string `json:"modelId"`
	// TenantID is the alert's Microsoft Entra tenant, so portal links open in that directory.
	TenantID string `json:"tenantId"`
	// NoSourceLinks is set on alerts that aren't Azure Monitor's (a custom model's, or an Azure model's states raised
	// by the plugin, states.StateAlerts): no portal links, no Acknowledge, no Azure state on the card.
	NoSourceLinks bool `json:"noAzureLinks,omitempty"`
	// Incident is the running number of the incident the alert belongs to (the plugin's own; 0: none, an alert it never
	// posted), set by the datasource from the app's events
	Incident int64 `json:"-"`
	// Ending is how the incident this row stands for ended ("recovered", "resolved" manually, or why its card was closed;
	// "" while open, or when the app's events don't tell), set by the datasource from the app's events
	Ending string `json:"-"`
	// Source is who raised the alert (AlertFromGrafana); empty: Azure Monitor (AlertFromAzure).
	Source string `json:"-"`
	// NoModelLink is set when the alert's model has no page in the Azure portal (a custom model's).
	NoModelLink bool `json:"-"`
}

// Alert origins (Alert.Source, the source label of the firedAlerts frames): who raised the alert.
const (
	// AlertFromAzure is an Azure Monitor alert of an Azure health model (the default when Alert.Source is empty).
	AlertFromAzure = "azure"
	// AlertFromGrafana is an alert the plugin raised from a model's health states: a custom model's, or an Azure
	// Monitor model's whose alerts source is Grafana alerts.
	AlertFromGrafana = "grafana"
)

// The kind of model a state alert is about, for its SourceCreatedID and whether its model has a page in Azure.
const (
	ModelKindAzure  = "azure"
	ModelKindCustom = "custom"
)

// SortAlerts orders alerts newest first.
func SortAlerts(a []Alert) {
	sort.SliceStable(a, func(i, j int) bool { return a[i].Fired.After(a[j].Fired) })
}

// MaxLabelRunes is the longest value an alert label of ours may have. Grafana's state historian writes each alert
// instance's labels as annotation tags and skips (with a warning) a value over 500 characters or a key over 100, and
// every tag that would take all of them past [annotations] tags_length (default 500, at most 4096: the image's and
// the stack's grafana.ini set 4096, docs/reference/settings.md). Free text (an alert's description, an entity's display name) is
// cut to it; links and IDs are short enough by themselves (tested, with the total against 4096). The labels can't move
// to annotations: a datasource's frame carries labels only, and they are the alert instance's identity.
const MaxLabelRunes = 500

// ClampLabel is s cut to MaxLabelRunes characters, with an ellipsis at the end when it was cut. The cut is the same
// every time, so a label's value stays stable for as long as its source text does.
func ClampLabel(s string) string {
	r := []rune(s)
	if len(r) <= MaxLabelRunes {
		return s
	}
	return strings.TrimRight(string(r[:MaxLabelRunes-1]), " ") + "…"
}

// AlertDetails is what Acknowledge checks before changing an alert.
type AlertDetails struct {
	ID             string
	Name           string
	ModelID        string // the alert's target resource: the health model that raised it
	MonitorService string
	State          string // New, Acknowledged, Closed
	Condition      string // Fired, Resolved
	Severity       string
	Description    string
}
