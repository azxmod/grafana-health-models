package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/images"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// Enriched alerts (docs/contributing/design/chat-platforms.md, "What stays with Grafana"): Grafana's Alertmanager takes no
// alerts posted to it, so the content of the open cards goes back through an alert rule of its own, one per team with a
// contact point (pkg/features/install). The rule's query is the datasource's openCards for the team, which reads
// HandleOpenCards below; the rule's alerts carry the card's text and links as labels, and the rule sends them to the
// team's contact point.
//
// The notifier treats it as one more channel: a team's contact point is its target of kind card.KindEnriched (the
// routing and the Following copies name it like a Teams channel). It keeps a card per team group in the store, so Mute,
// Notifications off, the render wait and the resolves apply as for every channel, and nothing is sent anywhere: the
// "post" is the card appearing among the team's open ones.

// enrichedChannel is the channel of kind card.KindEnriched: posting, updating and replying send nothing.
type enrichedChannel struct{}

var _ card.Updater = enrichedChannel{}

func (enrichedChannel) Name() string {
	return "Alert rule for Grafana's contact points (enriched alerts)"
}

func (enrichedChannel) Post(_ context.Context, _ string, n card.Notice) (card.Ref, error) {
	id, _ := json.Marshal(card.MuteKey(card.GroupKey(n.Payload)))
	return card.Ref{Kind: card.KindEnriched, ID: id}, nil
}

func (enrichedChannel) Update(context.Context, card.Ref, card.Notice) error { return nil }

func (enrichedChannel) Reply(context.Context, card.Ref, []card.ThreadLine, time.Time) error {
	return nil
}

// stableImage is the stable copy of the card's image, while any team has a contact point.
func (n *Notifier) stableImage(p card.Payload) images.Stable {
	if !slices.ContainsFunc(n.operations().Teams, func(t Team) bool { return t.Targets[card.KindEnriched] != "" }) {
		return images.Stable{}
	}
	name, started := card.StableImageName(p)
	return images.Stable{Name: name, Expires: started.AddDate(0, 0, images.LinkDays)}
}

// OpenCard is one open card as the enriched alert rule shows it (resource GET /open-cards): the series' labels.
type OpenCard struct {
	Labels map[string]string `json:"labels"`
}

// HandleOpenCards is the resource GET /open-cards?team=<ID>: the firing cards the team's enriched alerts show (its
// routed cards and its Following copies), newest first, then its destinations that don't reach Teams (unreached.go).
// For Editors and Admins, like the mute resource, and the
// datasource's service account: the caller checks (pkg/app). Only with Notifications on; a muted commitment's card is left out (its alert resolves,
// like a card the mute holds back), and so is the read error's card. A card is in the store once its images are
// ready, so the alert has the graph image's link.
func (n *Notifier) HandleOpenCards(w http.ResponseWriter, r *http.Request) {
	cards := []OpenCard{}
	teamID := r.URL.Query().Get("team")
	if teamID != "" && !n.Off() {
		type entry struct {
			at   time.Time
			card OpenCard
		}
		var found []entry
		for k, c := range n.messages.Open() {
			team, _ := card.SplitTeamGroup(records.GroupOfKey(k))
			copied := false
			if of, ok := card.FollowOf(team); ok {
				team, copied = of, true
			}
			if c.Kind != card.KindEnriched || c.Payload == nil || team != teamID {
				continue
			}
			if n.holdOf(r.Context(), records.GroupOfKey(k), *c.Payload) != nil {
				continue
			}
			if a, firing := c.Payload.Lead(); !firing || a.Labels["alertname"] == "DatasourceError" {
				continue
			}
			img := n.pics.Restore(c.Images)
			notice := card.Notice{Payload: *c.Payload, Team: teamID, Image: img}
			if copied {
				notice.Follow = c.Follow
				if notice.Follow == nil {
					notice.Follow = &card.Following{}
				}
			}
			e := card.EnrichedAlert(notice)
			found = append(found, entry{c.At, OpenCard{Labels: e.Labels}})
		}
		slices.SortFunc(found, func(a, b entry) int { return b.at.Compare(a.at) })
		for _, e := range found {
			cards = append(cards, e.card)
		}
		cards = append(cards, n.unreached(teamID, time.Now())...)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(cards)
}
