package teamsfake

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/channels/teams/connector"
)

func roster(t *testing.T, srv *httptest.Server, channel string) (post, members int) {
	t.Helper()
	params := `{"isGroup":true,"activity":{"text":"a"},"channelData":{"channel":{"id":"` + channel + `"}}}`
	resp, _ := do(t, "POST", srv.URL+"/x/"+connector.Conversations, params)
	post = resp.StatusCode
	resp, _ = do(t, "GET", srv.URL+"/x/"+connector.MembersPath(channel), "")
	return post, resp.StatusCode
}

// A channel the bot isn't in is refused as Teams does: every channel is in until a list is set, then only the listed
// ones, less those taken out one by one.
func TestRoster(t *testing.T) {
	srv := httptest.NewServer(New())
	defer srv.Close()
	a, b := "19:a@thread.tacv2", "19:b@thread.tacv2"
	if p, m := roster(t, srv, a); p != 200 || m != 200 {
		t.Fatalf("no list: post %d, members %d", p, m)
	}
	do(t, "POST", srv.URL+"/_fake/channels", `["`+a+`"]`)
	if p, m := roster(t, srv, b); p != 403 || m != 403 {
		t.Errorf("a channel not in the list: post %d, members %d, want 403", p, m)
	}
	_, body := do(t, "POST", srv.URL+"/x/"+connector.Conversations, `{"isGroup":true,"activity":{"text":"a"},"channelData":{"channel":{"id":"`+b+`"}}}`)
	if !strings.Contains(body, "BotNotInConversationRoster") {
		t.Errorf("body %s", body)
	}
	if p, m := roster(t, srv, a); p != 200 || m != 200 {
		t.Errorf("a listed channel: post %d, members %d", p, m)
	}
	do(t, "POST", srv.URL+"/_fake/removed", `{"channel":"`+a+`","removed":true}`)
	if p, m := roster(t, srv, a); p != 403 || m != 403 {
		t.Errorf("a removed channel: post %d, members %d", p, m)
	}
	do(t, "POST", srv.URL+"/_fake/removed", `{"channel":"`+a+`","removed":false}`)
	if p, _ := roster(t, srv, a); p != 200 {
		t.Errorf("a channel put back: post %d", p)
	}
	do(t, "POST", srv.URL+"/_fake/channels", `[]`)
	if p, _ := roster(t, srv, a); p != 403 {
		t.Errorf("an empty list: post %d, want 403", p)
	}
	do(t, "POST", srv.URL+"/_fake/channels", ``)
	if p, m := roster(t, srv, b); p != 200 || m != 200 {
		t.Errorf("after the reset: post %d, members %d", p, m)
	}
}
