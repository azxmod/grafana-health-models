package changes

import (
	"fmt"
	"net/mail"
	"os"
	"slices"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/channels/teams"
	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/seal"
)

// What a team's save is checked against before it is stored (the documents' types are pkg/platform/operations).

// checkWorkflowLink is nil for a link the app may post to: one of Teams' Workflows (teams.CheckWorkflowURL), or, with
// the fake chat channel (which never connects to it), any https:// link.
func checkWorkflowLink(link string) error {
	if os.Getenv(teams.FakeServiceEnv) != "" {
		if !strings.HasPrefix(link, "https://") {
			return fmt.Errorf("the Workflow link isn't an https:// link")
		}
		return nil
	}
	return teams.CheckWorkflowURL(link)
}

// cleanTeam is the settings as saved: the default model's ID in its current form; an error for a channel or a link
// that can't be one.
func cleanTeam(t operations.Team) (operations.Team, error) {
	t.DefaultModels = cleanModels(t.DefaultModels)
	t.Channel = strings.TrimSpace(t.Channel)
	t.Workflow = strings.TrimSpace(t.Workflow)
	t.ContactPoint = strings.TrimSpace(t.ContactPoint)
	var err error
	if t.Channel, err = channelID(t.Channel); err != nil {
		return t, err
	}
	if t.Email, err = cleanEmails(t.Email); err != nil {
		return t, err
	}
	if t.Slack, err = slackChannelID(t.Slack); err != nil {
		return t, err
	}
	t.TeamsTeam = strings.TrimSpace(t.TeamsTeam)
	if t.TeamsTeam != "" && !teamsTeamPattern.MatchString(t.TeamsTeam) {
		return t, fmt.Errorf("the Teams team %q is not an ID (the groupId of the channel's link)", t.TeamsTeam)
	}
	if t.Mentions, err = cleanMentions(t.Mentions); err != nil {
		return t, err
	}
	if ids.IsCardContactPoint(t.ContactPoint) {
		return t, fmt.Errorf("the contact point %q turns alerts into Teams cards; pick the one that sends email, a webhook or a pager", t.ContactPoint)
	}
	if t.Workflow != "" && !seal.IsSealed(t.Workflow) {
		if err := checkWorkflowLink(t.Workflow); err != nil {
			return t, err
		}
	}
	return t, nil
}

// maxEmails is how many addresses a team may have.
const maxEmails = 20

// cleanEmails are the addresses as saved: trimmed, each once, in the order given; an error for one that isn't an
// address (a bare address: no display name) or for too many.
func cleanEmails(in []string) ([]string, error) {
	var out []string
	for _, a := range in {
		if a = strings.TrimSpace(a); a == "" || slices.Contains(out, a) {
			continue
		}
		if p, err := mail.ParseAddress(a); err != nil || p.Address != a {
			return nil, fmt.Errorf("%q is not an email address", a)
		}
		out = append(out, a)
	}
	if len(out) > maxEmails {
		return nil, fmt.Errorf("a team can have at most %d email addresses", maxEmails)
	}
	return out, nil
}

// cleanModels is a list of model IDs trimmed, without empty entries and without a model twice (by ID, ignoring case
// like ARM), in the order given; none stays nil.
func cleanModels(in []string) []string {
	var out []string
	for _, id := range in {
		id = strings.TrimSpace(id)
		if id != "" && !slices.ContainsFunc(out, func(o string) bool { return strings.EqualFold(o, id) }) {
			out = append(out, id)
		}
	}
	return out
}
