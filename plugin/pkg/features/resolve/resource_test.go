package resolve

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/db/dbtest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
)

const secret = "bot secret"

type fixture struct {
	n    *notify.Notifier
	r    *Resolver
	am   *notifytest.Alertmanager
	bot  *notifytest.FakeBot
	file string
}

var (
	firing   = card.Payload{Alerts: []card.Alert{notifytest.Alert("firing", "Unhealthy")}}
	resolved = card.Payload{Alerts: []card.Alert{notifytest.Alert("resolved", "Unhealthy")}}
)

// teamOps: the shop model owned by team 7 (all its entities), whose channel is the fake bot's.
func teamOps() notify.Operations {
	return notify.Operations{Notifications: true, Teams: []notify.Team{{ID: "7",
		Targets: map[string]string{card.KindTeams: "19:chan@thread.tacv2"}}}}
}

// mayMembers lets the users named "member" and org Admins act.
func mayMembers(_ context.Context, u *backend.User, _ string) (bool, error) {
	return u != nil && (u.Role == "Admin" || u.Login == "member"), nil
}

func newFixture(t *testing.T, file string) fixture {
	t.Helper()
	if file == "" {
		file = filepath.Join(t.TempDir(), "state")
	}
	am, bot := notifytest.NewAlertmanager(), &notifytest.FakeBot{}
	n := notify.New(notify.Options{Channels: map[string]card.Poster{card.KindTeams: bot}, State: state.OpenUnlocked(state.Use(statetest.At(file))),
		FiringNow: am.Read, Operations: teamOps, ResolveSecret: secret})
	return fixture{n: n, r: New(n, mayMembers, teamAdmins, am.Fired), am: am, bot: bot, file: file}
}

func (x fixture) send(t *testing.T, ps ...card.Payload) {
	t.Helper()
	notifytest.Send(t, x.n.HandleNotify, x.am, ps...)
}

// token is the Resolve token on the last card the bot was sent.
func (x fixture) token(t *testing.T) string {
	t.Helper()
	s := notifytest.LastUpdate(t, x.bot)
	_, rest, ok := strings.Cut(s, "/resolve?c=")
	if !ok {
		t.Fatalf("no Resolve link in the card:\n%s", s)
	}
	tok, _, _ := strings.Cut(rest, `"`)
	return tok
}

func (x fixture) call(role, login, method, token string, form url.Values) (int, answer, string) {
	return x.callQuery(role, login, method, "c", token, form)
}

// callQuery is call with the card named by the parameter: its token (c) or a pasted link (link).
func (x fixture) callQuery(role, login, method, param, value string, form url.Values) (int, answer, string) {
	target := "/resolve?" + param + "=" + url.QueryEscape(value)
	body := strings.NewReader("")
	if method == http.MethodPost {
		target = "/resolve"
		form.Set(param, value)
		body = strings.NewReader(form.Encode())
	}
	r := httptest.NewRequest(method, target, body)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("X-Grafana-Org-Id", "1")
	r = r.WithContext(backend.WithUser(r.Context(), &backend.User{Login: login, Role: role}))
	w := httptest.NewRecorder()
	x.r.HandleResolve(w, r)
	var s answer
	_ = json.Unmarshal(w.Body.Bytes(), &s)
	return w.Code, s, w.Body.String()
}

func TestNewBotCardIsPostedThenUpdatedWithResolve(t *testing.T) {
	x := newFixture(t, "")
	x.send(t, firing)
	if got := x.bot.Calls; len(got) != 2 || got[0] != notifytest.PostCard || got[1] != notifytest.PutCard1 {
		t.Fatalf("calls = %v, want the post, then the update", got)
	}
	if x.bot.Posts != 1 || len(x.bot.Updates) != 1 {
		t.Errorf("posts %d, updates %d; want 1 and 1", x.bot.Posts, len(x.bot.Updates))
	}
	_ = x.token(t)
}

func TestOutcomes(t *testing.T) {
	x := newFixture(t, "")
	x.send(t, firing)
	tok := x.token(t)

	// Still fires, with a record: Acknowledge and Mute, no Resolve
	code, s, body := x.call("Editor", "member", http.MethodGet, tok, nil)
	if code != 200 || s.Outcome != Keep || !s.CanResolve || s.MuteKey == "" || s.AzureAlertID == "" || s.Commitment != "Checkout" || s.Team != "7" {
		t.Fatalf("firing with a record: %d %s", code, body)
	}
	if code, _, body := x.call("Editor", "member", http.MethodPost, tok, url.Values{"action": {Resolve}}); code != http.StatusConflict {
		t.Errorf("Resolve while it fires: %d %s, want 409", code, body)
	}

	// Stopped: Resolve
	x.am.Seen(resolved)
	if _, s, body := x.call("Editor", "member", http.MethodGet, tok, nil); s.Outcome != Resolve {
		t.Fatalf("stopped: %s", body)
	}
	code, s, body = x.call("Editor", "member", http.MethodPost, tok, url.Values{"action": {Resolve}})
	if code != 200 || !s.Done || s.Outcome != Closed {
		t.Fatalf("Resolve: %d %s", code, body)
	}
	last := notifytest.LastUpdate(t, x.bot)
	if !strings.Contains(last, "Checkout closed by member") || strings.Contains(last, "/resolve?c=") {
		t.Errorf("closed card:\n%s", last)
	}
	if n := len(x.bot.Replies); n != 1 {
		t.Fatalf("replies = %d, want 1", n)
	}
	if r, _ := json.Marshal(x.bot.Replies[0]); !strings.Contains(string(r), "Closed by member; the alert had stopped") {
		t.Errorf("thread reply: %s", r)
	}
	if _, s, _ := x.call("Editor", "member", http.MethodGet, tok, nil); s.Outcome != Closed {
		t.Errorf("after closing: %+v, want closed", s)
	}

	// The record is closed: the next incident posts a new card
	x.send(t, firing)
	if x.bot.Posts != 2 {
		t.Errorf("posts = %d, want a new card after the close", x.bot.Posts)
	}
}

func TestResolveWithoutARecordReplacesTheMessage(t *testing.T) {
	x := newFixture(t, "")
	x.send(t, firing)
	tok := x.token(t)
	// The state is lost: a new notifier knows no card, the link still works
	x.am.Seen(resolved)
	before := len(x.bot.Updates)
	code, s, body := x.callWith(t, x.bot, "Admin", "root", http.MethodPost, tok, url.Values{"action": {Resolve}})
	if code != 200 || !s.Done {
		t.Fatalf("Resolve without a record: %d %s", code, body)
	}
	if len(x.bot.Updates) != before+1 {
		t.Fatalf("updates = %d, want one more", len(x.bot.Updates))
	}
	last := notifytest.LastUpdate(t, x.bot)
	if !strings.Contains(last, "Closed by root. Grafana had no record of this card.") || strings.Contains(last, "Action.") {
		t.Errorf("short closed card:\n%s", last)
	}
	if len(x.bot.Replies) != 0 {
		t.Errorf("replies = %d, want none without a record", len(x.bot.Replies))
	}
}

// callWith is call on a notifier of a lost state that talks to the same bot.
func (x fixture) callWith(t *testing.T, bot *notifytest.FakeBot, role, login, method, token string, form url.Values) (int, answer, string) {
	n := notify.New(notify.Options{Channels: map[string]card.Poster{card.KindTeams: bot}, State: state.OpenUnlocked(state.Use(dbtest.DB(t))), FiringNow: x.am.Read,
		Operations: teamOps, ResolveSecret: secret})
	return fixture{n: n, r: New(n, mayMembers, teamAdmins, x.am.Fired), am: x.am, bot: bot}.call(role, login, method, token, form)
}

func TestReconnectTakesTheCardBack(t *testing.T) {
	x := newFixture(t, "")
	x.send(t, firing)
	tok := x.token(t)
	// A lost state; the alert still fires
	n := notify.New(notify.Options{Channels: map[string]card.Poster{card.KindTeams: x.bot}, State: state.OpenUnlocked(state.Use(dbtest.DB(t))), FiringNow: x.am.Read,
		Operations: teamOps, ResolveSecret: secret})
	y := fixture{n: n, r: New(n, mayMembers, teamAdmins, x.am.Fired), am: x.am, bot: x.bot}

	code, s, body := y.call("Editor", "member", http.MethodGet, tok, nil)
	if code != 200 || s.Outcome != Reconnect {
		t.Fatalf("firing without a record: %d %s", code, body)
	}
	if code, _, body := y.call("Editor", "member", http.MethodPost, tok, url.Values{"action": {Resolve}}); code != http.StatusConflict {
		t.Errorf("Resolve while it fires, without a record: %d %s, want 409", code, body)
	}
	before := len(x.bot.Updates)
	code, s, body = y.call("Editor", "member", http.MethodPost, tok, url.Values{"action": {Reconnect}, "base": {"http://evil.example"}})
	if code != 200 || !s.Done || s.Outcome != Keep {
		t.Fatalf("Reconnect: %d %s", code, body)
	}
	if len(x.bot.Updates) != before+1 {
		t.Fatalf("updates = %d, want the card redrawn once", len(x.bot.Updates))
	}
	last := notifytest.LastUpdate(t, x.bot)
	for _, want := range []string{"Checkout is unhealthy", "\"/a/azxmod-healthmodels-app/mute?card=", "/resolve?c="} {
		if !strings.Contains(last, want) {
			t.Errorf("reconnected card lacks %q:\n%s", want, last)
		}
	}
	if strings.Contains(last, "evil.example") {
		t.Errorf("the card links to a host the page sent:\n%s", last)
	}

	// Now an ordinary open card: the resolve updates it in place, no new post
	posts := x.bot.Posts
	notifytest.Send(t, n.HandleNotify, x.am, resolved)
	if x.bot.Posts != posts || !strings.Contains(notifytest.LastUpdate(t, x.bot), "Checkout recovered") {
		t.Errorf("the resolve did not update the reconnected card (posts %d → %d)", posts, x.bot.Posts)
	}
	if _, s, _ := y.call("Editor", "member", http.MethodGet, tok, nil); s.Outcome != Closed {
		t.Errorf("after the recovery: %+v, want Closed", s)
	}
}

func TestRefusals(t *testing.T) {
	x := newFixture(t, "")
	x.send(t, firing)
	tok := x.token(t)

	// A user outside the team reads nothing and can't act
	if code, s, body := x.call("Viewer", "stranger", http.MethodGet, tok, nil); code != 200 || s.CanResolve || s.Outcome != "" {
		t.Errorf("stranger reads: %d %s", code, body)
	}
	x.am.Seen(resolved)
	if code, _, body := x.call("Viewer", "stranger", http.MethodPost, tok, url.Values{"action": {Resolve}}); code != http.StatusForbidden || !strings.Contains(body, "member of its team") {
		t.Errorf("stranger resolves: %d %s, want 403", code, body)
	}

	body, sig, _ := strings.Cut(tok, ".")
	other := card.NewSigner("another secret").Sign(card.Claims{Key: "teams|team:7|x|y", Ref: card.Ref{Kind: card.KindTeams, ID: json.RawMessage(`{"conversationId":"19:chan@thread.tacv2;messageid=1","activityId":"1"}`)}}, time.Now())
	for name, bad := range map[string]string{"altered": body + "A." + sig, "other secret": other, "junk": "xyz"} {
		if code, _, msg := x.call("Admin", "root", http.MethodGet, bad, nil); code != http.StatusBadRequest || !strings.Contains(msg, "can't be used") {
			t.Errorf("%s: %d %s, want 400 with the reason", name, code, msg)
		}
	}
	if _, _, msg := x.call("Admin", "root", http.MethodGet, other, nil); !strings.Contains(msg, "key changed") {
		t.Errorf("a link of another secret says: %s", msg)
	}

	// Signed, but a channel the team doesn't own
	elsewhere := card.NewSigner(secret).Sign(card.Claims{Key: "teams|team:7|x|y", Ref: card.Ref{Kind: card.KindTeams,
		ID: json.RawMessage(`{"conversationId":"19:other@thread.tacv2;messageid=1","activityId":"1"}`)}}, time.Now())
	if code, _, msg := x.call("Admin", "root", http.MethodGet, elsewhere, nil); code != http.StatusForbidden || !strings.Contains(msg, "channel") {
		t.Errorf("another channel: %d %s, want 403", code, msg)
	}
}

func TestWorkflowCardsHaveNoResolve(t *testing.T) {
	post := &notifytest.PostOnly{}
	file := filepath.Join(t.TempDir(), "state")
	ops := func() notify.Operations {
		o := teamOps()
		o.Teams[0].Targets = map[string]string{card.KindWorkflow: "https://workflow.example/hook"}
		return o
	}
	am := notifytest.NewAlertmanager()
	n := notify.New(notify.Options{Channels: map[string]card.Poster{card.KindWorkflow: post}, State: state.OpenUnlocked(state.Use(statetest.At(file))),
		FiringNow: am.Read, Operations: ops, ResolveSecret: secret})
	notifytest.Send(t, n.HandleNotify, am, firing)
	if len(post.Posts) != 1 || strings.Contains(post.Posts[0], "/resolve?c=") {
		t.Errorf("a Workflow card has Resolve:\n%v", post.Posts)
	}
}

func TestNoSecretNoResolve(t *testing.T) {
	file := filepath.Join(t.TempDir(), "state")
	bot, am := &notifytest.FakeBot{}, notifytest.NewAlertmanager()
	n := notify.New(notify.Options{Channels: map[string]card.Poster{card.KindTeams: bot}, State: state.OpenUnlocked(state.Use(statetest.At(file))),
		FiringNow: am.Read, Operations: teamOps})
	notifytest.Send(t, n.HandleNotify, am, firing)
	if len(bot.Updates) != 0 || bot.Posts != 1 {
		t.Errorf("without a secret the card is posted once, not updated (posts %d, updates %d)", bot.Posts, len(bot.Updates))
	}
	if _, err := os.Stat(file); err != nil {
		t.Error(err)
	}
}
