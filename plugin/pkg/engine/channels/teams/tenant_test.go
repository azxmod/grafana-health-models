package teams

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

const botID = "11111111-2222-3333-4444-555555555555"

// The conversation names the Teams tenant; the token keeps the bot's.
func TestPostNamesTheTeamsTenant(t *testing.T) {
	for _, c := range []struct{ teamsTenant, want string }{{"", "bot-tenant"}, {"teams-tenant", "teams-tenant"}} {
		var body string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			body = string(b)
			_, _ = w.Write([]byte(`{"id":"c","activityId":"a"}`))
		}))
		bot := newBotWithCredential(botID, "bot-tenant", "", srv.URL, localFakeCred{}, srv.Client()).InTeamsTenant(c.teamsTenant)
		if _, err := bot.post(context.Background(), "19:x@thread.tacv2", map[string]any{"type": "message"}); err != nil {
			t.Fatal(err)
		}
		srv.Close()
		if !strings.Contains(body, `"tenantId":"`+c.want+`"`) {
			t.Errorf("teams tenant %q: body %s", c.teamsTenant, body)
		}
	}
}

func TestExplainSaysWhatToDo(t *testing.T) {
	for _, c := range []struct {
		err        error
		want, next string
	}{
		{signInError{errors.New("AADSTS700016")}, "can't sign in (see Configuration > Connections)", "Contact your Grafana admin"},
		{&botError{status: 403, msg: `403 Forbidden {"error":{"code":"BotNotInConversationRoster"}}`}, "app isn't in this team or channel: add it in Teams, then post a test card", "Add the AzX Health Models app to the team"},
		{&botError{status: 403, msg: `403 Forbidden {"error":{"code":"BotDisabledByAdmin"}}`}, "organization blocked the AzX Health Models app", "Contact your Microsoft Teams admin"},
		{&botError{status: 404, msg: "404 Not Found"}, "channel wasn't found: check the channel ID", "Paste the channel's link"},
		{&botError{status: 400, msg: "400 Bad Request", answer: "Unknown conversation"}, "channel wasn't found", "Paste the channel's link"},
	} {
		got := explain(c.err)
		if s := card.Explain(got); !strings.Contains(s, c.want) {
			t.Errorf("%v: %q, want %q", c.err, s, c.want)
		}
		if s := card.NextStep(got); !strings.HasPrefix(s, c.next) {
			t.Errorf("%v: next step %q, want %q…", c.err, s, c.next)
		}
	}
	// The request's path names conversations on every call: only the answer counts
	if malformed := (&botError{status: 400, msg: "teams bot: POST v3/conversations: 400 Bad Request", answer: `{"error":{"code":"BadSyntax"}}`}); card.NextStep(explain(malformed)) != "" {
		t.Error("a malformed card was explained as a channel that wasn't found")
	}
	other := &botError{status: 500, msg: "500 boom"}
	if card.Explain(explain(other)) != "The chat couldn't be reached" || card.NextStep(explain(other)) != "" {
		t.Error("an error without words was changed, or got a next step")
	}
}
