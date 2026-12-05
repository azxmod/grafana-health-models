package teams

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/channels/teams/teamsfake"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// The tags are Graph's list of the Teams team, read with the bot's token; a 403 says the app lacks its permission.
func TestBotListsTags(t *testing.T) {
	f := teamsfake.New()
	f.SetTags([]teamsfake.Tag{{ID: "dGFn", Name: "oncall"}, {ID: "dGFnMg==", Name: "sre"}})
	ch := testBot(t, f)
	ch.Bot.graphURL = ch.Bot.serviceURL + "graph/"
	tags, err := ch.Bot.ListTags(context.Background(), "0b1c2d3e-4f50-4162-8394-a5b6c7d8e9f0")
	if err != nil || len(tags) != 2 || tags[0] != (card.Tag{ID: "dGFn", Name: "oncall"}) {
		t.Fatalf("tags %v, %v", tags, err)
	}
	if _, err := ch.Bot.ListTags(context.Background(), ""); err == nil {
		t.Error("no Teams team: no error")
	}
	denied := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }))
	defer denied.Close()
	b := newBotWithCredential("app", "tenant", "c", "http://x/", fakeCred{}, denied.Client())
	b.graphURL = denied.URL + "/"
	if _, err := b.ListTags(context.Background(), "g"); !errors.Is(err, ErrTagsDenied) {
		t.Errorf("403: %v", err)
	}
}

// A card with a tag Teams doesn't have is posted again without its mentions, and says so; a reply likewise.
func TestBotDropsATagTeamsRefuses(t *testing.T) {
	f := teamsfake.New()
	f.SetTags([]teamsfake.Tag{{ID: "known", Name: "oncall"}})
	ch := testBot(t, f)
	ctx := context.Background()
	n := notice("Unhealthy")
	n.Notify = []card.Tag{{ID: "known", Name: "oncall"}}
	ref, err := ch.Post(ctx, "", n)
	if err != nil || ref.Dropped != "" || !strings.Contains(string(f.Records()[0].Activity), `"type":"tag"`) {
		t.Fatalf("known tag: %+v, %v", ref, err)
	}
	n.Notify = []card.Tag{{ID: "gone", Name: "old"}}
	ref2, err := ch.Post(ctx, "", n)
	if err != nil || ref2.Dropped == "" {
		t.Fatalf("deleted tag: %+v, %v", ref2, err)
	}
	if last := f.Records()[len(f.Records())-1]; strings.Contains(string(last.Activity), "entities") {
		t.Errorf("the second post still mentions: %s", last.Activity)
	}
	dropped, err := ch.ReplyMentioning(ctx, ref, []card.ThreadLine{{Text: "Checkout  Unhealthy"}}, time.Now(), n.Notify)
	if err != nil || dropped == "" {
		t.Errorf("reply: %q, %v", dropped, err)
	}
	// An update that carries a deleted tag is drawn without it, and says so
	if err := ch.Update(ctx, ref, n); !errors.Is(err, card.ErrTagsDropped) {
		t.Errorf("update: %v", err)
	}
}
