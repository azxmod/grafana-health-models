package notify

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// A tag with a model scope is mentioned only for the cards of those models (by ID, or by a name pattern); a tag without
// one for every card, a card without a model gets only those.
func TestAMentionIsScopedToItsModels(t *testing.T) {
	n, _ := testNotifier(t, &fakeBot{})
	n.ops = teamsOps(Team{ID: "7", Targets: map[string]string{card.KindTeams: "19:chan@thread.tacv2"},
		Mentions: []card.Mention{
			{Tag: "all", Name: "all", Rules: map[string]string{"Unhealthy": card.MentionOnce}},
			{Tag: "prod", Name: "prod", Rules: map[string]string{"Unhealthy": card.MentionOnce}, Models: []string{"/m/Prod-Shop"}},
			{Tag: "stg", Name: "stg", Rules: map[string]string{"Unhealthy": card.MentionOnce}, Match: "example-shop-*"},
		}})
	names := func(m card.ModelRef) string {
		var tags []card.Tag
		for _, x := range n.mentionsOf("7", card.KindTeams, m) {
			tags = append(tags, card.Tag{Name: x.Name})
		}
		return tagNames(tags)
	}
	for _, c := range []struct {
		m    card.ModelRef
		want string
	}{
		{card.ModelRef{ID: "/m/prod-shop", Name: "prod-shop"}, "all,prod"},
		{card.ModelRef{ID: "/m/x", Name: "Example-Shop-Payments"}, "all,stg"},
		{card.ModelRef{ID: "/m/other", Name: "other"}, "all"},
		{card.ModelRef{}, "all"},
	} {
		if got := names(c.m); got != c.want {
			t.Errorf("%+v mentions %q, want %q", c.m, got, c.want)
		}
	}
}
