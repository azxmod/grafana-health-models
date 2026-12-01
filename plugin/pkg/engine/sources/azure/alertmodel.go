package azurehm

import (
	"context"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// Azure names a model in its alerts (the alert's targetResource and its ID) by the resource group the model had when the
// alert rule was made, and keeps that after the model moves to another group. An alert therefore belongs to a model when
// the full ID matches, else when the subscription and the model's name match and exactly one listed model has that name
// in the subscription (modelRefs.resolve). The alert's own ID stays as Azure returns it (Acknowledge and the link to
// Azure use it); only ModelID is the model's current ID.

// modelKey is a model's subscription and name, lower-cased, "" for an ID that isn't a health model's.
func modelKey(id string) string {
	p := strings.Split(strings.ToLower(id), "/")
	if len(p) != 9 || p[0] != "" || p[1] != "subscriptions" || p[3] != "resourcegroups" || p[5] != "providers" ||
		p[6] != "microsoft.cloudhealth" || p[7] != "healthmodels" || p[2] == "" || p[8] == "" {
		return ""
	}
	return p[2] + "/" + p[8]
}

// modelRefs resolves the target of an alert to a listed model.
type modelRefs struct {
	exact map[string]string // lower-cased ID to the ID as listed
	byKey map[string][]string
}

func newModelRefs(models []healthmodels.Model) modelRefs {
	r := modelRefs{exact: map[string]string{}, byKey: map[string][]string{}}
	for _, m := range models {
		l := strings.ToLower(m.ID)
		if _, dup := r.exact[l]; dup {
			continue
		}
		r.exact[l] = m.ID
		if k := modelKey(m.ID); k != "" {
			r.byKey[k] = append(r.byKey[k], m.ID)
		}
	}
	return r
}

// resolve is the listed model an alert's target names: the same ID, else the one model of that name in that
// subscription.
func (r modelRefs) resolve(target string) (string, bool) {
	if id, ok := r.exact[strings.ToLower(target)]; ok {
		return id, true
	}
	if k := modelKey(target); k != "" && len(r.byKey[k]) == 1 {
		return r.byKey[k][0], true
	}
	return "", false
}

// refs reads the models the source lists; extra are IDs known to exist besides them (the model a page asks for), which
// match by their full ID only. When the list can't be read, or is empty, nothing is known about names: alerts match by
// the full ID alone (err is the list's failure, nil for an empty list).
func (s *Service) refs(ctx context.Context, extra ...string) (modelRefs, error) {
	list := s.Models
	if s.listed != nil {
		list = s.listed
	}
	models, err := list(ctx)
	r := newModelRefs(models)
	if err != nil || len(models) == 0 {
		r.byKey = map[string][]string{}
	}
	for _, id := range extra {
		if _, ok := r.exact[strings.ToLower(id)]; !ok {
			r.exact[strings.ToLower(id)] = id
		}
	}
	return r, err
}

// attach sets the ModelID of each alert to the current ID of the model it belongs to; an alert that belongs to none keeps
// the target Azure names.
func (r modelRefs) attach(list []healthmodels.Alert) []healthmodels.Alert {
	for i := range list {
		if id, ok := r.resolve(list[i].ModelID); ok {
			list[i].ModelID = id
		}
	}
	return list
}

// forModel keeps the alerts of one model, with ModelID set to its ID, out of the alerts raised on a model of its name.
func (s *Service) forModel(ctx context.Context, modelID string, list []healthmodels.Alert, err error) ([]healthmodels.Alert, error) {
	if err != nil {
		return nil, err
	}
	r, _ := s.refs(ctx, modelID)
	var out []healthmodels.Alert
	for _, a := range r.attach(list) {
		if strings.EqualFold(a.ModelID, modelID) {
			out = append(out, a)
		}
	}
	return out, nil
}

// UnmatchedAlerts lists the health model alerts firing now that belong to no listed model (healthmodels.AlertMatcher).
func (s *Service) UnmatchedAlerts(ctx context.Context, since time.Time) ([]healthmodels.Alert, error) {
	fired, err := s.FiredAlerts(ctx, since)
	if err != nil {
		return nil, err
	}
	r, err := s.refs(ctx)
	if err != nil {
		return nil, err
	}
	var out []healthmodels.Alert
	for _, a := range fired {
		if _, ok := r.resolve(a.ModelID); !ok {
			out = append(out, a)
		}
	}
	return out, nil
}
