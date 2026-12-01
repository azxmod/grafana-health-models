package operations

import (
	"encoding/json"
	"slices"
)

// What the settings API declares for a team or a model (pkg/features/settingsapi, docs/reference/settings-api.md), stored with the
// document beside what the settings file declares (Managed): the API's PUT declares the fields it names, GET reads back
// those, and with its lock flag the pages can't change them either. The file wins: a field the file manages is
// refused to the API.

// Declared is the settings a PUT through the API named, and whether it locked them.
type Declared struct {
	// Fields are the settings named: the Field* names, and FieldFollows or FieldTeams for the subscriptions
	Fields []string `json:"fields,omitempty"`
	// Locked: the pages' saves of those settings are refused (423), like a setting the file sets; the API's own are not
	Locked bool `json:"locked,omitempty"`
	// Form is each declared key as the PUT gave it (by the body's key, JSON), and Norm what GET would have answered for it
	// right after (null: nothing): while the current value is still Norm, GET answers Form, so a form the plugin normalizes
	// (a default left out, a pasted link, another casing) is no difference to a provider. The Workflow link has no Form.
	Form map[string]json.RawMessage `json:"form,omitempty"`
	Norm map[string]json.RawMessage `json:"norm,omitempty"`
}

// The declarations that are not a setting of the document: the subscriptions a team's follows or a model's teams make.
const (
	FieldFollows = "follows"
	FieldTeams   = "teams"
)

// Has says whether the API declared the setting.
func (d *Declared) Has(field string) bool { return d != nil && slices.Contains(d.Fields, field) }

// Locks says whether the API declared the setting and locked it.
func (d *Declared) Locks(field string) bool {
	return d != nil && d.Locked && slices.Contains(d.Fields, field)
}

// LockedFields are the settings the API locked.
func (d *Declared) LockedFields() []string {
	if d == nil || !d.Locked {
		return nil
	}
	var out []string
	for _, f := range d.Fields {
		if f != FieldFollows && f != FieldTeams {
			out = append(out, f)
		}
	}
	return out
}

// LockedUnion are the settings the pages can't change: the file's (managed) and the API's locked ones, and which of
// them only the API locks.
func LockedUnion(managed []string, d *Declared) (all, apiOnly []string) {
	all = slices.Clone(managed)
	for _, f := range d.LockedFields() {
		if !IsManaged(managed, f) {
			all, apiOnly = append(all, f), append(apiOnly, f)
		}
	}
	slices.Sort(all)
	return all, apiOnly
}

// RowsUnion is LockedUnion for the teams whose subscription is locked.
func RowsUnion(managed, locked []string) (all, apiOnly []string) {
	all = slices.Clone(managed)
	for _, t := range locked {
		if !IsManaged(managed, t) {
			all, apiOnly = append(all, t), append(apiOnly, t)
		}
	}
	return all, apiOnly
}

// APIRow is a subscription of a model that the API declared: by the model's PUT (Via ViaModel) or by a team's follows
// (ViaTeam), and whether the pages may change it.
type APIRow struct {
	Via    string `json:"via"`
	Locked bool   `json:"locked,omitempty"`
	// Pos is the place in the body the row was declared at, so GET gives the list in the order it came in
	Pos int `json:"pos,omitempty"`
	// Order is the entities (IDs) in the order the body named them: the subscription stores them sorted
	Order []string `json:"order,omitempty"`
	// Model (Via ViaTeam): the followed model as the team's PUT named it
	Model *ModelRef `json:"model,omitempty"`
}

// ModelRef is a model as a PUT named it: its name and the narrowing the request gave.
type ModelRef struct {
	Name          string `json:"name"`
	Tenant        string `json:"tenant,omitempty"`
	Subscription  string `json:"subscription,omitempty"`
	ResourceGroup string `json:"resourceGroup,omitempty"`
	Source        string `json:"source,omitempty"`
}

// Which PUT declared a subscription.
const (
	ViaModel = "model"
	ViaTeam  = "team"
)

// LockedRows are the teams whose subscription the API locked.
func (m Model) LockedRows() []string {
	var out []string
	for team, r := range m.APIRows {
		if r.Locked {
			out = append(out, team)
		}
	}
	slices.Sort(out)
	return out
}
