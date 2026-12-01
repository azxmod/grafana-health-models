package card

import (
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
)

// grafanaAlert is an alert the plugin raised from health states (a custom model, or an Azure model set to Grafana
// alerts): no Azure alert behind it.
func grafanaAlert(status, state string) Alert {
	a := alert(status, state)
	for _, k := range []string{"azure_alert_url", "azure_state", "azure_alert_id"} {
		delete(a.Labels, k)
	}
	a.Labels["source"] = "grafana"
	return a
}

// The buttons are Health model and the rule, with Mute behind it; no Acknowledge, no Azure state badge.
func TestCardOfAGrafanaAlertHasNoAcknowledge(t *testing.T) {
	a := grafanaAlert("firing", "Unhealthy")
	a.Labels[ids.RuleLabel] = ids.AlertsRuleUIDOf(ids.DatasourceUID, "custom")
	p := Payload{ExternalURL: "http://grafana/", Alerts: []Alert{a}}
	s := cardJSON(t, p, GraphImage{})
	for _, want := range []string{
		`"title":"Health model"`,
		`"title":"Alert in Grafana","type":"Action.OpenUrl","url":"http://grafana/alerting/grafana/azxmod-healthmodels-alerts-custom/view"`,
		`"title":"Mute"`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("card lacks %s:\n%s", want, s)
		}
	}
	for _, not := range []string{"Acknowledge", "Alert in Azure", `"text":"New"`} {
		if strings.Contains(s, not) {
			t.Errorf("card has %s; a Grafana alert has no Azure alert", not)
		}
	}
	// Azure's alerts keep their buttons
	az := Payload{ExternalURL: "http://grafana/", Alerts: []Alert{alert("firing", "Unhealthy")}}
	if s := cardJSON(t, az, GraphImage{}); strings.Contains(s, "Alert in Grafana") || !strings.Contains(s, "Acknowledge") {
		t.Error("an Azure alert's card changed")
	}
}

// Switching a model's alerts source keeps the commitment's card: the group is the model and the entity, not the source,
// so the next notification updates the same card (and the mute stays).
func TestSwitchingTheAlertsSourceKeepsTheCard(t *testing.T) {
	azure := Payload{Alerts: []Alert{alert("firing", "Unhealthy")}}
	grafana := Payload{Alerts: []Alert{grafanaAlert("firing", "Unhealthy")}}
	if GroupKey(azure) != GroupKey(grafana) || MuteKey(GroupKey(azure)) != MuteKey(GroupKey(grafana)) {
		t.Errorf("group keys %q and %q differ", GroupKey(azure), GroupKey(grafana))
	}
	// Azure's alert state going away isn't a change to report in the thread
	if line, _, ok := PhaseLine(grafana, Phase(azure), "", time.Time{}, time.Now()); ok {
		t.Errorf("switching the source posts the thread line %q", line.Text)
	}
}

// Its thread says when the state worsens and when it recovers, and nothing about Azure.
func TestPhaseLineOfAGrafanaAlert(t *testing.T) {
	mk := func(status, state string) Payload { return Payload{Alerts: []Alert{grafanaAlert(status, state)}} }
	now := time.Now()
	prev := Phase(mk("firing", "Degraded"))
	line, _, ok := PhaseLine(mk("firing", "Unhealthy"), prev, "", time.Time{}, now)
	if !ok || line.Text != "Checkout  Degraded → Unhealthy (Sev1)" {
		t.Errorf("worse: %q, %v", line.Text, ok)
	}
	if _, _, ok := PhaseLine(mk("firing", "Degraded"), prev, "", time.Time{}, now); ok {
		t.Error("same phase: a line")
	}
	if line, _, ok := PhaseLine(mk("resolved", "Unhealthy"), prev, "", time.Time{}, now); !ok || !strings.HasPrefix(line.Text, "Checkout  Healthy") {
		t.Errorf("recovered: %q, %v", line.Text, ok)
	}
}

// The card's group is the model and entity: the rule that raised the alert (its title is the alertname, its UID a
// label) is not in it, so an alert of a new rule updates the card an older rule opened.
func TestGroupKeyIsTheSameWhicheverRuleRaisedTheAlert(t *testing.T) {
	a, b := grafanaAlert("firing", "Unhealthy"), grafanaAlert("firing", "Unhealthy")
	a.Labels["alertname"] = "Health model alert"
	b.Labels["alertname"] = "Health model alert: Custom health models"
	b.Labels[ids.RuleLabel] = ids.AlertsRuleUIDOf(ids.DatasourceUID, "custom")
	if ga, gb := GroupKey(Payload{Alerts: []Alert{a}}), GroupKey(Payload{Alerts: []Alert{b}}); ga != gb {
		t.Errorf("group %q vs %q", ga, gb)
	}
}
