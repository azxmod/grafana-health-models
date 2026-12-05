package resolve

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/platform/dsroute"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

// What fires now is read from the source of truth: the datasource's firedAlerts query, the one the alert rule runs
// (pkg/features/install/rules.go). Grafana's Alertmanager would answer too, but it is empty until the rule's next
// evaluation after Grafana starts, and a card whose alert fires must not be closed then.

// FiredReader reads the alerts a model has fired now (modelID "": every model's) as their labels, the way the
// datasource's firedAlerts query lists them. answered is false when the read worked but said nothing (a source that is
// not ready yet answers no frames, not an empty list); gone is true only when the model is certainly not there any more.
type FiredReader func(ctx context.Context, modelID string) (alerts []map[string]string, answered, gone bool, err error)

// DatasourceFired is the FiredReader of the datasource as the app's service account (datasources:query; c nil: no
// access, every read fails). When firedAlerts fails for a model, the model list says whether the model still exists, but
// only a complete list can: when a source failed to list its models (the list is partial) the model may be there, and
// the failure stands.
func DatasourceFired(c *grafana.Client, r *dsroute.Router) FiredReader {
	return func(ctx context.Context, modelID string) ([]map[string]string, bool, bool, error) {
		if c == nil {
			return nil, false, false, errors.New("the plugin has no Grafana access (service account)")
		}
		query := map[string]any{"queryType": "firedAlerts"}
		if modelID != "" {
			query["modelId"] = modelID
		}
		frames, err := c.QueryFrames(ctx, query)
		if err != nil {
			if modelID != "" && absent(ctx, r, modelID) {
				return nil, true, true, nil
			}
			return nil, false, false, err
		}
		var out []map[string]string
		for _, f := range frames {
			if len(f.Labels) > 0 {
				out = append(out, f.Labels)
			}
		}
		return out, len(frames) > 0, false, nil
	}
}

// absent is whether the datasource's complete model list lacks the model.
func absent(ctx context.Context, r *dsroute.Router, modelID string) bool {
	frames, err := r.ModelListsAllowEmpty(ctx, map[string]any{"queryType": "modelList"})
	if err != nil {
		return false
	}
	list := dsroute.ReadModelList(frames)
	if list.Partial { // policy: the model is absent only from a complete list
		return false
	}
	_, there := list.Find(modelID)
	return !there && len(frames) > 0
}

// group is a notification group (card.GroupKey, without the team) taken apart.
type group struct {
	test, readError bool
	// datasource is the datasource a read error is about ("": the provisioned one's)
	datasource      string
	demo            string
	modelID, entity string
}

// parseGroup is the inverse of card.GroupKey.
func parseGroup(base string) group {
	var g group
	if rest, ok := strings.CutPrefix(base, "test|"); ok {
		g.test, base = true, rest
	} else if rest, ok := strings.CutPrefix(base, "demo|"); ok {
		g.demo, base, _ = strings.Cut(rest, "|")
	}
	if base == "DatasourceError" || card.DatasourceOfGroup(base) != "" {
		g.readError, g.datasource = true, card.DatasourceOfGroup(base)
		return g
	}
	g.modelID, g.entity, _ = strings.Cut(base, "|")
	return g
}

// fires is what of a notification group fires now, as alerts; none: it has stopped. An error: it can't be told (the
// read failed, or the source isn't ready) and nothing may be decided from it.
//   - A model's group fires while firedAlerts for the model lists its entity; a model that is gone has nothing fired.
//   - The "can't read Azure" group fires while the read fails: the error is its alert; once the read works it has stopped.
//   - A test card's or a demo's group has no alert in Grafana: it has stopped.
func (s *Resolver) fires(ctx context.Context, base string) ([]card.Alert, error) {
	g := parseGroup(base)
	switch {
	case g.test || g.demo != "":
		return nil, nil
	case g.readError:
		var err error
		if s.Readable != nil {
			err = s.Readable(ctx, cmp.Or(g.datasource, ids.DatasourceUID))
		} else {
			_, _, _, err = s.fired(ctx, "")
		}
		if err != nil {
			return []card.Alert{{Status: "firing", Labels: map[string]string{"alertname": "DatasourceError", "datasource_uid": g.datasource},
				Annotations: map[string]string{"Error": err.Error()}, StartsAt: time.Now()}}, nil
		}
		return nil, nil
	}
	listed, answered, gone, err := s.fired(ctx, g.modelID)
	switch {
	case err != nil:
		return nil, fmt.Errorf("reading the alerts the model has fired: %w", err)
	case gone:
		return nil, nil
	case !answered:
		return nil, errors.New("the model's source isn't ready yet, so what it has fired is unknown")
	}
	var out []card.Alert
	for _, l := range listed {
		if !strings.EqualFold(l["model_id"], g.modelID) || l["entity"] != g.entity {
			continue
		}
		a := card.Alert{Status: "firing", Labels: l, StartsAt: time.Now()}
		if t, err := time.Parse(time.RFC3339, l["fired"]); err == nil {
			a.StartsAt = t
		}
		out = append(out, a)
	}
	return out, nil
}

// DatasourceReadable is the Readable of the app: whether the datasource answers its firedAlerts query, the read its
// errors rule runs: for the models it owns when there are several datasources (as the rule asks), else for all.
func DatasourceReadable(c *grafana.Client, r *dsroute.Router) func(ctx context.Context, datasourceUID string) error {
	return func(ctx context.Context, uid string) error {
		if c == nil {
			return errors.New("the plugin has no Grafana access (service account)")
		}
		query := map[string]any{"queryType": "firedAlerts"}
		if r != nil {
			if list, err := r.Datasources(ctx); err == nil && len(list) > 1 {
				query["owned"] = true
			}
		}
		_, err := c.QueryFramesOn(ctx, uid, query, "now-1h", "now")
		return err
	}
}
