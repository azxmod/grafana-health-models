//go:build e2e

package e2e

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// e2eTeam is one of a run's Grafana teams: its ID and its Teams channel on the fake chat channel.
type e2eTeam struct{ id, channel string }

// modelState is GET model?id= as far as the scenarios read it.
type modelState struct {
	Owner         string                  `json:"owner"`
	Subscriptions map[string]subscription `json:"subscriptions"`
	Settings      struct {
		Notifications *bool `json:"notifications"`
	} `json:"settings"`
}

// subscription is a model's subscription of a team as GET model returns it and PUT model takes it.
type subscription struct {
	Kind     string   `json:"kind"`
	Entities []string `json:"entities"`
	Channel  string   `json:"channel,omitempty"`
}

// acting are Assigned subscriptions for the entities of each team.
func acting(entities map[string][]string) map[string]subscription {
	out := map[string]subscription{}
	for team, e := range entities {
		out[team] = subscription{Kind: "assigned", Entities: e}
	}
	return out
}

// setupTeams makes the run's three teams, each with a channel of its own, and makes the first the owner of the test
// model with notifications on and the other two subscribed (Assigned) to the entity e2e-<run>-owners. Cleanup gives the model
// back as it was and deletes the teams.
func (e *env) setupTeams() {
	e.t.Helper()
	for _, suffix := range []string{"a", "b", "c"} {
		name := "e2e-" + e.run + "-" + suffix
		t := e.newTeam(name, "19:"+name+"@thread.tacv2")
		e.teams = append(e.teams, t)
	}
	owned := "e2e-" + e.run + "-owners"
	e.ownModel(testModel, e.teams[0], map[string][]string{e.teams[1].id: {owned}, e.teams[2].id: {owned}})
}

// newTeam creates a Grafana team (deleted at cleanup) with the Teams channel, none for "".
func (e *env) newTeam(name, channel string) e2eTeam {
	e.t.Helper()
	code, body, err := e.do(http.MethodPost, "/api/teams", map[string]string{"name": name}, nil)
	e.must(err == nil && code == http.StatusOK, "team "+name+" created", code, string(body))
	var created struct {
		TeamID int64 `json:"teamId"`
	}
	e.must(json.Unmarshal(body, &created) == nil && created.TeamID != 0, "team ID", string(body))
	t := e2eTeam{id: fmt.Sprint(created.TeamID), channel: channel}
	e.t.Cleanup(func() { e.do(http.MethodDelete, "/api/teams/"+t.id, nil, nil) })
	// Again while the app is starting (a restart, a reload)
	saved := retry(time.Minute, func() bool {
		code, body, err = e.do(http.MethodPut, appResources+"teams/"+t.id, map[string]any{"channel": channel}, nil)
		return err == nil && code == http.StatusOK
	})
	e.must(saved, "team "+name+"'s channel saved", code, string(body))
	return t
}

func (e *env) modelState(model string) modelState {
	e.t.Helper()
	var m modelState
	code, body, err := e.do(http.MethodGet, appResources+"model?id="+url.QueryEscape(model), nil, nil)
	e.must(err == nil && code == http.StatusOK && json.Unmarshal(body, &m) == nil, "the model's ownership read", code, string(body))
	return m
}

// diagnosticLines are the IDs of the Diagnostics lines of the model (GET diagnostics?model=).
func (e *env) diagnosticLines(model string) []string {
	e.t.Helper()
	var rep struct {
		Lines []struct {
			ID string `json:"id"`
		} `json:"lines"`
	}
	code, body, err := e.do(http.MethodGet, appResources+"diagnostics?model="+url.QueryEscape(model), nil, nil)
	e.must(err == nil && code == http.StatusOK && json.Unmarshal(body, &rep) == nil, "the model's Diagnostics read", code, string(body))
	var out []string
	for _, l := range rep.Lines {
		out = append(out, l.ID)
	}
	return out
}

// ownerAction is POST model/owner (an org Admin may set any team, release any model).
func (e *env) ownerAction(model, action, team string) int {
	e.t.Helper()
	code, body, err := e.do(http.MethodPost, appResources+"model/owner?id="+url.QueryEscape(model), map[string]string{"action": action, "team": team}, nil)
	e.must(err == nil, "owner action "+action, err)
	if code != http.StatusOK && code != http.StatusConflict {
		e.t.Logf("owner action %s: %d %s", action, code, body)
	}
	return code
}

// putModel saves settings (PUT model, a field each) and, for a body with "subscriptions" (a map of all the model's
// rows, as the scenarios think of them), the rows that differ one by one: removed ones first, then set ones. It
// returns the first status that isn't 200.
func (e *env) putModel(model string, body map[string]any) int {
	e.t.Helper()
	subs, hasSubs := body["subscriptions"].(map[string]subscription)
	if !hasSubs {
		return e.putModelRaw(model, body)
	}
	rest := map[string]any{}
	for k, v := range body {
		if k != "subscriptions" {
			rest[k] = v
		}
	}
	if len(rest) > 0 {
		if code := e.putModelRaw(model, rest); code != http.StatusOK {
			return code
		}
	}
	cur := e.modelState(model).Subscriptions
	for team := range cur {
		if _, keep := subs[team]; !keep {
			row := map[string]any{"team": team, "value": nil}
			if code := e.putModelRaw(model, map[string]any{"subscription": row}); code != http.StatusOK {
				return code
			}
		}
	}
	for team, sub := range subs {
		if !slices.Equal(cur[team].Entities, sub.Entities) || cur[team].Kind != sub.Kind || cur[team].Channel != sub.Channel {
			row := map[string]any{"team": team, "value": sub}
			if code := e.putModelRaw(model, map[string]any{"subscription": row}); code != http.StatusOK {
				return code
			}
		}
	}
	return http.StatusOK
}

func (e *env) putModelRaw(model string, body map[string]any) int {
	e.t.Helper()
	code, out, err := e.do(http.MethodPut, appResources+"model?id="+url.QueryEscape(model), body, nil)
	e.must(err == nil, "PUT model", err)
	if code != http.StatusOK {
		e.t.Logf("PUT model: %d %s", code, out)
	}
	return code
}

// ownModel makes the team the model's owner, notifications on, with the subscriptions; cleanup restores what the
// model had (its owner, subscriptions and notifications).
func (e *env) ownModel(model string, owner e2eTeam, subscribed map[string][]string) {
	e.t.Helper()
	prev := e.modelState(model)
	e.t.Cleanup(func() {
		if prev.Owner == "" {
			e.ownerAction(model, "release", "")
		} else {
			e.ownerAction(model, "set", prev.Owner)
		}
		restore := map[string]any{"subscriptions": orNone(prev.Subscriptions)}
		if prev.Settings.Notifications != nil {
			restore["notifications"] = *prev.Settings.Notifications
		}
		e.putModel(model, restore)
	})
	// Again while the app is starting
	ok := retry(time.Minute, func() bool { return e.ownerAction(model, "set", owner.id) == http.StatusOK })
	e.must(ok, "the first team owns the test model")
	e.must(e.putModel(model, map[string]any{"notifications": true, "subscriptions": acting(subscribed)}) == http.StatusOK,
		"notifications on, the other teams subscribed")
}

func orNone(m map[string]subscription) map[string]subscription {
	if m == nil {
		return map[string]subscription{}
	}
	return m
}

func orEmpty(m map[string][]string) map[string][]string {
	if m == nil {
		return map[string][]string{}
	}
	return m
}

// 5. Who gets a card: the owner and each team subscribed (Assigned) to the entity get their own card in their channels,
// and a resolve updates each; an entity no Assigned team covers goes to the model's owner only.
func TestCardsGoToTheOwnerAndTheResponsibleTeams(t *testing.T) {
	e := newEnv(t)
	owner, b, c := e.teams[0], e.teams[1], e.teams[2]
	owned := "e2e-" + e.run + "-owners"
	e.notify(e.alert(owned, "firing", "Unhealthy"))
	recs := e.activities(owned)
	var channels []string
	for _, r := range recs {
		if r.Kind == "post" {
			channels = append(channels, r.Channel)
		}
	}
	slices.Sort(channels)
	want := []string{owner.channel, b.channel, c.channel}
	slices.Sort(want)
	e.ok(kinds(recs) == "post update post update post update" && strings.Join(channels, " ") == strings.Join(want, " "),
		"three cards: the owner's and one in each Assigned team's channel", kinds(recs), channels)
	base := card.GroupKey(e.alert(owned, "firing", "Unhealthy"))
	cards := e.section("cards")
	e.ok(cards["teams|"+card.TeamGroup(owner.id, base)] != nil && cards["teams|"+card.TeamGroup(b.id, base)] != nil && cards["teams|"+card.TeamGroup(c.id, base)] != nil,
		"the state file has each team's card")
	e.notify(e.alert(owned, "resolved", "Unhealthy"))
	e.ok(kinds(e.activities(owned)) == "post update post update post update update reply update reply update reply", "the resolve updates all three cards", kinds(e.activities(owned)))

	plain := "e2e-" + e.run + "-wholemodel"
	e.notify(e.alert(plain, "firing", "Unhealthy"))
	recs = e.activities(plain)
	e.ok(kinds(recs) == "post update" && recs[0].Channel == owner.channel, "an entity no Assigned team covers: one card, in the owner's channel", kinds(recs), recs)
	e.notify(e.alert(plain, "resolved", "Unhealthy"))
}

// 8. An Assigned team that lost its channel doesn't count: it gets no card, the owner's is the only one, and the model drawer
// says so. A team without a channel can't be subscribed in the first place.
func TestAResponsibleTeamWithoutAChannelPassesTheCardOn(t *testing.T) {
	e := newEnv(t)
	owner := e.teams[0]
	d := e.newTeam("e2e-"+e.run+"-d", "")
	entity := "e2e-" + e.run + "-nochannel"
	e.ok(e.putModel(testModel, map[string]any{"subscriptions": acting(map[string][]string{d.id: {entity}})}) == http.StatusBadRequest,
		"a team without a channel can't be subscribed")
	// It has a channel when it is subscribed, and loses it afterwards
	code, body, err := e.do(http.MethodPut, appResources+"teams/"+d.id, map[string]any{"channel": "19:e2e-" + e.run + "-d@thread.tacv2"}, nil)
	e.must(err == nil && code == http.StatusOK, "the channel set", code, string(body))
	prev := e.modelState(testModel)
	subs := orNone(prev.Subscriptions)
	subs[d.id] = subscription{Kind: "assigned", Entities: []string{entity}}
	e.must(e.putModel(testModel, map[string]any{"subscriptions": subs}) == http.StatusOK, "d subscribed")
	e.t.Cleanup(func() { e.putModel(testModel, map[string]any{"subscriptions": orNone(prev.Subscriptions)}) })
	code, body, err = e.do(http.MethodPut, appResources+"teams/"+d.id, map[string]any{"channel": ""}, nil)
	e.must(err == nil && code == http.StatusOK, "the channel taken away", code, string(body))

	e.notify(e.alert(entity, "firing", "Unhealthy"))
	recs := e.activities(entity)
	e.ok(kinds(recs) == "post update" && recs[0].Channel == owner.channel, "the owner gets the card", kinds(recs), recs)
	e.ok(slices.Contains(e.diagnosticLines(testModel), "act-no-channel-"+testModel+"-"+d.id), "Diagnostics flags the team", e.diagnosticLines(testModel))
	e.notify(e.alert(entity, "resolved", "Unhealthy"))
}

// 9. Post alert cards doesn't depend on the owner: a released model keeps it on, an alert no team receives posts nothing
// and is a Diagnostics line, taking the model makes the owner get the card, and the switch off stops it.
func TestPostingDoesNotDependOnTheOwner(t *testing.T) {
	e := newEnv(t)
	owner := e.teams[0]
	entity := "e2e-" + e.run + "-silent"
	// Released: unowned, the switch as it was
	e.must(e.ownerAction(testModel, "release", "") == http.StatusOK, "released")
	m := e.modelState(testModel)
	e.ok(m.Owner == "" && (m.Settings.Notifications == nil || *m.Settings.Notifications), "no owner, notifications still on", m)
	e.notify(e.alert(entity, "firing", "Unhealthy"))
	e.ok(len(e.activities(entity)) == 0, "no team receives it: nothing is posted", e.activities(entity))

	// Taken by the first team (its admin is this user): the owner gets the card, the switch is untouched
	e.must(e.ownerAction(testModel, "take", owner.id) == http.StatusOK, "taken")
	e.notify(e.alert(entity, "firing", "Unhealthy"))
	recs := e.activities(entity)
	e.ok(kinds(recs) == "post update" && recs[0].Channel == owner.channel, "now it posts, to the owner", kinds(recs))
	e.notify(e.alert(entity, "resolved", "Unhealthy"))
	// Switched off, it posts nothing, with the owner as before
	e.must(e.putModel(testModel, map[string]any{"notifications": false}) == http.StatusOK, "notifications off")
	quiet := "e2e-" + e.run + "-quiet"
	e.notify(e.alert(quiet, "firing", "Unhealthy"))
	e.ok(len(e.activities(quiet)) == 0, "a model switched off posts nothing", e.activities(quiet))
	e.must(e.putModel(testModel, map[string]any{"notifications": true}) == http.StatusOK, "notifications on")

	// Another team can't take it
	other := e.teams[1]
	e.ok(e.ownerAction(testModel, "take", other.id) == http.StatusConflict, "an owned model can't be taken again")
}
