package changes

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/settingsfile"
)

// A team's mentions (the Teams tags its cards mention, and when): checked and compared here; the tags to pick from
// are read by pkg/features/mentions.

// teamsTeamPattern is a Teams team's ID: its Microsoft 365 group's GUID.
var teamsTeamPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// ChannelGroup is the Teams team out of a pasted channel link: see channelGroup.
func ChannelGroup(input string) string { return channelGroup(input) }

// channelGroup is the Teams team out of a pasted channel link (its groupId parameter); "" for an ID or a link without one.
func channelGroup(input string) string {
	v := strings.TrimSpace(input)
	if !strings.HasPrefix(strings.ToLower(v), "http") {
		return ""
	}
	u, err := url.Parse(v)
	if err != nil {
		return ""
	}
	if g := u.Query().Get("groupId"); teamsTeamPattern.MatchString(g) {
		return g
	}
	return ""
}

// slackGroupPattern is a Slack user group's ID: it goes into <!subteam^ID>, so nothing else may be in it.
var slackGroupPattern = regexp.MustCompile(`^S[A-Z0-9]+$`)

// maxMentionTags is how many tags a team can pick.
const maxMentionTags = 20

// cleanMentions are the mentions as saved: each tag once, its rules for Unhealthy and Degraded only, "once" or
// "every"; a tag with no rule is dropped (every state Off). An error for a rule that isn't one.
func cleanMentions(in []card.Mention) ([]card.Mention, error) {
	var out []card.Mention
	for _, m := range in {
		m.Tag, m.Name = strings.TrimSpace(m.Tag), strings.TrimSpace(m.Name)
		if m.Chat != "" && m.Chat != card.ChatSlack {
			return nil, fmt.Errorf("a tag is in Teams or Slack, not %q", m.Chat)
		}
		if m.Chat == card.ChatSlack && !slackGroupPattern.MatchString(m.Tag) {
			return nil, fmt.Errorf("%q is not a Slack user group ID (S followed by letters and digits)", m.Tag)
		}
		if m.Tag == "" {
			continue
		}
		if m.Name == "" {
			return nil, fmt.Errorf("a mentioned tag has no name")
		}
		rules := map[string]string{}
		for state, rule := range m.Rules {
			switch {
			case rule == "" || rule == "off":
			case !slices.Contains(card.MentionStates, state):
				return nil, fmt.Errorf("a tag is mentioned for %s or %s, not %q", card.MentionStates[0], card.MentionStates[1], state)
			case rule != card.MentionOnce && rule != card.MentionEvery:
				return nil, fmt.Errorf("a tag's rule is %q or %q, not %q", card.MentionOnce, card.MentionEvery, rule)
			default:
				rules[state] = rule
			}
		}
		if m.Match = strings.TrimSpace(m.Match); m.Match != "" {
			if _, err := path.Match(strings.ToLower(m.Match), ""); err != nil {
				return nil, fmt.Errorf("the model pattern %q is not a pattern (* and ? stand for characters)", m.Match)
			}
		}
		m.Models = cleanModels(m.Models)
		if len(rules) == 0 || slices.ContainsFunc(out, func(o card.Mention) bool { return o.Tag == m.Tag && o.Chat == m.Chat }) {
			continue
		}
		m.Rules = rules
		out = append(out, m)
	}
	if len(out) > maxMentionTags {
		return nil, fmt.Errorf("a team can mention at most %d tags", maxMentionTags)
	}
	return out, nil
}

// SameMentions is whether two lists mention the same tags by the same rules (a rule that is off is none).
func SameMentions(a, b []card.Mention) bool {
	ca, _ := cleanMentions(a)
	cb, _ := cleanMentions(b)
	return slices.EqualFunc(ca, cb, func(x, y card.Mention) bool {
		return x.Tag == y.Tag && x.Chat == y.Chat && x.Name == y.Name && len(x.Rules) == len(y.Rules) && x.Match == y.Match && sameIDs(x.Models, y.Models) &&
			func() bool {
				for k, v := range x.Rules {
					if y.Rules[k] != v {
						return false
					}
				}
				return true
			}()
	})
}

// sameIDs is whether two lists hold the same model IDs, in any order and case.
func sameIDs(a, b []string) bool {
	norm := func(in []string) []string {
		out := make([]string, len(in))
		for i, id := range in {
			out[i] = strings.ToLower(id)
		}
		slices.Sort(out)
		return out
	}
	return slices.Equal(norm(a), norm(b))
}

// MentionsFrom are the mentions a settings declaration makes (the file's or the API's, resolved to tag and model IDs): the
// rules by state, the scope by model. An entry that could not be resolved changes nothing: the mention the team has under
// the declared name stays as it is, unless it is unscoped and the entry names models.
func MentionsFrom(plan []settingsfile.MentionPlan, stored []card.Mention) []card.Mention {
	out := []card.Mention{}
	for _, p := range plan {
		chat := ""
		if p.Slack {
			chat = card.ChatSlack
		}
		if p.Unresolved {
			// A declared scope is never widened: a stored mention that has none is not kept for an entry that names models
			if i := slices.IndexFunc(stored, func(m card.Mention) bool {
				return m.Chat == chat && (strings.EqualFold(m.Name, p.Declared) || m.Tag == p.Declared) && (m.Scoped() || !p.Scoped)
			}); i >= 0 {
				out = append(out, stored[i])
			}
			continue
		}
		out = append(out, card.Mention{Chat: chat, Tag: p.Tag, Name: p.Name, Rules: p.Rules, Models: p.Models, Match: p.Match})
	}
	return out
}
