package app

import (
	"context"
	"os"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/features/settingsfile"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/dsroute"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
	"github.com/azxmod/grafana-health-models/pkg/platform/namesread"
)

// nameReader is what the settings file and the settings API resolve names against.
func nameReader(client *grafana.Client, router *dsroute.Router, lists dsroute.Lister) namesread.Reader {
	r := namesread.Reader{Lists: lists}
	if client != nil {
		r.Teams = client.Teams
		if router != nil {
			r.Entities = func(ctx context.Context, modelID string) ([]frames.Frame, error) {
				return client.QueryFramesOn(ctx, router.Route(ctx, modelID), map[string]any{"queryType": "entityList", "modelId": modelID, "excludeRoot": true}, "now-1h", "now")
			}
		}
	}
	return r
}

// forgetTeam drops the cached read of Grafana's teams when it lacks the team: the settings API read the team fresh, and
// the pruning of the teams Grafana no longer has must not take one made a moment ago for gone.
func (a *App) forgetTeam(ctx context.Context, id string) {
	if ids, ok := access.TeamIDs(ctx, a.access); ok && ids[id] {
		return
	}
	a.access.Forget()
}

// settingsFile is the settings file (settings_dir in the app's ini section) with what it reads and writes through.
func (a *App) settingsFile(client *grafana.Client, names namesread.Reader, lists dsroute.Lister, n *notify.Notifier) *settingsfile.File {
	d := settingsfile.Deps{Dir: os.Getenv(settingsfile.DirEnv), Ops: a.ops, Lists: lists, Teams: names.Teams, Entities: names.Entities, Tags: names.Tags,
		ValidChannel: a.teams.ValidChannel, StateKeyErr: func() error { return a.conn.StateKeyErr }, Kick: a.kickSync,
		DropDelivery: func(team, kind string) { _ = n.Records().DropDelivery(team, kind) }}
	if client != nil {
		d.CreateTeam = client.CreateTeam
		d.ContactPoints = client.ContactPointNames
	}
	return settingsfile.New(d)
}
