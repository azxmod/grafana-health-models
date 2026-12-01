package azurehm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/azure/alerts"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// definitionsTTL is how long a signal definition is reused: it changes only when the model is edited.
const definitionsTTL = 10 * time.Minute

// withDefinitions fills in the query fields (and the refresh interval) that signals take from their signal
// definition (Signal Definitions - Get: each distinct one once, in parallel, cached for definitionsTTL). A definition
// that can't be read leaves its signals as they are; the error says which.
func (s *Service) withDefinitions(ctx context.Context, modelID string, e *healthmodels.Entity) error {
	if err := ValidateModelID(modelID); err != nil {
		return err
	}
	ref, err := parseModelID(modelID)
	if err != nil {
		return err
	}
	g := e.Properties.SignalGroups
	var groups [][]healthmodels.Signal
	if g.AzureResource != nil {
		groups = append(groups, g.AzureResource.Signals)
	}
	if g.AzureLogAnalytics != nil {
		groups = append(groups, g.AzureLogAnalytics.Signals)
	}
	if g.AzureMonitorWorkspace != nil {
		groups = append(groups, g.AzureMonitorWorkspace.Signals)
	}
	var needing []*healthmodels.Signal
	names := map[string]bool{}
	for _, signals := range groups {
		for i := range signals {
			if sig := &signals[i]; needsDefinition(*sig) {
				needing = append(needing, sig)
				names[sig.SignalDefinitionName] = true
			}
		}
	}

	now := s.now()
	var mu sync.Mutex
	definitions := map[string]healthmodels.SignalQuery{}
	var errs []error
	var wg errgroup.Group
	wg.SetLimit(s.Concurrency)
	for name := range names {
		key := modelID + "|" + name
		if def, ok := s.definitions.get(key, now); ok {
			definitions[name] = def
			continue
		}
		wg.Go(func() error {
			def, err := s.signalDefinition(ctx, ref, name)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs = append(errs, fmt.Errorf("signal definition %s: %w", name, err))
				return nil
			}
			definitions[name] = def
			s.definitions.put(key, def, now, definitionsTTL)
			return nil
		})
	}
	_ = wg.Wait()
	for _, sig := range needing {
		if def, ok := definitions[sig.SignalDefinitionName]; ok {
			sig.SignalQuery = mergeQuery(def, sig.SignalQuery)
		}
	}
	return errors.Join(errs...)
}

// needsDefinition says whether a signal takes fields from its signal definition: its query or its refresh interval.
func needsDefinition(s healthmodels.Signal) bool {
	return s.SignalDefinitionName != "" && (s.QueryText == "" && s.MetricName == "" || s.RefreshInterval == "")
}

// listAll follows nextLink through every page of an ARM list response.
func listAll[T any](ctx context.Context, s *Service, path string) ([]T, error) {
	var all []T
	for page := 0; path != "" && page < maxPagesPerWindow; page++ {
		var resp struct {
			Value    []T    `json:"value"`
			NextLink string `json:"nextLink"`
		}
		if err := s.client.Do(ctx, http.MethodGet, path, nil, &resp); err != nil {
			return nil, err
		}
		all = append(all, resp.Value...)
		path = resp.NextLink
	}
	return all, nil
}

// liveEntities lists every entity of the model, following the pager's pages.
func (s *Service) liveEntities(ctx context.Context, modelID string) ([]healthmodels.Entity, error) {
	m, err := parseModelID(modelID)
	if err != nil {
		return nil, err
	}
	client, err := s.entityClient(m)
	if err != nil {
		return nil, err
	}
	var all []healthmodels.Entity
	pager := client.NewListByHealthModelPager(m.group, m.name, nil)
	for page := 0; pager.More() && page < maxPagesPerWindow; page++ {
		resp, err := pager.NextPage(ctx)
		if err != nil {
			return nil, azure.SDKError(err)
		}
		for _, e := range resp.Value {
			all = append(all, entityFrom(e))
		}
	}
	return all, nil
}

// liveEntity reads one entity from Azure.
func (s *Service) liveEntity(ctx context.Context, modelID, name string) (*healthmodels.Entity, error) {
	m, err := parseModelID(modelID)
	if err != nil {
		return nil, err
	}
	if err := ValidateName("entity", name); err != nil {
		return nil, err
	}
	client, err := s.entityClient(m)
	if err != nil {
		return nil, err
	}
	resp, err := client.Get(ctx, m.group, m.name, name, nil)
	if err != nil {
		return nil, azure.SDKError(err)
	}
	e := entityFrom(&resp.Entity)
	return &e, nil
}

// liveRelationships lists every relationship of the model.
func (s *Service) liveRelationships(ctx context.Context, modelID string) ([]healthmodels.Relationship, error) {
	m, err := parseModelID(modelID)
	if err != nil {
		return nil, err
	}
	f, err := s.factory(m.subscription)
	if err != nil {
		return nil, err
	}
	var all []healthmodels.Relationship
	pager := f.NewRelationshipsClient().NewListByHealthModelPager(m.group, m.name, nil)
	for page := 0; pager.More() && page < maxPagesPerWindow; page++ {
		resp, err := pager.NextPage(ctx)
		if err != nil {
			return nil, azure.SDKError(err)
		}
		for _, r := range resp.Value {
			all = append(all, relationshipFrom(r))
		}
	}
	return all, nil
}

// liveModels lists every health model the identity can read.
func (s *Service) liveModels(ctx context.Context) ([]healthmodels.Model, error) {
	type row struct {
		healthmodels.Model
		TenantID       string `json:"tenantId"`
		SubscriptionID string `json:"subscriptionId"`
	}
	rows, err := azure.ResourceGraph[row](ctx, s.client,
		"resources | where type =~ 'microsoft.cloudhealth/healthmodels' | project id, name, tags, tenantId, subscriptionId | order by name asc")
	models := make([]healthmodels.Model, len(rows))
	for i, r := range rows {
		models[i] = r.Model
		models[i].Tenant = healthmodels.TenantKey(r.TenantID)
		models[i].ScopeLabel, models[i].Scope = "Subscription", strings.ToLower(r.SubscriptionID)
		models[i].ResourceGroup = resourceGroupOf(r.ID)
	}
	return models, err
}

// resourceGroupOf is the resource group in an Azure resource ID, in lower case ("" when it has none).
func resourceGroupOf(id string) string {
	parts := strings.Split(id, "/")
	for i := 0; i+1 < len(parts); i++ {
		if strings.EqualFold(parts[i], "resourceGroups") {
			return strings.ToLower(parts[i+1])
		}
	}
	return ""
}

// healthModelService is the monitorService of the alerts Azure raises for health models.
const healthModelService = "Health Model"

func alertsFrom(list []alerts.Alert, err error) ([]healthmodels.Alert, error) {
	if err != nil {
		return nil, err
	}
	var out []healthmodels.Alert
	for _, a := range list {
		out = append(out, healthmodels.Alert{ID: a.ID, SourceCreatedID: a.SourceCreatedID, Fired: a.Fired, Resolved: a.Resolved, EntityName: a.EntityName,
			Entity: a.Entity, Severity: a.Severity, Condition: a.Condition, State: a.State, Name: a.Name, Description: a.Description,
			ModelID: a.TargetResource, TenantID: a.TenantID})
	}
	return out, nil
}

// FiredAlerts returns the alerts that are currently fired, raised since `since` by any health model the identity
// can read, newest first, with ModelID set.
func (s *Service) FiredAlerts(ctx context.Context, since time.Time) ([]healthmodels.Alert, error) {
	ask := alertAsk{key: fmt.Sprintf("fired\x00%d", since.Unix()/60), scope: scopeFired, from: since,
		keep: func(a healthmodels.Alert) bool { return !a.Fired.Before(since) }}
	return s.alertRead(ctx, ask, func() ([]healthmodels.Alert, error) {
		list, err := alertsFrom(s.alerts.Fired(ctx, healthModelService, since))
		if err != nil {
			return nil, err
		}
		r, _ := s.refs(ctx)
		return r.attach(list), nil
	})
}

// Alerts returns alerts raised by the model in [from, to], newest first; entity filters by entity name.
// Inputs are validated against the API's ID and name patterns before being placed in the query.
func (s *Service) Alerts(ctx context.Context, modelID, entityName string, from, to time.Time) ([]healthmodels.Alert, error) {
	if err := ValidateModelID(modelID); err != nil {
		return nil, err
	}
	if entityName != "" {
		if err := ValidateName("entity", entityName); err != nil {
			return nil, err
		}
	}
	if healthmodels.IsRuleRead(ctx) {
		list, err := alertsFrom(s.alerts.ForTarget(ctx, modelID, entityName, from, to))
		return s.forModel(ctx, modelID, list, err)
	}
	return s.pageAlerts(ctx, modelID, entityName, from, to)
}

// mergeQuery returns q (a signal definition's) with the fields own (the signal's) sets.
func mergeQuery(q, own healthmodels.SignalQuery) healthmodels.SignalQuery {
	for _, f := range []struct {
		dst *string
		src string
	}{
		{&q.QueryText, own.QueryText}, {&q.TimeGrain, own.TimeGrain}, {&q.MetricNamespace, own.MetricNamespace},
		{&q.MetricName, own.MetricName}, {&q.AggregationType, own.AggregationType}, {&q.DimensionFilter, own.DimensionFilter},
		{&q.ValueColumnName, own.ValueColumnName}, {&q.RefreshInterval, own.RefreshInterval},
	} {
		if f.src != "" {
			*f.dst = f.src
		}
	}
	return q
}
