package settingsfile

import (
	"context"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
	"github.com/azxmod/grafana-health-models/pkg/engine/settingsfile"
	"github.com/azxmod/grafana-health-models/pkg/platform/dsroute"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// DirEnv is the folder of the settings files: [plugin.azxmod-healthmodels-app] settings_dir in Grafana's ini. Unset: no
// settings files.
const DirEnv = "GF_PLUGIN_SETTINGS_DIR"

// Actor is who the settings file's changes are made by (lastChange, ownerChange and the audit log).
const Actor = "settings file"

// Deps is what the settings file reads and writes through; pkg/app fills it.
type Deps struct {
	// Dir is the folder of the files ("": none)
	Dir string
	Ops *operations.Store
	// Lists reads the model lists (modelList) of every datasource
	Lists dsroute.Lister
	// Entities reads a model's entities (the entityList query on the datasource that owns the model)
	Entities func(ctx context.Context, modelID string) ([]frames.Frame, error)
	// Tags reads the tags of a team's chat for the mention names (namesread.Reader.Tags)
	Tags func(ctx context.Context, teamID, chat, channel string) ([]settingsfile.TagRef, string)
	// Teams are Grafana's teams
	Teams func(ctx context.Context) ([]grafana.Team, error)
	// CreateTeam makes a Grafana team (teams:create) without the app among its members; nil: no team is created
	CreateTeam func(ctx context.Context, name string) (grafana.Team, error)
	// ContactPoints are the names of Grafana's contact points
	ContactPoints func(ctx context.Context) ([]string, error)
	// ValidChannel is the Teams channel ID of a channel override (it needs the Teams bot)
	ValidChannel func(channel string) (string, error)
	// StateKeyErr is why the state encryption key can't seal a Workflow link (nil: it can, or there is none)
	StateKeyErr func() error
	// DropDelivery forgets a team's last delivery result of a destination that changed
	DropDelivery func(team, kind string)
	// Kick wakes the sync loop after a change
	Kick func()
	// Env reads an environment reference ($NAME is asked as NAME); nil: GF_PLUGIN_<NAME> in the plugin's environment
	Env func(name string) (string, bool)
	// Now is the time of a change (nil: now)
	Now func() time.Time
}

// File is the settings file's reader and applier: Notes for Diagnostics at any instance, Run at the one that holds the
// state.
type File struct {
	Deps

	// rm serializes refresh, which reads without mu; mu guards the state below
	rm sync.Mutex
	mu sync.Mutex
	// read is the folder as last read, at readAt; resolved the plan made from it at resolvedAt, from the models and
	// teams as they were then
	read       settingsfile.Loaded
	readErr    error
	readAt     time.Time
	plan       settingsfile.Plan
	resolvedAt time.Time
	// complete: a model that is not in the plan is one no declaration names (a folder without errors, and every declared
	// model matched, or every source listing its models), so its settings stop being managed; teamsComplete: the same for the
	// teams (a folder without errors)

	complete, teamsComplete bool
	// problems are what the last apply could not apply
	problems []settingsfile.Note
	// createFailed are the teams Grafana refused to create, by lower-case name: asked again after reresolve
	createFailed map[string]createFailure
}

// New is the settings file for the dependencies.
func New(d Deps) *File { return &File{Deps: d} }

const (
	// rescan is how often the folder is looked at again
	rescan = 10 * time.Second
	// reresolve is how often the models and teams are read again for an unchanged folder
	reresolve = time.Minute
)

func (f *File) now() time.Time {
	if f.Now != nil {
		return f.Now()
	}
	return time.Now()
}
