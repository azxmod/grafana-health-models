package slack

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/channels/slack/slackfake"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

func setup(t *testing.T) (*Channel, *slackfake.Server) {
	t.Helper()
	fake := slackfake.New()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	return &Channel{Client: NewClient("xoxb-test", srv.URL+"/api/", srv.Client())}, fake
}

func notice(state string) card.Notice {
	return card.Notice{Payload: card.Payload{ExternalURL: "http://g:3000", Alerts: []card.Alert{{
		Status: "firing", StartsAt: time.Now(),
		Labels:      map[string]string{"alertname": "x", "state": state, "commitment": "Checkout", "model": "shop", "model_id": "custom/shop", "entity": "Checkout"},
		Annotations: map[string]string{}}}}}
}

func TestPostUpdateReply(t *testing.T) {
	ch, fake := setup(t)
	ctx := context.Background()
	n := notice("Unhealthy")
	n.Notify = []card.Tag{{ID: "S1", Name: "@oncall"}}
	ref, err := ch.Post(ctx, "C0123456789", n)
	if err != nil {
		t.Fatal(err)
	}
	if ref.Kind != card.KindSlack || !strings.Contains(ref.Link, "C0123456789") || !ch.InTarget(ref, "C0123456789") || ch.InTarget(ref, "C999999999") {
		t.Errorf("ref %+v", ref)
	}
	if err := ch.Update(ctx, ref, notice("Degraded")); err != nil {
		t.Fatal(err)
	}
	if _, err := ch.ReplyMentioning(ctx, ref, []card.ThreadLine{{Text: "Checkout  Unhealthy", Icon: "ErrorCircle"}}, time.Now(), n.Notify); err != nil {
		t.Fatal(err)
	}
	recs := fake.Records()
	if len(recs) != 3 || recs[0].Kind != slackfake.KindPost || recs[1].Kind != slackfake.KindUpdate || recs[2].Kind != slackfake.KindReply {
		t.Fatalf("records %+v", recs)
	}
	if recs[1].TS != recs[0].TS || recs[2].ThreadTS != recs[0].TS {
		t.Errorf("update and reply are not about the card: %+v", recs)
	}
	if !strings.Contains(string(recs[0].Blocks), "!subteam^S1") || !strings.Contains(string(recs[2].Blocks), "!subteam^S1") {
		t.Errorf("the mentions are missing: %s / %s", recs[0].Blocks, recs[2].Blocks)
	}
}

func TestEmbeddedImageIsUploadedOnce(t *testing.T) {
	ch, fake := setup(t)
	ctx := context.Background()
	n := notice("Unhealthy")
	n.EmbedImages = true
	n.Image = card.GraphImage{LightPNG: "\x89PNGlight", DarkPNG: "\x89PNGdark"}
	ref, err := ch.Post(ctx, "C0123456789", n)
	if err != nil {
		t.Fatal(err)
	}
	if err := ch.Update(ctx, ref, n); err != nil {
		t.Fatal(err)
	}
	uploads := 0
	for _, r := range fake.Records() {
		if r.Kind == slackfake.KindUpload {
			uploads++
			if r.Bytes != len("\x89PNGlight") {
				t.Errorf("uploaded %d bytes", r.Bytes)
			}
		}
	}
	if uploads != 1 {
		t.Errorf("%d uploads, want 1", uploads)
	}
	if last := fake.Records()[len(fake.Records())-1]; !strings.Contains(string(last.Blocks), `"slack_file"`) {
		t.Errorf("the update has no uploaded image: %s", last.Blocks)
	}
}

func TestFailuresAreExplained(t *testing.T) {
	ch, fake := setup(t)
	ctx := context.Background()
	fake.SetChannels([]string{"C0123456789"})
	_, err := ch.Post(ctx, "C0999999999", notice("Unhealthy"))
	if !card.Checkable(err) || !strings.Contains(card.Explain(err), "isn't in the channel") || !strings.Contains(card.NextStep(err), "/invite") {
		t.Errorf("not in channel: %v / %q / %q", err, card.Explain(err), card.NextStep(err))
	}
	if err := ch.Check(ctx, "C0999999999"); !card.Checkable(err) {
		t.Errorf("check of a channel the bot is not in: %v", err)
	}
	if err := ch.Check(ctx, "C0123456789"); err != nil {
		t.Errorf("check: %v", err)
	}
	if _, err := ch.Post(ctx, "nope", notice("Unhealthy")); !strings.Contains(card.Explain(err), "no channel") {
		t.Errorf("no channel: %v", err)
	}
	bad := &Channel{Client: NewClient("wrong", ch.Client.base, http.DefaultClient)}
	if _, err := bad.Post(ctx, "C0123456789", notice("Unhealthy")); !strings.Contains(card.Explain(err), "bot token") {
		t.Errorf("bad token: %v", err)
	}
}

func TestUpdateOfAMissingMessageIsGone(t *testing.T) {
	ch, _ := setup(t)
	gone := card.Ref{Kind: card.KindSlack, ID: []byte(`{"channel":"C0123456789","ts":"1.000001"}`)}
	if err := ch.Update(context.Background(), gone, notice("Unhealthy")); !errors.Is(err, card.ErrCardGone) {
		t.Errorf("update: %v", err)
	}
	other := card.Ref{Kind: card.KindTeams, ID: []byte(`{}`)}
	if err := ch.Update(context.Background(), other, notice("Unhealthy")); !errors.Is(err, card.ErrCardGone) {
		t.Errorf("a Teams card: %v", err)
	}
}

func TestThrottledCallsAreRetried(t *testing.T) {
	ch, fake := setup(t)
	fake.Throttle(1)
	if _, err := ch.Post(context.Background(), "C0123456789", notice("Unhealthy")); err != nil {
		t.Errorf("post after a 429: %v", err)
	}
}

func TestGroupsAndSignIn(t *testing.T) {
	ch, fake := setup(t)
	fake.SetGroups([]slackfake.Group{{ID: "S1", Handle: "oncall", Name: "On call"}})
	tags, err := ch.Groups(context.Background())
	if err != nil || len(tags) != 1 || tags[0].ID != "S1" || tags[0].Name != "@oncall" {
		t.Errorf("groups %+v %v", tags, err)
	}
	if err := ch.SignIn(context.Background()); err != nil {
		t.Errorf("sign in: %v", err)
	}
}

// A long Retry-After fails the call at once, so a throttled channel doesn't hold up other teams' cards.
func TestLongRetryAfterFailsFast(t *testing.T) {
	ch, fake := setup(t)
	fake.ThrottleFor(5, "30")
	start := time.Now()
	_, err := ch.Post(context.Background(), "C0123456789", notice("Unhealthy"))
	if err == nil || time.Since(start) > 2*time.Second {
		t.Errorf("a 30 s Retry-After: err %v after %v", err, time.Since(start))
	}
	if !strings.Contains(card.Explain(err), "limiting") {
		t.Errorf("reason %q", card.Explain(err))
	}
}

func embedded(png string) card.Notice {
	n := notice("Unhealthy")
	n.EmbedImages = true
	n.Image = card.GraphImage{LightPNG: png}
	return n
}

// An image Slack refuses never blocks the card: it is posted without it, with the reason, and the next card uploads again.
func TestRefusedImageDoesNotBlockTheCard(t *testing.T) {
	ch, fake := setup(t)
	ctx := context.Background()
	fake.RefuseFiles(true)
	ref, err := ch.Post(ctx, "C0123456789", embedded("\x89PNGa"))
	if err != nil {
		t.Fatalf("a refused image blocked the card: %v", err)
	}
	var post slackfake.Record
	for _, r := range fake.Records() {
		if r.Kind == slackfake.KindPost {
			post = r
		}
	}
	if strings.Contains(string(post.Blocks), "slack_file") || !strings.Contains(string(post.Blocks), "Graph not shown") {
		t.Errorf("the card has the refused image or no reason: %s", post.Blocks)
	}
	if err := ch.Update(ctx, ref, embedded("\x89PNGa")); err != nil {
		t.Errorf("update with a refused image: %v", err)
	}
	fake.RefuseFiles(false)
	if err := ch.Update(ctx, ref, embedded("\x89PNGa")); err != nil {
		t.Fatal(err)
	}
	last := fake.Records()[len(fake.Records())-1]
	if !strings.Contains(string(last.Blocks), "slack_file") {
		t.Errorf("the image doesn't come back once Slack takes it: %s", last.Blocks)
	}
}

// A file no card shows any more is deleted; one another card still shows stays.
func TestReplacedImageIsDeleted(t *testing.T) {
	ch, fake := setup(t)
	ctx := context.Background()
	deleted := func() int {
		n := 0
		for _, r := range fake.Records() {
			if r.Kind == slackfake.KindDelete {
				n++
			}
		}
		return n
	}
	a, err := ch.Post(ctx, "C0123456789", embedded("\x89PNGa"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := ch.Post(ctx, "C0999999999", embedded("\x89PNGa")) // a copy: the same picture, the same file
	if err != nil {
		t.Fatal(err)
	}
	if err := ch.Update(ctx, a, embedded("\x89PNGb")); err != nil {
		t.Fatal(err)
	}
	if deleted() != 0 {
		t.Errorf("a file another card shows was deleted")
	}
	if err := ch.Update(ctx, b, embedded("\x89PNGb")); err != nil {
		t.Fatal(err)
	}
	if deleted() != 1 {
		t.Errorf("%d files deleted, want the replaced one", deleted())
	}
	if err := ch.Update(ctx, b, embedded("\x89PNGb")); err != nil || deleted() != 1 {
		t.Errorf("an unchanged image deleted a file: %v, %d", err, deleted())
	}
}
