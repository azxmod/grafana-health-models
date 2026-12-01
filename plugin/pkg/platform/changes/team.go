package changes

import (
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/directory"
	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
	"github.com/azxmod/grafana-health-models/pkg/platform/seal"
)

// TeamChange is what to set on a team's settings; a nil field leaves the stored one.
type TeamChange struct {
	// DefaultModels is the new list, in order ([]: none)
	DefaultModels *[]string
	Channel       *string
	// Workflow is the new Workflow link ("": remove it)
	Workflow     *string
	ContactPoint *string
	Email        *[]string
	EmailMembers *bool
	Slack        *string
	// Group is the Entra ID group's object ID ("": none)
	Group *string
	// TeamsTeam is the channel's Teams team; nil: with a changed channel, the link's groupId or none, else the stored one
	TeamsTeam *string
	Mentions  *[]card.Mention
	// Managed is set by the settings file only: the settings it declares for the team (the operations.Field* names),
	// stored with the document. Nil is a page's or the API's change, which is refused when it changes a managed setting.
	Managed *[]string
	// WorkflowFrom is set by the settings file only: the environment variable the Workflow link was read from
	WorkflowFrom string
	// FromAPI is the settings API's change: refused by the file's lock like a page's, not by the API's own (Team.API)
	FromAPI bool
}

// refuseLocked is the refusal (423) of a change to a setting the settings API locked; nil when it changes none.
func refuseLocked(what string, d *operations.Declared, changed []string) error {
	var hit []string
	for _, f := range changed {
		if d.Locks(f) {
			hit = append(hit, f)
		}
	}
	if len(hit) == 0 {
		return nil
	}
	return reply.Managed(fmt.Sprintf("The settings API locked the %s's %s: change it through the API, not here.", what, strings.Join(hit, ", ")))
}

// WorkflowHint is what the pages show of a Workflow link: its host and first path segment
// ("prod-12.westeurope.logic.azure.com/workflows"), never the rest of the path or the query, which hold the secret.
// "" when the link doesn't parse.
func WorkflowHint(link string) string {
	u, err := url.Parse(link)
	if err != nil || u.Hostname() == "" {
		return ""
	}
	first, _, _ := strings.Cut(strings.TrimPrefix(u.EscapedPath(), "/"), "/")
	if first == "" {
		return u.Hostname()
	}
	return u.Hostname() + "/" + first
}

// changedTeamFields are the managed-able settings a change changed.
func changedTeamFields(before, after operations.Team, workflow bool) []string {
	var out []string
	for _, c := range []struct {
		name    string
		changed bool
	}{
		{operations.FieldDefaultModels, !slices.Equal(before.DefaultModels, after.DefaultModels)},
		{operations.FieldChannel, before.Channel != after.Channel},
		{operations.FieldWorkflow, workflow},
		{operations.FieldContactPoint, before.ContactPoint != after.ContactPoint},
		{operations.FieldEmail, !slices.Equal(before.Email, after.Email)},
		{operations.FieldEmailMembers, before.MembersEmailed() != after.MembersEmailed()},
		{operations.FieldSlack, before.Slack != after.Slack},
		{operations.FieldGroup, !strings.EqualFold(before.Group, after.Group)},
		{operations.FieldMentions, !SameMentions(before.Mentions, after.Mentions)},
	} {
		if c.changed {
			out = append(out, c.name)
		}
	}
	return out
}

// refuseManaged is the refusal (423) of a change to a setting the settings file manages; nil when it changes none.
func refuseManaged(what string, managed, changed []string) error {
	var hit []string
	for _, f := range changed {
		if operations.IsManaged(managed, f) {
			hit = append(hit, f)
		}
	}
	if len(hit) == 0 {
		return nil
	}
	return reply.Managed(fmt.Sprintf("The settings file sets the %s's %s: change it in the file, not here.", what, strings.Join(hit, ", ")))
}

func nilIfEmpty(s []string) []string {
	if len(s) == 0 {
		return nil
	}
	return slices.Clone(s)
}

// TeamEnv is what a team change is checked against that the caller knows.
type TeamEnv struct {
	// Key seals the Workflow link; StateKeyErr is why it can't (nil: it can, or there is none)
	Key         seal.Key
	StateKeyErr error
	// CheckContactPoints: ContactPoints are Grafana's contact points (read by the caller, which may not under the
	// operations' lock) and a contact point the change sets must be one of them
	CheckContactPoints bool
	ContactPoints      []string
}

// TeamResult is what a team change did besides the new settings.
type TeamResult struct {
	// What is the change in words for lastChange and the audit log, "" when nothing changed
	What string
	// DropChannel, DropWorkflow, DropEmail and DropSlack: the destination changed or was cleared, so its last delivery
	// result says nothing
	DropChannel, DropWorkflow, DropEmail, DropSlack bool
}

// ApplyTeam is the rules of a change to a team's settings: the one place they live, whoever asks (the team's page, the
// settings file). It checks the change, sets it on the team's document as it is now and stamps lastChange when something
// changed. An error is a refusal (reply.Invalid), or a failure to seal the link.
func ApplyTeam(id string, before operations.Team, c TeamChange, env TeamEnv, who audit.Auditor) (operations.Team, TeamResult, error) {
	var res TeamResult
	if c.ContactPoint != nil && env.CheckContactPoints {
		cp := strings.TrimSpace(*c.ContactPoint)
		if cp != "" && cp != before.ContactPoint && !ids.IsCardContactPoint(cp) && !slices.Contains(env.ContactPoints, cp) {
			return before, res, reply.Invalid("Grafana has no contact point named " + fmt.Sprintf("%q", cp) + ".")
		}
	}
	t := before
	if c.DefaultModels != nil {
		t.DefaultModels = *c.DefaultModels
	}
	if c.Channel != nil {
		t.Channel = *c.Channel
		if t.Channel != before.Channel || c.TeamsTeam != nil {
			t.TeamsTeam = channelGroup(*c.Channel) // a changed channel is another team's, unless the change names it
		}
	}
	if c.TeamsTeam != nil {
		t.TeamsTeam = strings.TrimSpace(*c.TeamsTeam)
	}
	if c.Mentions != nil {
		t.Mentions = *c.Mentions
	}
	if c.ContactPoint != nil {
		t.ContactPoint = *c.ContactPoint
	}
	if c.Email != nil {
		t.Email = *c.Email
	}
	if c.EmailMembers != nil {
		t.EmailMembers = c.EmailMembers
	}
	if c.Slack != nil {
		t.Slack = *c.Slack
	}
	if c.Group != nil {
		if g := strings.TrimSpace(*c.Group); g != "" && !directory.IsGroupID(g) {
			return before, res, reply.Invalid(fmt.Sprintf("The group %q is not an object ID (a GUID).", g))
		}
		// As given (a provider compares what it sent); the same ID in another case is no change
		if g := strings.TrimSpace(*c.Group); !strings.EqualFold(g, before.Group) {
			t.Group = g
		}
	}
	newLink := ""
	switch {
	case c.Workflow != nil && *c.Workflow == "":
		t.Workflow, t.WorkflowHint = "", ""
	case c.Workflow != nil && strings.TrimSpace(*c.Workflow) != "":
		link := strings.TrimSpace(*c.Workflow)
		if err := checkWorkflowLink(link); err != nil {
			return before, res, reply.Invalid(err.Error())
		}
		if same, _ := before.Link(env.Key, id); same != link {
			switch {
			case env.StateKeyErr != nil:
				return before, res, reply.Invalid("The state encryption key is invalid: " + env.StateKeyErr.Error())
			case len(env.Key) == 0:
				return before, res, reply.Invalid("Set the state encryption key on the plugin page first: the Workflow link is stored encrypted.")
			}
			newLink = link
			t.Workflow = link
			t.WorkflowHint = WorkflowHint(link)
		} else if t.WorkflowHint == "" {
			t.WorkflowHint = WorkflowHint(link) // the same link, saved before the hint: the hint comes from the link given, never from opening the stored one
		}
	}
	t, err := cleanTeam(t)
	if err != nil {
		return before, res, reply.Invalid(err.Error())
	}
	if newLink != "" {
		if t.Workflow, err = env.Key.Seal(t.Workflow, operations.LinkAAD(id)); err != nil {
			return before, res, err
		}
	}
	res.DropChannel = t.Channel != before.Channel
	res.DropEmail = !slices.Equal(t.Email, before.Email) || t.MembersEmailed() != before.MembersEmailed()
	res.DropSlack = t.Slack != before.Slack
	res.DropWorkflow = newLink != "" || (c.Workflow != nil && *c.Workflow == "")
	if c.Managed == nil {
		// A page's or the API's change: not the settings the file manages
		changed := changedTeamFields(before, t, res.DropWorkflow)
		if err := refuseManaged("team", before.Managed, changed); err != nil {
			return before, TeamResult{}, err
		}
		if !c.FromAPI {
			if err := refuseLocked("team", before.API, changed); err != nil {
				return before, TeamResult{}, err
			}
		}
	} else {
		t.Managed = nilIfEmpty(*c.Managed)
		// Where the file read the link from: kept only while the file manages the link
		switch {
		case c.WorkflowFrom != "" && t.Workflow != "":
			t.WorkflowFrom = c.WorkflowFrom
		case !operations.IsManaged(t.Managed, operations.FieldWorkflow) || t.Workflow == "":
			t.WorkflowFrom = ""
		}
	}
	t.LastChange = before.LastChange
	res.What = teamChangeText(before, t)
	if res.What != "" {
		t.LastChange = &ownership.Change{By: who.By, At: who.Now.UTC(), What: res.What}
	}
	return t, res, nil
}

// teamChangeText says what a change did to the team's settings, "" when nothing.
func teamChangeText(before, after operations.Team) string {
	var ch, wf, dm, cp, em, sl, gr string
	if !slices.Equal(before.Email, after.Email) {
		em = "email addresses"
		if len(after.Email) == 0 {
			em = "email addresses removed"
		}
	}
	if before.MembersEmailed() != after.MembersEmailed() {
		em = audit.JoinWhat(em, map[bool]string{true: "email the members on", false: "email the members off"}[after.MembersEmailed()])
	}
	if before.Slack != after.Slack {
		sl = "Slack channel"
		if after.Slack == "" {
			sl = "Slack channel removed"
		}
	}
	if before.Group != after.Group {
		gr = "Entra ID group"
		if after.Group == "" {
			gr = "Entra ID group removed"
		}
	}
	if before.ContactPoint != after.ContactPoint {
		cp = "contact point"
		if after.ContactPoint == "" {
			cp = "contact point removed"
		}
	}
	if before.Channel != after.Channel {
		ch = "channel"
		if after.Channel == "" {
			ch = "channel removed"
		}
	}
	if before.Workflow != after.Workflow {
		wf = "workflow link set"
		if after.Workflow == "" {
			wf = "workflow link removed"
		}
	}
	if !slices.Equal(before.DefaultModels, after.DefaultModels) {
		dm = "default models"
	}
	mn := ""
	if !SameMentions(before.Mentions, after.Mentions) {
		mn = "mentions"
	}
	return audit.JoinWhat(ch, wf, em, sl, gr, cp, dm, mn)
}
