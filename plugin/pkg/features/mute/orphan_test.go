package mute

import (
	"context"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// An "until it recovers" mute whose card is gone (pruned, or its model or team went) and holds nothing is ended by the
// round; one with a card still open stays.
func TestRoundEndsAMuteWhoseCardIsGone(t *testing.T) {
	x := newFixture(t, &notifytest.FakeBot{})
	x.send(t, firing)
	stale := time.Now().Add(-48 * time.Hour)
	if err := x.n.Records().SetMute(group, records.Mute{Muted: card.Muted{By: "editor"}, At: stale}); err != nil {
		t.Fatal(err)
	}
	gone := "team:9|/m/gone|web"
	if err := x.n.Records().SetMute(gone, records.Mute{Muted: card.Muted{By: "editor"}, At: stale}); err != nil {
		t.Fatal(err)
	}
	x.m.Round(context.Background())
	mutes := x.n.Records().AllMutes()
	if _, ok := mutes[gone]; ok {
		t.Error("the mute of a group without a card is still there")
	}
	if _, ok := mutes[group]; !ok {
		t.Error("the mute of an open card ended")
	}
}
