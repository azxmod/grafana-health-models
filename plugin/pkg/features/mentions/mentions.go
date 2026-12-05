package mentions

import (
	"context"
	"net/http"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
	"github.com/azxmod/grafana-health-models/pkg/platform/tagread"
)

// API serves GET teams/{id}/tags. pkg/app fills it.
type API struct {
	Ops *operations.Store
	// MayEditTeam says whether the user may change the team's settings (the team's admins, org Admins)
	MayEditTeam func(ctx context.Context, u *backend.User, team string) (bool, error)
	// Reader reads the tags of the team's chat
	Reader *tagread.Reader
}

// Tags is the reply: the tags to choose from, with what the team's rules are, or Problem, why there are none.
type Tags struct {
	Tags    []Tag  `json:"tags"`
	Problem string `json:"problem,omitempty"`
}

// Tag is one tag of the Teams team.
type Tag struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// HandleTags is GET teams/{id}/tags: the tags of the team's Teams team, read now from Microsoft Graph. The team's admins
// and org Admins (who set the mentions). It answers 200 with Problem when the list can't be had, so the page says why
// where the tags would be.
func (a *API) HandleTags(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	u := backend.UserFromContext(r.Context())
	if may, err := a.MayEditTeam(r.Context(), u, id); !may {
		msg := "Only the team's admins and org Admins can pick its tags."
		if err != nil {
			msg = "Can't read the team's admins: " + err.Error()
		}
		reply.Fail(w, http.StatusForbidden, msg)
		return
	}
	reply.SendJSON(w, http.StatusOK, a.list(r.Context(), a.Ops.Get().Teams[id], r.URL.Query().Get("chat") == card.ChatSlack))
}

func (a *API) list(ctx context.Context, t operations.Team, slack bool) Tags {
	out := Tags{Tags: []Tag{}}
	tags, problem := a.Reader.List(ctx, t, slack)
	out.Problem = problem
	for _, tag := range tags {
		out.Tags = append(out.Tags, Tag{ID: tag.ID, Name: tag.Name})
	}
	return out
}
