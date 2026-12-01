// Package namesread reads what a declaration by name is resolved against (pkg/engine/settingsfile.Inputs): the models of
// every datasource, Grafana's teams and a model's entities. The settings file (pkg/features/settingsfile) and the
// settings API (pkg/features/settingsapi) resolve names the same way, so both read through it.
//
// Must not import: pkg/features, pkg/app, pkg/datasource.
package namesread

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
	"github.com/azxmod/grafana-health-models/pkg/engine/settingsfile"
	"github.com/azxmod/grafana-health-models/pkg/platform/dsroute"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

// ErrNoGrafana is the answer without the app's service account.
var ErrNoGrafana = errors.New("the plugin has no Grafana access (service account) to read the models and teams")

// Reader is what the names are read through; pkg/app fills it.
type Reader struct {
	// Lists reads the model lists (modelList) of every datasource
	Lists dsroute.Lister
	// Teams are Grafana's teams
	Teams func(ctx context.Context) ([]grafana.Team, error)
	// Entities reads a model's entities (the entityList query on the datasource that owns the model)
	Entities func(ctx context.Context, modelID string) ([]frames.Frame, error)
	// Tags reads the tags of a team's chat (chat: teams or slack), as the team would have them with the channel the
	// declaration sets ("": the stored one); the problem says why there are none
	Tags func(ctx context.Context, teamID, chat, channel string) (tags []settingsfile.TagRef, problem string)
}

// Inputs are the models and teams as they are now; Env reads the environment references (nil: none).
func (r Reader) Inputs(ctx context.Context, env func(string) (string, bool)) (settingsfile.Inputs, error) {
	var in settingsfile.Inputs
	if r.Lists == nil || r.Teams == nil {
		return in, ErrNoGrafana
	}
	fs, err := r.Lists.ModelLists(ctx, map[string]any{"queryType": "modelList"})
	if err != nil {
		return in, err
	}
	list := dsroute.ReadModelList(fs)
	in.ModelsPartial = list.Partial // policy: any partial answer is passed on, the plan decides what it may lift
	for _, m := range list.Distinct() {
		in.Models = append(in.Models, settingsfile.Listed{ID: m.ID, Name: m.Name, Tenant: m.Tenant, TenantName: m.TenantName,
			Subscription: m.Subscription, ResourceGroup: m.ResourceGroup, Source: m.Source})
	}
	teams, err := r.Teams(ctx)
	if err != nil {
		return in, err
	}
	for _, t := range teams {
		in.Teams = append(in.Teams, settingsfile.TeamRef{ID: strconv.FormatInt(t.ID, 10), Name: t.Name})
	}
	in.Entities = func(id string) (settingsfile.EntityList, error) { return r.EntityList(ctx, id) }
	if r.Tags != nil {
		in.Tags = func(team, chat, channel string) ([]settingsfile.TagRef, string) {
			return r.Tags(ctx, team, chat, channel)
		}
	}
	in.Env = env
	return in, nil
}

// EntityList are a model's entities: by display name (lower case), every ID, and the display name of each ID.
func (r Reader) EntityList(ctx context.Context, modelID string) (settingsfile.EntityList, error) {
	var out settingsfile.EntityList
	if r.Entities == nil {
		return out, ErrNoGrafana
	}
	fs, err := r.Entities(ctx, modelID)
	if err != nil {
		return out, err
	}
	out.ByName = map[string][]string{}
	out.Names = map[string]string{}
	for _, fr := range fs {
		for i := range fr.Cols["value"] {
			id, text := fr.Str("value", i), strings.TrimSpace(fr.Str("text", i))
			out.ByName[strings.ToLower(text)] = append(out.ByName[strings.ToLower(text)], id)
			out.All = append(out.All, id)
			out.Names[id] = text
		}
	}
	return out, nil
}
