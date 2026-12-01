package notify

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/images"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// imageBot records the image of each card update.
type imageBot struct {
	*fakeBot
	images []card.GraphImage
}

func (b *imageBot) Update(ctx context.Context, ref card.Ref, msg card.Notice) error {
	b.images = append(b.images, msg.Image)
	return b.fakeBot.Update(ctx, ref, msg)
}

// The watcher's reply for a changed dependency mentions the team's tags: the card shows them afterwards, drawn with the
// image it has (not the empty one of a check that drew nothing), and is not left stale.
func TestWatcherReplyShowsItsTagsOnTheCardWithItsImage(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	n.ops = teamsOps(Team{ID: "7", Targets: map[string]string{card.KindTeams: "19:chan@thread.tacv2"}}) // no tags yet
	bot := &imageBot{fakeBot: f}
	n.channels[card.KindTeams] = bot
	blobs := &alertevents.Memory{}
	n.pics.Blobs = blobs
	state := "Unhealthy"
	n.pics.Graphs = fakeGraphs(t, &state)
	ctx := context.Background()
	p := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	_, deps := n.pics.Of(ctx, p, false, images.Stable{}, nil)
	if err := n.send(ctx, p, card.GraphImage{}, deps); err != nil {
		t.Fatal(err)
	}
	key := records.CardKeyOf(card.KindTeams, card.TeamGroup("7", card.GroupKey(p)))
	c, _ := n.messages.Get(key)
	c.Images = images.Store(card.GraphImage{DarkPNG: "dark", LightPNG: "light", MomentPNG: "dark"}, true, blobs)
	if err := n.messages.Put(key, c); err != nil {
		t.Fatal(err)
	}

	n.ops = mentionOps() // the team has tags now; the first post had none
	state = "Healthy"
	n.check(ctx, key) // the dependency changed: its line waits for its minute
	c, _ = n.messages.Get(key)
	if c.Timeline.Pending == nil {
		t.Fatalf("no pending change: %+v", c.Timeline)
	}
	tl := c.Timeline.Clone()
	tl.Pending.At = tl.Pending.At.Add(-2 * time.Minute)
	c.Timeline = tl
	if err := n.messages.Put(key, c); err != nil {
		t.Fatal(err)
	}
	before := len(bot.images)
	n.check(ctx, key)

	if len(f.Replies) == 0 || len(bot.images) != before+1 {
		t.Fatalf("%d replies, %d updates after the reply", len(f.Replies), len(bot.images)-before)
	}
	if img := bot.images[len(bot.images)-1]; img.DarkPNG != "dark" {
		t.Errorf("the card was redrawn without its image: %+v", img)
	}
	b, _ := json.Marshal(f.Updates[len(f.Updates)-1])
	if !strings.Contains(string(b), "app-team") {
		t.Errorf("the card lacks the tags the reply mentioned: %s", b)
	}
	if c, _ := n.messages.Get(key); c.Stale || len(c.Timeline.Notified) == 0 {
		t.Errorf("stale %v, notified %v", c.Stale, c.Timeline.Notified)
	}
}
