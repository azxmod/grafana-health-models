package main

// Descriptions of the file format's fields, keyed by schema path: "." between fields, "[]" after a list. The
// structure (types, field names) comes from format.File by reflection and the shared enums from the custom
// package's vocabulary; the
// words are only here. The editor shows them on hover and in completion, and the field reference page
// (docs/reference/custom-model-fields.md) shows them in its tables, so they follow the docs rules in CONTRIBUTING.md: short sentences.
var descriptions = map[string]string{
	"": "A custom health model. It has entities, relationships and roll-up rules like an Azure Monitor health " +
		"model. Each signal is a query on a Grafana datasource. One model per file.",
	"apiVersion": "The version of the file format. Always healthmodels.azxmod.github.io/v1.",
	"kind":       "Always HealthModel.",
	"name": "The model's name. The model's ID is custom/<name>. The root entity has the same name. " +
		"Letters, digits, '-' and '_', at most 64. It starts and ends with a letter or a digit.",
	"tenant": "The tenant, AWS account or Google Cloud project this model belongs to: a key you choose, or an " +
		"Azure tenant ID to join that tenant. The Tenants tab in Settings names each key. Models without one are in Default.",
	"tags": "The model's tags, as on an Azure model resource. The plugin shows them and reads none.",
	"entities": "The model's entities. At least the root entity, which has the model's name. Every other entity " +
		"needs a parent in relationships.",
	"entities[].name":        "The entity's name, unique in the model. The same characters as the model's name.",
	"entities[].displayName": "The name the views show. Default: the name.",
	"entities[].icon": "An icon name, as in the Azure portal's health models. The graph draws the listed ones. " +
		"Other names get the default icon. With a resourceType, the icon you name here is the one drawn.",
	"entities[].resourceType": "A resource type from the resource type catalogs (Azure, AWS, GCP or Custom, on the " +
		"Settings > Resource types page). The cards show the type's name and icon. A type no catalog has shows " +
		"its last part as words, with the default icon.",
	"entities[].impact": "How much the entity's state counts in its parents' health rollup. Default: Standard.",
	"entities[].healthObjective": "The percentage of time the entity should be Healthy, above 0 and at most 100. " +
		"The Commitments table compares it with what the entity achieved.",
	"entities[].tags": "The entity's tags. The plugin shows them and reads none.",
	"entities[].alerts": "The alerts the entity raises, as in an Azure Monitor health model. Only an entity with alerts " +
		"alerts: a card for the entity's team when it is in the state, with the severity you set. Without it the " +
		"entity never alerts, however its state rolls up. A failure below reaches a parent only as its impact lets it.",
	"entities[].alerts.degraded":           "The alert when the entity is Degraded. Leave it out for no alert in that state.",
	"entities[].alerts.unhealthy":          "The alert when the entity is Unhealthy. Leave it out for no alert in that state.",
	"entities[].alerts.degraded.severity":  "The alert's severity, Sev0 (most severe) to Sev4. Shown on the card.",
	"entities[].alerts.unhealthy.severity": "The alert's severity, Sev0 (most severe) to Sev4. Shown on the card.",
	"entities[].nests": "Makes the entity stand for another custom model. Its state is that model's root's, or the " +
		"named entity's, as one more signal beside its own signals and children. A model that isn't loaded makes it " +
		"Unknown. Models that nest each other in a ring are refused.",
	"entities[].nests.model": "The name of the model nested in the entity, as in its file's name field. With source: its name in " +
		"that source (an Azure Monitor health model's name).",
	"entities[].nests.source": "The key of the source of a model that is not a custom one, such as azure. The entity " +
		"takes its state from that model's root, read from the source's last poll; the model's graph opens under " +
		"the entity. A model that can't be found or read makes the entity Unknown, and Diagnostics says why. " +
		"Default: custom.",
	"entities[].nests.modelId": "With source: the model's ID in that source, instead of model, for a name more than " +
		"one model has.",
	"entities[].nests.entity": "The entity of that custom model that the entity takes its state from. Default: the " +
		"model's root. Not with source.",
	"entities[].dependencies": "How the entity's state rolls up from its children. Default: WorstOf.",
	"entities[].dependencies.aggregationType": "The roll-up rule. WorstOf and BestOf take the worst or best " +
		"child state. MinHealthy and MaxNotHealthy count children against thresholds. They need unit and at " +
		"least one threshold.",
	"entities[].dependencies.degradedThreshold": "When the entity becomes Degraded. MinHealthy: when the healthy " +
		"children fall to this number. MaxNotHealthy: when the children that aren't healthy reach it. " +
		"At least 0. With Percentage, at most 100.",
	"entities[].dependencies.unhealthyThreshold": "When the entity becomes Unhealthy, like degradedThreshold. " +
		"MinHealthy: at most degradedThreshold. MaxNotHealthy: at least degradedThreshold. " +
		"At least 0. With Percentage, at most 100.",
	"entities[].dependencies.unit": "What the thresholds count: children or a percentage of them. " +
		"Required for MinHealthy and MaxNotHealthy.",
	"entities[].dependencies.ignoreUnknown": "Leave children in the Unknown state out of the roll-up. " +
		"Default: true, as in Azure.",
	"entities[].signals":               "The entity's signals. Each one is a query on a Grafana datasource.",
	"entities[].signals[].name":        "The signal's name, unique in the entity. The same characters as the model's name.",
	"entities[].signals[].displayName": "The name the views show. Default: the name.",
	"entities[].signals[].datasource": "The Grafana datasource to query, as in a panel's query. " +
		"It isn't checked when the file loads. A datasource the evaluator can't query shows as the signal's error.",
	"entities[].signals[].datasource.type": "The datasource's plugin type, for example prometheus.",
	"entities[].signals[].datasource.uid":  "The datasource's UID.",
	"entities[].signals[].query": "The query, in the datasource's own format, as in a panel's query. " +
		"For Prometheus that's expr. It's sent as it is.",
	"entities[].signals[].reducer": "How the first series of the result becomes one value. Default: last.",
	"entities[].signals[].dataUnit": "The value's unit, as in Azure: Percent, MilliSeconds, Count and so on. " +
		"Shown next to the value.",
	"entities[].signals[].refreshInterval": "How often the query runs. An ISO 8601 duration of at least 10 " +
		"seconds, such as PT30S or PT5M. Without it the app plugin's Evaluate signals every setting applies, 1 minute by default.",
	"entities[].signals[].evaluationRules": "When the signal is Degraded or Unhealthy. Give a degradedRule, an " +
		"unhealthyRule or both. The signal is Healthy when no rule holds.",
	"entities[].signals[].evaluationRules.degradedRule": "The signal is Degraded when its value compares to the " +
		"threshold this way.",
	"entities[].signals[].evaluationRules.unhealthyRule": "The signal is Unhealthy when its value compares to the " +
		"threshold this way. It wins over degradedRule.",
	"entities[].signals[].evaluationRules.degradedRule.operator":   "How the value is compared with the threshold.",
	"entities[].signals[].evaluationRules.unhealthyRule.operator":  "How the value is compared with the threshold.",
	"entities[].signals[].evaluationRules.degradedRule.threshold":  "The fixed value to compare with.",
	"entities[].signals[].evaluationRules.unhealthyRule.threshold": "The fixed value to compare with.",
	"relationships": "Links from a parent entity to a child entity. No duplicates and no cycles. The root " +
		"entity is never a child, and every entity is under the root.",
	"relationships[].parent": "The parent entity's name.",
	"relationships[].child":  "The child entity's name.",
}

// Descriptions of the enums' values that live outside the custom package's vocabulary.
var (
	impactDescriptions = map[string]string{
		"Standard":   "The entity's state counts in full in its parents' roll-up.",
		"Limited":    "The parents see the entity's Degraded as Healthy and its Unhealthy as Degraded.",
		"Suppressed": "The entity's state doesn't count in its parents' roll-up.",
	}
	severityDescriptions = map[string]string{
		"Sev0": "Critical.",
		"Sev1": "Error.",
		"Sev2": "Warning.",
		"Sev3": "Informational.",
		"Sev4": "Verbose.",
	}
	aggregationDescriptions = map[string]string{
		"WorstOf":       "The worst child state.",
		"BestOf":        "The best child state.",
		"MinHealthy":    "Degraded or Unhealthy when too few children are healthy.",
		"MaxNotHealthy": "Degraded or Unhealthy when too many children aren't healthy.",
	}
	reducerDescriptions = map[string]string{
		"last": "The last point of the first series.",
		"mean": "The mean of the first series.",
		"min":  "The smallest value of the first series.",
		"max":  "The largest value of the first series.",
		"sum":  "The sum of the first series.",
	}
)

// iconNames are the portal's icons the graph draws (plugin/src/panel/icons.ts); other names are accepted and drawn as
// the default.
var iconNames = []any{"Resource", "UserFlow", "SystemComponent", "Database", "SQLDatabase"}

// The field reference page: its sections in order, one per object of the file (a test checks every object has one).
var sections = []section{
	{Title: "Model", Path: ""},
	{Title: "Entity", Path: "entities[]",
		Intro: "An entity is one part of the workload, such as a user flow, a service or a database. It has signals, " +
			"children or both. Its state rolls up to its parents."},
	{Title: "Alerts", Path: "entities[].alerts"},
	{Title: "Alert", Path: "entities[].alerts.degraded",
		Intro: "degraded and unhealthy are both alerts: what the entity raises in that state.",
		Also:  []string{"entities[].alerts.unhealthy"}},
	{Title: "Nested entity", Path: "entities[].nests"},
	{Title: "Roll-up rule", Path: "entities[].dependencies"},
	{Title: "Signal", Path: "entities[].signals[]"},
	{Title: "Datasource", Path: "entities[].signals[].datasource"},
	{Title: "Evaluation rules", Path: "entities[].signals[].evaluationRules"},
	{Title: "Rule", Path: "entities[].signals[].evaluationRules.degradedRule",
		Intro: "A rule compares the signal's value with a fixed threshold. degradedRule and unhealthyRule are both rules.",
		Also:  []string{"entities[].signals[].evaluationRules.unhealthyRule"}},
	{Title: "Relationship", Path: "relationships[]"},
}

// conditionallyRequired is the Required column for a field the schema requires only in some cases.
var conditionallyRequired = map[string]string{
	"entities[].dependencies.unit":                       "for MinHealthy and MaxNotHealthy",
	"entities[].dependencies.degradedThreshold":          "this or unhealthyThreshold, for MinHealthy and MaxNotHealthy",
	"entities[].dependencies.unhealthyThreshold":         "this or degradedThreshold, for MinHealthy and MaxNotHealthy",
	"entities[].signals[].evaluationRules.degradedRule":  "this or unhealthyRule",
	"entities[].signals[].evaluationRules.unhealthyRule": "this or degradedRule",
}

// referenceIntro opens the field reference page, before the tables.
const referenceIntro = `Every field of a custom health model file. A field that isn't listed here is an error.
To write your first model, see [Write a model](../health-models/custom/write-a-model.md).

## Names

The model, its entities and its signals have names.
A name has letters, digits, ` + "`-` and `_`" + `, at most 64 characters.
It starts and ends with a letter or a digit.

## Empty values

An empty value, such as ` + "`relationships:`" + ` with nothing after it, means "not set".
A number or ` + "`true`" + ` in a text field reads as text, so ` + "`displayName: 2024`" + ` works.
`
