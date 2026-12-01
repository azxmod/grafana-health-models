//go:build e2e

package e2e

import (
	"net/http"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/channels/teams/teamsfake"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// follower makes a fourth team of the run follow the test model (all entities) (the filter: all, unhealthy or commitments) from
// its own team settings; cleanup ends it.
func (e *env) follower(filter string) e2eTeam {
	e.t.Helper()
	f := e.newTeam("e2e-"+e.run+"-f", "19:e2e-"+e.run+"-f@thread.tacv2")
	body := map[string]any{"modelId": testModel, "subscription": map[string]any{"all": true, "filter": filter}}
	code, out, err := e.do(http.MethodPut, appResources+"teams/"+f.id+"/follow", body, nil)
	e.must(err == nil && code == http.StatusOK, "the team follows the test model", code, string(out))
	e.t.Cleanup(func() {
		e.do(http.MethodPut, appResources+"teams/"+f.id+"/follow", map[string]any{"modelId": testModel, "subscription": nil}, nil)
	})
	return f
}

// in are the calls of recs about the cards in the team's channel (a post's Channel, an update's or reply's conversation).
func in(recs []teamsfake.Record, t e2eTeam) []teamsfake.Record {
	var out []teamsfake.Record
	for _, r := range recs {
		if r.Channel == t.channel || strings.HasPrefix(r.Conversation, t.channel+";") {
			out = append(out, r)
		}
	}
	return out
}

func (e *env) copyGroup(f e2eTeam, entity string) string {
	return card.TeamGroup(card.FollowTeam(f.id), card.GroupKey(e.alert(entity, "firing", "Unhealthy")))
}

// 10. A Following team gets a copy beside the owner's and the Assigned teams' cards: posted in its channel, without Acknowledge, Mute and
// Resolve, naming who acts; updated in place with its thread kept; closed by the resolve. Its record is its own.
func TestAFollowCopyIsPostedUpdatedAndClosed(t *testing.T) {
	e := newEnv(t)
	f := e.follower("all")
	owned := "e2e-" + e.run + "-owners" // the Assigned teams b and c; the owner a gets its card too
	e.notify(e.alert(owned, "firing", "Degraded"))
	recs := e.activities(owned)
	e.ok(kinds(in(recs, f)) == "post", "the follower's copy is posted (no Resolve to add)", kinds(in(recs, f)))
	e.ok(kinds(in(recs, e.teams[0])) == "post update", "the owner has its card as well", kinds(in(recs, e.teams[0])))
	e.ok(kinds(in(recs, e.teams[1])) == "post update" && kinds(in(recs, e.teams[2])) == "post update", "each Assigned team has its card")
	copyJSON := string(in(recs, f)[0].Activity)
	e.ok(strings.Contains(copyJSON, `"text":"`+card.CopyLabel+`"`), "the copy says Following", copyJSON)
	for _, banned := range []string{"Acknowledge", "/mute?card=", "/resolve?c="} {
		e.ok(!strings.Contains(copyJSON, banned), "the copy has no "+banned)
	}
	cards := e.section("cards")
	e.ok(cards["teams|"+e.copyGroup(f, owned)] != nil && cards["teams|"+card.TeamGroup(e.teams[1].id, card.GroupKey(e.alert(owned, "firing", "Degraded")))] != nil,
		"the copy and the card have records of their own")

	e.notify(e.alert(owned, "firing", "Unhealthy"))
	recs = e.activities(owned)
	e.ok(kinds(in(recs, f)) == "post update reply", "the copy is updated in place with a thread line", kinds(in(recs, f)))
	e.notify(e.alert(owned, "resolved", "Unhealthy"))
	recs = e.activities(owned)
	e.ok(kinds(in(recs, f)) == "post update reply update reply", "the resolve closes the copy in place, no new post", kinds(in(recs, f)))
	c := e.section("cards")["teams|"+e.copyGroup(f, owned)]
	e.ok(c != nil && c["resolved"] == true, "the copy's record is resolved")
}

// 11. The filter decides only whether a copy starts: Unhealthy only: Degraded starts nothing, Unhealthy starts it, a
// drop to Degraded updates it, the resolve closes it.
func TestAFollowFilterDecidesOnlyTheStart(t *testing.T) {
	e := newEnv(t)
	f := e.follower("unhealthy")
	entity := "e2e-" + e.run + "-filter"
	e.notify(e.alert(entity, "firing", "Degraded"))
	e.ok(len(in(e.activities(entity), f)) == 0, "Degraded starts no copy", kinds(e.activities(entity)))
	e.ok(len(in(e.activities(entity), e.teams[0])) > 0, "the owner's card is posted all the same")
	e.notify(e.alert(entity, "firing", "Unhealthy"))
	e.ok(strings.Count(kinds(in(e.activities(entity), f)), "post") == 1, "Unhealthy starts it", kinds(in(e.activities(entity), f)))
	e.notify(e.alert(entity, "firing", "Degraded"))
	k := kinds(in(e.activities(entity), f))
	e.ok(strings.Count(k, "post") == 1 && strings.Contains(k, "update"), "a drop to Degraded updates the open copy", k)
	e.notify(e.alert(entity, "resolved", "Unhealthy"))
	e.ok(strings.Count(kinds(in(e.activities(entity), f)), "post") == 1, "the resolve posts no second copy")
}

// 12. A copy survives a restart: it is updated in place afterwards, not posted again.
func TestAFollowCopySurvivesARestart(t *testing.T) {
	e := newEnv(t)
	f := e.follower("all")
	entity := "e2e-" + e.run + "-copyrestart"
	e.notify(e.alert(entity, "firing", "Unhealthy"))
	e.must(strings.Count(kinds(in(e.activities(entity), f)), "post") == 1, "the copy is posted")
	e.restart()
	e.ok(e.section("cards")["teams|"+e.copyGroup(f, entity)] != nil, "the copy's record survives in the state file")
	e.notify(e.alert(entity, "resolved", "Unhealthy"))
	k := kinds(in(e.activities(entity), f))
	e.ok(strings.Count(k, "post") == 1 && strings.Contains(k, "update"), "the resolve updates the same copy", k)
}

// 14. An Assigned subscription's channel for the model is where its card goes (not the team's channel).
func TestAnActChannelOverrideIsWhereTheCardGoes(t *testing.T) {
	e := newEnv(t)
	b := e.teams[1]
	entity := "e2e-" + e.run + "-override"
	override := e2eTeam{id: b.id, channel: "19:e2e-" + e.run + "-override@thread.tacv2"}
	prev := e.modelState(testModel)
	subs := orNone(prev.Subscriptions)
	subs[b.id] = subscription{Kind: "assigned", Entities: []string{entity}, Channel: override.channel}
	e.must(e.putModel(testModel, map[string]any{"subscriptions": subs}) == http.StatusOK, "the Assigned team's channel for the model saved")
	e.t.Cleanup(func() { e.putModel(testModel, map[string]any{"subscriptions": orNone(prev.Subscriptions)}) })
	e.notify(e.alert(entity, "firing", "Unhealthy"))
	recs := e.activities(entity)
	e.ok(kinds(in(recs, override)) == "post update" && len(in(recs, b)) == 0, "the card is in the override channel, not the team's", kinds(recs), recs)
	e.notify(e.alert(entity, "resolved", "Unhealthy"))
}
