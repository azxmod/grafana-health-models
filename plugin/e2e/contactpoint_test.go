//go:build e2e

package e2e

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// contactPoint is the local Grafana's provisioned email contact point
// (stack/grafana/provisioning/alerting/contact-points.yaml).
const contactPoint = "Email"

const rulesPath = "/apis/rules.alerting.grafana.app/v0alpha1/namespaces/default/alertrules/"

// withContactPoint gives the team the contact point, keeping its channel.
func (e *env) withContactPoint(t e2eTeam) {
	e.t.Helper()
	ok := retry(time.Minute, func() bool {
		code, _, err := e.do(http.MethodPut, appResources+"teams/"+t.id, map[string]any{"channel": t.channel, "contactPoint": contactPoint}, nil)
		return err == nil && code == http.StatusOK
	})
	e.must(ok, "the team's contact point saved")
}

// teamGroup is the team's group of the entity's test card, as its records keep it.
func (e *env) teamGroup(t e2eTeam, entity string) string {
	return card.TeamGroup(t.id, card.GroupKey(e.alert(entity, "firing", "Unhealthy")))
}

// openCards are the labels of the team's open enriched cards (GET open-cards?team=).
func (e *env) openCards(t e2eTeam) []map[string]string {
	e.t.Helper()
	code, body, err := e.do(http.MethodGet, appResources+"open-cards?team="+t.id, nil, nil)
	e.must(err == nil && code == http.StatusOK, "the team's open cards read", code, string(body))
	var cards []struct {
		Labels map[string]string `json:"labels"`
	}
	e.must(json.Unmarshal(body, &cards) == nil, "the open cards decode", string(body))
	var out []map[string]string
	for _, c := range cards {
		out = append(out, c.Labels)
	}
	return out
}

// 15. A team with a contact point gets its card as an enriched alert beside its Teams card: kept under the team's
// group, listed for its rule only, across a restart, closed by the resolve; the team's rule exists.
func TestATeamsContactPointGetsItsCardAsAnEnrichedAlert(t *testing.T) {
	e := newEnv(t)
	b, c := e.teams[1], e.teams[2]
	e.withContactPoint(b)
	entity := "e2e-" + e.run + "-owners"
	e.notify(e.alert(entity, "firing", "Unhealthy"))
	recs := e.activities(entity)
	e.ok(kinds(in(recs, b)) == "post update", "the Teams card is posted as before", kinds(in(recs, b)))
	cards := e.openCards(b)
	e.must(len(cards) == 1, "the team has one open enriched card", cards)
	e.ok(cards[0]["team_id"] == b.id && cards[0]["azxmod_enriched"] == "true" && cards[0]["copy"] == "", "its labels carry the team's ID", cards[0])
	e.ok(len(e.openCards(c)) == 0, "a team without a contact point has none")
	e.ok(e.section("cards")["enriched|"+e.teamGroup(b, entity)] != nil, "the enriched card is kept under the team's group")

	e.restart()
	e.ok(len(e.openCards(b)) == 1, "the card survives a restart")
	rule := retry(2*time.Minute, func() bool {
		code, body, err := e.do(http.MethodGet, rulesPath+"azxmod-healthmodels-enriched-"+b.id, nil, nil)
		return err == nil && code == http.StatusOK && strings.Contains(string(body), contactPoint)
	})
	e.ok(rule, "the team's alert rule exists, routed to its contact point")

	e.notify(e.alert(entity, "resolved", "Unhealthy"))
	e.ok(len(e.openCards(b)) == 0, "the resolve closes it")
}

// 16. A following team with a contact point gets the copy as an enriched alert: marked as a copy, naming who acts.
func TestAFollowersContactPointGetsTheCopy(t *testing.T) {
	e := newEnv(t)
	f := e.follower("all")
	e.withContactPoint(f)
	entity := "e2e-" + e.run + "-owners"
	e.notify(e.alert(entity, "firing", "Unhealthy"))
	cards := e.openCards(f)
	e.must(len(cards) == 1, "the follower has one open enriched card", cards)
	e.ok(cards[0]["copy"] == "true", "it is marked as a copy", cards[0])
	e.notify(e.alert(entity, "resolved", "Unhealthy"))
	e.ok(len(e.openCards(f)) == 0, "the resolve closes the copy")
}
