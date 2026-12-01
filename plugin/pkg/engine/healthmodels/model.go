package healthmodels

import (
	"encoding/json"
	"time"
)

// Entity is a health model entity (Entities - Get).
type Entity struct {
	Name       string `json:"name"`
	Properties struct {
		DisplayName     string   `json:"displayName"`
		HealthState     string   `json:"healthState"`
		Impact          string   `json:"impact"`
		HealthObjective *float64 `json:"healthObjective"`
		Icon            *struct {
			IconName string `json:"iconName"`
		} `json:"icon"`
		// ResourceType is a type the model's author named (custom models: a resource type catalog's type, such as
		// "Microsoft.Sql/servers" or "AWS::S3::Bucket"); Azure entities have their type in the Azure resource's ID.
		// core.TypeLook tells a custom entity by this key being set; ARM has none today (if it adds one, revisit).
		ResourceType string `json:"resourceType,omitempty"`
		// Nests is the health model the entity nests (a custom model's entity; Azure's nesting is an Azure resource
		// entity, see Nester). Its state is the nested model's.
		Nests        *Nesting          `json:"nests,omitempty"`
		SignalGroups SignalGroups      `json:"signalGroups"`
		Tags         map[string]string `json:"tags"`
		// Alerts is the entity's alert configuration (not alerts that fired): Azure Monitor's, or a custom entity's.
		// An entity without it doesn't alert, whoever raises the alert.
		Alerts *EntityAlerts `json:"alerts"`
	} `json:"properties"`
}

// EntityAlerts are the alerts an entity raises: one per state, as in Azure's EntityAlerts.
type EntityAlerts struct {
	Degraded  *AlertConfig `json:"degraded"`
	Unhealthy *AlertConfig `json:"unhealthy"`
}

// Nesting points at the health model an entity nests: its ID and the entity of it the nesting entity takes its
// state from, "" for its root. A custom entity can nest a model of another source (Source, the source's key): then
// only its root, and the model is named by its ID or by Name (ModelID is "" until the source's models are read).
type Nesting struct {
	ModelID string `json:"model"`
	Entity  string `json:"entity,omitempty"`
	Source  string `json:"source,omitempty"`
	Name    string `json:"name,omitempty"`
}

// AlertConfig is the alert Azure raises when the entity changes to a state (EntityAlerts in the API).
type AlertConfig struct {
	Severity    string `json:"severity"`
	Description string `json:"description"`
}

type SignalGroups struct {
	AzureResource *struct {
		AzureResourceID string          `json:"azureResourceId"`
		Signals         []Signal        `json:"signals"`
		ResourceHealth  *ResourceHealth `json:"resourceHealth"`
	} `json:"azureResource"`
	AzureLogAnalytics *struct {
		LogAnalyticsWorkspaceResourceID string   `json:"logAnalyticsWorkspaceResourceId"`
		Signals                         []Signal `json:"signals"`
	} `json:"azureLogAnalytics"`
	AzureMonitorWorkspace *struct {
		AzureMonitorWorkspaceResourceID string   `json:"azureMonitorWorkspaceResourceId"`
		Signals                         []Signal `json:"signals"`
	} `json:"azureMonitorWorkspace"`
	External *struct {
		Signals []Signal `json:"signals"`
	} `json:"external"`
	// Datasources is a custom model's signals: each a query on a Grafana datasource (Signal.Datasource and Query).
	// Azure has no such group.
	Datasources *struct {
		Signals []Signal `json:"signals"`
	} `json:"datasources,omitempty"`
	Dependencies *DependenciesRule `json:"dependencies"`
}

// DependenciesRule is how an entity's children roll up into its state (DependenciesSignalGroupV2): AggregationType
// is one of AggregationTypes; MinHealthy and MaxNotHealthy count children against the thresholds, in Unit
// (Unit: Absolute, a number of children, or Percentage of them).
type DependenciesRule struct {
	AggregationType    string   `json:"aggregationType"`
	DegradedThreshold  *float64 `json:"degradedThreshold,omitempty"`
	UnhealthyThreshold *float64 `json:"unhealthyThreshold,omitempty"`
	Unit               string   `json:"unit,omitempty"`
	// IgnoreUnknown leaves children with an Unknown state out of the roll-up; nil is true, as in the API.
	IgnoreUnknown *bool `json:"ignoreUnknown,omitempty"`
}

// IgnoresUnknown says whether children with an Unknown state are left out of the roll-up (the API's default).
func (r *DependenciesRule) IgnoresUnknown() bool { return r.IgnoreUnknown == nil || *r.IgnoreUnknown }

// The values the schema allows (Azure's enums; custom model files are validated against them).
var (
	Impacts = []string{"Standard", "Limited", "Suppressed"}
	// AlertSeverities are the severities of an entity's alerts, as Azure Monitor names them (Sev0 is the most severe).
	AlertSeverities  = []string{"Sev0", "Sev1", "Sev2", "Sev3", "Sev4"}
	AggregationTypes = []string{"WorstOf", "BestOf", "MinHealthy", "MaxNotHealthy"}
)

// SignalKindDatasourceQuery is a custom model's signal: a query on a Grafana datasource.
const SignalKindDatasourceQuery = "DatasourceQuery"

// DatasourceRef names a Grafana datasource, as a panel's target does.
type DatasourceRef struct {
	Type string `json:"type,omitempty"`
	UID  string `json:"uid"`
}

type Signal struct {
	Name            string       `json:"name"`
	DisplayName     string       `json:"displayName"`
	SignalKind      string       `json:"signalKind"`
	DataUnit        string       `json:"dataUnit"`
	Status          SignalStatus `json:"status"`
	EvaluationRules struct {
		DegradedRule  *Rule `json:"degradedRule"`
		UnhealthyRule *Rule `json:"unhealthyRule"`
	} `json:"evaluationRules"`
	// SignalDefinitionName names the model's signal definition that gives the fields the signal leaves out
	// (WithDefinitions fills in the query's).
	SignalDefinitionName string `json:"signalDefinitionName"`
	SignalQuery
	// Datasource and Query are a custom model's signal (SignalKindDatasourceQuery): the datasource's own query
	// model, as a panel's target has it. Reducer reduces the result to one value ("": the last point of the first
	// series).
	Datasource *DatasourceRef  `json:"datasource,omitempty"`
	Query      json.RawMessage `json:"query,omitempty"`
	Reducer    string          `json:"reducer,omitempty"`
}

// SignalQuery is what a signal evaluates: a Log Analytics (KQL) or Prometheus (PromQL) query, or a resource metric,
// and how often (RefreshInterval, ISO 8601; the API's default is a minute).
type SignalQuery struct {
	QueryText       string `json:"queryText"`
	ValueColumnName string `json:"valueColumnName"`
	TimeGrain       string `json:"timeGrain"`
	MetricNamespace string `json:"metricNamespace"`
	MetricName      string `json:"metricName"`
	AggregationType string `json:"aggregationType"`
	DimensionFilter string `json:"dimensionFilter"`
	RefreshInterval string `json:"refreshInterval"`
}

type SignalStatus struct {
	HealthState       string    `json:"healthState"`
	Value             *float64  `json:"value"`
	ReportedAt        time.Time `json:"reportedAt"`
	Error             string    `json:"error"`
	AdditionalContext string    `json:"additionalContext"`
}

type Rule struct {
	Operator    string   `json:"operator"`
	Threshold   *float64 `json:"threshold"`
	Sensitivity string   `json:"sensitivity"`
}

type ResourceHealth struct {
	Enabled    string `json:"enabled"`
	SignalName string `json:"signalName"`
	Status     struct {
		HealthState       string    `json:"healthState"`
		ReportedAt        time.Time `json:"reportedAt"`
		AvailabilityState string    `json:"availabilityState"`
		Summary           string    `json:"summary"`
		Error             string    `json:"error"`
	} `json:"status"`
}

// AllSignals returns the signals of every signal group.
func (g SignalGroups) AllSignals() []Signal {
	var out []Signal
	if g.AzureResource != nil {
		out = append(out, g.AzureResource.Signals...)
	}
	if g.AzureLogAnalytics != nil {
		out = append(out, g.AzureLogAnalytics.Signals...)
	}
	if g.AzureMonitorWorkspace != nil {
		out = append(out, g.AzureMonitorWorkspace.Signals...)
	}
	if g.External != nil {
		out = append(out, g.External.Signals...)
	}
	if g.Datasources != nil {
		out = append(out, g.Datasources.Signals...)
	}
	return out
}

// FindSignal returns the signal with the given name from any signal group, or nil.
func (g SignalGroups) FindSignal(name string) *Signal {
	for _, s := range g.AllSignals() {
		if s.Name == name {
			return &s
		}
	}
	return nil
}

// ResourceHealthSignal returns the automatic Azure Resource Health signal, if enabled.
func (g SignalGroups) ResourceHealthSignal() *ResourceHealth {
	if g.AzureResource == nil || g.AzureResource.ResourceHealth == nil || g.AzureResource.ResourceHealth.Enabled == "Disabled" {
		return nil
	}
	return g.AzureResource.ResourceHealth
}

// Relationship links a parent entity to a child entity.
type Relationship struct {
	Name       string `json:"name"`
	Properties struct {
		ParentEntityName string `json:"parentEntityName"`
		ChildEntityName  string `json:"childEntityName"`
	} `json:"properties"`
}

// Model is a health model resource found through Resource Graph.
type Model struct {
	ID   string            `json:"id"`
	Name string            `json:"name"`
	Tags map[string]string `json:"tags"`
	// Tenant is the key of the tenant the model lives in (an Azure tenant ID, or what a custom model's file names:
	// a tenant, AWS account or Google Cloud project); "" is the Default tenant. Sources fill it in (TenantKey).
	Tenant string `json:"tenant"`
	// ScopeLabel and Scope are one more fact about where the model lives, as its source words it, for the model page
	// ("Subscription", an Azure subscription ID); both "" when the source has none (custom models).
	ScopeLabel string `json:"scopeLabel,omitempty"`
	Scope      string `json:"scope,omitempty"`
	// ResourceGroup is the Azure resource group an Azure model sits in (lower case); "" for a source without one. The
	// settings file narrows a model name by it.
	ResourceGroup string `json:"resourceGroup,omitempty"`
	// Source is the key of the source that lists the model (Keyer: azure, custom); Sources.List fills it in.
	Source string `json:"-"`
	// Type is the source's own label for the kind of model it serves ("Azure Monitor", "Custom"); Sources.Models
	// fills it in from the source's Typer.
	Type string `json:"-"`
}

// SignalPoint is one getSignalHistory data point.
type SignalPoint struct {
	OccurredAt  time.Time `json:"occurredAt"`
	HealthState string    `json:"healthState"`
	Value       *float64  `json:"value"`
}

// Transition is one getHistory entry: an entity state change.
type Transition struct {
	OccurredAt    time.Time `json:"occurredAt"`
	PreviousState string    `json:"previousState"`
	NewState      string    `json:"newState"`
	Reason        string    `json:"reason"`
}

// Stats describes how a history query was served.
type Stats struct {
	Windows    int
	CacheHits  int
	Pages      int
	Truncated  bool
	FirstPoint time.Time
}
