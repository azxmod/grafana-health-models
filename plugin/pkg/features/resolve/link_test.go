package resolve

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/db/dbtest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
)

// teamAdmins: org Admins, and the user "teamadmin" for team 7 only (the team whose channel the fake bot's is).
func teamAdmins(_ context.Context, u *backend.User, team string) (bool, error) {
	return u != nil && (u.Role == "Admin" || (u.Login == "teamadmin" && team == "7")), nil
}

// The fake bot's first card is message 1 of the owners' channel.
const cardLink = "https://teams.microsoft.com/l/message/19%3Achan%40thread.tacv2/1?tenantId=t&parentMessageId=1"

func (x fixture) callLink(role, login, method, link string, form url.Values) (int, answer, string) {
	if form == nil {
		form = url.Values{}
	}
	return x.callQuery(role, login, method, "link", link, form)
}

func TestPastedLinkOfACardWithARecordActsLikeTheButton(t *testing.T) {
	x := newFixture(t, "")
	x.send(t, firing)

	// Still fires: Keep, for the team's members; the strangers read nothing
	code, a, body := x.callLink("Editor", "member", http.MethodGet, cardLink, nil)
	if code != 200 || a.Outcome != Keep || a.Team != "7" || !a.CanResolve || a.MuteKey == "" || a.AzureAlertID == "" {
		t.Fatalf("firing: %d %s", code, body)
	}
	if _, a, _ := x.callLink("Viewer", "stranger", http.MethodGet, cardLink, nil); a.CanResolve || a.Outcome != "" {
		t.Errorf("a stranger reads %+v", a)
	}
	// A team admin who isn't a member is not the team's member: the record's team decides, as for the button
	if code, _, _ := x.callLink("Viewer", "teamadmin", http.MethodPost, cardLink, url.Values{"action": {Resolve}}); code != http.StatusForbidden {
		t.Errorf("a non-member closes: %d, want 403", code)
	}
	if code, _, body := x.callLink("Editor", "member", http.MethodPost, cardLink, url.Values{"action": {Resolve}}); code != http.StatusConflict {
		t.Errorf("Resolve while it fires: %d %s, want 409", code, body)
	}

	// Stopped: Resolve, redrawn closed with the thread line, as the button does
	x.am.Seen(resolved)
	code, a, body = x.callLink("Editor", "member", http.MethodPost, cardLink, url.Values{"action": {Resolve}})
	if code != 200 || !a.Done || a.Outcome != Closed {
		t.Fatalf("Resolve: %d %s", code, body)
	}
	if !strings.Contains(notifytest.LastUpdate(t, x.bot), "Checkout closed by member") || len(x.bot.Replies) != 1 {
		t.Errorf("the card is not closed with its thread line:\n%s", notifytest.LastUpdate(t, x.bot))
	}
}

func TestPastedLinkOfAMessageWithoutARecordIsForAdminsOfItsChannel(t *testing.T) {
	x := newFixture(t, "")
	x.send(t, firing)
	// The state is lost: a notifier that knows no card, on the same bot
	lost := func() fixture {
		n := notify.New(notify.Options{Channels: map[string]card.Poster{card.KindTeams: x.bot}, State: state.OpenUnlocked(state.Use(dbtest.DB(t))), FiringNow: x.am.Read,
			Operations: teamOps, ResolveSecret: secret})
		return fixture{n: n, r: New(n, mayMembers, teamAdmins, x.am.Fired), am: x.am, bot: x.bot}
	}
	y := lost()
	if _, a, body := y.callLink("Editor", "member", http.MethodGet, cardLink, nil); a.CanResolve || a.Outcome != "" {
		t.Errorf("a plain member reads: %s, want nothing offered", body)
	}
	for name, who := range map[string][2]string{"a member": {"Editor", "member"}, "a team admin of another team": {"Editor", "teamadmin8"},
		"someone else": {"Viewer", "stranger"}} {
		if code, _, body := y.callLink(who[0], who[1], http.MethodPost, cardLink, url.Values{"action": {Resolve}}); code != http.StatusForbidden ||
			!strings.Contains(body, "org Admin or the admin of the team") {
			t.Errorf("%s closes: %d %s, want 403 and why", name, code, body)
		}
	}
	if len(x.bot.Updates) != 1 {
		t.Fatalf("updates = %d: a refusal changed the card", len(x.bot.Updates))
	}

	// The team's admin, and an org Admin, may: the page warns first, Close replaces the message
	for _, who := range [][2]string{{"Editor", "teamadmin"}, {"Admin", "root"}} {
		y := lost()
		code, a, body := y.callLink(who[0], who[1], http.MethodGet, cardLink, nil)
		if code != 200 || a.Outcome != Orphan || !a.CanResolve {
			t.Fatalf("%s reads: %d %s", who[1], code, body)
		}
		if code, _, body := y.callLink(who[0], who[1], http.MethodPost, cardLink, url.Values{"action": {Reconnect}}); code != http.StatusConflict {
			t.Errorf("Reconnect without a card key: %d %s, want 409", code, body)
		}
		code, a, body = y.callLink(who[0], who[1], http.MethodPost, cardLink, url.Values{"action": {Resolve}})
		if code != 200 || !a.Done {
			t.Fatalf("%s closes: %d %s", who[1], code, body)
		}
		last := notifytest.LastUpdate(t, x.bot)
		if !strings.Contains(last, "Closed by "+who[1]+". Grafana had no record of this card.") || strings.Contains(last, "Action.") {
			t.Errorf("the message is not the short closed card:\n%s", last)
		}
	}
	if len(x.bot.Replies) != 0 {
		t.Errorf("replies = %d, want none without a record", len(x.bot.Replies))
	}
}

func TestPastedLinkRefusals(t *testing.T) {
	x := newFixture(t, "")
	x.send(t, firing)
	for name, link := range map[string]string{
		"not a link":    "close it please",
		"another host":  "https://example.com/l/message/19%3Achan%40thread.tacv2/1",
		"http":          "http://teams.microsoft.com/l/message/19%3Achan%40thread.tacv2/1",
		"a bad message": "https://teams.microsoft.com/l/message/19%3Achan%40thread.tacv2/",
	} {
		if code, _, body := x.callLink("Admin", "root", http.MethodGet, link, nil); code != http.StatusBadRequest || !strings.Contains(body, "not a link to a card") {
			t.Errorf("%s: %d %s, want 400", name, code, body)
		}
	}
	// A channel no owner has
	if code, _, body := x.callLink("Admin", "root", http.MethodPost, "https://teams.microsoft.com/l/message/19%3Aother%40thread.tacv2/1", url.Values{"action": {Resolve}}); code != http.StatusForbidden ||
		!strings.Contains(body, "any owner") {
		t.Errorf("a channel no owner has: %d %s, want 403", code, body)
	}
	if code, _, _ := x.call("Admin", "root", http.MethodGet, "", nil); code != http.StatusBadRequest {
		t.Errorf("no token and no link: %d, want 400", code)
	}
}

// A message that is an older card of a group with a newer one is replaced, not reopened; a resolved record of the message
// is closed whether or not the alert fires.
func TestOlderCardsAndResolvedRecords(t *testing.T) {
	x := newFixture(t, "")
	x.send(t, firing)
	old := x.token(t)
	x.send(t, resolved, firing) // the first card resolves; the next incident posts a new one
	if x.bot.Posts != 2 {
		t.Fatalf("posts = %d, want a new card for the new incident", x.bot.Posts)
	}
	if _, a, body := x.call("Editor", "member", http.MethodGet, old, nil); a.Outcome != Replaced {
		t.Errorf("the older card while it fires: %s, want Replaced", body)
	}
	if code, _, body := x.call("Editor", "member", http.MethodPost, old, url.Values{"action": {Reconnect}}); code != http.StatusConflict {
		t.Errorf("Reconnect of an older card: %d %s, want 409", code, body)
	}
	x.am.Seen(resolved)
	code, a, body := x.call("Editor", "member", http.MethodPost, old, url.Values{"action": {Resolve}})
	if code != 200 || !a.Done {
		t.Fatalf("Resolve of the older card: %d %s", code, body)
	}
	if last := notifytest.LastUpdate(t, x.bot); !strings.Contains(last, "A newer card replaced this one.") {
		t.Errorf("the older card says:\n%s", last)
	}

	// A card Grafana resolved: closed, also if the alert fires again before its next card
	y := newFixture(t, "")
	y.send(t, firing)
	tok := y.token(t)
	y.send(t, resolved)
	y.am.Seen(firing)
	if _, a, body := y.call("Editor", "member", http.MethodGet, tok, nil); a.Outcome != Closed {
		t.Errorf("a resolved card while the alert fires again: %s, want Closed (no Reconnect)", body)
	}
	if code, _, _ := y.call("Editor", "member", http.MethodPost, tok, url.Values{"action": {Reconnect}}); code != http.StatusConflict {
		t.Errorf("Reconnect of a resolved card: %d, want 409", code)
	}
}
