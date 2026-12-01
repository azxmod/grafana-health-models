package mute

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// HandleMute is the mute resource behind the app's Mute page (/a/<app>/mute?card=<key>, src/pages/Mute), which the
// card's Mute (or Unmute) button opens. JSON: GET mute?card=<key> is the card's commitment, model and current mute;
// POST (a form: card, action=mute with for=1h|4h|24h|recovered and reason, or action=unmute) mutes or unmutes and
// redraws the card. Grafana serves resource responses sandboxed (no forms, no scripts), and only its frontend
// rotates sessions, so the card links to the page, not to this resource. Everyone reads; the card's team members and
// org Admins mute; the user's login is "Muted by". Cross-site POSTs
// are refused by Grafana's CSRF check for cookie sessions (the Origin header must be Grafana's own); with anonymous
// access (the local Grafana) there's no session to protect, and nothing stops them.
func (s *Mutes) HandleMute(w http.ResponseWriter, r *http.Request) {
	u := backend.UserFromContext(r.Context())
	var key string
	switch r.Method {
	case http.MethodGet:
		key = r.URL.Query().Get("card")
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
		if r.PostForm.Get("scope") == "alert" {
			s.handleAlert(w, r, u)
			return
		}
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	t, ok := s.n.Records().MuteTarget(key)
	if !ok {
		reply.Fail(w, http.StatusNotFound, "Grafana doesn't know this card (any more): cards are kept 30 days after they resolve.")
		return
	}
	if t.IsError {
		reply.Fail(w, http.StatusBadRequest, "Only a commitment's cards can be muted, not this one.")
		return
	}
	may, err := s.may(r.Context(), u, t.Team)
	if err != nil {
		reply.Fail(w, http.StatusBadGateway, "Can't read the team's members: "+err.Error())
		return
	}
	res := muteState{Card: key, Team: t.Team, CanMute: may, Commitment: t.Commitment, Model: t.Model, Recovered: t.Resolved}
	now := time.Now()
	if r.Method == http.MethodGet {
		if m, ok := s.n.Records().MuteOf(t.Group, now); ok {
			res.Mute = m.Shown()
		}
		reply.SendJSON(w, http.StatusOK, res)
		return
	}

	if !may {
		reply.Fail(w, http.StatusForbidden, "Muting this card needs a member of its team, or an org Admin.")
		return
	}
	// The mute the page showed (its start, RFC 3339; "none": not muted) is what a mute or an unmute replaces: if it
	// is not what stands now, someone changed it since the page was read and nothing is saved (409)
	// The check is made with the change, under the records' lock (Records.SetMuteIf, EndMuteIf)
	var seen *string
	if v, said := r.PostForm["seen"]; said {
		seen = &v[0]
	}
	// Unmuting may post a held-back alert, with its graph rendered
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()

	action, bad := muteAction(r.PostForm.Get("action"))
	if bad != nil {
		bad.Send(w)
		return
	}
	switch action {
	case actionMute:
		d, bad := muteLength(r.PostForm.Get("for"), t.Resolved)
		if bad != nil {
			bad.Send(w)
			return
		}
		m := newMute(access.NameOf(u), r.PostForm.Get("reason"), d, now, t.Commitment, t.Model)
		err = s.SetIf(ctx, t.Group, &m, seen)
		res.Mute = m.Shown()
		res.Message = "No new card and no thread replies for this commitment while it's muted; its card still updates and says so."
	case actionUnmute:
		err = s.SetIf(ctx, t.Group, nil, seen)
		res.Message = "New cards and thread replies are posted again; an alert that started while it was muted and still fires is posted now."
	}
	var stale *records.StaleMute
	if errors.As(err, &stale) {
		res.Mute, res.Message = nil, ""
		if stale.Muted {
			res.Mute = stale.Current.Shown()
		}
		s.conflict(w, res, stale.Current, stale.Muted)
		return
	}
	switch {
	case err != nil:
		res.Warning = "The card couldn't be updated: " + err.Error()
	case s.n.Off():
		res.Warning = "Notifications are off in the plugin's settings: nothing is posted now, and the card shows this when it's next updated."
	}
	reply.SendJSON(w, http.StatusOK, res)
}

// conflict answers a mute or an unmute made from a page that showed another mute than the one standing (409): the
// state as it is now, and who muted it (none: the mute ended or was lifted).
func (s *Mutes) conflict(w http.ResponseWriter, now muteState, cur records.Mute, muted bool) {
	msg := "Not saved: the mute was lifted or ended since you opened this page."
	body := map[string]any{"rev": 0, "current": now}
	if muted {
		msg = "Not saved: " + cmp.Or(cur.By, "someone") + " muted this commitment at " + cur.At.Local().Format("15:04") + " since you opened this page."
		body["lastChange"] = map[string]any{"by": cur.By, "at": cur.At, "what": "muted"}
	}
	reply.SendJSON(w, http.StatusConflict, map[string]any{"message": msg + " The page shows the mute as it is now; decide again.", "conflict": body})
}

// muteState is the mute resource's answer: the card's commitment and its mute (none: not muted); after a POST, what
// happened (message) and what went wrong without undoing it (warning: the card not redrawn, notifications off).
type muteState struct {
	Card string `json:"card"`
	// Team is the Grafana team whose card it is; CanMute whether the user may mute it
	Team       string        `json:"team,omitempty"`
	CanMute    bool          `json:"canMute"`
	Commitment string        `json:"commitment,omitempty"`
	Model      string        `json:"model,omitempty"`
	Mute       *records.Mute `json:"mute,omitempty"`
	// Recovered: the card has recovered, so not "until it recovers"
	Recovered bool   `json:"recovered"`
	Message   string `json:"message,omitempty"`
	Warning   string `json:"warning,omitempty"`
}
