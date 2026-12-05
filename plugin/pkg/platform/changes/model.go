package changes

import (
	"maps"
	"reflect"

	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// ModelEnv is what a change to a model is checked against that the caller knows.
type ModelEnv struct {
	// CanReceive says whether a team has somewhere to receive cards (operations.Ops.Destinations().CanReceive)
	CanReceive func(team string) bool
	// ValidChannel is the Teams channel ID of a channel override, "" for none, an error for anything else
	ValidChannel func(channel string) (string, error)
}

// ModelChange is what to set on a model's settings; a nil part leaves the stored one.
type ModelChange struct {
	AlertsSource  *string
	Notifications *bool
	// Subscriptions set or end teams' subscriptions
	Subscriptions []SubscriptionChange
	// Managed is set by the settings file only: what it declares for the model, stored with the document. Nil is a
	// page's or the API's change, which is refused when it changes a managed setting or subscription.
	Managed *ModelManaged
	// FromAPI is the settings API's change: refused by the file's lock like a page's, not by the API's own
	FromAPI bool
}

// ModelManaged is what the settings file declares for a model: its settings (the operations.Field* names, owner
// included) and the teams whose subscription it sets.
type ModelManaged struct {
	Fields, Rows []string
}

// SubscriptionChange sets one team's subscription (Value), or ends it (Value nil).
type SubscriptionChange struct {
	Team  string
	Value *ownership.Subscription
}

// ApplyModel is the rules of a change to a model's settings and subscriptions: the one place they live, whoever asks.
// It returns the model as it is after the change with its lastChange stamped when something changed, and what changed in
// words ("" when nothing). An error is a refusal (reply.Invalid).
func ApplyModel(before operations.Model, c ModelChange, env ModelEnv, who audit.Auditor) (operations.Model, string, error) {
	m := before
	if c.AlertsSource != nil {
		m.AlertsSource = *c.AlertsSource
	}
	m = m.Clean()
	if c.Notifications != nil {
		m.Model = m.SwitchNotifications(*c.Notifications)
	}
	if len(c.Subscriptions) > 0 {
		subs := maps.Clone(m.Subscriptions)
		if subs == nil {
			subs = map[string]ownership.Subscription{}
		}
		for _, e := range c.Subscriptions {
			if e.Value == nil {
				delete(subs, e.Team)
				continue
			}
			row := *e.Value
			var err error
			if row.Channel, err = env.ValidChannel(row.Channel); err != nil {
				return before, "", reply.Invalid(err.Error())
			}
			subs[e.Team] = row
		}
		var err error
		if m.Model, err = m.SetSubscriptions(subs, env.CanReceive, who.Now); err != nil {
			return before, "", reply.Invalid(err.Error())
		}
	}
	if c.Managed == nil {
		changed := changedModelFields(before, m)
		if err := refuseManaged("model", before.Managed, changed); err != nil {
			return before, "", err
		}
		if !c.FromAPI {
			if err := refuseLocked("model", before.API, changed); err != nil {
				return before, "", err
			}
		}
		for _, e := range c.Subscriptions {
			// A row that comes out as it was is no change, whoever sets it
			if ownership.SameRow(operations.RowOf(before, e.Team), operations.RowOf(m, e.Team)) {
				continue
			}
			if err := refuseRow(before, e.Team, c.FromAPI); err != nil {
				return before, "", err
			}
		}
	} else {
		m.Managed, m.ManagedRows = nilIfEmpty(c.Managed.Fields), nilIfEmpty(c.Managed.Rows)
	}
	what := ModelChangeText(before, m)
	m.Model = m.Changed(who.By, what, who.Now)
	return m, what, nil
}

// FollowChange is a team following a model: its Following subscription set (Subscription) or ended (nil).
type FollowChange struct {
	// TeamName is the team's name for the change text
	TeamName     string
	Subscription *ownership.Subscription
	// FromAPI is the settings API's change (see ModelChange.FromAPI)
	FromAPI bool
}

// ApplyFollow is the rules of a team following a model, on the model as it is now: only a Following subscription is
// the team's to change (an Assigned one is the model owner's). It returns the model and what changed ("" when nothing).
func ApplyFollow(team string, before operations.Model, c FollowChange, env ModelEnv, who audit.Auditor) (operations.Model, string, error) {
	m := before
	// The same row again (or no row to end) is no change, whoever sets it
	unchanged := (c.Subscription == nil && operations.RowOf(before, team) == nil)
	if c.Subscription != nil {
		next := *c.Subscription
		next.Kind = ownership.KindFollowing
		unchanged = ownership.SameRow(operations.RowOf(before, team), &next)
	}
	if !unchanged {
		if err := refuseRow(before, team, c.FromAPI); err != nil {
			return before, "", err
		}
	}
	old, had := m.Subscriptions[team]
	if had && old.Kind != ownership.KindFollowing {
		return before, "", reply.Forbidden("The model's owner subscribed the team to act on it; the owner's admins change that in the model's settings.")
	}
	subs := maps.Clone(m.Subscriptions)
	if subs == nil {
		subs = map[string]ownership.Subscription{}
	}
	if c.Subscription == nil {
		delete(subs, team)
	} else {
		sub := *c.Subscription
		sub.Kind = ownership.KindFollowing
		var err error
		if sub.Channel, err = env.ValidChannel(sub.Channel); err != nil {
			return before, "", reply.Invalid(err.Error())
		}
		subs[team] = sub
	}
	var err error
	if m.Model, err = m.SetSubscriptions(subs, env.CanReceive, who.Now); err != nil {
		return before, "", reply.Invalid(err.Error())
	}
	// SetSubscriptions leaves out a team with nothing to follow: that is ending it
	_, has := m.Subscriptions[team]
	what := ""
	switch {
	case c.Subscription != nil && !has:
		return before, "", reply.Invalid("Pick All entities or at least one entity to follow.")
	case has && (!had || !before.Subscriptions[team].At.Equal(m.Subscriptions[team].At)):
		what = c.TeamName + " follows"
	case had && !has:
		what = c.TeamName + " stopped following"
	}
	m.Model = m.Changed(who.By, what, who.Now)
	return m, what, nil
}

// changedModelFields are the managed-able settings a change changed (the owner is ApplyOwner's).
func changedModelFields(before, after operations.Model) []string {
	var out []string
	if before.AlertsSource != after.AlertsSource {
		out = append(out, operations.FieldAlertsSource)
	}
	if onOff(before.Notifications) != onOff(after.Notifications) {
		out = append(out, operations.FieldNotifications)
	}
	return out
}

// refuseRow is the refusal (423) of a change to the subscription of a team the settings file sets, or the settings API
// locked (not to the API's own change).
func refuseRow(m operations.Model, team string, fromAPI bool) error {
	if operations.IsManaged(m.ManagedRows, team) {
		return reply.Managed("The settings file sets this team's subscription to the model: change it in the file, not here.")
	}
	if !fromAPI && m.APIRows[team].Locked {
		return reply.Managed("The settings API locked this team's subscription to the model: change it through the API, not here.")
	}
	return nil
}

// ModelChangeText says what a change did to the model, "" when nothing.
func ModelChangeText(before, after operations.Model) string {
	var alerts, notif, subs string
	if before.AlertsSource != after.AlertsSource {
		alerts = "alerts source " + map[bool]string{true: "grafana", false: "azure"}[after.AlertsSource == "grafana"]
	}
	if onOff(before.Notifications) != onOff(after.Notifications) {
		notif = "notifications " + onOff(after.Notifications)
	}
	if !reflect.DeepEqual(before.Subscriptions, after.Subscriptions) {
		subs = "subscriptions"
	}
	return audit.JoinWhat(notif, alerts, subs)
}

func onOff(b *bool) string {
	if b != nil && *b {
		return "on"
	}
	return "off"
}
