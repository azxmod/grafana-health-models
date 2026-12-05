package ownership

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func on() *bool { v := true; return &v }

func ids(r []Routed) string {
	var out []string
	for _, x := range r {
		out = append(out, x.Team)
	}
	return strings.Join(out, ",")
}

func TestTakeReleaseSet(t *testing.T) {
	var m Model
	m, err := m.Take("2")
	if err != nil || m.Owner != "2" || !m.Posting() || m.Notifications != nil {
		t.Fatalf("take: %+v %v", m, err)
	}
	if _, err := m.Take("3"); !errors.Is(err, ErrOwned) {
		t.Errorf("take of an owned model: %v", err)
	}
	if m2, err := m.Take("2"); err != nil || m2.Owner != "2" {
		t.Errorf("the owner again: %v", err)
	}
	if !(Model{}).Posting() || !(Model{}).SwitchNotifications(true).Posting() || (Model{}).SwitchNotifications(false).Posting() {
		t.Error("an unowned model posts unless switched off")
	}
	m = m.SwitchNotifications(false)
	m.Subscriptions = Assigned(map[string][]string{"5": {"storage"}})
	// No owner change touches the switch, either way
	set := m.Set("7")
	if set.Owner != "7" || set.Posting() || len(set.Subscriptions) != 1 {
		t.Errorf("set: %+v", set)
	}
	rel := m.Release()
	if rel.Owner != "" || rel.Posting() || len(rel.Subscriptions) != 1 {
		t.Errorf("release: %+v", rel)
	}
	if on := m.SwitchNotifications(true); !on.Release().Posting() || !on.Set("7").Posting() {
		t.Error("an owner change switched cards off")
	}
	if m.Set("").Owner != "" {
		t.Error("set of nobody is a release")
	}
}

func TestSetSubscriptionsNeedsADestinationForNewTeams(t *testing.T) {
	d := Destinations{"5": {"teams": "19:x"}}
	m, err := Model{Owner: "1"}.SetSubscriptions(Assigned(map[string][]string{"5": {"queue", " storage", "queue"}, "6": {}}), d.CanReceive, time.Time{})
	if err != nil || strings.Join(m.Subscriptions["5"].Entities, ",") != "queue,storage" || len(m.Subscriptions) != 1 {
		t.Fatalf("%+v %v", m, err)
	}
	var nd NoDestinationError
	if _, err := m.SetSubscriptions(Assigned(map[string][]string{"9": {"cache"}}), d.CanReceive, time.Time{}); !errors.As(err, &nd) || nd.Team != "9" {
		t.Errorf("a team without a channel: %v", err)
	}
	// One that was responsible stays after it lost its channel
	if _, err := m.SetSubscriptions(Assigned(map[string][]string{"5": {"cache"}}), Destinations{}.CanReceive, time.Time{}); err != nil {
		t.Errorf("an existing team: %v", err)
	}
}

func TestRoute(t *testing.T) {
	d := Destinations{"1": {"teams": "19:a"}, "2": {"teams": "19:b"}, "3": {"workflow": "https://x"}}
	m := Model{Owner: "1", Subscriptions: Assigned(map[string][]string{"2": {"storage", "cache"}, "3": {"storage"}, "4": {"queue"}})}
	for entity, want := range map[string]string{"storage": "1,2,3", "cache": "1,2", "web": "1", "": "1"} {
		if got := ids(Route(m, d, entity)); got != want {
			t.Errorf("%q: %s, want %s", entity, got, want)
		}
	}
	// An owner that acts on the entity too gets one card
	acting := Model{Owner: "1", Subscriptions: Assigned(map[string][]string{"1": {"web"}, "2": {"web"}})}
	if got := Route(acting, d, "web"); ids(got) != "1,2" || got[0].Owner {
		t.Errorf("owner acting: %+v", got)
	}
	// An acting team without an owner
	if got := ids(Route(Model{Subscriptions: m.Subscriptions}, d, "cache")); got != "2" {
		t.Errorf("no owner: %s", got)
	}
	// 4 has no destination: the owner gets queue
	if got := ids(Route(m, d, "queue")); got != "1" {
		t.Errorf("queue: %s", got)
	}
	// An owner without a destination: nobody
	if got := Route(m, Destinations{"2": d["2"]}, "web"); len(got) != 0 {
		t.Errorf("owner without channel got %v", got)
	}
	if got := Route(Model{}, d, "web"); len(got) != 0 {
		t.Errorf("unowned model without acting teams got %v", got)
	}
	p := ProblemsOf(m, d)
	if strings.Join(p.AssignedWithoutChannel, ",") != "4" || p.OwnerWithoutChannel {
		t.Errorf("problems %+v", p)
	}
	if !ProblemsOf(m, Destinations{}).OwnerWithoutChannel {
		t.Error("owner without a channel not flagged")
	}
}

// A team with no destination of its own but a channel for the model gets the model's cards there, and isn't flagged.
func TestASubscriptionsOwnChannelCounts(t *testing.T) {
	d := Destinations{"1": {"teams": "19:a"}}
	m := Model{Owner: "1", Subscriptions: map[string]Subscription{
		"4": {Kind: KindAssigned, Entities: []string{"queue"}, Channel: "19:q@thread.tacv2"},
		"5": {Kind: KindFollowing, All: true, Channel: "19:f@thread.tacv2"},
		"6": {Kind: KindAssigned, Entities: []string{"cache"}},
	}}
	got := Route(m, d, "queue")
	if len(got) != 2 || got[0].Team != "1" || !got[0].Owner || got[1].Team != "4" || got[1].Owner || got[1].Targets[TargetTeams] != "19:q@thread.tacv2" {
		t.Errorf("queue: %+v", got)
	}
	if got := ids(Route(m, d, "cache")); got != "1" {
		t.Errorf("a team with nothing at all gets nothing: the owner gets cache, got %s", got)
	}
	if c := Copies(m, d, "queue"); len(c) != 1 || c[0].Team != "5" || c[0].Targets[TargetTeams] != "19:f@thread.tacv2" {
		t.Errorf("copies %+v", c)
	}
	p := ProblemsOf(m, d)
	if strings.Join(p.AssignedWithoutChannel, ",") != "6" || len(p.FollowingWithoutChannel) != 0 {
		t.Errorf("problems %+v", p)
	}
}

func TestTeamDeleted(t *testing.T) {
	m := Model{Owner: "1", Subscriptions: Assigned(map[string][]string{"2": {"a"}}), Notifications: on()}
	got, changed := m.WithoutTeam("2")
	if !changed || got.Subscriptions != nil || got.Owner != "1" || !got.Posting() {
		t.Errorf("responsible team gone: %+v", got)
	}
	got, changed = m.WithoutTeam("1")
	if !changed || got.Owner != "" || !got.Posting() {
		t.Errorf("owner team gone: %+v", got)
	}
	if _, changed := m.WithoutTeam("9"); changed {
		t.Error("an unrelated team changed the model")
	}
}

func TestOwnersAndOrder(t *testing.T) {
	got := Owners(map[string]Model{"a": {Owner: "10"}, "b": {Owner: "9"}, "c": {Owner: "9"}, "d": {}})
	if strings.Join(got, ",") != "9,10" {
		t.Errorf("owners %v", got)
	}
}
