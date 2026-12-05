//go:build e2e

package e2e

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/channels/teams/teamsfake"
	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
)

// resolveToken is the Resolve link's token in the last update of the card with this text (a test card's title, or the
// heading of a real one), "" without one.
func (e *env) resolveToken(match func(teamsfake.Record) bool) (token string, rec teamsfake.Record) {
	e.t.Helper()
	resp, err := http.Get(e.fake + "/_fake/activities")
	if err != nil {
		e.t.Fatalf("the fake chat channel at %s isn't reachable: %v", e.fake, err)
	}
	defer resp.Body.Close()
	var all []teamsfake.Record
	if err := json.NewDecoder(resp.Body).Decode(&all); err != nil {
		e.t.Fatal(err)
	}
	for _, r := range all {
		if r.Kind != teamsfake.KindUpdate && r.Kind != teamsfake.KindPost || !match(r) {
			continue
		}
		if _, rest, ok := strings.Cut(string(r.Activity), "/resolve?c="); ok {
			token, _, _ = strings.Cut(rest, `"`)
			rec = r
		}
	}
	return token, rec
}

// dropCards stops Grafana, removes the cards of the state that drop says so of (their records: the message stays
// in the channel), and starts Grafana again: what a lost volume or an old backup does.
func (e *env) dropCards(drop func(key string, card map[string]any) bool) {
	e.t.Helper()
	if out, err := exec.Command("docker", "stop", e.container).CombinedOutput(); err != nil {
		e.t.Fatalf("docker stop: %v\n%s", err, out)
	}
	dropped, total := 0, 0
	e.withDB(true, func(d *db.DB) {
		st := state.OpenUnlocked(state.Use(d))
		for _, doc := range st.List(state.KindCard) {
			var c map[string]any
			e.must(doc.Decode(&c) == nil, "a card record parsed", doc.Key)
			total++
			if drop(doc.Key, c) {
				e.must(st.Delete(state.KindCard, doc.Key, state.Any) == nil, "a card record dropped", doc.Key)
				dropped++
			}
		}
	})
	e.must(dropped > 0, "a card record to drop", total)
	if out, err := exec.Command("docker", "start", e.container).CombinedOutput(); err != nil {
		e.t.Fatalf("docker start: %v\n%s", err, out)
	}
	e.waitHolding("Grafana started without the dropped records, the app holds the state")
}

// resolveCall is the Resolve page's resource: GET (what it offers) or POST (an action), as admin.
func (e *env) resolveCall(token, action string) (int, map[string]any) {
	e.t.Helper()
	return e.resolveBy("c", token, action)
}

// resolveBy is resolveCall for a card named by the parameter: its token (c) or a pasted Teams link (link).
func (e *env) resolveBy(param, value, action string) (int, map[string]any) {
	e.t.Helper()
	var code int
	var body []byte
	var err error
	if action == "" {
		code, body, err = e.do(http.MethodGet, appResources+"resolve?"+param+"="+url.QueryEscape(value), nil, nil)
	} else {
		code, body, err = e.do(http.MethodPost, appResources+"resolve", nil, url.Values{param: {value}, "action": {action}})
	}
	e.must(err == nil, "resolve resource reachable", err)
	var out map[string]any
	_ = json.Unmarshal(body, &out)
	return code, out
}

// 6. Resolve closes a card left open: with its record (redrawn closed, a thread line, the record closed), and when the
// state file lost the record (the message is replaced by a short card, nothing to reply to).
func TestResolveACardLeftOpen(t *testing.T) {
	e := newEnv(t)
	withRecord, lost, pasted := "e2e-"+e.run+"-closes", "e2e-"+e.run+"-lost", "e2e-"+e.run+"-pasted"
	for _, entity := range []string{withRecord, lost, pasted} {
		e.notify(e.alert(entity, "firing", "Unhealthy"))
		e.must(kinds(e.activities(entity)) == "post update", "a new card is posted, then updated with Resolve", kinds(e.activities(entity)))
	}
	tokenOf := func(entity string) string {
		tok, _ := e.resolveToken(func(r teamsfake.Record) bool { return strings.Contains(string(r.Activity), "TEST · "+entity) })
		e.must(tok != "", "the card of "+entity+" has a Resolve link")
		return tok
	}

	// With its record. A test card isn't an alert in Grafana's Alertmanager: it has stopped
	tok := tokenOf(withRecord)
	code, out := e.resolveCall(tok, "")
	e.ok(code == http.StatusOK && out["outcome"] == "resolve" && out["canResolve"] == true, "the page offers Resolve", code, out)
	code, out = e.resolveCall(tok, "resolve")
	e.ok(code == http.StatusOK && out["done"] == true, "Resolve closes the card", code, out)
	var recs []teamsfake.Record
	for _, r := range e.activities(withRecord) { // (the reply's line names the entity too)
		if r.Kind != teamsfake.KindReply {
			recs = append(recs, r)
		}
	}
	e.ok(kinds(recs) == "post update update", "the card is redrawn in place", kinds(recs))
	if len(recs) == 3 {
		e.ok(strings.Contains(string(recs[2].Activity), "closed by admin"), "it reads closed by admin")
		replied := false
		for _, r := range e.allActivities() {
			replied = replied || (r.Kind == teamsfake.KindReply && r.ReplyTo == recs[0].ActivityID && strings.Contains(string(r.Activity), "Closed by admin; the alert had stopped"))
		}
		e.ok(replied, "and the thread says who closed it")
	}
	c := e.section("cards")["teams|"+e.group(withRecord)]
	e.ok(c != nil && c["resolved"] == true && c["closed"] != nil && c["stale"] == nil, "the record is closed, and nothing is stale", c)
	code, out = e.resolveCall(tok, "")
	e.ok(out["outcome"] == "closed", "the page says it is closed", code, out)

	// Without the record (the state file lost it while Grafana was stopped)
	lostPost := e.activities(lost)[0]
	tok = tokenOf(lost)
	e.dropCards(func(_ string, c map[string]any) bool {
		p, _ := json.Marshal(c["payload"])
		return strings.Contains(string(p), "TEST · "+lost) || strings.Contains(string(p), "TEST · "+pasted)
	})
	e.ok(e.section("cards")["teams|"+e.group(lost)] == nil, "the record is gone")
	code, out = e.resolveCall(tok, "")
	e.ok(code == http.StatusOK && out["outcome"] == "resolve", "the page still offers Resolve", code, out)
	code, out = e.resolveCall(tok, "resolve")
	e.ok(code == http.StatusOK && out["done"] == true, "Resolve closes it", code, out)
	all := e.allActivities()
	last := all[len(all)-1]
	e.ok(last.Kind == teamsfake.KindUpdate && last.ActivityID == lostPost.ActivityID, "the post's message is the one updated", last.Kind, last.ActivityID)
	e.ok(strings.Contains(string(last.Activity), "Closed by admin. Grafana had no record of this card.") && !strings.Contains(string(last.Activity), "Action."),
		"it says so, without buttons", string(last.Activity))
	e.ok(e.section("cards")["teams|"+e.group(lost)] == nil, "no record is made for it")

	// Without the record and without the button's link: the message's Teams link ("Copy link"), as an org Admin
	post := e.activities(pasted)[0]
	channel, _, _ := strings.Cut(post.Conversation, ";")
	link := "https://teams.microsoft.com/l/message/" + url.PathEscape(channel) + "/" + post.ActivityID + "?tenantId=t&parentMessageId=" + post.ActivityID
	code, out = e.resolveBy("link", "https://example.com/l/message/x/1", "")
	e.ok(code == http.StatusBadRequest, "a link that isn't a Teams message link is refused", code, out)
	code, out = e.resolveBy("link", link, "")
	e.ok(code == http.StatusOK && out["outcome"] == "orphan" && out["canResolve"] == true, "the pasted link finds a message Grafana has no record of", code, out)
	code, out = e.resolveBy("link", link, "reconnect")
	e.ok(code == http.StatusConflict, "Reconnect is not offered without a card key", code, out)
	code, out = e.resolveBy("link", link, "resolve")
	e.ok(code == http.StatusOK && out["done"] == true, "Close replaces the message", code, out)
	all = e.allActivities()
	last = all[len(all)-1]
	e.ok(last.Kind == teamsfake.KindUpdate && last.ActivityID == post.ActivityID && strings.Contains(string(last.Activity), "Closed by admin. Grafana had no record of this card."),
		"the pasted link's message is the one replaced by the short card", last.ActivityID, string(last.Activity))
}

func (e *env) allActivities() []teamsfake.Record {
	e.t.Helper()
	resp, err := http.Get(e.fake + "/_fake/activities")
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	var all []teamsfake.Record
	if err := json.NewDecoder(resp.Body).Decode(&all); err != nil {
		e.t.Fatal(err)
	}
	return all
}

// 7. Reconnect takes back a card whose alert still fires after the state file lost it. It needs a real alert: the
// custom demo's checkout made unhealthy (Grafana's rule, the Alertmanager the page reads), so it takes a few minutes.
func TestReconnectACardAfterALostStateFile(t *testing.T) {
	if testing.Short() {
		t.Skip("takes a few minutes: a real alert")
	}
	e := newEnv(t)
	// The first team owns the online shop too, so its channel gets the real card
	owner := e.teams[0]
	e.ownModel("custom/online-shop", owner, nil)
	demo := filepath.Join("..", "..", "scripts", "test", "custom-demo.sh")
	set := func(args ...string) {
		if out, err := exec.Command(demo, args...).CombinedOutput(); err != nil {
			t.Fatalf("custom-demo.sh %v: %v\n%s", args, err, out)
		}
	}
	t.Cleanup(func() { set("reset") })
	// Start from nothing firing: an alert that fires already sends no new notification
	set("reset")
	firing := func() int {
		_, body, _ := e.do(http.MethodGet, "/api/alertmanager/grafana/api/v2/alerts?active=true&filter=entity%3D%22checkout%22", nil, nil)
		var alerts []json.RawMessage
		_ = json.Unmarshal(body, &alerts)
		return len(alerts)
	}
	e.must(retry(5*time.Minute, func() bool { return firing() == 0 }), "no checkout alert fires before the test")
	set("set", "checkout", "unhealthy")

	inOwners := func(r teamsfake.Record) bool {
		return strings.HasPrefix(r.Conversation, owner.channel+";") && strings.Contains(string(r.Activity), "Checkout is unhealthy")
	}
	var tok string
	var rec teamsfake.Record
	e.must(retry(5*time.Minute, func() bool { tok, rec = e.resolveToken(inOwners); return tok != "" }), "Grafana's alert posts the real card, with Resolve")
	e.dropCards(func(_ string, c map[string]any) bool {
		ref, _ := json.Marshal(c["ref"])
		return strings.Contains(string(ref), rec.Conversation)
	})
	code, out := e.resolveCall(tok, "")
	e.ok(code == http.StatusOK && out["outcome"] == "reconnect", "the alert still fires, the record is lost: Reconnect", code, out)
	code, out = e.resolveCall(tok, "resolve")
	e.ok(code == http.StatusConflict, "Resolve is refused while it fires", code, out)
	before := len(e.allActivities())
	code, out = e.resolveCall(tok, "reconnect")
	e.ok(code == http.StatusOK && out["done"] == true, "Reconnect works", code, out)
	all := e.allActivities()
	e.must(len(all) == before+1, "the card is redrawn once", len(all)-before)
	last := all[len(all)-1]
	e.ok(last.Kind == "update" && last.Conversation == rec.Conversation && strings.Contains(string(last.Activity), "Checkout is unhealthy") &&
		strings.Contains(string(last.Activity), "/a/azxmod-healthmodels-app/mute?card="), "it is the same message, drawn from what fires now")
	found := false
	for _, c := range e.section("cards") {
		if ref, _ := json.Marshal(c["ref"]); strings.Contains(string(ref), rec.Conversation) {
			found = c["resolved"] != true
		}
	}
	e.ok(found, "the state file has an open record again")

	// It is an ordinary card again: the alert's resolve closes it
	set("reset")
	e.ok(retry(5*time.Minute, func() bool {
		for _, c := range e.section("cards") {
			if ref, _ := json.Marshal(c["ref"]); strings.Contains(string(ref), rec.Conversation) {
				return c["resolved"] == true
			}
		}
		return false
	}), "when the alert resolves, the reconnected card closes")
}
