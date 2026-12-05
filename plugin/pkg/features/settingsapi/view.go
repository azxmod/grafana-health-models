package settingsapi

import (
	"net/http"
	"slices"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/engine/settingsfile"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// The objects as GET answers them: the settings the API declared for the object, read from the stored document as it is
// now (so a change on a page shows as a difference), in the form a PUT takes. Nothing else: no revision, no setting the
// API didn't declare, never the Workflow link.

// listedByKey is the listed model whose operations key is key.
func listedByKey(in settingsfile.Inputs, key string) (settingsfile.Listed, bool) {
	for _, m := range in.Models {
		if ids.ModelKey(m.ID) == key {
			return m, true
		}
	}
	return settingsfile.Listed{}, false
}

// entitiesOf gives a model's entities by its operations key. A GET reads them live (live); a PUT reads them before it takes
// the operations' lock (prefetch), so what GET will answer can be recorded inside the same change.
type entitiesOf func(key string) (settingsfile.EntityList, error)

// live reads a model's entities when asked ({} for a model no source lists: its entities show as IDs).
func (a *API) live(r *http.Request, in settingsfile.Inputs) entitiesOf {
	return func(key string) (settingsfile.EntityList, error) {
		m, ok := listedByKey(in, key)
		if !ok {
			return settingsfile.EntityList{}, nil
		}
		return a.Names.EntityList(r.Context(), m.ID)
	}
}

// prefetch reads the entities of the models now, and answers from what it read.
func (a *API) prefetch(r *http.Request, in settingsfile.Inputs, keys ...string) (entitiesOf, error) {
	read := map[string]settingsfile.EntityList{}
	for _, key := range keys {
		el, err := a.live(r, in)(key)
		if err != nil {
			return nil, err
		}
		read[key] = el
	}
	return func(key string) (settingsfile.EntityList, error) { return read[key], nil }, nil
}

// teamObject is the team's declared settings.
func (a *API) teamObject(ents entitiesOf, ops operations.Ops, in settingsfile.Inputs, id string) (settingsfile.TeamObject, error) {
	t := ops.Teams[id]
	has := t.API.Has
	var o settingsfile.TeamObject
	if has(operations.FieldEmailMembers) {
		v := t.MembersEmailed()
		o.EmailMembers = &v
	}
	if has(operations.FieldEmail) {
		e := slices.Clone(t.Email)
		if e == nil {
			e = []string{}
		}
		o.Email = &e
	}
	if has(operations.FieldChannel) {
		o.TeamsChannel = t.Channel
	}
	if has(operations.FieldWorkflow) {
		// Never the link: its host and first path segment, so a caller can see one is set
		if t.Workflow != "" {
			o.Workflow = t.WorkflowHint
			if o.Workflow == "" {
				o.Workflow = "(set)"
			}
		}
	}
	if has(operations.FieldSlack) {
		o.SlackChannel = t.Slack
	}
	if has(operations.FieldGroup) {
		o.Group = t.Group
	}
	if has(operations.FieldContactPoint) {
		o.ContactPoint = t.ContactPoint
	}
	if has(operations.FieldDefaultModels) && len(t.DefaultModels) > 0 {
		// Every stored model keeps its place: one the list doesn't have now (its source is down) is answered as the
		// ID, so a GET never shortens or reorders the list
		names := make([]string, len(t.DefaultModels))
		for i, id := range t.DefaultModels {
			names[i] = id
			if m, ok := listedByKey(in, ids.ModelKey(id)); ok {
				names[i] = m.Name
			}
		}
		o.DefaultModels = names
	}
	if has(operations.FieldMentions) {
		list := []settingsfile.MentionEntry{}
		for _, m := range t.Mentions {
			e := settingsfile.MentionEntry{Tag: m.Name, Match: m.Match, Unhealthy: m.Rules["Unhealthy"], Degraded: m.Rules["Degraded"]}
			if m.Chat == card.ChatSlack {
				e.Chat = "slack"
			}
			for _, id := range m.Models {
				name := id
				if lm, ok := listedByKey(in, ids.ModelKey(id)); ok {
					name = lm.Name
				}
				e.Models = append(e.Models, settingsfile.MentionModel{Name: name})
			}
			list = append(list, e)
		}
		o.Mentions = &list
	}
	if has(operations.FieldFollows) {
		var rows []operations.APIRow
		var keys []string
		for key, m := range ops.Models {
			if row, ok := m.APIRows[id]; ok && row.Via == operations.ViaTeam {
				rows, keys = append(rows, row), append(keys, key)
			}
		}
		idx := make([]int, len(rows))
		for i := range idx {
			idx[i] = i
		}
		slices.SortFunc(idx, func(x, y int) int { return rows[x].Pos - rows[y].Pos })
		o.Follows = []settingsfile.FollowEntry{}
		for _, i := range idx {
			m := ops.Models[keys[i]]
			sub := m.Subscriptions[id]
			ref := rows[i].Model
			if ref == nil {
				continue
			}
			f := settingsfile.FollowEntry{Model: ref.Name, Narrow: settingsfile.Narrow{Tenant: ref.Tenant, Subscription: ref.Subscription, ResourceGroup: ref.ResourceGroup, Source: ref.Source},
				Filter: orAll(sub.Filter)}
			ents, err := entitiesFor(ents, keys[i], sub, rows[i].Order)
			if err != nil {
				return o, err
			}
			f.Entities = ents
			f.Channel = sub.Channel
			o.Follows = append(o.Follows, f)
		}
	}
	return o, nil
}

func orAll(filter string) string {
	if filter == "" {
		return ownership.FilterAll
	}
	return filter
}

// entities is a stored subscription's entities as a body names them: all, or the entities by name as the model shows them.
func entitiesFor(ents entitiesOf, key string, sub ownership.Subscription, order []string) (*settingsfile.Entities, error) {
	if sub.All {
		return &settingsfile.Entities{All: true}, nil
	}
	el, err := ents(key)
	if err != nil {
		return nil, err
	}
	if sub.Kind == ownership.KindAssigned && len(sub.Entities) == len(el.All) && sameSet(sub.Entities, el.All) {
		return &settingsfile.Entities{All: true}, nil
	}
	list := sub.Entities
	if sameSet(order, list) {
		list = order
	}
	names := make([]string, 0, len(list))
	for _, id := range list {
		n := el.Names[id]
		if n == "" {
			n = id
		}
		names = append(names, n)
	}
	return &settingsfile.Entities{Names: names}, nil
}

func sameSet(a, b []string) bool {
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}

// modelObject is the model's declared settings.
func (a *API) modelObject(ents entitiesOf, ops operations.Ops, in settingsfile.Inputs, key string) (settingsfile.ModelSettings, error) {
	m := ops.Models[key]
	has := m.API.Has
	var o settingsfile.ModelSettings
	if has(operations.FieldOwner) && m.Owner != "" {
		o.Owner = teamName(in, m.Owner)
	}
	if has(operations.FieldNotifications) {
		v := m.Posting()
		o.Notifications = &v
	}
	if has(operations.FieldAlertsSource) {
		o.AlertsSource = "azure"
		if m.AlertsSource == "grafana" {
			o.AlertsSource = "grafana"
		}
	}
	if has(operations.FieldTeams) {
		type row struct {
			team string
			row  operations.APIRow
		}
		var rows []row
		for team, ar := range m.APIRows {
			if ar.Via == operations.ViaModel {
				rows = append(rows, row{team, ar})
			}
		}
		slices.SortFunc(rows, func(x, y row) int { return x.row.Pos - y.row.Pos })
		o.Teams = []settingsfile.ModelTeam{}
		for _, rw := range rows {
			sub := m.Subscriptions[rw.team]
			ents, err := entitiesFor(ents, key, sub, rw.row.Order)
			if err != nil {
				return o, err
			}
			t := settingsfile.ModelTeam{Team: teamName(in, rw.team), Channel: sub.Channel}
			if sub.Kind == ownership.KindFollowing {
				t.Follows, t.Filter = ents, orAll(sub.Filter)
			} else {
				t.ActsOn = ents
			}
			o.Teams = append(o.Teams, t)
		}
	}
	return o, nil
}

// refOf is the model as its PUT named it.
func refOf(name string, n settingsfile.Narrow) *operations.ModelRef {
	return &operations.ModelRef{Name: strings.TrimSpace(name), Tenant: n.Tenant, Subscription: n.Subscription, ResourceGroup: n.ResourceGroup, Source: n.Source}
}
