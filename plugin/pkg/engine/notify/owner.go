package notify

import "github.com/azxmod/grafana-health-models/pkg/engine/notify/card"

// modeOf is the mode of the team's card of the notification: ModeOwner when it is the owner's card (the owner not acting on the entity).
func (n *Notifier) modeOf(team string, p card.Payload) string {
	lead, _ := p.Lead()
	if fallback := n.operations().OwnerCard; fallback != nil && team != "" && fallback(lead.Labels["model_id"], lead.Labels["entity"]) == team {
		return card.ModeOwner
	}
	return card.ModeAssigned
}

// withOwner is the notification with the model's owner team's name as the label "owner" on each alert (the card's meta
// line and the enriched alert read it), so a stored card keeps it for its redraws. The labels are copied: the caller's
// stay as they were.
func (n *Notifier) withOwner(p card.Payload) card.Payload {
	owner := n.operations().Owner
	if owner == nil {
		return p
	}
	alerts := make([]card.Alert, len(p.Alerts))
	for i, a := range p.Alerts {
		labels := make(map[string]string, len(a.Labels)+1)
		for k, v := range a.Labels {
			labels[k] = v
		}
		if name := owner(a.Labels["model_id"]); name != "" {
			labels["owner"] = name
		} else {
			delete(labels, "owner")
		}
		a.Labels = labels
		alerts[i] = a
	}
	p.Alerts = alerts
	return p
}

// tenantOfModel is the tenant text of a model for the image's caption (Operations.Tenant), "" for none.
func (n *Notifier) tenantOfModel(modelID string) string {
	tenant := n.operations().Tenant
	if tenant == nil {
		return ""
	}
	return tenant(modelID)
}
