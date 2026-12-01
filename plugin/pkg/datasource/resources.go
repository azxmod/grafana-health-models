package datasource

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

var _ backend.CallResourceHandler = (*Datasource)(nil)

// CallResource serves azure-alert?model=<name>&entity=<name>[&state=Degraded|Unhealthy] (or modelId=<ID>
// instead of model): a redirect to the Azure Monitor alert the health model raised for that state change, in
// the Azure portal, where it can be acknowledged. Teams messages link here, since a notification can't look the
// alert up when it's sent; the model is named rather than given by ID, because Teams drops links whose address
// has both encoded slashes and "&". Read-only: Resource Graph and the entity's state history.
func (d *Datasource) CallResource(ctx context.Context, req *backend.CallResourceRequest, sender backend.CallResourceResponseSender) error {
	if req.Path == "acknowledge" {
		return d.alerts.Acknowledge(ctx, req, sender)
	}
	if req.Path == "signal-query" && req.Method == http.MethodGet {
		return d.signalQuery(ctx, req, sender)
	}
	if req.Path == "layout" && req.Method == http.MethodPost {
		return d.layout(ctx, req, sender)
	}
	if req.Path == "model-name" && req.Method == http.MethodGet {
		return d.modelName(req, sender)
	}
	if req.Path != "azure-alert" || req.Method != http.MethodGet {
		return sender.Send(&backend.CallResourceResponse{Status: http.StatusNotFound})
	}
	u, err := url.Parse(req.URL)
	if err != nil {
		return sendText(sender, http.StatusBadRequest, "invalid URL")
	}
	params := u.Query()
	entity, state := params.Get("entity"), params.Get("state")
	modelID, err := d.resolveModel(ctx, params.Get("modelId"), params.Get("model"))
	if err != nil {
		return sendText(sender, http.StatusBadRequest, err.Error())
	}
	if entity == "" {
		return sendText(sender, http.StatusBadRequest, "entity is required")
	}
	now := time.Now()
	alerts, err := d.Opt().Alerts(ctx, modelID, entity, d.Sources.LookBackFor(modelID, now), now)
	if err != nil {
		return sendText(sender, http.StatusBadRequest, err.Error())
	}
	// The state change behind the alert: the entity's latest change into that state (best effort)
	var changedAt time.Time
	if state != "" {
		if _, transitions, _, err := d.Sources.EntityHistory(ctx, modelID, entity, d.Sources.LookBackFor(modelID, now), now); err == nil {
			for _, t := range transitions {
				if strings.EqualFold(t.NewState, state) && t.OccurredAt.After(changedAt) {
					changedAt = t.OccurredAt
				}
			}
		}
	}
	return sender.Send(&backend.CallResourceResponse{
		Status:  http.StatusFound,
		Headers: map[string][]string{"Location": {azureAlertURL(alerts, modelID, entity, state, changedAt)}},
	})
}

// modelName serves model-name?id=<model ID>: {"name": …}, the name the owning source gives the ID (Sources.ModelName,
// which reads nothing), "" when no source owns it. For the Configuration page, which shows a saved model the
// datasource can't list by its name without taking the ID apart itself.
func (d *Datasource) modelName(req *backend.CallResourceRequest, sender backend.CallResourceResponseSender) error {
	u, err := url.Parse(req.URL)
	if err != nil {
		return sendText(sender, http.StatusBadRequest, "invalid URL")
	}
	body, _ := json.Marshal(map[string]string{"name": d.Sources.ModelName(u.Query().Get("id"))})
	return sender.Send(&backend.CallResourceResponse{Status: http.StatusOK,
		Headers: map[string][]string{"Content-Type": {"application/json"}}, Body: body})
}

// resolveModel returns the model ID: modelId as given, or the ID of the one health model named model (Model.Name,
// ignoring case) among every source's. A name that two visible models have (in two sources, or two Azure resource
// groups) is refused rather than guessed: such a link must give modelId. Any source failing to list is an error
// too, since the model it hides could make the name ambiguous.
func (d *Datasource) resolveModel(ctx context.Context, modelID, name string) (string, error) {
	if modelID != "" {
		return modelID, nil
	}
	if name == "" {
		return "", fmt.Errorf("model or modelId is required")
	}
	models, err := d.Sources.Models(ctx)
	if err != nil {
		return "", err
	}
	var found []string
	for _, m := range models {
		if strings.EqualFold(m.Name, name) {
			found = append(found, m.ID)
		}
	}
	switch len(found) {
	case 0:
		return "", fmt.Errorf("no health model named %q is visible", name)
	case 1:
		return found[0], nil
	}
	return "", fmt.Errorf("%d health models are named %q: use modelId instead of model", len(found), name)
}

// azureAlertURL picks the alert to open (alerts are newest first):
//  1. the one raised by that exact state change: sourceCreatedId ends with _<entity>_<state>_<epoch ms>, within a
//     second of the change in the entity's history (the two timestamps differ by a few milliseconds);
//  2. else the newest one for that entity and state, preferring one still firing;
//  3. else, without a state, the newest one still firing, then the newest;
//
// and without any, the model's alerts in the portal.
func azureAlertURL(alerts []healthmodels.Alert, modelID, entity, state string, changedAt time.Time) string {
	tenant := ""
	if len(alerts) > 0 {
		tenant = alerts[0].TenantID
	}
	open := func(id string) string { return core.PortalAlertURL(id, tenant) }
	if state != "" && !changedAt.IsZero() {
		prefix := strings.ToLower(fmt.Sprintf("_%s_%s_", entity, state))
		for _, a := range alerts {
			src := strings.ToLower(a.SourceCreatedID)
			i := strings.LastIndex(src, prefix)
			if a.ID == "" || i < 0 {
				continue
			}
			if ms, err := strconv.ParseInt(src[i+len(prefix):], 10, 64); err == nil && abs(ms-changedAt.UnixMilli()) <= 1000 {
				return open(a.ID)
			}
		}
	}
	matches := func(a healthmodels.Alert) bool {
		return a.ID != "" && (state == "" || strings.Contains(strings.ToLower(a.SourceCreatedID), strings.ToLower(fmt.Sprintf("_%s_%s_", entity, state))))
	}
	pick := ""
	for _, a := range alerts {
		if !matches(a) {
			continue
		}
		if a.Condition == "Fired" {
			return open(a.ID)
		}
		if pick == "" {
			pick = a.ID
		}
	}
	if pick != "" {
		return open(pick)
	}
	return core.Portal(tenant) + "resource" + modelID + "/alerts"
}

func abs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// signalQuery serves signal-query?modelId=&entity=&signal=: the signal's own query on its own datasource with its
// unit and thresholds (signalchart.SignalQuery), which the datasource's frontend runs for the entity view's chart.
func (d *Datasource) signalQuery(ctx context.Context, req *backend.CallResourceRequest, sender backend.CallResourceResponseSender) error {
	u, err := url.Parse(req.URL)
	if err != nil {
		return sendText(sender, http.StatusBadRequest, "invalid URL")
	}
	p := u.Query()
	if p.Get("modelId") == "" || p.Get("entity") == "" || p.Get("signal") == "" {
		return sendText(sender, http.StatusBadRequest, "modelId, entity and signal are required")
	}
	res, err := d.signalchart.SignalQuery(ctx, p.Get("modelId"), p.Get("entity"), p.Get("signal"))
	if err != nil {
		return sendText(sender, http.StatusBadRequest, err.Error())
	}
	body, _ := json.Marshal(res)
	return sender.Send(&backend.CallResourceResponse{Status: http.StatusOK,
		Headers: map[string][]string{"Content-Type": {"application/json"}}, Body: body})
}

func sendText(sender backend.CallResourceResponseSender, status int, text string) error {
	return sender.Send(&backend.CallResourceResponse{Status: status,
		Headers: map[string][]string{"Content-Type": {"text/plain; charset=utf-8"}}, Body: []byte(text)})
}
