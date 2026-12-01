// Package cardtest builds the test notifications the tools and the end-to-end tests post to the app's notify
// endpoint: the body Grafana's webhook contact point sends, for the alerts the test model raises.
//
// Test cards are titled "TEST · …" and labeled test=true, so they get a card key of their own and never touch a
// real alert's card (card.GroupKey); demo cards are titled like real ones and labeled demo=<run>, so each run's cards
// are new. Firing, then resolved, with the same Spec otherwise, updates the same card.
package cardtest

import (
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// Entity is a commitment of the test model: its name, the severity and Azure's alert description.
type Entity struct {
	Name, Severity, Description string
}

// Entities are the test model's commitments by entity ID.
var Entities = map[string]Entity{
	"checkout":    {"Checkout", "Sev1", "Customers can't complete their orders."},
	"search":      {"Product search", "Sev2", "Customers can't search for products."},
	"reporting":   {"Sales reporting", "Sev3", "Sales reports are late: the nightly export hasn't finished."},
	"web":         {"Web frontend", "Sev2", "The web frontend returns errors to some customers."},
	"orders-api":  {"Orders API", "Sev2", "The Orders API answers slowly."},
	"catalog-api": {"Catalog API", "Sev3", "Catalog API latency is above 2 seconds."},
	"queue":       {"Order queue", "Sev3", "Orders wait in the queue for more than 5 minutes."},
}

// EntityIDs are the keys of Entities in a fixed order.
var EntityIDs = []string{"checkout", "search", "reporting", "web", "orders-api", "catalog-api", "queue"}

// degraded are the alerts the test model configures their own Degraded severity and description for
// (stack/models/azure/main.tf alerts.degraded).
var degraded = map[string]Entity{
	"checkout": {Severity: "Sev2", Description: "Checkout is slow or failing for some customers."},
}

// Kinds are the notifications Build knows.
var Kinds = []string{"firing", "degraded", "resolved", "error", "error-resolved"}

// Spec says which notification to build. Kind is one of Kinds; the zero values of the rest give a plain test card.
type Spec struct {
	Kind   string
	Entity string // an Entities key
	State  string // the alert's state; default Degraded for kind degraded, else Unhealthy
	Ack    bool   // as if acknowledged in Azure
	Long   bool   // a long commitment name and description (wrapping)
	// Ago is how many minutes ago the alert fired; ResolvedAgo how many minutes ago it resolved (0: now).
	Ago, ResolvedAgo int
	Demo             string // a demo run: label demo=<run> in place of test=true
	GrafanaAlert     bool   // as an alert the plugin raised from health states (source grafana): no Azure alert, no Acknowledge
	GrafanaURL       string // the notification's externalURL
	ModelID          string // the model's ID (the test model's)
	Tenant           string // "@<tenant>/" for the portal links, or empty
	// NoAzureLinks leaves the model's portal link out; Model, Commitment, Severity and Description replace what the
	// Entities table gives (a model that isn't the Azure test model).
	NoAzureLinks                             bool
	Model, Commitment, Severity, Description string
	Now                                      time.Time // default: the current time
}

// Build is the notification of s.
func Build(s Spec) card.Payload {
	now := s.Now
	if now.IsZero() {
		now = time.Now()
	}
	now = now.UTC().Truncate(time.Second)
	fired := now.Add(-time.Duration(s.Ago) * time.Minute)
	ended := now.Add(-time.Duration(s.ResolvedAgo) * time.Minute)
	a := card.Alert{Status: "firing", Annotations: map[string]string{}, StartsAt: fired}
	if strings.HasPrefix(s.Kind, "error") {
		a.Labels = map[string]string{"alertname": "DatasourceError"}
		a.Annotations["Error"] = "test: failed to authenticate: managed identity token request failed"
	} else {
		a.Labels = s.azureLabels(fired)
	}
	if s.Demo != "" {
		a.Labels["demo"] = s.Demo
	} else {
		a.Labels["test"] = "true"
	}
	if strings.HasSuffix(s.Kind, "resolved") {
		a.Status, a.EndsAt = "resolved", ended
	}
	return card.Payload{Status: a.Status, ExternalURL: s.GrafanaURL + "/", Alerts: []card.Alert{a}}
}

func (s Spec) azureLabels(fired time.Time) map[string]string {
	e := Entities[s.Entity]
	state := s.State
	if state == "" {
		state = "Unhealthy"
		if s.Kind == "degraded" {
			state = "Degraded"
		}
	}
	if d, ok := degraded[s.Entity]; ok && state == "Degraded" {
		e.Severity, e.Description = d.Severity, d.Description
	}
	if s.Long {
		e.Name += " for customers in the European online shop and the partner portal"
		e.Description += " More than 5 % of the requests to the checkout API fail with HTTP 500 since " +
			"the last deployment; payments are retried, but orders placed in the last 15 minutes may be " +
			"missing from the order history. The on-call engineer should check the Payment gateway in " +
			"the nested Payments entity first, then the Orders API and its storage account."
	}
	if s.Commitment != "" {
		e.Name = s.Commitment
	}
	if s.Severity != "" {
		e.Severity = s.Severity
	}
	if s.Description != "" {
		e.Description = s.Description
	}
	model := s.Model
	if model == "" {
		model = s.ModelID[strings.LastIndex(s.ModelID, "/")+1:]
	}
	portal := "https://portal.azure.com/#" + s.Tenant
	l := map[string]string{
		"alertname": "Health model alert", "model": model, "model_id": s.ModelID, "entity": s.Entity,
		"commitment": e.Name, "state": state, "severity": e.Severity, "description": e.Description,
		"fired": fired.Format(time.RFC3339), "source": "azure", "azure_state": "New",
		"azure_model_url": portal + "resource" + s.ModelID,
		// a test card has no real alert
		"azure_alert_url": portal + "resource" + s.ModelID + "/alerts",
	}
	if s.Ack {
		l["azure_state"] = "Acknowledged"
	}
	if s.NoAzureLinks {
		delete(l, "azure_model_url")
	}
	if s.GrafanaAlert {
		l["source"] = "grafana"
		delete(l, "azure_alert_url")
		delete(l, "azure_state")
	}
	return l
}

// DemoCard is one card of the demo set: the entity, its state, the minutes since it fired, the minutes it lasted
// (0 while it fires) and whether it is acknowledged.
type DemoCard struct {
	Entity, State string
	Ago, Lasted   int
	Ack           bool
}

// Demo is the set for screenshots, oldest first: five resolved (collapsed), one degraded (acknowledged) and one
// unhealthy, with Since times spread over the last hours.
var Demo = []DemoCard{
	{"reporting", "Degraded", 420, 35, false},
	{"catalog-api", "Degraded", 330, 20, false},
	{"queue", "Unhealthy", 250, 15, true},
	{"web", "Unhealthy", 180, 40, true},
	{"orders-api", "Degraded", 95, 25, false},
	{"search", "Degraded", 30, 0, true},
	{"checkout", "Unhealthy", 6, 0, false},
}
