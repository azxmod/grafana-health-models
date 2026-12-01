package ownership

import (
	"errors"
	"testing"
	"time"
)

// Only an Assigned subscription routes a card; a Following one never changes who gets a card.
func TestRouteFollowsActSubscriptionsOnly(t *testing.T) {
	d := Destinations{"1": {"teams": "19:a"}, "2": {"teams": "19:b"}, "3": {"teams": "19:c"}}
	m := Model{Owner: "1", Subscriptions: map[string]Subscription{
		"2": {Kind: KindAssigned, Entities: []string{"cache"}},
		"3": {Kind: KindFollowing, Entities: []string{"cache"}},
	}}
	if got := ids(Route(m, d, "cache")); got != "1,2" {
		t.Errorf("cache goes to %s, want the owner and the Assigned team", got)
	}
	if got := ids(Route(m, d, "web")); got != "1" {
		t.Errorf("web goes to %s, want the owner", got)
	}
	if got := m.ActTeams(); len(got) != 1 || got[0] != "2" {
		t.Errorf("act teams %v", got)
	}
}

// Changing a subscription stamps its time, leaving it keeps it.
func TestSetSubscriptionsStampsChanges(t *testing.T) {
	t0 := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Hour)
	all := func(string) bool { return true }
	m, err := Model{}.SetSubscriptions(map[string]Subscription{"2": {Entities: []string{"a"}}}, all, t0)
	if err != nil || m.Subscriptions["2"].Kind != KindAssigned || !m.Subscriptions["2"].At.Equal(t0) {
		t.Fatalf("%+v %v", m, err)
	}
	same, _ := m.SetSubscriptions(map[string]Subscription{"2": {Kind: KindAssigned, Entities: []string{"a"}}}, all, t1)
	if !same.Subscriptions["2"].At.Equal(t0) {
		t.Errorf("an unchanged subscription got a new time: %v", same.Subscriptions["2"].At)
	}
	changed, _ := m.SetSubscriptions(map[string]Subscription{"2": {Kind: KindAssigned, Entities: []string{"a", "b"}}}, all, t1)
	if !changed.Subscriptions["2"].At.Equal(t1) {
		t.Errorf("a changed subscription kept its time: %v", changed.Subscriptions["2"].At)
	}
}

// A Following subscription is created for a team that can receive, covers entities or the model, has a filter, and
// leaves the routing alone.
func TestFollowSubscriptions(t *testing.T) {
	t0 := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	d := Destinations{"1": {"teams": "19:a"}, "2": {"teams": "19:b"}, "3": {"teams": "19:c"}, "4": {"teams": "19:d"}}
	can := func(team string) bool { return team != "9" }
	m, err := Model{Owner: "1"}.SetSubscriptions(map[string]Subscription{
		"2": {Kind: KindFollowing, All: true, Entities: []string{"x"}, Filter: " Unhealthy "},
		"3": {Kind: KindFollowing, Entities: []string{"cache", "cache", " "}},
		"4": {Kind: KindAssigned, Entities: []string{"cache"}, Channel: " 19:override "},
	}, can, t0)
	if err != nil {
		t.Fatal(err)
	}
	if s := m.Subscriptions["2"]; !s.All || s.Entities != nil || s.Filter != FilterUnhealthy || !s.At.Equal(t0) {
		t.Errorf("Model follow: %+v", s)
	}
	if s := m.Subscriptions["3"]; s.All || len(s.Entities) != 1 || s.Filter != FilterAll {
		t.Errorf("entity follow: %+v", s)
	}
	if got := ids(Route(m, d, "cache")); got != "1,4" {
		t.Errorf("cache is routed to %s; Following must not change the routing", got)
	}
	if r := Route(m, d, "cache"); r[1].Targets["teams"] != "19:override" {
		t.Errorf("the Assigned team's channel override: %v", r[1].Targets)
	}
	if got := ids(Route(m, d, "web")); got != "1" {
		t.Errorf("web is routed to %s, want the owner", got)
	}
	var copies []string
	for _, c := range Copies(m, d, "cache") {
		copies = append(copies, c.Team+"/"+c.Filter)
	}
	if len(copies) != 2 || copies[0] != "2/unhealthy" || copies[1] != "3/all" {
		t.Errorf("copies of cache: %v", copies)
	}
	if got := Copies(m, d, "web"); len(got) != 1 || got[0].Team != "2" {
		t.Errorf("copies of web: %v", got)
	}
	if got := Copies(m, d, ""); len(got) != 1 || got[0].Team != "2" {
		t.Errorf("copies of the model itself: %v", got)
	}
	if _, err := m.SetSubscriptions(map[string]Subscription{"9": {Kind: KindFollowing, All: true}}, can, t0); !errors.As(err, new(NoDestinationError)) {
		t.Errorf("a team without a channel followed: %v", err)
	}
	if _, err := m.SetSubscriptions(map[string]Subscription{"2": {Kind: KindFollowing, All: true, Filter: "some"}}, can, t0); err == nil {
		t.Error("an unknown filter was accepted")
	}
	if _, err := m.SetSubscriptions(map[string]Subscription{"2": {Kind: "watch", All: true}}, can, t0); err == nil {
		t.Error("an unknown kind was accepted")
	}
	// A Following team that lost its channel stays, is flagged, and gets no copy
	lost := Destinations{"1": d["1"], "3": d["3"], "4": d["4"]}
	if p := ProblemsOf(m, lost); len(p.FollowingWithoutChannel) != 1 || p.FollowingWithoutChannel[0] != "2" {
		t.Errorf("problems: %+v", p)
	}
	if got := Copies(m, lost, "web"); len(got) != 0 {
		t.Errorf("a team without a channel got a copy: %v", got)
	}
	// Changing only the filter stamps the time; ending a subscription is leaving it out
	t1 := t0.Add(time.Hour)
	ch, _ := m.SetSubscriptions(map[string]Subscription{"2": {Kind: KindFollowing, All: true, Filter: FilterCommitments}}, can, t1)
	if !ch.Subscriptions["2"].At.Equal(t1) || len(ch.Subscriptions) != 1 {
		t.Errorf("%+v", ch.Subscriptions)
	}
}
