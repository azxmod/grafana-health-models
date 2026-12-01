package settingsfile

import (
	"hash/fnv"
	"strconv"
)

// Listed is a model as the model list names it.
type Listed struct {
	ID, Name string
	// Tenant is the tenant key ("default" for none), TenantName the name people gave it ("": none)
	Tenant, TenantName string
	Subscription       string
	ResourceGroup      string
	// Source is the source's key: azure or custom
	Source string
}

// TeamRef is a Grafana team.
type TeamRef struct{ ID, Name string }

// EntityList are a model's entities: the IDs by display name (lower case; a name two entities share has two), and every ID.
type EntityList struct {
	ByName map[string][]string
	All    []string
	// Names are the display names by ID (the API gives a stored subscription back by name)
	Names map[string]string
}

// Inputs are what the declarations are resolved against.
type Inputs struct {
	Models []Listed
	// ModelsPartial: a source didn't answer, so a model that is not listed may only be missing from the answers
	ModelsPartial bool
	Teams         []TeamRef
	// Entities reads a model's entities (by its ID)
	Entities func(modelID string) (EntityList, error)
	// Tags are the tags of a team's chat (chat: teams or slack) for the mention names: the team by ID, and the chat's
	// channel the declaration sets ("": the stored one); or why there are none
	Tags func(teamID, chat, channel string) (tags []TagRef, problem string)
	// Env reads an environment reference's value ($NAME is asked as NAME)
	Env func(name string) (string, bool)
}

// Note is something Diagnostics says about the files: an entry that is not applied, in whole or in part, or that waits.
type Note struct {
	ID string
	// Severity is "warning" (something declared is not applied) or "info" (it waits for a model, or is applied in a way
	// worth knowing)
	Severity string
	What     string
	// Waiting: the entry waits for a model that no source lists
	Waiting bool
	// Unread: the entry could not be judged because something it needs can't be read (a chat's tags)
	Unread bool
	// Where is the file and line of the declaration ("demo.yaml:21"; "": none), Model the name of the model it is about,
	// ModelID that model's ID when exactly one is listed, Team the team's name
	Where, Model, ModelID, Team string
}

// NewNote is a note of the given severity, place and text; its ID follows them.
func NewNote(sev, where, what string) Note {
	h := fnv.New32a()
	_, _ = h.Write([]byte(where + "\x00" + what))
	return Note{ID: "settings-" + strconv.FormatUint(uint64(h.Sum32()), 16), Severity: sev, Where: where, What: what}
}

// Plan is what the files make of the settings, resolved to IDs: the fields they set, as pointers (nil: not managed).
type Plan struct {
	// Teams by Grafana team ID
	Teams map[string]*TeamPlan
	// Models by the model's ID as listed
	Models map[string]*ModelPlan
	Notes  []Note
	// Missing are the teams a `teams:` entry names that Grafana lacks, in the file's order: the only teams the app creates
	Missing []MissingTeam
	// Transient: something declared could not be read this round (a model's entities), so what the plan lacks says
	// nothing of what is no longer declared
	Transient bool
}

// MissingTeam is a team a `teams:` entry names that Grafana has no team of.
type MissingTeam struct {
	Name string
	// At is the declaration's file and line
	At string
}

// TeamPlan is a team's declared settings.
type TeamPlan struct {
	// At is the declaration's file and line
	At           string
	Name         string
	EmailMembers *bool
	Email        *[]string
	Channel      *string
	// Workflow is the link read from the environment
	Workflow *string
	// WorkflowFrom is the environment variable the link came from
	WorkflowFrom string
	Slack        *string
	// Group is the Entra ID group's object ID
	Group        *string
	ContactPoint *string
	// DefaultModels are model IDs, in order
	DefaultModels *[]string
	// Mentions are the mentions, resolved (nil: not managed)
	Mentions *[]MentionPlan
}

// ModelPlan is a model's declared settings.
type ModelPlan struct {
	// At is the first declaration's file and line
	At   string
	Name string
	// Custom: a custom model, which always uses Grafana alerts
	Custom        bool
	Owner         *string // a team ID
	OwnerName     string
	Notifications *bool
	AlertsSource  *string // azure or grafana
	// Rows are the subscriptions by team ID
	Rows map[string]Row
}

// Row is one team's subscription to a model as declared.
type Row struct {
	// Kind is "assigned" or "following"
	Kind string
	// All: every entity (Following only; an Assigned row lists them)
	All      bool
	Entities []string
	Filter   string
	Channel  string
}
