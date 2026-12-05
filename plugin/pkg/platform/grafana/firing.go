package grafana

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// ourRules matches the alerts of the app's own rules that post cards, by the rule UID Grafana's Alertmanager keeps
// (__alert_rule_uid__): "can't read Azure" is alertname DatasourceError, which any rule can raise; the enriched
// alerts' rule posts no cards.
// Every source of a datasource has its own alerts rule (ids.AlertsRuleUIDOf: the UID with the source's key or a short
// hash) and every datasource an errors rule (ids.ErrorsRuleUIDOf).
var ourRules = `__alert_rule_uid__=~"(` + ids.AlertsRuleUID + "|" + ids.ErrorsRuleUID + `)(-[0-9a-z]+)?"`

// FiringNow are the active alerts of the app's own rules (ourRules) with the labels in Grafana's Alertmanager (not
// silenced or inhibited), as the app's service account reads them (alert.instances:read): what of a held
// notification's group still fires (the notifier's FiringNow).
func (c *Client) FiringNow(ctx context.Context, labels map[string]string) ([]card.Alert, error) {
	return c.alertsNow(ctx, labels, false)
}

// ActiveNow is FiringNow with the silenced and inhibited alerts too: an alert that a Grafana silence holds back is still
// active, so the watcher doesn't take its card for one whose alert is gone (the notifier's ActiveNow).
func (c *Client) ActiveNow(ctx context.Context, labels map[string]string) ([]card.Alert, error) {
	return c.alertsNow(ctx, labels, true)
}

func (c *Client) alertsNow(ctx context.Context, labels map[string]string, withSuppressed bool) ([]card.Alert, error) {
	suppressed := strconv.FormatBool(withSuppressed)
	q := url.Values{"active": {"true"}, "silenced": {suppressed}, "inhibited": {suppressed}, "filter": {ourRules}}
	for k, v := range labels {
		q.Add("filter", k+"="+strconv.Quote(v))
	}
	var list []struct {
		Labels      map[string]string `json:"labels"`
		Annotations map[string]string `json:"annotations"`
		StartsAt    time.Time         `json:"startsAt"`
		EndsAt      time.Time         `json:"endsAt"`
	}
	if err := c.Do(ctx, http.MethodGet, "/api/alertmanager/grafana/api/v2/alerts?"+q.Encode(), nil, &list); err != nil {
		return nil, fmt.Errorf("reading the alerts that still fire: %w", err)
	}
	var out []card.Alert
	for _, a := range list {
		if a.Labels[card.EnrichedLabel] != "" {
			continue
		}
		out = append(out, card.Alert{Status: "firing", Labels: a.Labels, Annotations: a.Annotations, StartsAt: a.StartsAt, EndsAt: a.EndsAt})
	}
	return out, nil
}
