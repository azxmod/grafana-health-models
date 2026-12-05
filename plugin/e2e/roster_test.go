//go:build e2e

package e2e

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// setRemoved takes a channel out of the fake chat channel's roster (the app removed from its team), or puts it back.
func (e *env) setRemoved(channel string, removed bool) {
	e.t.Helper()
	b, _ := json.Marshal(map[string]any{"channel": channel, "removed": removed})
	resp, err := http.Post(e.fake+"/_fake/removed", "application/json", strings.NewReader(string(b)))
	e.must(err == nil && resp.StatusCode == http.StatusNoContent, "the fake's roster set", err)
	resp.Body.Close()
}

// The bot isn't in the owner's channel (the app was removed from its team, or the channel ID is stale): the card is
// refused with BotNotInConversationRoster, the team's delivery says so in words, and nothing is lost: once the app is
// back in the channel the same alert's card posts.
func TestACardIsRefusedWhileTheAppIsNotInTheChannelAndPostsOnceItIs(t *testing.T) {
	e := newEnv(t)
	owner := e.teams[0]
	entity := "e2e-" + e.run + "-roster"
	e.resetFake()
	e.setRemoved(owner.channel, true)
	t.Cleanup(func() { e.setRemoved(owner.channel, false) })

	// Grafana's webhook may be answered with an error for the refusal: it sends the notification again
	e.do(http.MethodPost, appResources+"notify", e.alert(entity, "firing", "Unhealthy"), nil)
	e.ok(len(e.activities(entity)) == 0, "no card reached the channel", kinds(e.activities(entity)))
	var explained string
	e.ok(retry(30*time.Second, func() bool {
		code, body, err := e.do(http.MethodGet, appResources+"teams/"+owner.id, nil, nil)
		explained = string(body)
		return err == nil && code == http.StatusOK && strings.Contains(explained, "isn't in this team or channel")
	}), "the team's delivery explains that the app isn't in the channel", explained)

	e.setRemoved(owner.channel, false)
	e.must(retry(2*time.Minute, func() bool {
		e.do(http.MethodPost, appResources+"notify", e.alert(entity, "firing", "Unhealthy"), nil)
		return strings.Contains(kinds(e.activities(entity)), "post")
	}), "the card posts once the app is in the channel", kinds(e.activities(entity)))
	e.notify(e.alert(entity, "resolved", "Unhealthy"))
}
