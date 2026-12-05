package resolve

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// handleTeam is one team's card of the alert in the Handle drawer.
type handleTeam struct {
	Team   string `json:"team"`
	Follow bool   `json:"follow,omitempty"`
	// Card is the team's Mute key: the mute resource's card parameter
	Card    string `json:"card"`
	CanMute bool   `json:"canMute"`
}

// handleState is the Handle resource's answer for one alert: its facts, the teams that got its card and what the user
// may do.
type handleState struct {
	ModelID    string `json:"modelId"`
	Model      string `json:"model"`
	Entity     string `json:"entity"`
	Commitment string `json:"commitment"`
	Severity   string `json:"severity,omitempty"`
	State      string `json:"state,omitempty"`
	// AzureAlertID is the Azure alert Acknowledge acts on, when the card has one
	AzureAlertID string `json:"azureAlertId,omitempty"`
	// Acknowledged: the Azure alert was acknowledged
	Acknowledged bool         `json:"acknowledged,omitempty"`
	Fired        int64        `json:"fired,omitempty"`
	Teams        []handleTeam `json:"teams"`
	CanResolve   bool         `json:"canResolve"`
	// CanMute: a member of a team that acts on the alert, or an org Admin (an alert is muted for every team that got it)
	CanMute bool `json:"canMute"`
	// MutedTeams is how many of the teams that got the alert have it muted; Mute is set when all of them do
	Mute       *records.Mute `json:"mute,omitempty"`
	MutedTeams int           `json:"mutedTeams,omitempty"`
	Message    string        `json:"message,omitempty"`
	Warning    string        `json:"warning,omitempty"`
}

// handleItem is one entry of the list GET handle answers: the alert's model and entity, and a card to open it by.
type handleItem struct {
	ModelID string `json:"modelId"`
	Entity  string `json:"entity"`
	Card    string `json:"card"`
	// Muted: every team that got the alert has it muted; Acknowledged: the Azure alert was acknowledged (the rows' status badge)
	Muted        bool `json:"muted,omitempty"`
	Acknowledged bool `json:"acknowledged,omitempty"`
	// Ended: the alert has no open card because it was closed for a reason (card.Why: "paused", "removed", "off", "gone", "noalert"); Card is empty then
	Ended string `json:"ended,omitempty"`
}

// HandleAlert is the resource behind the Alerts page's Handle drawer. GET handle lists the alerts with an open card
// (the page marks their rows); GET handle?card=<Mute key> is that alert: its facts, the teams that got its card (with
// whether the user may mute for each: a member of the team or an org Admin) and whether the user may resolve it (an
// admin of any team that got it, or an org Admin). POST (a form: card, action=resolve, an optional reason) closes the alert's cards of
// every team and channel, as the user, the same way the Resolve link does. Muting goes through the mute resource.
func (s *Resolver) HandleAlert(w http.ResponseWriter, r *http.Request) {
	u := backend.UserFromContext(r.Context())
	var key string
	switch r.Method {
	case http.MethodGet:
		if key = r.URL.Query().Get("card"); key == "" {
			list := []handleItem{}
			for _, a := range s.n.Records().OpenAlerts() {
				if !a.Acting() {
					continue // only copies: handled in their team's settings
				}
				muted := true
				for _, t := range a.Teams {
					if _, ok := s.n.Records().MuteOf(t.Group, time.Now()); !ok {
						muted = false
					}
				}
				list = append(list, handleItem{ModelID: a.ModelID, Entity: a.Entity, Card: a.Teams[0].MuteKey, Muted: muted, Acknowledged: a.Acknowledged})
			}
			for _, e := range s.n.Records().EndedAlerts() {
				list = append(list, handleItem{ModelID: e.ModelID, Entity: e.Entity, Ended: string(e.Why)})
			}
			reply.SendJSON(w, http.StatusOK, list)
			return
		}
	case http.MethodPost:
		if !reply.FromFrontend(r.Header) {
			reply.Fail(w, http.StatusForbidden, "Post this from Grafana's pages.")
			return
		}
		if err := r.ParseForm(); err != nil {
			reply.Fail(w, http.StatusBadRequest, "Invalid form: "+err.Error())
			return
		}
		key = r.PostForm.Get("card")
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	a, ok := s.n.Records().OpenAlertOf(key)
	if !ok || !a.Acting() {
		reply.Fail(w, http.StatusNotFound, "This alert has no open card of a team that acts on it (any more): it was resolved, or its card was closed. A copy is muted in its team's settings.")
		return
	}
	res := handleState{ModelID: a.ModelID, Model: a.Model, Entity: a.Entity, Commitment: a.Commitment, Severity: a.Severity, State: a.State, AzureAlertID: a.AzureAlertID, Acknowledged: a.Acknowledged, Teams: []handleTeam{}}
	if !a.Fired.IsZero() {
		res.Fired = a.Fired.UnixMilli()
	}
	for _, t := range a.Teams {
		may, err := s.may(r.Context(), u, t.Team)
		if err != nil {
			reply.Fail(w, http.StatusBadGateway, "Can't read the team's members: "+err.Error())
			return
		}
		res.Teams = append(res.Teams, handleTeam{Team: t.Team, Follow: t.Follow, Card: t.MuteKey, CanMute: may})
		if t.Follow {
			continue // a copy closes with the card it copies, and its team's members don't mute or resolve the alert
		}
		res.CanMute = res.CanMute || may
		admin, err := s.admin(r.Context(), u, t.Team)
		if err != nil {
			reply.Fail(w, http.StatusBadGateway, "Can't read the team's admins: "+err.Error())
			return
		}
		res.CanResolve = res.CanResolve || admin
	}
	// The alert is muted when every team that got it is; some of them is "muted for X of Y teams"
	var first *records.Mute
	for _, t := range a.Teams {
		if m, ok := s.n.Records().MuteOf(t.Group, time.Now()); ok {
			res.MutedTeams++
			if first == nil {
				first = m.Shown()
			}
		}
	}
	if res.MutedTeams == len(a.Teams) {
		res.Mute = first
	}
	if r.Method == http.MethodGet {
		reply.SendJSON(w, http.StatusOK, res)
		return
	}
	if bad := resolveOnly(r.PostForm.Get("action")); bad != nil {
		bad.Send(w)
		return
	}
	if !res.CanResolve {
		reply.Fail(w, http.StatusForbidden, "Resolving this card for everyone needs an admin of a team that got it, or an org Admin.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	by := cmp.Or(access.NameOf(u), "someone")
	s.closeAll(ctx, a, by, notify.Clip(strings.TrimSpace(r.PostForm.Get("reason")), 200), &res)
	reply.SendJSON(w, http.StatusOK, res)
}

// closeAll closes every card of the alert (its copies close with them) under the notifier's lock, then redraws and
// tells each thread; a failure of a redraw is a warning, the records are changed.
func (s *Resolver) closeAll(ctx context.Context, a records.OpenAlert, by, reason string, res *handleState) {
	var closed []string
	var failed int
	unlock := s.n.Lock()
	for _, t := range a.Teams {
		if t.Follow {
			continue
		}
		for _, c := range t.Cards {
			recorded, err := s.n.CloseWithReason(ctx, c, by, reason)
			if err != nil {
				failed++
				continue
			}
			if recorded {
				closed = append(closed, c.Key)
			}
		}
	}
	unlock()
	for _, t := range a.Teams {
		for _, c := range t.Cards {
			// A copy was closed with its card (the records), and says so in its thread too
			if i := s.n.CardInfo(c); slices.Contains(closed, c.Key) || (t.Follow && i.Found && !i.Open) {
				if err := s.n.Draw(ctx, c.Key); err != nil {
					failed++
				}
				s.n.ReplyResolved(ctx, c, by, reason)
			}
		}
	}
	res.Message = "The card is closed for every team that got it."
	if failed > 0 {
		res.Warning = "Some cards couldn't be updated in their channel; they are redrawn shortly."
	}
}
