package settingsapi

import (
	"net/http"
	"slices"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/engine/settingsfile"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/changes"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// The models a team follows through its own PUT.

// follow is a followed model of a team's PUT, resolved.
type follow struct {
	key string
	sub ownership.Subscription
	row operations.APIRow
}

// resolveFollows makes the body's follows into subscriptions: the model each names (one model, else the problem) and the
// row the resolver made for it.
func (a *API) resolveFollows(in settingsfile.Inputs, plan settingsfile.Plan, list []settingsfile.FollowEntry, team string, lock bool) ([]follow, *reply.Refusal) {
	var out []follow
	seen := map[string]bool{}
	for i, f := range list {
		m, p := a.pick(in, f.Model, f.Narrow)
		if p != nil {
			return nil, p
		}
		key := ids.ModelKey(m.ID)
		row, ok := plan.Models[m.ID].Rows[team]
		if !ok || seen[key] {
			return nil, reply.Refuse(http.StatusBadRequest, "The model "+f.Model+" is followed twice or has nothing to follow.")
		}
		seen[key] = true
		sub := ownership.Subscription{Kind: ownership.KindFollowing, Entities: row.Entities, All: row.All, Filter: row.Filter, Channel: row.Channel}
		ref := operations.ModelRef{Name: f.Model, Tenant: f.Tenant, Subscription: f.Subscription, ResourceGroup: f.ResourceGroup, Source: f.Source}
		out = append(out, follow{key, sub, operations.APIRow{Via: operations.ViaTeam, Locked: lock, Pos: i, Order: slices.Clone(row.Entities), Model: &ref}})
	}
	return out, nil
}

// applyFollows sets the team's followed models on the operations it is given (inside the Change of its PUT, so a refusal
// leaves everything as it was): the subscriptions set, and the declarations of the models it no longer names ended
// (their subscriptions stay). It returns the audit lines.
func applyFollows(cur *operations.Ops, id, name string, fols []follow, env changes.ModelEnv, who audit.Auditor) ([][2]string, error) {
	var logs [][2]string
	keep := map[string]bool{}
	for _, f := range fols {
		keep[f.key] = true
		sub := f.sub
		next, text, err := changes.ApplyFollow(id, cur.Models[f.key], changes.FollowChange{TeamName: name, Subscription: &sub, FromAPI: true}, env, who)
		if err != nil {
			return nil, err
		}
		next.APIRows = withRow(next.APIRows, id, &f.row)
		if cur.Models == nil {
			cur.Models = map[string]operations.Model{}
		}
		cur.Models[f.key] = next
		if text != "" {
			logs = append(logs, [2]string{f.key, text})
		}
	}
	for key, m := range cur.Models {
		if row, ok := m.APIRows[id]; ok && row.Via == operations.ViaTeam && !keep[key] {
			m.APIRows = withRow(m.APIRows, id, nil)
			cur.Models[key] = m
		}
	}
	return logs, nil
}

// withRow is the rows with the team's row set (nil: removed), as a copy.
func withRow(rows map[string]operations.APIRow, team string, row *operations.APIRow) map[string]operations.APIRow {
	out := map[string]operations.APIRow{}
	for k, v := range rows {
		out[k] = v
	}
	if row == nil {
		delete(out, team)
	} else {
		out[team] = *row
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
