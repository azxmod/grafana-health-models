package azurehm

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/cloudhealth/armcloudhealth"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// The reads of the Health Models API go through Microsoft's Go SDK (armcloudhealth, pinned in go.mod to the API
// version of APIVersion); the types it returns are converted to healthmodels', which every source returns.

// modelRef is a validated model ID taken apart: the SDK's calls take the resource group and the model's name.
type modelRef struct{ subscription, group, name string }

// parseModelID takes a model ID apart. The ID must have passed ValidateModelID.
func parseModelID(id string) (modelRef, error) {
	if err := ValidateModelID(id); err != nil {
		return modelRef{}, err
	}
	p := strings.Split(id, "/") // "", subscriptions, <sub>, resourceGroups, <rg>, providers, Microsoft.CloudHealth, healthmodels, <name>
	return modelRef{subscription: p[2], group: p[4], name: p[8]}, nil
}

// sdkClients holds the SDK's client factory per subscription.
type sdkClients struct {
	mu        sync.Mutex
	factories map[string]*armcloudhealth.ClientFactory
}

func (s *Service) factory(subscription string) (*armcloudhealth.ClientFactory, error) {
	s.sdk.mu.Lock()
	defer s.sdk.mu.Unlock()
	if f, ok := s.sdk.factories[subscription]; ok {
		return f, nil
	}
	// A nil credential: the client's HTTP client authenticates (azure.Client.ARMOptions)
	f, err := armcloudhealth.NewClientFactory(subscription, nil, s.client.ARMOptions())
	if err != nil {
		return nil, azure.SDKError(err)
	}
	if s.sdk.factories == nil {
		s.sdk.factories = map[string]*armcloudhealth.ClientFactory{}
	}
	s.sdk.factories[subscription] = f
	return f, nil
}

// entities, relationships, definitions and entityClient are the SDK clients for a model's subscription.
func (s *Service) entityClient(m modelRef) (*armcloudhealth.EntitiesClient, error) {
	f, err := s.factory(m.subscription)
	if err != nil {
		return nil, err
	}
	return f.NewEntitiesClient(), nil
}

func str[T ~string](p *T) string {
	if p == nil {
		return ""
	}
	return string(*p)
}

func plain(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func when(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

// float64Of widens a float32 the way its JSON text reads (the spec types healthObjective as a float, which the SDK
// makes a float32): 99.9 stays 99.9.
func float64Of(f *float32) *float64 {
	if f == nil {
		return nil
	}
	v, _ := strconv.ParseFloat(strconv.FormatFloat(float64(*f), 'g', -1, 32), 64)
	return &v
}

func tags(m map[string]*string) map[string]string {
	if m == nil {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = plain(v)
	}
	return out
}

func rule(r *armcloudhealth.ThresholdRuleV2) *healthmodels.Rule {
	if r == nil {
		return nil
	}
	return &healthmodels.Rule{Operator: str(r.Operator), Threshold: r.Threshold, Sensitivity: str(r.Sensitivity)}
}

// signal converts the fields every kind of signal has; the caller adds its kind's query.
func signal(name *string, kind *armcloudhealth.SignalKind, displayName, dataUnit, definition *string, rules *armcloudhealth.EvaluationRule, status *armcloudhealth.SignalStatus) healthmodels.Signal {
	s := healthmodels.Signal{Name: plain(name), SignalKind: str(kind), DisplayName: plain(displayName), DataUnit: plain(dataUnit), SignalDefinitionName: plain(definition)}
	if rules != nil {
		s.EvaluationRules.DegradedRule, s.EvaluationRules.UnhealthyRule = rule(rules.DegradedRule), rule(rules.UnhealthyRule)
	}
	if status != nil {
		s.Status = healthmodels.SignalStatus{HealthState: str(status.HealthState), Value: status.Value, ReportedAt: when(status.ReportedAt),
			Error: plain(status.Error), AdditionalContext: plain(status.AdditionalContext)}
	}
	return s
}

func convertAll[S, T any](in []*S, f func(*S) T) []T {
	if in == nil {
		return nil
	}
	out := make([]T, len(in))
	for i, v := range in {
		out[i] = f(v)
	}
	return out
}

func entityFrom(e *armcloudhealth.Entity) healthmodels.Entity {
	var out healthmodels.Entity
	out.Name = plain(e.Name)
	p := e.Properties
	if p == nil {
		return out
	}
	o := &out.Properties
	o.DisplayName, o.HealthState, o.Impact = plain(p.DisplayName), str(p.HealthState), str(p.Impact)
	o.HealthObjective = float64Of(p.HealthObjective)
	o.Tags = tags(p.Tags)
	if p.Icon != nil {
		o.Icon = &struct {
			IconName string `json:"iconName"`
		}{plain(p.Icon.IconName)}
	}
	if a := p.Alerts; a != nil {
		alert := func(c *armcloudhealth.AlertConfiguration) *healthmodels.AlertConfig {
			if c == nil {
				return nil
			}
			return &healthmodels.AlertConfig{Severity: str(c.Severity), Description: plain(c.Description)}
		}
		o.Alerts = &healthmodels.EntityAlerts{Degraded: alert(a.Degraded), Unhealthy: alert(a.Unhealthy)}
	}
	if g := p.SignalGroups; g != nil {
		o.SignalGroups = signalGroupsFrom(g)
	}
	return out
}

func signalGroupsFrom(g *armcloudhealth.SignalGroups) healthmodels.SignalGroups {
	var out healthmodels.SignalGroups
	if r := g.AzureResource; r != nil {
		group := &struct {
			AzureResourceID string                       `json:"azureResourceId"`
			Signals         []healthmodels.Signal        `json:"signals"`
			ResourceHealth  *healthmodels.ResourceHealth `json:"resourceHealth"`
		}{AzureResourceID: plain(r.AzureResourceID)}
		group.Signals = convertAll(r.Signals, func(s *armcloudhealth.AzureResourceSignal) healthmodels.Signal {
			out := signal(s.Name, s.SignalKind, s.DisplayName, s.DataUnit, s.SignalDefinitionName, s.EvaluationRules, s.Status)
			out.SignalQuery = healthmodels.SignalQuery{MetricNamespace: plain(s.MetricNamespace), MetricName: plain(s.MetricName), AggregationType: str(s.AggregationType),
				DimensionFilter: plain(s.DimensionFilter), TimeGrain: plain(s.TimeGrain), RefreshInterval: str(s.RefreshInterval)}
			return out
		})
		if rh := r.ResourceHealth; rh != nil {
			h := &healthmodels.ResourceHealth{Enabled: str(rh.Enabled), SignalName: plain(rh.SignalName)}
			if st := rh.Status; st != nil {
				h.Status.HealthState, h.Status.ReportedAt = str(st.HealthState), when(st.ReportedAt)
				h.Status.AvailabilityState, h.Status.Summary, h.Status.Error = str(st.AvailabilityState), plain(st.Summary), plain(st.Error)
			}
			group.ResourceHealth = h
		}
		out.AzureResource = group
	}
	if l := g.AzureLogAnalytics; l != nil {
		out.AzureLogAnalytics = &struct {
			LogAnalyticsWorkspaceResourceID string                `json:"logAnalyticsWorkspaceResourceId"`
			Signals                         []healthmodels.Signal `json:"signals"`
		}{plain(l.LogAnalyticsWorkspaceResourceID), convertAll(l.Signals, func(s *armcloudhealth.LogAnalyticsSignal) healthmodels.Signal {
			out := signal(s.Name, s.SignalKind, s.DisplayName, s.DataUnit, s.SignalDefinitionName, s.EvaluationRules, s.Status)
			out.SignalQuery = healthmodels.SignalQuery{QueryText: plain(s.QueryText), ValueColumnName: plain(s.ValueColumnName), TimeGrain: plain(s.TimeGrain), RefreshInterval: str(s.RefreshInterval)}
			return out
		})}
	}
	if w := g.AzureMonitorWorkspace; w != nil {
		out.AzureMonitorWorkspace = &struct {
			AzureMonitorWorkspaceResourceID string                `json:"azureMonitorWorkspaceResourceId"`
			Signals                         []healthmodels.Signal `json:"signals"`
		}{plain(w.AzureMonitorWorkspaceResourceID), convertAll(w.Signals, func(s *armcloudhealth.PrometheusMetricsSignal) healthmodels.Signal {
			out := signal(s.Name, s.SignalKind, s.DisplayName, s.DataUnit, s.SignalDefinitionName, s.EvaluationRules, s.Status)
			out.SignalQuery = healthmodels.SignalQuery{QueryText: plain(s.QueryText), TimeGrain: plain(s.TimeGrain), RefreshInterval: str(s.RefreshInterval)}
			return out
		})}
	}
	if x := g.External; x != nil {
		out.External = &struct {
			Signals []healthmodels.Signal `json:"signals"`
		}{convertAll(x.Signals, func(s *armcloudhealth.ExternalSignal) healthmodels.Signal {
			return signal(s.Name, s.SignalKind, nil, nil, s.SignalDefinitionName, s.EvaluationRules, s.Status)
		})}
	}
	if d := g.Dependencies; d != nil {
		out.Dependencies = &healthmodels.DependenciesRule{AggregationType: str(d.AggregationType), DegradedThreshold: d.DegradedThreshold,
			UnhealthyThreshold: d.UnhealthyThreshold, Unit: str(d.Unit), IgnoreUnknown: d.IgnoreUnknown}
	}
	return out
}

func relationshipFrom(r *armcloudhealth.Relationship) healthmodels.Relationship {
	var out healthmodels.Relationship
	out.Name = plain(r.Name)
	if p := r.Properties; p != nil {
		out.Properties.ParentEntityName, out.Properties.ChildEntityName = plain(p.ParentEntityName), plain(p.ChildEntityName)
	}
	return out
}

// definitionQuery is the query fields of a signal definition, whatever its kind.
func definitionQuery(d armcloudhealth.SignalDefinitionPropertiesClassification) (healthmodels.SignalQuery, error) {
	switch p := d.(type) {
	case *armcloudhealth.ResourceMetricSignalDefinitionProperties:
		return healthmodels.SignalQuery{MetricNamespace: plain(p.MetricNamespace), MetricName: plain(p.MetricName), AggregationType: str(p.AggregationType),
			DimensionFilter: plain(p.DimensionFilter), TimeGrain: plain(p.TimeGrain), RefreshInterval: str(p.RefreshInterval)}, nil
	case *armcloudhealth.LogAnalyticsQuerySignalDefinitionProperties:
		return healthmodels.SignalQuery{QueryText: plain(p.QueryText), ValueColumnName: plain(p.ValueColumnName), TimeGrain: plain(p.TimeGrain), RefreshInterval: str(p.RefreshInterval)}, nil
	case *armcloudhealth.PrometheusMetricsSignalDefinitionProperties:
		return healthmodels.SignalQuery{QueryText: plain(p.QueryText), TimeGrain: plain(p.TimeGrain), RefreshInterval: str(p.RefreshInterval)}, nil
	case nil:
		return healthmodels.SignalQuery{}, nil
	default:
		return healthmodels.SignalQuery{}, fmt.Errorf("unknown signal definition kind %T", d)
	}
}

// signalDefinition reads a signal definition's query fields (Signal Definitions - Get).
func (s *Service) signalDefinition(ctx context.Context, m modelRef, name string) (healthmodels.SignalQuery, error) {
	if err := ValidateName("signal definition", name); err != nil {
		return healthmodels.SignalQuery{}, err
	}
	f, err := s.factory(m.subscription)
	if err != nil {
		return healthmodels.SignalQuery{}, err
	}
	resp, err := f.NewSignalDefinitionsClient().Get(ctx, m.group, m.name, name, nil)
	if err != nil {
		return healthmodels.SignalQuery{}, azure.SDKError(err)
	}
	return definitionQuery(resp.Properties)
}
