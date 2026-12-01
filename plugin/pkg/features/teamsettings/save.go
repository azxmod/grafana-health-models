package teamsettings

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/changes"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

// teamSave is PUT teams/{id}: the settings, with the Workflow link only when it changes (WorkflowURL set: the new
// link; RemoveWorkflow: none; else the stored one stays).
type teamSave struct {
	// Rev is the revision of the team's document the page read (operations.Stale); none: no check
	Rev *int64 `json:"rev"`
	// DefaultModels are the models its people's dashboards list first, in order ([] clears them); absent: the stored
	// ones stay
	DefaultModels *[]string `json:"defaultModels"`
	// Channel: absent, the stored one stays; "" clears it. Each box of the team settings sends the settings it
	// changes only
	Channel        *string `json:"channel"`
	WorkflowURL    string  `json:"workflowUrl"`
	RemoveWorkflow bool    `json:"removeWorkflow"`
	// ContactPoint is the Grafana contact point's name ("": none); absent: the stored one stays
	ContactPoint *string `json:"contactPoint"`
	// Email are the addresses ([] clears them); absent: the stored ones stay
	Email *[]string `json:"email"`
	// EmailMembers: whether its emails also go to the team's members; absent: the stored one stays
	EmailMembers *bool `json:"emailMembers"`
	// Slack is the Slack channel, its ID or its link ("" clears it); absent: the stored one stays
	Slack *string `json:"slack"`
	// TeamsTeam is the channel's Teams team (a GUID, the groupId of the channel's link); absent: with a changed
	// channel, the link's groupId or none; else the stored one stays
	TeamsTeam *string `json:"teamsTeam"`
	// Mentions are the tags the team's cards mention and when ([] clears them); absent: the stored ones stay
	Mentions *[]card.Mention `json:"mentions"`
	// Expect are the settings above as the page read them; workflowSet whether a link was set
	Expect *teamExpect `json:"expect"`
}

// teamExpect are the team's settings as the page read them (teamSave.Expect); a missing one wasn't read.
type teamExpect struct {
	DefaultModels *[]string       `json:"defaultModels"`
	Channel       *string         `json:"channel"`
	ContactPoint  *string         `json:"contactPoint"`
	Email         *[]string       `json:"email"`
	EmailMembers  *bool           `json:"emailMembers"`
	Slack         *string         `json:"slack"`
	WorkflowSet   *bool           `json:"workflowSet"`
	Mentions      *[]card.Mention `json:"mentions"`
}

// change is the save as a change to apply (changes.ApplyTeam).
func (in teamSave) change() changes.TeamChange {
	c := changes.TeamChange{DefaultModels: in.DefaultModels, Channel: in.Channel, ContactPoint: in.ContactPoint, Email: in.Email,
		EmailMembers: in.EmailMembers, Slack: in.Slack, TeamsTeam: in.TeamsTeam, Mentions: in.Mentions}
	switch link := strings.TrimSpace(in.WorkflowURL); {
	case in.RemoveWorkflow:
		none := ""
		c.Workflow = &none
	case link != "":
		c.Workflow = &link
	}
	return c
}

// sameAsRead is whether every setting the save changes is still what the page read (or already what it sets).
func (in teamSave) sameAsRead(cur operations.Team) bool {
	ex := in.Expect
	if ex == nil {
		ex = &teamExpect{}
	}
	str := func(set, read *string, now string) bool {
		return set == nil || strings.TrimSpace(*set) == now || (read != nil && strings.TrimSpace(*read) == now)
	}
	if !str(in.Channel, ex.Channel, cur.Channel) ||
		!str(in.ContactPoint, ex.ContactPoint, cur.ContactPoint) || !str(in.Slack, ex.Slack, cur.Slack) {
		return false
	}
	if in.DefaultModels != nil && !slices.Equal(*in.DefaultModels, cur.DefaultModels) && (ex.DefaultModels == nil || !slices.Equal(*ex.DefaultModels, cur.DefaultModels)) {
		return false
	}
	if in.Email != nil && !slices.Equal(*in.Email, cur.Email) && (ex.Email == nil || !slices.Equal(*ex.Email, cur.Email)) {
		return false
	}
	if in.EmailMembers != nil && *in.EmailMembers != cur.MembersEmailed() && (ex.EmailMembers == nil || *ex.EmailMembers != cur.MembersEmailed()) {
		return false
	}
	if in.Mentions != nil && !changes.SameMentions(*in.Mentions, cur.Mentions) && (ex.Mentions == nil || !changes.SameMentions(*ex.Mentions, cur.Mentions)) {
		return false
	}
	if in.WorkflowURL != "" || in.RemoveWorkflow {
		return ex.WorkflowSet != nil && *ex.WorkflowSet == (cur.Workflow != "")
	}
	return true
}

// HandlePut is PUT teams/{id}: the team's admins and org Admins.
func (a *API) HandlePut(w http.ResponseWriter, r *http.Request) {
	id, name, ok := a.teamOf(w, r)
	if !ok {
		return
	}
	u := backend.UserFromContext(r.Context())
	if may, err := a.Access.MayEditTeam(r.Context(), u, id); !may {
		msg := "Only the team's admins and org Admins can change where its cards go and its default model."
		if err != nil {
			msg = "Can't read the team's admins: " + err.Error()
		}
		reply.Fail(w, http.StatusForbidden, msg)
		return
	}
	var in teamSave
	if !reply.Decode(w, r, 1<<20, &in) {
		return
	}
	// Grafana's contact points are read before the operations' lock; the change is checked against them
	var contactPoints []string
	checkContactPoints := false
	if cp := a.newContactPoint(in, id); cp != "" {
		var err error
		if contactPoints, err = a.contactPointNames(r.Context()); err != nil {
			reply.Fail(w, http.StatusBadGateway, "Can't check the contact point: "+err.Error())
			return
		}
		checkContactPoints = true
	}
	au := audit.Of(u)
	var res changes.TeamResult
	_, err := a.Ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		before := cur.Teams[id]
		if operations.Stale(cur.Rev(state.KindTeam, id), in.Rev, func() bool { return in.sameAsRead(before) }) {
			return cur, operations.StaleError{Last: before.LastChange}
		}
		t, done, err := changes.ApplyTeam(id, before, in.change(), changes.TeamEnv{Key: cur.Key(), StateKeyErr: a.StateKeyErr(),
			CheckContactPoints: checkContactPoints, ContactPoints: contactPoints}, au)
		if err != nil {
			return cur, err
		}
		res = done
		if cur.Teams == nil {
			cur.Teams = map[string]operations.Team{}
		}
		cur.Teams[id] = t
		return cur, nil
	})
	var stl operations.StaleError
	if errors.As(err, &stl) {
		rep := a.view(r.Context(), u, id, name)
		last := stl.Last
		reply.SendConflict(w, "the team's settings", rep.Rev, last, rep, time.Now())
		return
	}
	if err != nil {
		a.SaveFailed(w, err)
		return
	}
	audit.LogChange(au, "team", id, res.What)
	// A result says nothing about a target that changed or was cleared
	if res.DropChannel {
		_ = a.Notifier.Records().DropDelivery(id, card.KindTeams)
	}
	if res.DropWorkflow {
		_ = a.Notifier.Records().DropDelivery(id, card.KindWorkflow)
	}
	if res.DropSlack {
		_ = a.Notifier.Records().DropDelivery(id, card.KindSlack)
	}
	if res.DropEmail {
		_ = a.Notifier.Records().DropDelivery(id, card.KindEmail)
	}
	a.Kick() // the team's enriched alert rule follows its contact point
	reply.SendJSON(w, http.StatusOK, a.view(r.Context(), u, id, name))
}

// newContactPoint is the contact point a save sets that the team doesn't have yet ("": none to check).
func (a *API) newContactPoint(in teamSave, team string) string {
	if in.ContactPoint == nil {
		return ""
	}
	cp := strings.TrimSpace(*in.ContactPoint)
	if cp == a.Ops.Get().Teams[team].ContactPoint || ids.IsCardContactPoint(cp) {
		return "" // unchanged, or refused by cleanTeam with its own message
	}
	return cp
}

// contactPointNames are Grafana's contact points' names, read with the app's service account.
func (a *API) contactPointNames(ctx context.Context) ([]string, error) {
	if a.Grafana == nil {
		return nil, errors.New("the plugin has no service account to read Grafana's contact points with")
	}
	return a.Grafana.ContactPointNames(ctx)
}

// HandleContactPoints is GET contact-points: the names of Grafana's contact points, for the team drawer's picker. For
// everyone who may use the plugin: the names reveal nothing the pages don't, and a team admin can't list them in
// Grafana.
func (a *API) HandleContactPoints(w http.ResponseWriter, r *http.Request) {
	if a.Grafana == nil {
		reply.Fail(w, http.StatusBadGateway, "The plugin has no service account to read Grafana's contact points with.")
		return
	}
	names, err := a.Grafana.ContactPointNames(r.Context())
	if err != nil {
		reply.Fail(w, http.StatusBadGateway, err.Error())
		return
	}
	reply.SendJSON(w, http.StatusOK, names)
}
