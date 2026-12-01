//go:build e2e

package e2e

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// 1. A card posted before a restart is updated in place after it.
func TestCardAcrossARestart(t *testing.T) {
	e := newEnv(t)
	entity := "e2e-" + e.run + "-restart"
	e.notify(e.alert(entity, "firing", "Unhealthy"))
	e.must(kinds(e.activities(entity)) == "post update", "firing posts one card, then adds Resolve to it", kinds(e.activities(entity)))
	took := e.restart()
	t.Logf("        restart took %.1f s", took.Seconds())
	e.notify(e.alert(entity, "resolved", "Unhealthy"))
	recs := e.activities(entity)
	e.ok(kinds(recs) == "post update update reply", "resolved updates the same card (and replies in its thread), no new post", kinds(recs))
	if len(recs) == 3 {
		e.ok(recs[0].Conversation == recs[2].Conversation && recs[0].ActivityID == recs[2].ActivityID, "the update is of the post's activity", recs[2].Path)
	}
	cards := e.section("cards")
	c := cards["teams|"+e.group(entity)]
	e.ok(c != nil && c["resolved"] == true, "the state file has the card, resolved")
}

// 2. A settings save (a new app instance) while a card posts: the card arrives, no intent is left, the new instance
// holds the state file.
func TestSettingsSaveWhileACardPosts(t *testing.T) {
	e := newEnv(t)
	entity := "e2e-" + e.run + "-settings"
	code, body, err := e.do(http.MethodGet, appSettings, nil, nil)
	e.must(err == nil && code == http.StatusOK, "settings read", code, err)
	var cur struct {
		Enabled  bool            `json:"enabled"`
		Pinned   bool            `json:"pinned"`
		JSONData json.RawMessage `json:"jsonData"`
	}
	e.must(json.Unmarshal(body, &cur) == nil, "settings parsed", string(body))
	posted := make(chan struct{})
	go func() {
		defer close(posted)
		e.notify(e.alert(entity, "firing", "Unhealthy"))
	}()
	time.Sleep(30 * time.Millisecond)
	code, body, err = e.do(http.MethodPost, appSettings, map[string]any{"enabled": cur.Enabled, "pinned": cur.Pinned, "jsonData": cur.JSONData}, nil)
	e.ok(err == nil && code == http.StatusOK, "settings saved back", code, string(body))
	select {
	case <-posted:
	case <-time.After(2 * time.Minute):
		t.Fatal("the notification wasn't accepted")
	}
	e.waitHolding("the new instance holds the state file")
	recs := e.activities(entity)
	e.ok(len(recs) >= 1 && recs[0].Kind == "post", "the card arrived", kinds(recs))
	e.ok(kinds(recs) == "post update", "exactly once", kinds(recs))
	e.ok(len(e.section("intents")) == 0, "no intent left in the state file", e.section("intents"))
	e.ok(e.section("cards")["teams|"+e.group(entity)] != nil, "the card is in the state file")
	// Leave no open test card: Grafana's watcher would keep redrawing it (with a later real channel, a missing message)
	e.notify(e.alert(entity, "resolved", "Unhealthy"))
}

// 3. A maintenance window that ends during a restart is applied as done afterwards, its annotation closed.
func TestMaintenanceWindowAcrossARestart(t *testing.T) {
	e := newEnv(t)
	entity := "e2e-" + e.run + "-window"
	start := time.Now()
	code, body, err := e.do(http.MethodPost, appResources+"maintenance", map[string]any{
		"name": "e2e", "targets": []map[string]any{{"modelId": testModel}}, "duration": "20s", "reason": "e2e " + e.run}, nil)
	e.must(err == nil && code == http.StatusOK, "window scheduled", code, string(body))
	var w struct {
		ID string `json:"id"`
	}
	e.must(json.Unmarshal(body, &w) == nil && w.ID != "", "window has an ID", string(body))
	defer e.do(http.MethodDelete, appResources+"maintenance/"+w.ID, nil, nil)
	e.ok(retry(15*time.Second, func() bool { return e.section("windows")[w.ID]["phase"] == "active" }), "window is active in the state file")

	// What the window covers is held back, not posted
	e.notify(e.alert(entity, "firing", "Unhealthy"))
	e.ok(len(e.activities(entity)) == 0, "a notification inside the window posts nothing", kinds(e.activities(entity)))
	e.ok(e.section("held")[e.group(entity)] != nil, "it is held in the state file")

	e.restart()
	e.ok(retry(90*time.Second, func() bool { return e.section("windows")[w.ID]["phase"] == "done" }),
		"after the restart the window is done in the state file", time.Since(start).Round(time.Second))
	win := e.section("windows")[w.ID]
	e.ok(win["annotation"] != nil && win["annotation"] != float64(0), "the window has an annotation", win)
	e.ok(retry(15*time.Second, func() bool { return e.annotationClosed(w.ID) }), "the annotation region ended")
	// Nothing fires in Grafana's Alertmanager for a test notification, so the release posts nothing
	e.ok(retry(15*time.Second, func() bool { return e.section("held")[e.group(entity)] == nil }), "the held notification is released")
	e.ok(len(e.activities(entity)) == 0, "a test notification isn't posted when the window ends", kinds(e.activities(entity)))
}

// annotationClosed is whether the window's annotation is a region that ended.
func (e *env) annotationClosed(id string) bool {
	code, body, err := e.do(http.MethodGet, "/api/annotations?tags="+url.QueryEscape("azx-window:"+id), nil, nil)
	if err != nil || code != http.StatusOK {
		return false
	}
	var as []struct {
		Time    int64 `json:"time"`
		TimeEnd int64 `json:"timeEnd"`
	}
	if json.Unmarshal(body, &as) != nil || len(as) != 1 {
		return false
	}
	return as[0].TimeEnd > as[0].Time && as[0].TimeEnd <= time.Now().UnixMilli()
}

// 4. A mute holds a notification, across a restart, until it is lifted. (What a lifted mute posts is what still fires
// in Grafana's Alertmanager, so a test notification is never posted; the real-alert release is a manual end-to-end check.)
func TestMuteHoldsAcrossARestart(t *testing.T) {
	e := newEnv(t)
	entity := "e2e-" + e.run + "-mute"
	group := e.group(entity)
	key := card.MuteKey(group)
	// A mute belongs to a card that was posted: here one that has recovered
	e.notify(e.alert(entity, "firing", "Unhealthy"))
	// (it recovered 30 minutes ago by its own end time, past the flapping cooldown: a firing alert within the cooldown
	// continues the card instead of being held)
	resolved := e.alert(entity, "resolved", "Unhealthy")
	for i := range resolved.Alerts {
		resolved.Alerts[i].StartsAt = time.Now().Add(-time.Hour)
		resolved.Alerts[i].EndsAt = time.Now().Add(-30 * time.Minute)
	}
	e.notify(resolved)
	e.must(kinds(e.activities(entity)) == "post update update reply", "a recovered card exists", kinds(e.activities(entity)))

	code, body, err := e.do(http.MethodPost, appResources+"mute", nil, url.Values{"card": {key}, "action": {"mute"}, "for": {"1h"}, "reason": {"e2e"}})
	e.must(err == nil && code == http.StatusOK, "muted for 1 h", code, string(body))
	before := len(e.activities(entity))
	e.notify(e.alert(entity, "firing", "Unhealthy"))
	recs := e.activities(entity)
	e.ok(!strings.Contains(kinds(recs[before:]), "post"), "a firing notification while muted posts no card", kinds(recs[before:]))
	heldIn := func() any { return e.section("mutes")[group]["held"] }
	e.ok(heldIn() != nil, "it is held in mutes[group].held", e.section("mutes")[group])
	e.ok(e.section("held")[group] == nil, "and not in the top-level held")

	e.restart()
	e.ok(heldIn() != nil, "the mute and its held notification survive the restart")
	e.ok(e.section("mutes")[group]["ended"] == nil, "the mute is still active")

	n := len(e.activities(entity))
	code, body, err = e.do(http.MethodPost, appResources+"mute", nil, url.Values{"card": {key}, "action": {"unmute"}})
	e.must(err == nil && code == http.StatusOK, "unmuted", code, string(body))
	e.ok(retry(15*time.Second, func() bool { return e.section("mutes")[group] == nil }), "the mute is cleared from the state file")
	e.ok(e.section("held")[group] == nil, "nothing left held")
	recs = e.activities(entity)
	e.ok(!strings.Contains(kinds(recs[n:]), "post"), "the test notification isn't re-posted (it isn't a Grafana alert)", kinds(recs[n:]))
}
