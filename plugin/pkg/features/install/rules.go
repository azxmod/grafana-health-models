package install

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"

	"github.com/prometheus/common/model"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

// The alert rules on the models' fired Azure alerts, which the app creates in its folder through Grafana's alert
// rule API (rules.alerting.grafana.app), so their interval follows the datasource's "Check Azure every" setting.
// They're locked (provenance "api": Grafana's UI doesn't edit them); the app rewrites them when the setting or the
// app's version of them changes.
//
// One rule for every model of a source of a datasource (a rule set per datasource, an alerts rule per source, see Datasource): firedAlerts returns each Azure Monitor alert a model has currently fired (one Grafana
// alert per Azure alert, labeled model, model_id, entity, commitment, state, severity, description, …). Azure
// decides what alerts; the rule fires when Azure fires and resolves when Azure resolves. Models whose
// notifications are off are left out. A model on Azure alerts delivers every alert Azure fires; a model on Grafana
// alerts and a custom model alert for the entities that define alerts (healthmodels.AlertFor), each on its own state, with the
// severity the entity sets for it. Errors
// (Grafana can't read Azure) don't resolve anything (KeepLast: resolving on an error would post false "Resolved"
// cards); the second rule exists only to alert on them, so a broken connection isn't silent. It waits for the
// error to last (a pending period). A custom model not evaluated yet (after a start) is no data for the rules, not an
// error: the first keeps its alerts on no data, and answers 0 when nothing is fired.
//
// Further rules, one per team with a contact point (azxmod-healthmodels-enriched-<team ID>), hand the team's open cards
// back to Grafana's contact points (docs/contributing/design/chat-platforms.md): the query is openCards for the team, one alert per
// open card (its routed cards and its Following copies), labeled azxmod_enriched and with the card's text and links in
// labels the annotations template. Each routes to its team's contact point (never the app's own), grouped by model and
// commitment. Errors keep its last state like the first rule, and no data means no open cards; the errors rule above
// covers a broken connection. A team that loses its contact point or is deleted loses its rule.
const (
	// provenanceAnnotation "api" locks a rule in Grafana's UI, like a provisioned one
	provenanceAnnotation = "grafana.com/provenance"
)

// alertRule is one rule as the app writes it (metadata.name and spec of an AlertRule resource).
type alertRule struct {
	name string
	spec map[string]any
}

// RuleErrors are the rules that could not be written or removed (a contact point Grafana refuses, say). The others
// were written all the same, and the deletion pass ran.
type RuleErrors []error

func (e RuleErrors) Error() string {
	msgs := make([]string, len(e))
	for i, err := range e {
		msgs[i] = err.Error()
	}
	return strings.Join(msgs, "; ")
}

// Rules creates or updates the alert rules in the app's folder, paused or not, with a rule per team in teams sending to
// its contact point. Each rule is written on its own: one that fails doesn't hold up the others or the deletion of the
// rules the app no longer makes (the enriched rules of teams not in teams, the rules of the retired UIDs); the failures
// come back together as RuleErrors.
func Rules(ctx context.Context, c *grafana.Client, datasources []Datasource, paused bool, teams []EnrichedTeam) ([]string, error) {
	if len(datasources) == 0 {
		return nil, errors.New("no datasource to make the rules for")
	}
	if err := ensureFolder(ctx, c); err != nil {
		return nil, fmt.Errorf("folder: %w", err)
	}
	collection := "/apis/rules.alerting.grafana.app/v0alpha1/namespaces/" + namespace + "/alertrules"
	var done []string
	var failed RuleErrors
	rules := alertRules(datasources, paused, teams)
	for _, r := range rules {
		what, err := writeRule(ctx, c, collection, r)
		if err != nil {
			failed = append(failed, fmt.Errorf("rule %s: %w", r.spec["title"], err))
			continue
		}
		done = append(done, what)
	}
	// The enriched rules there is no team for any more, and the rules of the retired UIDs
	var list struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
		} `json:"items"`
	}
	if err := c.Do(ctx, http.MethodGet, collection, nil, &list); err != nil {
		failed = append(failed, fmt.Errorf("listing the rules: %w", err))
	}
	wanted := map[string]bool{}
	for _, r := range rules {
		wanted[r.name] = true
	}
	for _, item := range list.Items {
		name := item.Metadata.Name
		if wanted[name] || !(strings.HasPrefix(name, ids.EnrichedRuleUID+"-") || ids.IsDatasourceRuleUID(name) || isRetiredRule(name)) {
			continue
		}
		switch err := c.Do(ctx, http.MethodDelete, collection+"/"+name, nil, nil); {
		case errors.Is(err, grafana.ErrNotFound):
		case err != nil:
			failed = append(failed, fmt.Errorf("removing the rule %s: %w", name, err))
		default:
			done = append(done, name+" removed")
		}
	}
	if len(failed) > 0 {
		return done, failed
	}
	return done, nil
}

// retiredRules are the UIDs the alert rules had before the one prefix, retiredEnrichedPrefix the enriched rules': the app
// deletes them with the enriched rules it has no team for.
var retiredRules = []string{"azxmod-health-model-alerts", "azxmod-health-model-errors"}

const retiredEnrichedPrefix = "azxmod-health-model-enriched-"

func isRetiredRule(name string) bool {
	return slices.Contains(retiredRules, name) || strings.HasPrefix(name, retiredEnrichedPrefix)
}

// writeRule creates the rule, updates it when it differs from the stored one, or leaves it; it says which.
func writeRule(ctx context.Context, c *grafana.Client, collection string, r alertRule) (string, error) {
	var existing struct {
		Metadata map[string]any `json:"metadata"`
		Spec     map[string]any `json:"spec"`
	}
	err := c.Do(ctx, http.MethodGet, collection+"/"+r.name, nil, &existing)
	switch {
	case errors.Is(err, grafana.ErrNotFound):
		body := map[string]any{"apiVersion": "rules.alerting.grafana.app/v0alpha1", "kind": "AlertRule", "spec": r.spec,
			"metadata": map[string]any{"name": r.name,
				"annotations": map[string]string{folderAnnotation: ids.FolderUID, provenanceAnnotation: "api"}}}
		if err := c.Do(ctx, http.MethodPost, collection, body, nil); err != nil {
			return "", err
		}
		return r.name + " created", nil
	case err != nil:
		return "", err
	}
	annotations, _ := existing.Metadata["annotations"].(map[string]any)
	if annotations == nil {
		annotations = map[string]any{}
	}
	// Grafana's rules API keeps no custom annotations or labels (no hash like the dashboards'), so the
	// stored rule itself is compared with the app's
	if specMatches(r.spec, existing.Spec) && annotations[folderAnnotation] == ids.FolderUID && annotations[provenanceAnnotation] == "api" {
		return r.name + " unchanged", nil
	}
	annotations[folderAnnotation], annotations[provenanceAnnotation] = ids.FolderUID, "api"
	existing.Metadata["annotations"] = annotations
	body := map[string]any{"apiVersion": "rules.alerting.grafana.app/v0alpha1", "kind": "AlertRule",
		"metadata": existing.Metadata, "spec": r.spec}
	if err := c.Do(ctx, http.MethodPut, collection+"/"+r.name, body, nil); err != nil {
		return "", err
	}
	return r.name + " updated", nil
}

// specMatches says whether the stored rule has every field of the app's spec. Grafana adds defaults (intervalMs,
// maxDataPoints), leaves out false (paused) and rewrites durations ("10m" as "10m0s", "24h" as "1d"), so extra fields
// are fine, a missing boolean is false and durations are compared by value.
func specMatches(want, got map[string]any) bool {
	b, _ := json.Marshal(want)
	var w any
	_ = json.Unmarshal(b, &w)
	return contains(w, got)
}

func contains(want, got any) bool {
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			return false
		}
		for k, v := range w {
			if !contains(v, g[k]) {
				return false
			}
		}
		return true
	case []any:
		g, ok := got.([]any)
		if !ok || len(g) != len(w) {
			return false
		}
		for i := range w {
			if !contains(w[i], g[i]) {
				return false
			}
		}
		return true
	case bool:
		g, _ := got.(bool)
		return g == w
	case string:
		g, ok := got.(string)
		if w == "" && got == nil {
			return true // Grafana leaves out an empty value
		}
		if !ok {
			return false
		}
		if g == w {
			return true
		}
		dw, err1 := model.ParseDuration(w)
		dg, err2 := model.ParseDuration(g)
		return err1 == nil && err2 == nil && dw == dg
	default:
		return reflect.DeepEqual(want, got)
	}
}
