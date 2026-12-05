package teamsettings

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/changes"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// A team follows a model from its own page (docs/contributing/design/model-ownership.md, "Following subscriptions"): PUT
// teams/{id}/follow sets or ends the team's Following subscription on one model. The team's admins and org Admins do it,
// to any model, with no approval: a subscription changes nothing for anyone else. The owner's admins set and end the same
// subscription in the model's settings (PUT model?id=); an Assigned subscription is theirs only and is refused here.

// followSave is PUT teams/{id}/follow: the model, and the subscription (nil: end it).
type followSave struct {
	ModelID      string                  `json:"modelId"`
	Subscription *ownership.Subscription `json:"subscription"`
	// Rev is the revision of the model's document the page read (the row's rev in GET teams/{id}); Expect the team's
	// subscription as the page read it (null: none). With Expect and no Rev the row alone is compared (operations.Stale).
	Rev    *int64          `json:"rev"`
	Expect json.RawMessage `json:"expect"`
}

// expected is the subscription the page read, and whether it said (Expect present, null included).
func (in followSave) expected() (*ownership.Subscription, bool, error) {
	if in.Expect == nil {
		return nil, false, nil
	}
	var s *ownership.Subscription
	err := json.Unmarshal(in.Expect, &s)
	return s, true, err
}

// HandlePutFollow is PUT teams/{id}/follow.
func (a *API) HandlePutFollow(w http.ResponseWriter, r *http.Request) {
	id, name, ok := a.teamOf(w, r)
	if !ok {
		return
	}
	u := backend.UserFromContext(r.Context())
	if may, err := a.Access.MayEditTeam(r.Context(), u, id); !may {
		reply.Fail(w, http.StatusForbidden, reply.OrRead(err, "Only the team's admins and org Admins can make the team follow a model."))
		return
	}
	var in followSave
	if !reply.Decode(w, r, 1<<16, &in) {
		return
	}
	if strings.TrimSpace(in.ModelID) == "" {
		reply.Fail(w, http.StatusBadRequest, "Which model? modelId is empty.")
		return
	}
	expect, said, err := in.expected()
	if err != nil {
		reply.Fail(w, http.StatusBadRequest, "Invalid JSON: "+err.Error())
		return
	}
	read := in.Rev
	if read == nil && said {
		never := int64(-1) // no revision: the row decides
		read = &never
	}
	env := changes.ModelEnv{CanReceive: a.Ops.Get().Destinations().CanReceive, ValidChannel: a.ValidChannel}
	au := audit.Of(u)
	var what string
	err = a.Ops.ChangeModel(in.ModelID, func(m operations.Model, rev int64) (operations.Model, error) {
		if operations.Stale(rev, read, func() bool {
			return said && (ownership.SameRow(operations.RowOf(m, id), in.Subscription) || ownership.SameRow(operations.RowOf(m, id), expect))
		}) {
			return m, operations.StaleError{Last: m.LastChange}
		}
		next, text, err := changes.ApplyFollow(id, m, changes.FollowChange{TeamName: name, Subscription: in.Subscription}, env, au)
		what = text
		return next, err
	})
	var s operations.StaleError
	if errors.As(err, &s) {
		ops := a.Ops.Get()
		rep := a.view(r.Context(), u, id, name)
		last := s.Last
		if last == nil {
			last = ops.ModelOf(in.ModelID).LastChange
		}
		reply.SendConflict(w, "the model's subscription", ops.Rev(state.KindModel, ids.ModelKey(in.ModelID)), last, rep, time.Now())
		return
	}
	if err != nil {
		a.SaveFailed(w, err)
		return
	}
	audit.LogChange(au, "model", in.ModelID, what)
	a.Kick()
	reply.SendJSON(w, http.StatusOK, a.view(r.Context(), u, id, name))
}
