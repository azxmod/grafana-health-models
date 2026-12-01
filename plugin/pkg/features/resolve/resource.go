package resolve

import (
	"cmp"
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// Permission is whether u may act for the team's cards.
type Permission func(ctx context.Context, u *backend.User, team string) (bool, error)

// Resolver is the resolve resource.
type Resolver struct {
	n *notify.Notifier
	// may acts for a card Grafana has a record of; admin for a message it has none of (a pasted link): org Admins and the
	// admins of the team whose channel it is
	may, admin Permission
	fired      FiredReader
	// Readable says whether a datasource's reads work (nil: the provisioned datasource's firedAlerts, through fired)
	Readable func(ctx context.Context, datasourceUID string) error
}

// New is the resolve resource of the notifier, for those may allows (a team's members and org Admins) and, for a
// message without a record, those admin allows (a team's admins and org Admins), reading what fires with fired.
func New(n *notify.Notifier, may, admin Permission, fired FiredReader) *Resolver {
	return &Resolver{n: n, may: may, admin: admin, fired: fired}
}

// The outcomes: what the page offers.
const (
	// Resolve: the alert has stopped (or no longer exists); the card can be closed
	Resolve = "resolve"
	// Keep: it still fires and the plugin has the card; Acknowledge and Mute are offered
	Keep = "keep"
	// Reconnect: it still fires and the group has no record at all (the state lost it)
	Reconnect = "reconnect"
	// Closed: the card is closed already
	Closed = "closed"
	// Replaced: the group has another record of its own, so this message is an older card
	Replaced = "replaced"
	// Orphan: a message a pasted link points at, which Grafana has no record of: it can be replaced by the short card
	Orphan = "orphan"
)

// answer is the resource's answer.
type answer struct {
	Outcome    string `json:"outcome,omitempty"`
	Team       string `json:"team,omitempty"`
	CanResolve bool   `json:"canResolve"`
	Commitment string `json:"commitment,omitempty"`
	Model      string `json:"model,omitempty"`
	// MuteKey and AzureAlertID are the Keep outcome's links
	MuteKey      string `json:"muteKey,omitempty"`
	AzureAlertID string `json:"azureAlertId,omitempty"`
	// Done: the POST did what it was for. Warning: what went wrong without undoing it (the card not redrawn yet)
	Done    bool   `json:"done,omitempty"`
	Message string `json:"message,omitempty"`
	Warning string `json:"warning,omitempty"`
}

// HandleResolve answers GET resolve?c=<token> (or ?link=<a Teams message link>) with what the page offers, and POST (a
// form: c or link, action=resolve or reconnect) with the action done. The token is signed: its team's members and org
// Admins read and act. A pasted link has no signature: it is the user's input, so the checks are the gate: the channel
// must be one of the owners', and the user may act for the team of the record Grafana has of that message, or, with no
// record (the alert is unknown), is an org Admin or the admin of the team whose channel it is: the message is only
// replaced by the short closed card. The user's login is "closed by". A POST checks what fires and changes the records
// under the notifier's lock, so a notification can't land between. Failures are JSON {"message"}.
func (s *Resolver) HandleResolve(w http.ResponseWriter, r *http.Request) {
	u := backend.UserFromContext(r.Context())
	var token, link, action string
	switch r.Method {
	case http.MethodGet:
		token, link = r.URL.Query().Get("c"), r.URL.Query().Get("link")
	case http.MethodPost:
		if !reply.FromFrontend(r.Header) {
			reply.Fail(w, http.StatusForbidden, "Post this from Grafana's pages.")
			return
		}
		if err := r.ParseForm(); err != nil {
			reply.Fail(w, http.StatusBadRequest, "Invalid form: "+err.Error())
			return
		}
		token, link, action = r.PostForm.Get("c"), r.PostForm.Get("link"), r.PostForm.Get("action")
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var claims card.Claims
	switch {
	case token != "":
		var err error
		if claims, err = s.n.VerifyResolve(token); err != nil {
			reply.Fail(w, http.StatusBadRequest, "This Resolve link can't be used: "+err.Error()+".")
			return
		}
	case strings.TrimSpace(link) != "":
		ref, err := s.n.RefOfLink(link)
		if err != nil {
			reply.Fail(w, http.StatusBadRequest, "That is not a link to a card: "+err.Error()+".")
			return
		}
		claims.Ref = ref
		claims.Key, _ = s.n.CardKeyOf(ref)
	default:
		reply.Fail(w, http.StatusBadRequest, "The link has no card: paste a Teams message link, or use the card's Resolve button.")
		return
	}
	res := answer{}
	var allowed bool
	if claims.Key != "" {
		if notify.IsCopyKey(claims.Key) {
			reply.Fail(w, http.StatusBadRequest, "This is a copy; it closes with the card it copies.")
			return
		}
		if !s.n.InOwnersChannel(claims) {
			reply.Fail(w, http.StatusForbidden, "This card is not in a channel its team owns any more.")
			return
		}
		res.Team = notify.TeamOfKey(claims.Key)
		var err error
		if allowed, err = s.may(r.Context(), u, res.Team); err != nil {
			reply.Fail(w, http.StatusBadGateway, "Can't read the team's members: "+err.Error())
			return
		}
	} else {
		owners := s.n.OwnerTeams(claims.Ref)
		if bad := unrecorded(len(owners), len(owners) == 0 && s.n.InFollowChannel(claims.Ref)); bad != nil {
			bad.Send(w)
			return
		}
		for _, t := range owners {
			ok, err := s.admin(r.Context(), u, t)
			if err != nil {
				reply.Fail(w, http.StatusBadGateway, "Can't read the team's members: "+err.Error())
				return
			}
			allowed = allowed || ok
		}
	}
	res.CanResolve = allowed
	if !allowed {
		if r.Method == http.MethodPost {
			denied(claims.Key != "").Send(w)
			return
		}
		reply.SendJSON(w, http.StatusOK, res)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	by := cmp.Or(access.NameOf(u), "someone")

	if claims.Key == "" {
		s.orphan(ctx, w, r.Method == http.MethodPost, action, claims, by, res)
		return
	}
	if r.Method == http.MethodGet {
		v, err := s.inspect(ctx, claims)
		if err != nil {
			reply.Fail(w, http.StatusBadGateway, "Can't tell whether the alert still fires: "+err.Error())
			return
		}
		res.fill(v)
		reply.SendJSON(w, http.StatusOK, res)
		return
	}

	// What fires is read before the lock (an HTTP read, up to a minute: notifications and the watcher wait for the
	// lock); under it only the record is checked unchanged since, so nothing landed in between
	v, err := s.inspect(ctx, claims)
	if err != nil {
		reply.Fail(w, http.StatusBadGateway, "Can't tell whether the alert still fires: "+err.Error())
		return
	}
	unlock := s.n.Lock()
	released := false
	release := func() {
		if !released {
			released = true
			unlock()
		}
	}
	defer release()
	if s.n.CardInfo(claims).Stamp != v.info.Stamp {
		reply.Fail(w, http.StatusConflict, "The card changed while you were looking at it. Reload the page.")
		return
	}
	res.fill(v)
	if !possible(action, res.Outcome) {
		reply.Fail(w, http.StatusConflict, "That is not possible now (the page shows "+res.Outcome+"). Reload the page.")
		return
	}
	switch action {
	case Resolve:
		recorded, err := s.n.Close(ctx, claims, by, v.info.Found)
		release()
		if err != nil {
			reply.Fail(w, http.StatusBadGateway, "The card couldn't be updated: "+err.Error())
			return
		}
		res.Message = "The card is closed."
		if recorded {
			if err := s.n.Draw(ctx, claims.Key); err != nil {
				res.Warning = "The card is closed in Grafana; its message is redrawn shortly (updating it failed: " + err.Error() + ")."
			}
			s.n.ReplyClosed(ctx, claims, by)
		}
		res.Outcome = Closed
	case Reconnect:
		err := s.n.Reconnect(claims, v.alerts, s.n.KnownURL(claims))
		release()
		if err != nil {
			reply.Fail(w, http.StatusBadGateway, "The card couldn't be taken back: "+err.Error())
			return
		}
		res.Message = "The card is connected to Grafana again: it updates, and closes when the alert resolves."
		if err := s.n.Draw(ctx, claims.Key); err != nil {
			res.Warning = "The card is connected in Grafana; its message is redrawn shortly (updating it failed: " + err.Error() + ")."
		}
		res.Outcome, res.MuteKey = Keep, v.key
	}
	res.Done = true
	reply.SendJSON(w, http.StatusOK, res)
}

// orphan is a pasted link to a message Grafana has no record of: the alert is unknown (the bot can't read messages), so
// it offers Close only, which replaces the message with the short closed card. Checked again under the lock: a record
// that has appeared since is not this path's.
func (s *Resolver) orphan(ctx context.Context, w http.ResponseWriter, post bool, action string, c card.Claims, by string, res answer) {
	res.Outcome = Orphan
	if !post {
		reply.SendJSON(w, http.StatusOK, res)
		return
	}
	unlock := s.n.Lock()
	defer unlock()
	if _, ok := s.n.CardKeyOf(c.Ref); ok || action != Resolve {
		reply.Fail(w, http.StatusConflict, "That is not possible now. Reload the page.")
		return
	}
	if _, err := s.n.Close(ctx, c, by, false); err != nil {
		reply.Fail(w, http.StatusBadGateway, "The card couldn't be updated: "+err.Error())
		return
	}
	res.Outcome, res.Done, res.Message = Closed, true, "The message is replaced by the short closed card."
	reply.SendJSON(w, http.StatusOK, res)
}
