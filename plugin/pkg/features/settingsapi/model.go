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

// modelKeys maps a model's body keys to the settings they declare.
var modelKeys = map[string]string{
	"owner": operations.FieldOwner, "notifications": operations.FieldNotifications,
	"alertsSource": operations.FieldAlertsSource, "teams": operations.FieldTeams,
}

// where is the place the resolver's notes name for what the request declares.
var where = settingsfile.Where{File: "the request"}

// pick is the one model a name and its narrowing mean (the file's rule: exactly one, else a problem that says what to add).
func (a *API) pick(in settingsfile.Inputs, name string, n settingsfile.Narrow) (settingsfile.Listed, *reply.Refusal) {
	plan := settingsfile.Resolve(settingsfile.Entries{Models: []settingsfile.Placed[settingsfile.ModelEntry]{{Entry: settingsfile.ModelEntry{Name: name, Narrow: n}, At: where}}}, in)
	if p := notesProblem(plan.Notes, in.ModelsPartial); p != nil {
		return settingsfile.Listed{}, p
	}
	for id := range plan.Models {
		for _, m := range in.Models {
			if m.ID == id {
				return m, nil
			}
		}
	}
	return settingsfile.Listed{}, reply.Refuse(http.StatusNotFound, "No source lists a model named "+name+" yet; apply again once it exists.")
}

func (a *API) putModel(w http.ResponseWriter, r *http.Request) {
	name, n, lock := r.PathValue("name"), narrow(r), lockFlag(r)
	var obj settingsfile.ModelSettings
	b, err := decode(r, &obj)
	if err != nil {
		reply.Fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if b.keys["alertsSource"] && !slices.Contains(append([]string{""}, settingsfile.AlertSources...), obj.AlertsSource) {
		reply.Fail(w, http.StatusBadRequest, "alertsSource is azure or grafana.")
		return
	}
	in, ok := a.read(w, r)
	if !ok {
		return
	}
	entry := settingsfile.ModelEntry{Name: name, Narrow: n, ModelSettings: obj}
	plan := settingsfile.Resolve(settingsfile.Entries{Models: []settingsfile.Placed[settingsfile.ModelEntry]{{Entry: entry, At: where}}}, in)
	if p := notesProblem(plan.Notes, in.ModelsPartial); p != nil {
		p.Send(w)
		return
	}
	var mid string
	var mp *settingsfile.ModelPlan
	for id, p := range plan.Models {
		mid, mp = id, p
	}
	if mp == nil {
		reply.Fail(w, http.StatusNotFound, "No source lists a model named "+name+" yet; apply again once it exists.")
		return
	}
	key := ids.ModelKey(mid)
	if mp.Owner != nil {
		a.forgetTeams(r, *mp.Owner)
	}
	for tid := range mp.Rows {
		a.forgetTeams(r, tid)
	}
	mc := changes.ModelChange{FromAPI: true, Notifications: obj.Notifications}
	if b.keys["alertsSource"] {
		v := obj.AlertsSource
		mc.AlertsSource = &v
	}
	rows := map[string]operations.APIRow{}
	for i, t := range obj.Teams {
		tid, ok := teamID(in, t.Team)
		if !ok {
			continue // the resolver noted it
		}
		row, ok := mp.Rows[tid]
		if !ok {
			continue
		}
		sub := ownership.Subscription{Kind: row.Kind, Entities: row.Entities, All: row.All, Filter: row.Filter, Channel: row.Channel}
		mc.Subscriptions = append(mc.Subscriptions, changes.SubscriptionChange{Team: tid, Value: &sub})
		rows[tid] = operations.APIRow{Via: operations.ViaModel, Locked: lock, Pos: i, Order: slices.Clone(row.Entities)}
	}
	oc := changes.OwnerChange{Action: changes.OwnerSet, FromAPI: true}
	if mp.Owner != nil {
		oc.Team, oc.TeamName = *mp.Owner, mp.OwnerName
	}
	who := a.who(r)
	menv := changes.ModelEnv{CanReceive: a.Ops.Get().Destinations().CanReceive, ValidChannel: a.ValidChannel}
	ents, err := a.prefetch(r, in, key)
	if err != nil {
		reply.Fail(w, http.StatusBadGateway, "Can't read the entities: "+err.Error())
		return
	}
	var logs []string
	_, err = a.Ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		logs = nil
		next, text, err := changes.ApplyModel(cur.Models[key], mc, menv, who)
		if err != nil {
			return cur, err
		}
		logs = append(logs, text)
		if b.keys["owner"] {
			var text string
			if next, text, err = changes.ApplyOwner(next, oc, who); err != nil {
				return cur, err
			}
			logs = append(logs, text)
		}
		next.API = declared(b, modelKeys, lock)
		next.APIRef = refOf(name, n)
		kept := map[string]operations.APIRow{}
		for team, row := range next.APIRows {
			if row.Via == operations.ViaTeam {
				kept[team] = row
			}
		}
		for team, row := range rows {
			kept[team] = row
		}
		next.APIRows = nil
		if len(kept) > 0 {
			next.APIRows = kept
		}
		if cur.Models == nil {
			cur.Models = map[string]operations.Model{}
		}
		cur.Models[key] = next
		// What GET answers for it now, recorded with the change: no page save can come between the two
		obj, err := a.modelObject(ents, cur, in, key)
		if err != nil {
			return cur, err
		}
		next.API.Norm = normOf(asMap(obj), next.API, modelKeys)
		cur.Models[key] = next
		return cur, nil
	})
	if err != nil {
		a.SaveFailed(w, err)
		return
	}
	if what := audit.JoinWhat(logs...); what != "" {
		audit.LogChange(who, "model", mid, what)
	}
	a.kick()
	a.sendModel(w, r, in, key)
}

func (a *API) getModel(w http.ResponseWriter, r *http.Request) {
	in, ok := a.read(w, r)
	if !ok {
		return
	}
	m, p := a.pick(in, r.PathValue("name"), narrow(r))
	if p != nil {
		p.Send(w)
		return
	}
	a.sendModel(w, r, in, ids.ModelKey(m.ID))
}
