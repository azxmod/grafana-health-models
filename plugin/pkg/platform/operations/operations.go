package operations

import (
	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/platform/seal"
)

// Ops are the operations as the state and the resource have them (src/settings.ts Operations): what people decide
// and change while running the plugin, kept in the state (pkg/engine/state), not in the app plugin's jsonData. The
// Configuration page reads and saves them through GET /operations; the datasource reads them through GET /operations
// as its service account; the notifier reads them on each use. Without a state they are the process's (lost on a
// restart); an empty or missing field is its default.
type Ops struct {
	// Models are the models' settings and ownership by model key (model.go); the model page's PUT model?id= and POST model/owner change them
	Models map[string]Model `json:"models,omitempty"`
	// Teams are the team settings by Grafana team ID (team.go); the
	// owner page's PUT teams/{id} changes them
	Teams map[string]Team `json:"teams,omitempty"`
	// Catalogs are the organization's changes to the resource type catalogs by name (catalog.go); the
	// Resource types page changes them through PUT, POST upload and DELETE resource-types/{name}
	Catalogs map[string]Catalog `json:"catalogs,omitempty"`
	// Tenants are the names people gave the tenants, by tenant key (tenant.go); the Tenants tab changes them
	// through PUT tenants?key=&rev=
	Tenants map[string]Tenant `json:"tenants,omitempty"`
	// CustomModels are the custom models made through the API, by name (custommodel.go). Never in GET /operations:
	// the custom models' resources serve them
	CustomModels map[string]CustomModel `json:"-"`

	// key opens the teams' Workflow links; unreadable hears of a team whose link it can't open (the store warns once)
	key        seal.Key
	unreadable func(team string)
	// emailChannel says the plugin can send email (SMTP is set): a team that emails its members then has an email
	// destination without addresses of its own
	emailChannel bool
	// membersReach says whether a member of the team has an email address to send to (nil: yes); read for a team that
	// emails its members and lists no address
	membersReach func(team string) bool
	// revs are the revisions of the documents these were read from, by kind and key (the pages send them back)
	revs Revs
}

// ForNotifier is what the notifier follows of them.
func (o Ops) ForNotifier() notify.Operations {
	d := o.Destinations()
	return notify.Operations{Notifications: true, Teams: o.TeamsForNotifier(), ModelOff: o.OffModel,
		Route: func(modelID, entity string) []string {
			var ids []string
			for _, r := range ownership.Route(o.ModelOf(modelID).Model, d, entity) {
				ids = append(ids, r.Team)
			}
			return ids
		},
		Owners: func() []string { return o.ownersOfAll() },
		Targets: func(modelID, entity string) map[string]map[string]string {
			out := map[string]map[string]string{}
			for _, r := range ownership.Route(o.ModelOf(modelID).Model, d, entity) {
				out[r.Team] = r.Targets
			}
			return out
		},
		Channels: func(team string) []string {
			var out []string
			for _, m := range o.Models {
				if s, ok := m.Subscriptions[team]; ok && s.Channel != "" {
					out = append(out, s.Channel)
				}
			}
			return out
		},
		FollowChannels: func() []string { return o.followOnlyChannels() },
		Copies: func(modelID, entity string) []ownership.Copy {
			return ownership.Copies(o.ModelOf(modelID).Model, d, entity)
		},
		OwnerCard: func(modelID, entity string) string {
			for _, r := range ownership.Route(o.ModelOf(modelID).Model, d, entity) {
				if r.Owner {
					return r.Team
				}
			}
			return ""
		},
		OwnerTeam: func(modelID string) string { return o.ModelOf(modelID).Owner },
		Owner:     func(modelID string) string { return o.ModelOf(modelID).Owner }}
}

// followOnlyChannels are the channels only Following copies go to: a Following subscription's own channel, and the channel
// of a team that owns nothing and acts on nothing.
func (o Ops) followOnlyChannels() []string {
	cards := map[string]bool{}
	for _, m := range o.Models {
		if m.Owner != "" {
			cards[m.Owner] = true
		}
		for _, t := range m.ActTeams() {
			cards[t] = true
		}
	}
	var out []string
	for _, m := range o.Models {
		for team, s := range m.Subscriptions {
			switch {
			case s.Kind != ownership.KindFollowing:
			case s.Channel != "":
				out = append(out, s.Channel)
			case !cards[team] && o.Teams[team].Channel != "":
				out = append(out, o.Teams[team].Channel)
			}
		}
	}
	return out
}

// ownersOfAll are the IDs of the teams that own any model.
func (o Ops) ownersOfAll() []string {
	models := map[string]ownership.Model{}
	for k, m := range o.Models {
		models[k] = m.Model
	}
	return ownership.Owners(models)
}

// Shown is the operations as GET /operations answers them, to everyone: the teams without their Workflow links.
func (o Ops) Shown() Shown {
	s := Shown{Ops: o, Teams: map[string]TeamShown{}}
	for id, t := range o.Teams {
		s.Teams[id] = t.Shown(o.key, id, o.MembersOK(id))
	}
	return s
}

// Shown is the operations with the teams as shown.
type Shown struct {
	Ops
	Teams map[string]TeamShown `json:"teams,omitempty"`
}

// Rev is the revision of a document (kind: state.KindModel, KindTeam, KindCatalog or KindTenant); 0: not stored.
func (o Ops) Rev(kind, key string) int64 { return o.revs[kind][key] }

// Key is the key that opens the teams' Workflow links (nil: none).
func (o Ops) Key() seal.Key { return o.key }
