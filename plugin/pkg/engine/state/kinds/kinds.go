// Package kinds is the registry of the state's kinds of documents: for each, its table and its key column. The state (the store's backend, its log, its tests' helpers) reads every kind from here, so a
// new kind is one entry in All and its migration (the table, and its row in hm_state_gen). It imports nothing of ours,
// so the state's test helpers can use it.
package kinds

// The names of the kinds, in the order of All.
const (
	Model       = "model"       // a model's settings and ownership, by model key
	Team        = "team"        // a team's settings, by Grafana team ID
	Catalog     = "catalog"     // a resource type catalog's changes, by name
	Tenant      = "tenant"      // a tenant's name, by tenant key
	CustomModel = "custommodel" // a custom model made through the API, by its name
	Card        = "card"        // a posted card, by card key
	Mute        = "mute"        // a mute (and what it holds back), by group
	Intent      = "intent"      // a card about to be posted, by card key
	Window      = "window"      // a maintenance window, by ID
	Delivery    = "delivery"    // the last result of a team's destination, by team ID and channel kind ("7/teams")
)

// GenTable is the table of the generation counters: a row per kind, raised in the transaction of every write of that
// kind, so an instance that doesn't hold the lock reads only the kinds whose counter moved.
const GenTable = "hm_state_gen"

// Kind is where the documents of one kind live: its table and its key column. Every table has the key, rev,
// changed_at and data, in that order.
type Kind struct {
	Name  string
	Table string
	Key   string
}

// All are the kinds, in the order the start-up read lists them.
var All = []*Kind{
	{Name: Model, Table: "hm_models", Key: "model_key"},
	{Name: Team, Table: "hm_teams", Key: "team_id"},
	{Name: Catalog, Table: "hm_resource_types", Key: "catalog"},
	{Name: Tenant, Table: "hm_tenants", Key: "tenant_key"},
	{Name: CustomModel, Table: "hm_custom_models", Key: "model_name"},
	{Name: Card, Table: "hm_cards", Key: "card_key"},
	{Name: Mute, Table: "hm_mutes", Key: "mute_group"},
	{Name: Intent, Table: "hm_intents", Key: "intent_key"},
	{Name: Window, Table: "hm_maintenance", Key: "window_id"},
	{Name: Delivery, Table: "hm_deliveries", Key: "delivery_key"},
}

// Lookup is the kind of that name.
func Lookup(name string) (*Kind, bool) {
	for _, k := range All {
		if k.Name == name {
			return k, true
		}
	}
	return nil, false
}

// Names are the kinds' names, in the order of All.
func Names() []string {
	out := make([]string, len(All))
	for i, k := range All {
		out[i] = k.Name
	}
	return out
}
