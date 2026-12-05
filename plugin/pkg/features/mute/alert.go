package mute

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// alertAnswer is what a POST of scope=alert answers.
type alertAnswer struct {
	Message string `json:"message,omitempty"`
	Warning string `json:"warning,omitempty"`
}

// handleAlert is the POST of the mute resource with scope=alert (the Alerts page's drawer): card is the Mute key of any
// team's card of the alert, and the mute (action=mute with for and reason) or its end (action=unmute) is made for the
// card of every team that got it, owner, Assigned and Following copies, one group each, as the user. Allowed for a member of a
// team that got the card (not a Following copy's), their team admins and org Admins (Permission, as for one team's mute); an alert that only Following copies got is the team's own
// (the mute resource without scope).
//
// A mute is set only for the groups that aren't muted: a mute a team set meanwhile is not overwritten (409 with how many
// are muted now). An unmute with seen (the start of the mute the drawer showed) is refused (409) when the mute standing
// is another. A group that couldn't be saved is named (502, the others stay as they were set); a card that couldn't be
// redrawn is only a warning, its mute is saved.
func (s *Mutes) handleAlert(w http.ResponseWriter, r *http.Request, u *backend.User) {
	a, ok := s.n.Records().OpenAlertOf(r.PostForm.Get("card"))
	if !ok || !a.Acting() {
		reply.Fail(w, http.StatusNotFound, "This alert has no open card of a team that acts on it (any more): it was resolved, or its card was closed. A copy is muted in its team's settings.")
		return
	}
	allowed := false
	for _, t := range a.Teams {
		if t.Follow {
			continue
		}
		ok, err := s.may(r.Context(), u, t.Team)
		if err != nil {
			reply.Fail(w, http.StatusBadGateway, "Can't read the team's admins: "+err.Error())
			return
		}
		if allowed = ok; allowed {
			break
		}
	}
	if !allowed {
		reply.Fail(w, http.StatusForbidden, "Muting this alert needs a member of a team that got its card (not only a copy of it), or an org Admin.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	now := time.Now()
	standing := func(group string) (records.Mute, bool) { return s.n.Records().MuteOf(group, now) }
	var notSaved []string
	var redrawFailed int
	// done is what one group's change ended in: false stops the loop (409)
	done := func(team string, err error) (ok bool) {
		var stale *records.StaleMute
		var save *saveError
		switch {
		case err == nil:
		case errors.As(err, &stale):
			return false
		case errors.As(err, &save):
			notSaved = append(notSaved, fmt.Sprintf("team %s (%v)", team, save.err))
		default:
			redrawFailed++
		}
		return true
	}
	res := alertAnswer{}
	var conflict bool
	action, bad := muteAction(r.PostForm.Get("action"))
	if bad != nil {
		bad.Send(w)
		return
	}
	switch action {
	case actionMute:
		d, bad := muteLength(r.PostForm.Get("for"), false)
		if bad != nil {
			bad.Send(w)
			return
		}
		for _, t := range a.Teams {
			if _, muted := standing(t.Group); muted {
				continue // a mute stands: it is not overwritten
			}
			m := newMute(access.NameOf(u), r.PostForm.Get("reason"), d, now, a.Commitment, a.Model)
			none := "none"
			if !done(t.Team, s.SetIf(ctx, t.Group, &m, &none)) {
				conflict = true
				break
			}
		}
		res.Message = "No new card and no thread replies for this alert while it's muted, for every team that got it; its card still updates and says so."
	case actionUnmute:
		var seen *string
		if v, said := r.PostForm["seen"]; said {
			seen = &v[0]
		}
		for _, t := range a.Teams {
			if _, muted := standing(t.Group); !muted {
				continue
			}
			// The mute the drawer showed is checked once, on the first group that is muted
			if !done(t.Team, s.SetIf(ctx, t.Group, nil, seen)) {
				conflict = true
				break
			}
			seen = nil
		}
		res.Message = "New cards and thread replies are posted again; an alert that started while it was muted and still fires is posted now."
	}
	switch {
	case conflict:
		n := 0
		for _, t := range a.Teams {
			if _, muted := s.n.Records().MuteOf(t.Group, time.Now()); muted {
				n++
			}
		}
		reply.SendJSON(w, http.StatusConflict, map[string]any{
			"message":  "Not done: the alert's mute changed since you opened it (muted for " + fmt.Sprint(n) + " of " + fmt.Sprint(len(a.Teams)) + " teams now). The drawer shows it as it is now; decide again.",
			"conflict": map[string]any{"rev": 0, "current": map[string]any{"mutedTeams": n, "teams": len(a.Teams)}},
		})
		return
	case len(notSaved) > 0:
		reply.Fail(w, http.StatusBadGateway, "Not saved for "+strings.Join(notSaved, ", ")+": those teams are as they were; the others were changed.")
		return
	case redrawFailed > 0:
		res.Warning = "Some cards couldn't be updated in their channel; they are redrawn shortly."
	case s.n.Off():
		res.Warning = "Notifications are off in the plugin's settings: nothing is posted now, and the card shows this when it's next updated."
	}
	reply.SendJSON(w, http.StatusOK, res)
}
