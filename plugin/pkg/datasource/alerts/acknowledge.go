package alerts

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/datasource/appdata"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// Acknowledge is the resource behind the app's Acknowledge page, which the Teams card's Acknowledge button opens.
// JSON: GET acknowledge?alert=<Azure alert ID> is the alert, POST (a form: alert) acknowledges it in Azure (a write:
// Alerts_ChangeState) with the datasource's identity, which needs Microsoft.AlertsManagement/alerts/changestate/action.
// Grafana serves resource responses sandboxed (no forms, no scripts), and only its frontend rotates sessions, so the
// card links to the page, not to this resource. Grafana Editors and Admins, and the members of a team that owns the alert's model
// (teamAcknowledges); only alerts raised by a health model this datasource can see.
// The card updates by itself (label azure_state).
func (d *Views) Acknowledge(ctx context.Context, req *backend.CallResourceRequest, sender backend.CallResourceResponseSender) error {
	var id string
	switch req.Method {
	case http.MethodGet:
		u, err := url.Parse(req.URL)
		if err != nil {
			return sendJSON(sender, http.StatusBadRequest, ackResult{Message: "Invalid URL."})
		}
		id = u.Query().Get("alert")
	case http.MethodPost:
		// A form on another site can't set this header (Grafana's frontend adds it)
		if !fromFrontend(req.Headers) {
			return sendJSON(sender, http.StatusForbidden, ackResult{Message: "Acknowledge from Grafana's page."})
		}
		form, err := url.ParseQuery(string(req.Body))
		if err != nil {
			return sendJSON(sender, http.StatusBadRequest, ackResult{Message: "Invalid form."})
		}
		id = form.Get("alert")
	default:
		return sender.Send(&backend.CallResourceResponse{Status: http.StatusMethodNotAllowed})
	}
	models, err := d.Sources.Models(ctx)
	if err != nil {
		return sendJSON(sender, http.StatusBadGateway, ackResult{Message: "Can't read the health models: " + err.Error()})
	}
	alert, err := d.Opt().AlertByID(ctx, id)
	if err != nil {
		return sendJSON(sender, http.StatusBadRequest, ackResult{Message: "Can't read the alert: " + err.Error()})
	}
	if !canAcknowledge(req.PluginContext.User) && !d.teamAcknowledges(ctx, req.PluginContext.User, alert.ModelID) {
		return sendJSON(sender, http.StatusForbidden, ackResult{Message: "Acknowledging this alert needs a member of a Grafana team " +
			"that owns its health model or one of its entities, or the Editor or Admin role in Grafana."})
	}
	if req.Method == http.MethodGet {
		return sendJSON(sender, http.StatusOK, d.ackResult(alert, ""))
	}
	a, err := d.Opt().Acknowledge(ctx, id, models)
	if err != nil {
		r := d.ackResult(a, "Not acknowledged: "+err.Error())
		return sendJSON(sender, http.StatusBadRequest, r)
	}
	return sendJSON(sender, http.StatusOK,
		d.ackResult(a, "The alert is acknowledged in Azure; its Teams card shows it in a minute or two."))
}

// ackResult is the acknowledge resource's answer: the alert (none when it can't be read), its model's name, and
// what happened or why not (message).
type ackResult struct {
	Alert   *ackAlert `json:"alert,omitempty"`
	Model   string    `json:"model,omitempty"`
	Message string    `json:"message,omitempty"`
}

type ackAlert struct {
	ID          string `json:"id"`
	Description string `json:"description,omitempty"`
	Severity    string `json:"severity,omitempty"`
	State       string `json:"state,omitempty"`     // New, Acknowledged, Closed
	Condition   string `json:"condition,omitempty"` // Fired, Resolved
}

func (d *Views) ackResult(a healthmodels.AlertDetails, msg string) ackResult {
	r := ackResult{Message: msg}
	if a.ID != "" {
		r.Alert = &ackAlert{ID: a.ID, Description: a.Description, Severity: a.Severity, State: a.State, Condition: a.Condition}
		r.Model = d.Sources.ModelName(a.ModelID)
	}
	return r
}

// fromFrontend is whether the request has the header Grafana's frontend adds (any case).
func fromFrontend(h map[string][]string) bool {
	for k, v := range h {
		if strings.EqualFold(k, "X-Grafana-Org-Id") && len(v) > 0 && v[0] != "" {
			return true
		}
	}
	return false
}

// canAcknowledge: Grafana Editors and Admins (the organization role), not Viewers.
func canAcknowledge(u *backend.User) bool {
	return u != nil && (u.Role == "Editor" || u.Role == "Admin")
}

// teamAcknowledges is whether u is a member of a Grafana team that owns anything in the model (the app decides,
// appdata.MayAcknowledge: the owners are its settings).
func (d *Views) teamAcknowledges(ctx context.Context, u *backend.User, modelID string) bool {
	if u == nil || modelID == "" {
		return false
	}
	ok, err := appdata.MayAcknowledge(ctx, d.Grafana, d.AppHTTP, u.Login, modelID)
	if err != nil {
		log.DefaultLogger.Warn("Asking the app whether an owner may acknowledge failed", "error", err)
	}
	return ok
}

func sendJSON(sender backend.CallResourceResponseSender, status int, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return sender.Send(&backend.CallResourceResponse{Status: status,
		Headers: map[string][]string{"Content-Type": {"application/json"}}, Body: b})
}
