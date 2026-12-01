package settingsfile

import (
	"encoding/json"
	"fmt"

	"go.yaml.in/yaml/v3"
)

// File is one settings file: the teams' and the models' operations settings, declared by name. The JSON Schema
// (plugin/schemas/settings-v1.json) is generated from these types and their yaml tags (cmd/schema).
type File struct {
	// Teams are Grafana teams' settings, each named by the team's name in Grafana.
	Teams []TeamEntry `yaml:"teams,omitempty" json:"teams,omitempty"`
	// Models are models' settings, each named by the model's name or a name pattern.
	Models []ModelEntry `yaml:"models,omitempty" json:"models,omitempty"`
}

// TeamEntry is one team's settings in a file: the team by name, and its settings.
type TeamEntry struct {
	// Name is the Grafana team's name (case ignored). A team Grafana doesn't have is not applied and Diagnostics says so.
	Name         string `yaml:"name" json:"name"`
	TeamSettings `yaml:",inline"`
}

// TeamSettings are a team's settings as declared: the part the documented API takes as a request body, without the
// file's selector. A field left out is not managed; one set is read-only on the pages.
type TeamSettings struct {
	// EmailMembers: the team's emails also go to its members' Grafana addresses.
	EmailMembers *bool `yaml:"emailMembers,omitempty" json:"emailMembers,omitempty"`
	// Email are the addresses the team's cards are also emailed to.
	Email *[]string `yaml:"email,omitempty" json:"email,omitempty"`
	// TeamsChannel is the team's Teams channel (its ID, or a pasted link to the channel).
	TeamsChannel string `yaml:"teamsChannel,omitempty" json:"teamsChannel,omitempty"`
	// Workflow is the team's Teams Workflow link, as a reference to the environment: $NAME. The link itself is a secret.
	Workflow string `yaml:"workflow,omitempty" json:"workflow,omitempty"`
	// SlackChannel is the team's Slack channel (its ID, or a link to it).
	SlackChannel string `yaml:"slackChannel,omitempty" json:"slackChannel,omitempty"`
	// ContactPoint is the name of a Grafana contact point the team's alerts also go to.
	ContactPoint string `yaml:"contactPoint,omitempty" json:"contactPoint,omitempty"`
	// DefaultModels are the names of the models the team's people's dashboards list first, in this order; the first is
	// what they open on.
	DefaultModels []string `yaml:"defaultModels,omitempty" json:"defaultModels,omitempty"`
	// Group is the object ID of an Entra ID group: the plugin makes its users the team's members (matched by email, else by
	// login) at start, after a change and every 5 minutes. Needs the plugin's Directory setting.
	Group string `yaml:"group,omitempty" json:"group,omitempty"`
	// Follows are the models the team follows: it gets a read-only copy of their cards.
	Follows []FollowEntry `yaml:"follows,omitempty" json:"follows,omitempty"`
	// Mentions are the tags the team's cards mention (Teams tags, Slack user groups), by name, and for which models.
	Mentions *[]MentionEntry `yaml:"mentions,omitempty" json:"mentions,omitempty"`
}

// Narrow says which model a name means when the name alone matches several: every field set must match.
type Narrow struct {
	// Tenant is the model's tenant: its key (an Azure tenant ID) or the name given to it on the Tenants tab.
	Tenant string `yaml:"tenant,omitempty" json:"tenant,omitempty"`
	// Subscription is the Azure subscription ID of an Azure model.
	Subscription string `yaml:"subscription,omitempty" json:"subscription,omitempty"`
	// ResourceGroup is the Azure resource group of an Azure model.
	ResourceGroup string `yaml:"resourceGroup,omitempty" json:"resourceGroup,omitempty"`
	// Source is the kind of model: azure or custom.
	Source string `yaml:"source,omitempty" json:"source,omitempty"`
}

// FollowEntry is a team following a model, declared under the team.
type FollowEntry struct {
	// Model is the model's name; it must match exactly one model (add the fields below to say which).
	Model  string `yaml:"model" json:"model"`
	Narrow `yaml:",inline"`
	// Entities are the entities followed, by name: all (the default), or a list.
	Entities *Entities `yaml:"entities,omitempty" json:"entities,omitempty"`
	// Filter says which changes start a copy: all (the default), unhealthy or commitments.
	Filter string `yaml:"filter,omitempty" json:"filter,omitempty"`
	// Channel is a Teams channel for this model's copies instead of the team's.
	Channel string `yaml:"channel,omitempty" json:"channel,omitempty"`
}

// ModelEntry is one model's settings (name) or the settings of every model whose name fits a pattern (match).
type ModelEntry struct {
	// Name is the model's name; it must match exactly one model. An entry with a name wins over a match entry for the same model.
	Name string `yaml:"name,omitempty" json:"name,omitempty"`
	// Match is a name pattern (* and ?, case ignored) for many models at once.
	Match         string `yaml:"match,omitempty" json:"match,omitempty"`
	Narrow        `yaml:",inline"`
	ModelSettings `yaml:",inline"`
}

// ModelSettings are a model's settings as declared: the part the documented API takes as a request body, without the
// file's selector (name or pattern, and the narrowing fields).
type ModelSettings struct {
	// Owner is the name of the Grafana team that owns the model.
	Owner string `yaml:"owner,omitempty" json:"owner,omitempty"`
	// Notifications: post the model's alert cards.
	Notifications *bool `yaml:"notifications,omitempty" json:"notifications,omitempty"`
	// AlertsSource says who raises an Azure model's alerts: azure or grafana. Custom models always use Grafana alerts.
	AlertsSource string `yaml:"alertsSource,omitempty" json:"alertsSource,omitempty"`
	// Teams are the teams that act on or follow entities of the model.
	Teams []ModelTeam `yaml:"teams,omitempty" json:"teams,omitempty"`
}

// ModelTeam is one team's relation to a model, declared under the model: it acts on entities or follows them.
type ModelTeam struct {
	// Team is the Grafana team's name.
	Team string `yaml:"team" json:"team"`
	// ActsOn are the entities the team acts on, by name, or all: it gets their cards with Acknowledge, Mute and Resolve.
	ActsOn *Entities `yaml:"actsOn,omitempty" json:"actsOn,omitempty"`
	// Follows are the entities the team follows, by name, or all: it gets read-only copies.
	Follows *Entities `yaml:"follows,omitempty" json:"follows,omitempty"`
	// Filter (with follows) says which changes start a copy: all (the default), unhealthy or commitments.
	Filter string `yaml:"filter,omitempty" json:"filter,omitempty"`
	// Channel is a Teams channel for this model's cards instead of the team's.
	Channel string `yaml:"channel,omitempty" json:"channel,omitempty"`
}

// Entities is every entity of a model (the word all) or a list of entities by name.
type Entities struct {
	All   bool
	Names []string
}

// UnmarshalYAML reads the word all or a list of names.
func (e *Entities) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		if n.Value != "all" {
			return fmt.Errorf("line %d: entities are the word all or a list of names, not %q", n.Line, n.Value)
		}
		*e = Entities{All: true}
		return nil
	case yaml.SequenceNode:
		var names []string
		if err := n.Decode(&names); err != nil {
			return err
		}
		*e = Entities{Names: names}
		return nil
	}
	return fmt.Errorf("line %d: entities are the word all or a list of names", n.Line)
}

// UnmarshalJSON reads the word all or a list of names, as the API's bodies carry them.
func (e *Entities) UnmarshalJSON(b []byte) error {
	var word string
	if json.Unmarshal(b, &word) == nil {
		if word != "all" {
			return fmt.Errorf("entities are the word all or a list of names, not %q", word)
		}
		*e = Entities{All: true}
		return nil
	}
	var names []string
	if err := json.Unmarshal(b, &names); err != nil {
		return fmt.Errorf("entities are the word all or a list of names")
	}
	*e = Entities{Names: names}
	return nil
}

// MarshalJSON writes what UnmarshalJSON reads.
func (e Entities) MarshalJSON() ([]byte, error) {
	if e.All {
		return []byte(`"all"`), nil
	}
	if e.Names == nil {
		return []byte(`[]`), nil
	}
	return json.Marshal(e.Names)
}

// MarshalYAML writes what UnmarshalYAML reads.
func (e Entities) MarshalYAML() (any, error) {
	if e.All {
		return "all", nil
	}
	return e.Names, nil
}

// Vocabulary: the values the schema allows.
var (
	Filters      = []string{"all", "unhealthy", "commitments"}
	AlertSources = []string{"azure", "grafana"}
	Sources      = []string{"azure", "custom"}
)

// Where an entry sits in its file, for the notes.
type Where struct {
	File string
	Line int
}

func (w Where) String() string {
	if w.Line > 0 {
		return fmt.Sprintf("%s:%d", w.File, w.Line)
	}
	return w.File
}

// Placed is an entry with its place.
type Placed[T any] struct {
	Entry T
	At    Where
}

// Entries are the declarations of the files read, in order (the files by name, an entry by its place). A file with
// errors contributes none.
type Entries struct {
	Teams  []Placed[TeamEntry]
	Models []Placed[ModelEntry]
}
