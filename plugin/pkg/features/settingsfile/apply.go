package settingsfile

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/engine/settingsfile"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/changes"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// Apply makes the stored settings what the files declare, through the same apply functions the pages use
// (pkg/platform/changes), as the settings file. Only the instance that holds the state calls it. It is idempotent: a
// setting that already is what the file says writes nothing and stamps no lastChange. What can't be applied (a refusal
// of the rules) is left out and noted; the rest of the entry is applied.
func (f *File) Apply(ctx context.Context) {
	plan, ok := f.refresh(ctx)
	if !ok {
		return
	}
	var createNotes []settingsfile.Note
	if len(plan.Missing) > 0 {
		var made bool
		if made, createNotes = f.createTeams(ctx, plan.Missing); made {
			// The teams exist now: plan again, so what the file declares for them is applied in this round
			f.mu.Lock()
			f.resolvedAt = time.Time{}
			f.mu.Unlock()
			if plan, ok = f.refresh(ctx); !ok {
				return
			}
		}
	}
	f.mu.Lock()
	complete, teamsComplete := f.complete, f.teamsComplete
	f.mu.Unlock()
	var contactPoints []string
	contactPointsRead := false
	if f.ContactPoints != nil && planHasContactPoint(plan) {
		names, err := f.ContactPoints(ctx)
		contactPoints, contactPointsRead = names, err == nil
	}
	a := &applier{f: f, plan: plan, who: audit.Auditor{By: Actor, Now: f.now()}, complete: complete, teamsComplete: teamsComplete, cps: contactPoints, cpsRead: contactPointsRead}
	if complete {
		a.lift = f.judged(ctx, plan)
	}
	a.reset()
	a.notes = createNotes
	_, err := f.Ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		a.teams(&cur)
		return cur, nil
	})
	if err == nil {
		// Read after the teams were applied (a team's new channel counts), and outside the lock
		canReceive := f.Ops.Get().Destinations().CanReceive
		_, err = f.Ops.Change(func(cur operations.Ops) (operations.Ops, error) {
			a.models(&cur, canReceive)
			return cur, nil
		})
	}
	if err != nil {
		if err != state.ErrNotHolder && err != state.ErrReadOnly {
			log.DefaultLogger.Warn("Applying the settings file failed", "error", err)
		}
		return
	}
	f.mu.Lock()
	f.problems = a.notes
	f.mu.Unlock()
	for _, l := range a.logs {
		audit.LogChange(a.who, l[0], l[1], l[2])
	}
	if f.DropDelivery != nil {
		for _, d := range a.drops {
			f.DropDelivery(d[0], d[1])
		}
	}
	if len(a.logs) > 0 && f.Kick != nil {
		f.Kick()
	}
}

func planHasContactPoint(p settingsfile.Plan) bool {
	for _, t := range p.Teams {
		if t.ContactPoint != nil && *t.ContactPoint != "" {
			return true
		}
	}
	return false
}

// applier is one pass of Apply under the operations' lock.
type applier struct {
	f                       *File
	plan                    settingsfile.Plan
	who                     audit.Auditor
	complete, teamsComplete bool
	cps                     []string
	cpsRead                 bool
	// lift are the keys of the managed models no declaration names whose source listed completely (File.judged)
	lift map[string]bool

	notes []settingsfile.Note
	// logs are what changed ({kind, id, what}), drops the destinations whose last result is stale ({team, kind})
	logs, drops [][3]string
}

func (a *applier) reset() { a.notes, a.logs, a.drops = nil, nil, nil }

func (a *applier) warn(where, model, modelID, team, format string, args ...any) {
	n := settingsfile.NewNote("warning", where, fmt.Sprintf(format, args...))
	n.Model, n.ModelID, n.Team = model, modelID, team
	a.notes = append(a.notes, n)
}

func (a *applier) own(cur *operations.Ops) {
	if cur.Teams == nil {
		cur.Teams = map[string]operations.Team{}
	}
	if cur.Models == nil {
		cur.Models = map[string]operations.Model{}
	}
	cur.Teams, cur.Models = maps.Clone(cur.Teams), maps.Clone(cur.Models)
}

// teams is the first pass, under the operations' lock: the teams' settings, and the teams that are no longer declared
// stop being managed. Nothing here reads Grafana or the network: what needs it was read before the lock.
func (a *applier) teams(cur *operations.Ops) {
	a.own(cur)
	env := changes.TeamEnv{Key: cur.Key(), CheckContactPoints: a.cpsRead, ContactPoints: a.cps}
	if a.f.StateKeyErr != nil {
		env.StateKeyErr = a.f.StateKeyErr()
	}
	for _, id := range slices.SortedFunc(maps.Keys(a.plan.Teams), ownership.CompareIDs) {
		a.team(cur, id, a.plan.Teams[id], env)
	}
	if !a.teamsComplete {
		return
	}
	for id, t := range cur.Teams {
		if len(t.Managed) > 0 && a.plan.Teams[id] == nil {
			none := []string{}
			if next, _, err := changes.ApplyTeam(id, t, changes.TeamChange{Managed: &none}, env, a.who); err == nil {
				cur.Teams[id] = next
			}
		}
	}
}

// models is the second pass: the models' settings and subscriptions, with which teams can receive cards read after the
// first pass (it asks Grafana for the members of a team that emails them, so not under the lock), and the models that
// are no longer declared stop being managed.
func (a *applier) models(cur *operations.Ops, canReceive func(team string) bool) {
	a.own(cur)
	menv := changes.ModelEnv{CanReceive: canReceive, ValidChannel: a.f.ValidChannel}
	if menv.ValidChannel == nil {
		menv.ValidChannel = func(c string) (string, error) { return c, nil }
	}
	planned := map[string]bool{}
	for _, id := range slices.Sorted(maps.Keys(a.plan.Models)) {
		planned[ids.ModelKey(id)] = true
		a.model(cur, id, a.plan.Models[id], menv)
	}
	if !a.complete {
		return
	}
	for key, m := range cur.Models {
		if (len(m.Managed) > 0 || len(m.ManagedRows) > 0) && !planned[key] && a.lift[key] {
			if next, _, err := changes.ApplyModel(m, changes.ModelChange{Managed: &changes.ModelManaged{}}, menv, a.who); err == nil {
				cur.Models[key] = next
			}
		}
	}
}

type teamField struct {
	name   string
	change changes.TeamChange
}

func (a *applier) team(cur *operations.Ops, id string, tp *settingsfile.TeamPlan, env changes.TeamEnv) {
	before := cur.Teams[id]
	var fields []teamField
	var unread []string
	add := func(name string, c changes.TeamChange) { fields = append(fields, teamField{name, c}) }
	if tp.DefaultModels != nil {
		add(operations.FieldDefaultModels, changes.TeamChange{DefaultModels: tp.DefaultModels})
	}
	if tp.Channel != nil {
		add(operations.FieldChannel, changes.TeamChange{Channel: tp.Channel})
	}
	if tp.Workflow != nil {
		add(operations.FieldWorkflow, changes.TeamChange{Workflow: tp.Workflow, WorkflowFrom: tp.WorkflowFrom})
	}
	if tp.ContactPoint != nil {
		if env.CheckContactPoints {
			add(operations.FieldContactPoint, changes.TeamChange{ContactPoint: tp.ContactPoint})
		} else {
			a.warn(tp.At, "", "", tp.Name, "Team %q: the contact point is not applied: Grafana's contact points can't be read", tp.Name)
			unread = append(unread, operations.FieldContactPoint) // not judged this round: a lock it has stays
		}
	}
	if tp.Group != nil {
		add(operations.FieldGroup, changes.TeamChange{Group: tp.Group})
	}
	if tp.Mentions != nil {
		ms := changes.MentionsFrom(*tp.Mentions, before.Mentions)
		add(operations.FieldMentions, changes.TeamChange{Mentions: &ms})
	}
	if tp.Email != nil {
		add(operations.FieldEmail, changes.TeamChange{Email: tp.Email})
	}
	if tp.EmailMembers != nil {
		add(operations.FieldEmailMembers, changes.TeamChange{EmailMembers: tp.EmailMembers})
	}
	if tp.Slack != nil {
		add(operations.FieldSlack, changes.TeamChange{Slack: tp.Slack})
	}
	t, managed := before, []string{}
	for _, fl := range fields {
		c := fl.change
		keep := slices.Clone(t.Managed)
		c.Managed = &keep
		next, res, err := changes.ApplyTeam(id, t, c, env, a.who)
		if err != nil {
			a.warn(tp.At, "", "", tp.Name, "Team %q: %s is not applied: %v", tp.Name, fl.name, err)
			continue
		}
		t = next
		managed = append(managed, fl.name)
		if res.What != "" {
			a.logs = append(a.logs, [3]string{"team", id, res.What})
		}
		for kind, dropped := range map[string]bool{card.KindTeams: res.DropChannel, card.KindWorkflow: res.DropWorkflow, card.KindEmail: res.DropEmail, card.KindSlack: res.DropSlack} {
			if dropped {
				a.drops = append(a.drops, [3]string{id, kind})
			}
		}
	}
	// While the round isn't complete (a file has an error), or for a setting that couldn't be judged, a lock it has stays
	for _, f := range unread {
		if operations.IsManaged(before.Managed, f) {
			managed = append(managed, f)
		}
	}
	if !a.teamsComplete {
		managed = append(managed, before.Managed...)
	}
	managed = sortedSet(managed)
	final := changes.TeamChange{Managed: &managed}
	if slices.Contains(managed, operations.FieldWorkflow) {
		final.WorkflowFrom = tp.WorkflowFrom
	}
	if next, _, err := changes.ApplyTeam(id, t, final, env, a.who); err == nil {
		t = next
	}
	if !reflect.DeepEqual(t, before) {
		cur.Teams[id] = t
	}
}

func (a *applier) model(cur *operations.Ops, id string, mp *settingsfile.ModelPlan, env changes.ModelEnv) {
	key := ids.ModelKey(id)
	before := cur.Models[key]
	m := before
	managed := changes.ModelManaged{Fields: []string{}, Rows: []string{}}
	// try applies one change; the managed lists are set with it, so the file's own change is never refused
	try := func(what string, c changes.ModelChange) bool {
		keep := changes.ModelManaged{Fields: slices.Clone(m.Managed), Rows: slices.Clone(m.ManagedRows)}
		c.Managed = &keep
		next, text, err := changes.ApplyModel(m, c, env, a.who)
		if err != nil {
			a.warn(mp.At, mp.Name, id, "", "%s is not applied: %v", what, err)
			return false
		}
		m = next
		if text != "" {
			a.logs = append(a.logs, [3]string{"model", id, text})
		}
		return true
	}
	if mp.Notifications != nil && try("notifications", changes.ModelChange{Notifications: mp.Notifications}) {
		managed.Fields = append(managed.Fields, operations.FieldNotifications)
	}
	if mp.AlertsSource != nil && try("alerts source", changes.ModelChange{AlertsSource: mp.AlertsSource}) {
		managed.Fields = append(managed.Fields, operations.FieldAlertsSource)
	}
	for _, team := range slices.SortedFunc(maps.Keys(mp.Rows), ownership.CompareIDs) {
		r := mp.Rows[team]
		sub := ownership.Subscription{Kind: r.Kind, Entities: r.Entities, All: r.All, Filter: r.Filter, Channel: r.Channel}
		if try("the subscription of team "+team, changes.ModelChange{Subscriptions: []changes.SubscriptionChange{{Team: team, Value: &sub}}}) {
			managed.Rows = append(managed.Rows, team)
		}
	}
	if mp.Owner != nil {
		next, text, err := changes.ApplyOwner(m, changes.OwnerChange{Action: changes.OwnerSet, Team: *mp.Owner, TeamName: mp.OwnerName, FromFile: true}, a.who)
		if err != nil {
			a.warn(mp.At, mp.Name, id, "", "The owner is not applied: %v", err)
		} else {
			m = next
			managed.Fields = append(managed.Fields, operations.FieldOwner)
			if text != "" {
				a.logs = append(a.logs, [3]string{"model", id, text})
			}
		}
	}
	// While the round isn't complete (a file has an error, or declared entities couldn't be read), a lock it has stays
	if !a.complete {
		managed.Fields = append(managed.Fields, before.Managed...)
		managed.Rows = append(managed.Rows, before.ManagedRows...)
	}
	managed.Fields, managed.Rows = sortedSet(managed.Fields), sortedSet(managed.Rows)
	if next, _, err := changes.ApplyModel(m, changes.ModelChange{Managed: &managed}, env, a.who); err == nil {
		m = next
	}
	if !reflect.DeepEqual(m, before) {
		cur.Models[key] = m
	}
}

// sortedSet is the values once each, in order (a lock list is a set, kept in one order so it never churns).
func sortedSet(in []string) []string {
	out := slices.Clone(in)
	slices.Sort(out)
	return slices.Compact(out)
}
