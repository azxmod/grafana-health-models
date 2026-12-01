package diagnostics

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// The Open cards tab of Diagnostics: every card still open in a channel, one row per card.

// openCard is one open card: what it is about, who got it, in which channel and how, and when.
type openCard struct {
	// Card is the team's card key of the alert: the handle resource's card parameter (the Alerts page's drawer)
	Card    string `json:"card"`
	ModelID string `json:"modelId"`
	Model   string `json:"model"`
	// Entity is the commitment the card is about
	Entity string `json:"entity"`
	State  string `json:"state,omitempty"`
	// Severity is the alert's
	Severity string `json:"severity,omitempty"`
	// Team is the Grafana team's ID and TeamName its name; Mode is Owner, Assigned or Following as the card shows it
	Team     string `json:"team"`
	TeamName string `json:"teamName"`
	Mode     string `json:"mode"`
	// Test is set for a card of tools/card (a test or demo card), not a real alert's
	Test bool `json:"test,omitempty"`
	// Channel is the kind of channel that posted it (Teams, Email, Workflow link)
	Channel string `json:"channel"`
	// Since is when the alert fired; Updated when the card was last drawn
	Since   time.Time `json:"since,omitzero"`
	Updated time.Time `json:"updated,omitzero"`
	// ReadError marks the "can't read" card: it is of no model and has no alert to handle. Entity is its title ("Can't
	// read Azure"), Cause the plain sentence for why ("Grafana can't sign in to Azure")
	ReadError bool   `json:"readError,omitempty"`
	Cause     string `json:"cause,omitempty"`
}

var channelNames = map[string]string{card.KindTeams: "Teams", card.KindWorkflow: "Workflow link", card.KindEmail: "Email", card.KindSlack: "Slack"}

// HandleOpenCards answers GET /cards: the open cards, the worst state first, then the longest open. A "can't read" card
// is a row of its own (ReadError): it has no model, entity or alert to handle.
func (a *API) HandleOpenCards(w http.ResponseWriter, r *http.Request) {
	out := []openCard{}
	if a.OpenCards != nil {
		forNotifier := a.Ops.Get().ForNotifier()
		ownerCard := forNotifier.OwnerCard
		var owners []string
		if forNotifier.Owners != nil {
			owners = forNotifier.Owners()
		}
		for key, c := range a.OpenCards() {
			if c.Payload == nil {
				continue
			}
			lead, _ := c.Payload.Lead()
			l := lead.Labels
			group := records.GroupOfKey(key)
			if l["alertname"] == "DatasourceError" {
				out = append(out, a.readErrorRow(r.Context(), key, group, c, lead, owners))
				continue
			}
			team, _ := card.SplitTeamGroup(group)
			mode := card.ModeAssigned
			if id, ok := card.FollowOf(team); ok {
				team, mode = id, card.ModeFollowing
			} else if ownerCard != nil && ownerCard(l["model_id"], l["entity"]) == team {
				mode = card.ModeOwner
			}
			kind, _, _ := strings.Cut(key, "|")
			since, _ := time.Parse(time.RFC3339, l["fired"])
			out = append(out, openCard{Card: card.MuteKey(group), ModelID: l["model_id"], Model: l["model"],
				Entity: cmp.Or(l["commitment"], l["entity"]), State: l["state"], Severity: l["severity"],
				Team: team, TeamName: a.TeamName(r.Context(), team), Mode: mode, Test: card.IsTestGroup(group),
				Channel: cmp.Or(channelNames[kind], kind), Since: since, Updated: c.At})
		}
	}
	rank := map[string]int{"Unhealthy": 0, "Degraded": 1}
	slices.SortFunc(out, func(x, y openCard) int {
		return cmp.Or(cmp.Compare(rank[x.State], rank[y.State]), x.Since.Compare(y.Since), cmp.Compare(x.TeamName, y.TeamName), cmp.Compare(x.Card, y.Card))
	})
	reply.SendJSON(w, http.StatusOK, out)
}

// readErrorRow is the row of an open "can't read" card: the team and channel, since and last update, with the title in
// place of the entity and the cause sentence in place of the model; the mode is Owner for a team that owns a model, else none.
func (a *API) readErrorRow(ctx context.Context, key, group string, c records.Card, lead card.Alert, owners []string) openCard {
	team, _ := card.SplitTeamGroup(group)
	// The card goes to the teams that own a model (Owner); when none of them can receive it, to every team with a chat,
	// which is no owner's: no mode
	mode := ""
	if slices.Contains(owners, team) {
		mode = card.ModeOwner
	}
	if id, ok := card.FollowOf(team); ok {
		team, mode = id, card.ModeFollowing
	}
	kind, _, _ := strings.Cut(key, "|")
	since := lead.StartsAt
	if c.Timeline != nil && !c.Timeline.Since.IsZero() {
		since = c.Timeline.Since
	}
	cause := card.ReadErrorCause(lead.Annotations["Error"])
	if cause == card.ReadErrorHeading {
		cause = "" // nothing more specific than the title
	}
	return openCard{Card: card.MuteKey(group), Entity: card.ReadErrorTitle(lead), State: "Unhealthy", Team: team,
		TeamName: a.TeamName(ctx, team), Mode: mode, Test: card.IsTestGroup(group), Channel: cmp.Or(channelNames[kind], kind),
		Since: since, Updated: c.At, ReadError: true, Cause: cause}
}
