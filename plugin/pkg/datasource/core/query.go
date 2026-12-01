package core

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

const (
	QueryTypeSignalHistory = "signalHistory"
	// QueryTypeSignalData is the data behind a signal, for a source that reads it itself (SignalDataReader), with the
	// signal's unit and thresholds. A signal on a Grafana datasource of its own is queried there by the datasource's
	// frontend (docs/contributing/design/signal-charts.md).
	QueryTypeSignalData    = "signalData"
	QueryTypeEntityHistory = "entityHistory"
	// QueryTypeEntityTimeline is the entity's state plus each signal's state, one frame per row.
	QueryTypeEntityTimeline = "entityTimeline"
	// QueryTypeSignalTrends is one value series per signal, labeled name=<signal>, for table sparklines.
	QueryTypeSignalTrends = "signalTrends"
	QueryTypeGraph        = "graph"
	QueryTypeEntities     = "entities"
	QueryTypeEntity       = "entity"
	QueryTypeSignals      = "signals"
	// QueryTypeDependencies lists the entity's child entities with their current state.
	QueryTypeDependencies = "dependencies"
	// QueryTypeAlerts lists the model's alerts raised in the time range; with ActiveOnly, those firing now.
	QueryTypeAlerts = "alerts"
	// QueryTypeAlertCount is one row: the alerts firing now (Active) and the alerts raised in the time range
	// (Raised), 0 when there are none, for a Stat panel.
	QueryTypeAlertCount = "alertCount"
	// QueryTypeCommitments lists the entities with the commitment tag, with their health objective and the
	// share of the time range they were healthy.
	QueryTypeCommitments = "commitments"
	// QueryTypeModelObjectives is, per visible model, how many of its commitments met, missed or could not measure their
	// health objective over the time range (the Objective column of commitments, counted): the model rows of the root and Models pages.
	QueryTypeModelObjectives = "modelObjectives"
	// QueryTypeFiredAlerts is the Azure Monitor alerts that are currently fired, one labeled frame each, for an
	// alert rule that posts them to Teams: of every visible model (or only ModelID), leaving out models whose
	// notifications are off.
	QueryTypeFiredAlerts = "firedAlerts"
	// QueryTypeUnmatchedAlerts is the fired alerts that belong to no listed model (healthmodels.AlertMatcher), one row each:
	// Model (the name the alert claims), Entity name, Entity, Fired (ms) and Severity; for Diagnostics.
	QueryTypeUnmatchedAlerts = "unmatchedAlerts"
	// QueryTypeOpenCards is the app's open alert cards, one labeled frame each, for the enriched alerts' rule: the
	// cards' content handed back to Grafana's contact points: the cards of the Team (its ID) only.
	QueryTypeOpenCards = "openCards"
	// QueryTypeModelTimeline is every entity's state over the time range, in graph order and indented by depth,
	// for one state timeline of the model (the portal's Timeline view).
	QueryTypeModelTimeline = "modelTimeline"
	// QueryTypeAnnotations is the notes on the model's entities (or only Entity) in the time range, as a frame
	// Grafana takes for annotations (time, title, text, tags): Azure data annotations, or Grafana annotations
	// tagged azx-model:<name> and azx-entity:<name> for custom models. Also the datasource's annotation query.
	QueryTypeAnnotations = "annotations"
	// QueryTypeIncidentRegions is the model's (or Entity's) incidents in the time range as annotation regions: the bands
	// the dashboards draw over their timelines.
	QueryTypeIncidentRegions = "incidentRegions"
	// QueryTypeIncidentCounts is the incidents raised per day and severity in the time range (the model's, or Entity's),
	// one stacked bar a day; Timezone says where a day starts.
	QueryTypeIncidentCounts = "incidentCounts"
	// QueryTypeModelFeatures lists what the model's source has beyond the common views, as a variable frame (text and
	// value: resourceHealth, annotations), so a dashboard shows the parts a source may lack only where they exist.
	QueryTypeModelFeatures = "modelFeatures"
	// QueryTypeEntityHeader is one row for the entity view's header: its name, type, state, health objective and
	// the incidents of the time range, with the facts the header shows.
	QueryTypeEntityHeader = "entityHeader"
	// QueryTypeMaintenanceWindows is the model's maintenance windows from the app (active, upcoming, past), for the model
	// dashboard's annotations and the app's pages.
	QueryTypeMaintenanceWindows = "maintenanceWindows"
	// QueryTypeResourceHealthEvents lists Resource Health events of the entity's Azure resource.
	QueryTypeResourceHealthEvents = "resourceHealthEvents"
	// QueryTypeModelStatus is every visible model with its notification tags and how many entities have
	// alerts, for the app's Health models page.
	QueryTypeModelStatus = "modelStatus"
	// QueryTypeModelSources lists the datasource's sources (key and display name) without reading any of them, so
	// the app can ask modelStatus for one source at a time.
	QueryTypeModelSources = "modelSources"
	// QueryTypeSourceReads is what each source says of its reads of the service behind it in the last hour, by kind
	// (healthmodels.ReadReporter): requests, slow ones, failed ones. For Diagnostics, and for a check of the request rate.
	QueryTypeSourceReads = "sourceReads"
	// QueryTypeSignalErrors lists the signals of every model that have an error text, with when each was last evaluated: for Diagnostics.
	QueryTypeSignalErrors = "signalErrors"
	// QueryTypeNestedRoot is the root state of the models of one source that a name or an ID matches: what the app's
	// evaluator reads for a custom entity that nests a model of another source, from the source's own snapshot
	// without the alerts, tenants and other models modelStatus reads.
	QueryTypeNestedRoot = "nestedRoot"
	// The app's recorder copies a source's own history into the plugin's database: the models it can copy, a
	// model's entities and signal states, and an entity's (or a signal's) history as the source has it.
	QueryTypeRecordModels   = "recordModels"
	QueryTypeRecordEntities = "recordEntities"
	QueryTypeRecordHistory  = "recordHistory"
	// QueryTypeDailyStatus is, per entity and day, the worst state and the seconds in each state and in maintenance,
	// the commitments (the default) or the chosen Entities.
	QueryTypeDailyStatus = "dailyStatus"
	// Variable queries: frames with text/value fields.
	QueryTypeModelList  = "modelList"
	QueryTypeEntityList = "entityList"
	QueryTypeSignalList = "signalList"
	// QueryTypeDependencyList lists the entity's child entities.
	QueryTypeDependencyList = "dependencyList"

	// FormatValue returns time + value, FormatState time + health state, FormatBoth all three.
	FormatValue = "value"
	FormatState = "state"
	FormatBoth  = "both"
)

// Query is the query model sent by the frontend; template variables are already interpolated.
type Query struct {
	QueryType string `json:"queryType"`
	ModelID   string `json:"modelId"`
	// Team (openCards) is the Grafana team's ID whose open cards are returned
	Team        string `json:"team"`
	Entity      string `json:"entity"`
	Signal      string `json:"signal"`
	Aggregation string `json:"aggregation"`
	Format      string `json:"format"`
	// DefaultModel (modelList) is listed first, so a model variable starts on it: the viewer's own default model,
	// added by the datasource frontend. DefaultModels follow it, in order (the default models of the teams the
	// viewer looks as), then Favorites (the viewer's starred models, the own default first); the rest come in the
	// order of the picker (main models, then nested ones, by name). Each model is listed once.
	DefaultModel  string   `json:"defaultModel"`
	DefaultModels []string `json:"defaultModels"`
	Favorites     []string `json:"favorites"`
	// Check (modelList) are model IDs the caller wants to know it may take for gone when the list lacks them: the
	// frame's meta.custom.unjudged has those whose source did not list its models completely
	Check []string `json:"check"`
	// OnlyCommitments (dailyStatus) shows only the commitments (the default) when Entities is empty; false shows every entity.
	OnlyCommitments *bool `json:"onlyCommitments"`
	// Owned (firedAlerts) keeps only the models this datasource owns (the app's route): the alert rules of each
	// datasource ask so, and no alert is raised twice.
	Owned Flag `json:"owned"`
	// Source (modelStatus, firedAlerts) is the key of the one source to read (from modelSources); empty: every source.
	// The alerts rules of a datasource ask for one source each, so a failing source holds back only its own alerts.
	Source string `json:"source"`
	// ModelName (nestedRoot) is the name of the model to find in Source; ModelID (with it empty) its ID.
	ModelName string `json:"modelName"`
	// Entities (dailyStatus) are the entities to show, by name; empty: the commitments (OnlyCommitments, the default).
	Entities []string `json:"entities"`
	// Timezone (dailyStatus) is the IANA name of the dashboard's time zone, where a day starts; empty or unknown: UTC.
	Timezone string `json:"timezone"`
	// ModelIDs (alerts) asks for the alerts of several models in one query, instead of ModelID's: one table, a row's
	// modelId column says which model it is of. A model that can't be read is left out with a notice.
	ModelIDs []string `json:"modelIds"`
	// ActiveOnly (alerts) returns only the alerts firing now, whatever the time range.
	ActiveOnly bool `json:"activeOnly"`
	// ViaModel is the model the query was asked in when it was about a nested entity (ResolvePaths moved it to the
	// nested model); empty otherwise.
	ViaModel string `json:"-"`
	// ExcludeRoot (entityList) leaves the model's root entity out: the root is the model, which a dashboard's Entity
	// variable says as All.
	ExcludeRoot Flag `json:"excludeRoot"`
	// ExpandNested (graph) opens the nested models below Entity ("": the whole model): "failing" the
	// failing path, the entities of every Degraded or Unhealthy nesting entity's model, "all" every nesting entity's
	// model whole (healthmodels.ExpandNested). The dashboard passes it as a variable, so a string counts.
	ExpandNested ExpandMode `json:"expandNested"`
	// Parents (graph) adds a card for each entity of another model that nests the model (the models that use it), above
	// it: the model page's context. Only models that can be read without a live read count (graph/parents.go).
	Parents Flag `json:"parents"`
	// Dependents (graph, with Entity) adds, for an entity that is not a commitment or the model's root, cards of kind parent for who is
	// affected in the other models that nest it, an entity above it or the model (the commitments that depend on the
	// nesting entity, else that model's root; only models of the model's tenant), from stored states: the alert image's view above the entity (graph/parents.go).
	Dependents Flag `json:"dependents"`
	// Fresh asks for the source's own current states, not the poll's stored ones (the alert card's image).
	Fresh Flag `json:"fresh"`
	// NestingDepth (graph with ExpandNested) is how many levels of nested models open; 0 or empty: the app's
	// nestingDepth setting (healthmodels.ClampNestingDepth).
	NestingDepth Count `json:"nestingDepth"`
}

// Count is a whole number a panel option may send as text: anything that isn't a whole number is 0.
type Count int

func (c *Count) UnmarshalJSON(b []byte) error {
	n, err := strconv.Atoi(strings.Trim(string(b), `" `))
	if err != nil {
		n = 0
	}
	*c = Count(n)
	return nil
}

// ExpandMode is how far a graph opens its nested models: the zero value opens none.
type ExpandMode string

const (
	// ExpandFailing opens the failing path; ExpandAll every nested model, whole.
	ExpandFailing ExpandMode = "failing"
	ExpandAll     ExpandMode = "all"
)

// UnmarshalJSON reads "all", "failing" (also the variable's text "Failing path") and anything else as off.
func (m *ExpandMode) UnmarshalJSON(b []byte) error {
	switch strings.ToLower(strings.Trim(string(b), `" `)) {
	case "all":
		*m = ExpandAll
	case "failing", "failing path":
		*m = ExpandFailing
	default:
		*m = ""
	}
	return nil
}

// AllEntity is the dashboard's Entity variable's "All" value (its custom all value): no entity.
const AllEntity = "*"

// Flag is a boolean a dashboard variable may send as text: true, "true" and "1" are on, anything else is off.
type Flag bool

func (f *Flag) UnmarshalJSON(b []byte) error {
	switch strings.Trim(string(b), `"`) {
	case "true", "1":
		*f = true
	default:
		*f = false
	}
	return nil
}

// NeedsModel reports whether the query type reads a specific health model.
func (q Query) NeedsModel() bool {
	if q.QueryType == QueryTypeAlerts && len(q.ModelIDs) > 0 {
		return false
	}
	return q.QueryType != QueryTypeModelList && q.QueryType != QueryTypeModelStatus && q.QueryType != QueryTypeModelSources && q.QueryType != QueryTypeSourceReads && q.QueryType != QueryTypeSignalErrors && q.QueryType != QueryTypeNestedRoot && q.QueryType != QueryTypeModelObjectives && q.QueryType != QueryTypeRecordModels && q.QueryType != QueryTypeFiredAlerts && q.QueryType != QueryTypeUnmatchedAlerts &&
		q.QueryType != QueryTypeOpenCards
}

// NeedsEntity reports whether the query type reads a specific entity.
func (q Query) NeedsEntity() bool {
	switch q.QueryType {
	case QueryTypeSignalHistory, QueryTypeSignalData, QueryTypeEntityHistory, QueryTypeEntityTimeline, QueryTypeSignalTrends, QueryTypeEntity, QueryTypeEntityHeader, QueryTypeSignals, QueryTypeDependencies, QueryTypeResourceHealthEvents, QueryTypeSignalList, QueryTypeDependencyList, QueryTypeRecordHistory:
		return true
	}
	return false
}

func ParseQuery(raw json.RawMessage) (Query, error) {
	var q Query
	if err := json.Unmarshal(raw, &q); err != nil {
		return q, fmt.Errorf("invalid query: %w", err)
	}
	q.ModelID = strings.TrimSpace(q.ModelID)
	q.Team = strings.TrimSpace(q.Team)
	q.Entity = strings.TrimSpace(q.Entity)
	if q.Entity == AllEntity {
		q.Entity = ""
	}
	q.Signal = strings.TrimSpace(q.Signal)
	if q.QueryType == "" {
		q.QueryType = QueryTypeSignalHistory
	}
	if q.Format == "" {
		q.Format = FormatValue
	}
	switch q.Format {
	case FormatValue, FormatState, FormatBoth:
	default:
		return q, fmt.Errorf("unknown format %q", q.Format)
	}
	return q, nil
}
