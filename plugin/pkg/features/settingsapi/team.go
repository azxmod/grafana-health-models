package settingsapi

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/settingsfile"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/changes"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// teamKeys maps a team's body keys to the settings they declare (the names the pages and Team.API use).
var teamKeys = map[string]string{
	"emailMembers": operations.FieldEmailMembers, "email": operations.FieldEmail, "teamsChannel": operations.FieldChannel,
	"workflow": operations.FieldWorkflow, "slackChannel": operations.FieldSlack, "group": operations.FieldGroup, "contactPoint": operations.FieldContactPoint,
	"defaultModels": operations.FieldDefaultModels, "follows": operations.FieldFollows, "mentions": operations.FieldMentions,
}

// teamChange is the body as a change to apply (changes.ApplyTeam): the settings it names.
func teamChange(o settingsfile.TeamObject, b body, tp *settingsfile.TeamPlan) changes.TeamChange {
	c := changes.TeamChange{FromAPI: true}
	if b.keys["defaultModels"] {
		v := []string{}
		if tp.DefaultModels != nil {
			v = *tp.DefaultModels
		}
		c.DefaultModels = &v
	}
	if b.keys["mentions"] {
		ms := []card.Mention{}
		if tp.Mentions != nil {
			ms = changes.MentionsFrom(*tp.Mentions, nil) // an entry that can't be resolved is refused before, never kept
		}
		c.Mentions = &ms
	}
	if b.keys["teamsChannel"] {
		c.Channel = &o.TeamsChannel
	}
	if b.keys["workflow"] {
		c.Workflow = &o.Workflow
	}
	if b.keys["contactPoint"] {
		c.ContactPoint = &o.ContactPoint
	}
	if b.keys["slackChannel"] {
		c.Slack = &o.SlackChannel
	}
	if b.keys["group"] {
		c.Group = &o.Group
	}
	if b.keys["email"] {
		e := []string{}
		if o.Email != nil {
			e = *o.Email
		}
		c.Email = &e
	}
	if o.EmailMembers != nil {
		c.EmailMembers = o.EmailMembers
	}
	return c
}

func (a *API) putTeam(w http.ResponseWriter, r *http.Request) {
	name, lock := r.PathValue("name"), lockFlag(r)
	var obj settingsfile.TeamObject
	b, err := decode(r, &obj)
	if err != nil {
		reply.Fail(w, http.StatusBadRequest, err.Error())
		return
	}
	in, ok := a.read(w, r)
	if !ok {
		return
	}
	id, ok := teamID(in, name)
	if !ok {
		reply.Fail(w, http.StatusNotFound, "Grafana has no team named "+name+": create it first (Terraform: grafana_team).")
		return
	}
	name = teamName(in, id)
	a.forgetTeams(r, id)
	// The resolver makes the model names and the followed entities into IDs; the Workflow link is not its to read
	entry := settingsfile.TeamEntry{Name: name, TeamSettings: obj.TeamSettings}
	entry.Workflow = ""
	plan := settingsfile.Resolve(settingsfile.Entries{Teams: []settingsfile.Placed[settingsfile.TeamEntry]{{Entry: entry, At: where}}}, in)
	if p := notesProblem(plan.Notes, in.ModelsPartial); p != nil {
		p.Send(w)
		return
	}
	tp := plan.Teams[id]
	if tp == nil {
		reply.Fail(w, http.StatusInternalServerError, "The team's settings can't be resolved.")
		return
	}
	fols, p := a.resolveFollows(in, plan, obj.Follows, id, lock)
	if p != nil {
		p.Send(w)
		return
	}
	env := changes.TeamEnv{}
	if a.StateKeyErr != nil {
		env.StateKeyErr = a.StateKeyErr()
	}
	if b.keys["contactPoint"] && obj.ContactPoint != "" && a.ContactPoints != nil {
		names, err := a.ContactPoints(r.Context())
		if err != nil {
			reply.Fail(w, http.StatusBadGateway, "Can't check the contact point: "+err.Error())
			return
		}
		env.CheckContactPoints, env.ContactPoints = true, names
	}
	who := a.who(r)
	c := teamChange(obj, b, tp)
	// Which teams can receive cards counts the team's own new settings: read before the lock (it may ask Grafana)
	pre := a.Ops.Get()
	penv := env
	penv.Key = pre.Key()
	t0, _, err := changes.ApplyTeam(id, pre.Teams[id], c, penv, who)
	if err != nil {
		a.SaveFailed(w, err)
		return
	}
	pre.Teams = maps.Clone(pre.Teams)
	if pre.Teams == nil {
		pre.Teams = map[string]operations.Team{}
	}
	pre.Teams[id] = t0
	menv := changes.ModelEnv{CanReceive: pre.Destinations().CanReceive, ValidChannel: a.ValidChannel}
	var fkeys []string
	for _, f := range fols {
		fkeys = append(fkeys, f.key)
	}
	ents, err := a.prefetch(r, in, fkeys...)
	if err != nil {
		reply.Fail(w, http.StatusBadGateway, "Can't read the entities: "+err.Error())
		return
	}
	// The team's settings, its declaration and its follows are one change: a refusal of any leaves all as it was
	var res changes.TeamResult
	var logs [][2]string
	_, err = a.Ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		env.Key = cur.Key()
		t, rs, err := changes.ApplyTeam(id, cur.Teams[id], c, env, who)
		if err != nil {
			return cur, err
		}
		res = rs
		t.API = declared(b, teamKeys, lock)
		if cur.Teams == nil {
			cur.Teams = map[string]operations.Team{}
		}
		cur.Teams[id] = t
		if logs, err = applyFollows(&cur, id, name, fols, menv, who); err != nil {
			return cur, err
		}
		// What GET answers for it now, recorded with the change: no page save can come between the two
		obj, err := a.teamObject(ents, cur, in, id)
		if err != nil {
			return cur, err
		}
		t = cur.Teams[id]
		t.API.Norm = normOf(asMap(obj), t.API, teamKeys)
		cur.Teams[id] = t
		return cur, nil
	})
	if err != nil {
		a.SaveFailed(w, err)
		return
	}
	if res.What != "" {
		audit.LogChange(who, "team", id, res.What)
	}
	for _, l := range logs {
		audit.LogChange(who, "model", l[0], l[1])
	}
	a.drop(id, res)
	a.kick()
	a.sendTeam(w, r, id)
}

// drop forgets the last delivery result of a destination a change moved.
func (a *API) drop(id string, res changes.TeamResult) {
	if a.DropDelivery == nil {
		return
	}
	for kind, dropped := range map[string]bool{card.KindTeams: res.DropChannel, card.KindWorkflow: res.DropWorkflow, card.KindEmail: res.DropEmail, card.KindSlack: res.DropSlack} {
		if dropped {
			a.DropDelivery(id, kind)
		}
	}
}

func (a *API) getTeam(w http.ResponseWriter, r *http.Request) {
	a.sendTeam(w, r, "")
}

// sendTeam answers the team's object: the team of the request's name, or the one with that ID.
func (a *API) sendTeam(w http.ResponseWriter, r *http.Request, id string) {
	in, ok := a.read(w, r)
	if !ok {
		return
	}
	name := r.PathValue("name")
	if id == "" {
		var found bool
		if id, found = teamID(in, name); !found {
			reply.Fail(w, http.StatusNotFound, "Grafana has no team named "+name+".")
			return
		}
	}
	ops := a.Ops.Get()
	if ops.Teams[id].API == nil {
		reply.Fail(w, http.StatusNotFound, "The settings API doesn't manage team "+teamName(in, id)+".")
		return
	}
	obj, err := a.teamView(r, ops, in, id)
	if err != nil {
		reply.Fail(w, http.StatusBadGateway, err.Error())
		return
	}
	reply.SendJSON(w, http.StatusOK, obj)
}

// teamView is what GET answers for a team.
func (a *API) teamView(r *http.Request, ops operations.Ops, in settingsfile.Inputs, id string) (map[string]json.RawMessage, error) {
	cur, err := a.teamObject(a.live(r, in), ops, in, id)
	if err != nil {
		return nil, err
	}
	return shape(asMap(cur), ops.Teams[id].API, teamKeys), nil
}

func (a *API) deleteTeam(w http.ResponseWriter, r *http.Request) {
	in, ok := a.read(w, r)
	if !ok {
		return
	}
	id, found := teamID(in, r.PathValue("name"))
	if !found || a.Ops.Get().Teams[id].API == nil {
		reply.Fail(w, http.StatusNotFound, "The settings API doesn't manage team "+r.PathValue("name")+".")
		return
	}
	// Stop managing: the values stay, and the pages can change them again
	_, err := a.Ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		t := cur.Teams[id]
		t.API = nil
		cur.Teams[id] = t
		for key, m := range cur.Models {
			if row, ok := m.APIRows[id]; ok && row.Via == operations.ViaTeam {
				m.APIRows = withRow(m.APIRows, id, nil)
				cur.Models[key] = m
			}
		}
		return cur, nil
	})
	if err != nil {
		a.SaveFailed(w, err)
		return
	}
	audit.LogChange(a.who(r), "team", id, "no longer managed through the settings API")
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) listTeams(w http.ResponseWriter, r *http.Request) {
	in, ok := a.read(w, r)
	if !ok {
		return
	}
	ops := a.Ops.Get()
	out := []map[string]json.RawMessage{}
	for _, t := range in.Teams {
		if ops.Teams[t.ID].API == nil {
			continue
		}
		obj, err := a.teamView(r, ops, in, t.ID)
		if err != nil {
			reply.Fail(w, http.StatusBadGateway, err.Error())
			return
		}
		obj["name"], _ = json.Marshal(t.Name)
		out = append(out, obj)
	}
	slices.SortFunc(out, func(x, y map[string]json.RawMessage) int {
		return strings.Compare(strings.ToLower(string(x["name"])), strings.ToLower(string(y["name"])))
	})
	reply.SendJSON(w, http.StatusOK, out)
}
