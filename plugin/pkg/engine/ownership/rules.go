package ownership

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

var (
	// ErrOwned is a take of a model that has an owner.
	ErrOwned = errors.New("the model already has an owner")
)

// NoDestinationError is a team subscribed that has no channel or Workflow link to receive cards.
type NoDestinationError struct{ Team string }

func (e NoDestinationError) Error() string {
	return fmt.Sprintf("team %s has no Teams channel or Workflow link, so it can't be subscribed; set one in its team settings first", e.Team)
}

// Take makes the team the owner of an unowned model (the team's admins do it; first come). The same team again is
// no change. The notifications switch stays as it is.
func (m Model) Take(team string) (Model, error) {
	switch {
	case team == "":
		return m, errors.New("no team to take the model for")
	case m.Owner == team:
		return m, nil
	case m.Owner != "":
		return m, ErrOwned
	}
	m.Owner = team
	return m, nil
}

// Release makes the model unowned: the subscriptions and the notifications switch stay. It is also an Admin's reset
// and what the owner team being deleted does.
func (m Model) Release() Model {
	m.Owner = ""
	return m
}

// Set makes the team the owner (an Admin does it, whoever owns the model now); the settings, the notifications
// switch and the subscriptions stay. The current owner again is no change; a new owner of nothing ("") is Release.
func (m Model) Set(team string) Model {
	if team == "" {
		return m.Release()
	}
	if m.Owner == team {
		return m
	}
	m.Owner = team
	return m
}

// SwitchNotifications turns the model's cards on or off, with or without an owner.
func (m Model) SwitchNotifications(on bool) Model {
	m.Notifications = &on
	return m
}

// SetSubscriptions replaces the subscriptions: entities trimmed, each once and sorted, teams with none left out (a
// Following subscription may instead cover the model: All). A Following subscription has a filter (all when empty),
// either kind an optional channel. A team that wasn't subscribed before, or changes kind, must be able to receive
// (canReceive); one that already was stays even if it lost its channel (the pages flag it). A subscription that
// didn't change keeps its time; the others get now.
func (m Model) SetSubscriptions(in map[string]Subscription, canReceive func(team string) bool, now time.Time) (Model, error) {
	out := map[string]Subscription{}
	for team, sub := range in {
		team = strings.TrimSpace(team)
		var clean []string
		for _, e := range sub.Entities {
			if e = strings.TrimSpace(e); e != "" && !slices.Contains(clean, e) {
				clean = append(clean, e)
			}
		}
		kind := sub.Kind
		if kind == "" {
			kind = KindAssigned
		}
		if kind != KindAssigned && kind != KindFollowing {
			return m, fmt.Errorf("a subscription is %q or %q, not %q", KindAssigned, KindFollowing, kind)
		}
		all := kind == KindFollowing && sub.All
		if all {
			clean = nil
		}
		if team == "" || (len(clean) == 0 && !all) {
			continue
		}
		slices.Sort(clean)
		next := Subscription{Kind: kind, Entities: clean, All: all, Channel: strings.TrimSpace(sub.Channel)}
		if kind == KindFollowing {
			next.Filter = strings.ToLower(strings.TrimSpace(sub.Filter))
			switch next.Filter {
			case "", FilterAll:
				next.Filter = FilterAll
			case FilterUnhealthy, FilterCommitments:
			default:
				return m, fmt.Errorf("a Following filter is %q, %q or %q, not %q", FilterAll, FilterUnhealthy, FilterCommitments, sub.Filter)
			}
		}
		old, was := m.Subscriptions[team]
		if (!was || old.Kind != kind) && canReceive != nil && !canReceive(team) {
			return m, NoDestinationError{Team: team}
		}
		next.At = old.At
		if !was || !old.same(next) {
			next.At = now.UTC()
		}
		out[team] = next
	}
	m.Subscriptions = out
	if len(out) == 0 {
		m.Subscriptions = nil
	}
	return m, nil
}

// WithoutTeam is the model once Grafana no longer has the team: its subscription goes, and if it was the
// owner the model is released. changed says whether anything was.
func (m Model) WithoutTeam(team string) (_ Model, changed bool) {
	if _, ok := m.Subscriptions[team]; ok {
		m.Subscriptions = maps.Clone(m.Subscriptions)
		delete(m.Subscriptions, team)
		if len(m.Subscriptions) == 0 {
			m.Subscriptions = nil
		}
		changed = true
	}
	if m.Owner == team {
		return m.Release(), true
	}
	return m, changed
}
