package teams

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"

	"github.com/azxmod/grafana-health-models/pkg/engine/channels/teams/teamsfake"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

type fakeCred struct{}

func (fakeCred) GetToken(context.Context, policy.TokenRequestOptions) (azcore.AccessToken, error) {
	return azcore.AccessToken{Token: "tok", ExpiresOn: time.Now().Add(time.Hour)}, nil
}

func testBot(t *testing.T, f *teamsfake.Server) BotChannel {
	f.Token = "tok"
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return BotChannel{Bot: newBotWithCredential("app", "tenant", "19:chan@thread.tacv2", srv.URL+"/teams/", fakeCred{}, srv.Client())}
}

func notice(state string) card.Notice {
	return card.Notice{Payload: card.Payload{Alerts: []card.Alert{{Status: "firing",
		Labels: map[string]string{"model_id": "/m/shop", "model": "shop", "entity": "checkout", "commitment": "Checkout", "state": state}}}}}
}

// A card is posted as a new thread in the default channel, updated in place and replied to in its thread.
func TestBotPostsUpdatesAndReplies(t *testing.T) {
	f := teamsfake.New()
	ch := testBot(t, f)
	ctx := context.Background()
	ref, err := ch.Post(ctx, "", notice("Degraded"))
	if err != nil || ref.Kind != card.KindTeams || string(ref.ID) != `{"conversationId":"19:chan@thread.tacv2;messageid=1","activityId":"1"}` {
		t.Fatalf("post: %+v, %v", ref, err)
	}
	if err := ch.Update(ctx, ref, notice("Unhealthy")); err != nil {
		t.Fatal(err)
	}
	if err := ch.Reply(ctx, ref, []card.ThreadLine{{Text: "Checkout is unhealthy", Icon: "ErrorCircle", Color: "Attention"}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"post POST /teams/v3/conversations",
		"update PUT /teams/v3/conversations/19:chan@thread.tacv2%3Bmessageid=1/activities/1",
		"reply POST /teams/v3/conversations/19:chan@thread.tacv2%3Bmessageid=1/activities/1",
	}
	recs := f.Records()
	var got []string
	for _, r := range recs {
		got = append(got, r.Kind+" "+r.Method+" "+r.Path)
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if recs[0].Channel != "19:chan@thread.tacv2" || recs[2].ReplyTo != "1" {
		t.Errorf("records: %+v", recs)
	}
	for i, wantText := range []string{`"text":"Checkout is degraded"`, `"text":"Checkout is unhealthy"`, `"text":"Checkout is unhealthy"`} {
		if !strings.Contains(string(recs[i].Activity), wantText) {
			t.Errorf("call %d: want %s:\n%s", i, wantText, recs[i].Activity)
		}
	}
}

// A card that can't be updated (deleted, or not the bot's) is ErrCardGone, so the notifier posts a new one.
func TestBotCardGone(t *testing.T) {
	f := teamsfake.New()
	ch := testBot(t, f)
	ctx := context.Background()
	ref, _ := ch.Post(ctx, "", notice("Unhealthy"))
	f.SetGone(true)
	if err := ch.Update(ctx, ref, notice("Unhealthy")); !errors.Is(err, card.ErrCardGone) {
		t.Errorf("deleted card: %v, want ErrCardGone", err)
	}
	if err := ch.Update(ctx, card.Ref{Kind: "chat", ID: json.RawMessage(`"m1"`)}, notice("Unhealthy")); !errors.Is(err, card.ErrCardGone) {
		t.Errorf("another channel's card: %v, want ErrCardGone", err)
	}
}

func TestBotRetriesWhenThrottled(t *testing.T) {
	f := teamsfake.New()
	f.Throttle(2)
	ch := testBot(t, f)
	if _, err := ch.Post(context.Background(), "", notice("Unhealthy")); err != nil || len(f.Records()) != 1 || f.Requests() != 3 {
		t.Errorf("err = %v, posts = %d, calls = %d; want the third attempt to post", err, len(f.Records()), f.Requests())
	}
	before := f.Requests()
	f.Throttle(5)
	if _, err := ch.Post(context.Background(), "", notice("Unhealthy")); err == nil || f.Requests()-before != maxAttempts {
		t.Errorf("err = %v after %d calls; want an error after %d attempts", err, f.Requests()-before, maxAttempts)
	}
}

// The fake bot (local testing) signs in to nothing and posts to the fake connector.
func TestFakeBotPostsToTheFake(t *testing.T) {
	f := teamsfake.New()
	srv := httptest.NewServer(f)
	defer srv.Close()
	ch := BotChannel{Bot: NewFakeBot(srv.URL+"/teams/", "19:fake@thread.tacv2", srv.Client())}
	if _, err := ch.Post(context.Background(), "", notice("Unhealthy")); err != nil {
		t.Fatal(err)
	}
	if r := f.Records(); len(r) != 1 || r[0].Channel != "19:fake@thread.tacv2" {
		t.Errorf("records: %+v", r)
	} else if !strings.Contains(r[0].Summary, "is unhealthy") {
		t.Errorf("the post's summary is %q, want the card's heading", r[0].Summary)
	}
}

// The Workflow link only posts, to the team's link (the target): the card as the body, no reference to update; its
// URL (a signature) never shows.
func TestWorkflowPosts(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
	}))
	defer srv.Close()
	wf := Workflow{HTTP: srv.Client(), AnyHost: true}
	ref, err := wf.Post(context.Background(), srv.URL, notice("Unhealthy"))
	if err != nil || ref.Kind != card.KindWorkflow || ref.ID != nil || len(bodies) != 1 ||
		!strings.Contains(bodies[0], `"text":"Checkout is unhealthy"`) {
		t.Fatalf("post: %+v, %v, %v", ref, err, bodies)
	}
	srv.Close()
	if _, err := wf.Post(context.Background(), srv.URL, notice("Unhealthy")); err == nil || strings.Contains(err.Error(), srv.URL) {
		t.Errorf("err = %v, want an error without the URL", err)
	}
}

// The check posts nothing and answers like a post: the app removed, a shared channel's paged call, a working one.
func TestBotCheck(t *testing.T) {
	f := teamsfake.New()
	srv := httptest.NewServer(f)
	defer srv.Close()
	ch := BotChannel{Bot: NewFakeBot(srv.URL+"/teams/", "19:fake@thread.tacv2", srv.Client())}
	if err := ch.Check(context.Background(), "19:a@thread.tacv2"); err != nil {
		t.Fatalf("a channel with the app: %v", err)
	}
	f.SetShared(true)
	if err := ch.Check(context.Background(), "19:a@thread.tacv2"); err != nil {
		t.Errorf("a shared channel: %v; want the plain members call to pass", err)
	}
	f.SetRemoved(true)
	err := ch.Check(context.Background(), "19:a@thread.tacv2")
	if !card.Checkable(err) || !strings.Contains(card.Explain(err), "isn't in this team or channel") || card.NextStep(err) == "" {
		t.Errorf("the app removed: %v; want the reason and the next step", err)
	}
	if len(f.Records()) != 0 {
		t.Errorf("the check posted: %+v", f.Records())
	}
}
