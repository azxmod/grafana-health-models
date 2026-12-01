package settingsfile

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// A team's mentions in a file or the API: the tags (Teams tags, Slack user groups) its cards mention, named by name, and
// the models each applies to.

// MentionEntry is one tag a team's cards mention.
type MentionEntry struct {
	// Tag is the tag's name, looked up among the tags of the team's channel's Teams team (case ignored); for Slack, the
	// name of a user group of the workspace. A name that fits no tag, or several, applies nothing from the entry.
	Tag string `yaml:"tag" json:"tag"`
	// TagID picks the tag by its ID when two tags share the name.
	TagID string `yaml:"tagId,omitempty" json:"tagId,omitempty"`
	// Chat is where the tag is: teams (the default) or slack.
	Chat string `yaml:"chat,omitempty" json:"chat,omitempty"`
	// Models are the models the tag is mentioned for, by name. Without models and match: every card of the team.
	Models []MentionModel `yaml:"models,omitempty" json:"models,omitempty"`
	// Match is a model name pattern (* and ?, case ignored), for the models whose name fits it, now or later.
	Match string `yaml:"match,omitempty" json:"match,omitempty"`
	// Unhealthy: when a card that is Unhealthy mentions the tag: off, once (the first time) or every (each change).
	Unhealthy string `yaml:"unhealthy,omitempty" json:"unhealthy,omitempty"`
	// Degraded: the same for Degraded.
	Degraded string `yaml:"degraded,omitempty" json:"degraded,omitempty"`
}

// MentionModel is a model a mention names: its name, or the name with the fields that say which when several fit.
type MentionModel struct {
	Name   string `yaml:"name" json:"name"`
	Narrow `yaml:",inline"`
}

// UnmarshalYAML reads a name or an object.
func (m *MentionModel) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*m = MentionModel{Name: n.Value}
		return nil
	}
	type plain MentionModel
	var p plain
	if err := n.Decode(&p); err != nil {
		return err
	}
	*m = MentionModel(p)
	return nil
}

// UnmarshalJSON reads a name or an object.
func (m *MentionModel) UnmarshalJSON(b []byte) error {
	var name string
	if json.Unmarshal(b, &name) == nil {
		*m = MentionModel{Name: name}
		return nil
	}
	type plain MentionModel
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return fmt.Errorf("a model is its name or an object with name")
	}
	*m = MentionModel(p)
	return nil
}

// MarshalJSON writes the bare name when nothing narrows it.
func (m MentionModel) MarshalJSON() ([]byte, error) {
	if m.Narrow == (Narrow{}) {
		return json.Marshal(m.Name)
	}
	type plain MentionModel
	return json.Marshal(plain(m))
}

// MarshalYAML writes the bare name when nothing narrows it.
func (m MentionModel) MarshalYAML() (any, error) {
	if m.Narrow == (Narrow{}) {
		return m.Name, nil
	}
	type plain MentionModel
	return plain(m), nil
}

// Chats a mention's tag can be in.
var Chats = []string{"teams", "slack"}

// MentionRules are the values of unhealthy and degraded.
var MentionRules = []string{"off", "once", "every"}

// validateMentions are the problems of a team's mentions that need no model or tag list.
func validateMentions(list *[]MentionEntry) (out []string) {
	if list == nil {
		return nil
	}
	seen := map[string]bool{}
	for i, m := range *list {
		at := fmt.Sprintf("mentions[%d]", i)
		add := func(s string) {
			if s != "" {
				out = append(out, s)
			}
		}
		if strings.TrimSpace(m.Tag) == "" {
			add(at + ": tag is required (the tag's name)")
		}
		add(oneOf(at+".chat", m.Chat, Chats))
		add(oneOf(at+".unhealthy", m.Unhealthy, MentionRules))
		add(oneOf(at+".degraded", m.Degraded, MentionRules))
		if !slices.Contains([]string{"once", "every"}, m.Unhealthy) && !slices.Contains([]string{"once", "every"}, m.Degraded) {
			add(at + ": unhealthy or degraded must be once or every, else the tag is never mentioned")
		}
		key := strings.ToLower(strings.TrimSpace(m.Tag))
		if m.Chat == "slack" {
			key = "slack|" + key
		}
		if seen[key] {
			add(fmt.Sprintf("%s: tag %q is listed twice", at, m.Tag))
		}
		seen[key] = true
		if m.Match != "" {
			if _, err := path.Match(strings.ToLower(m.Match), ""); err != nil {
				add(at + ".match is not a pattern: " + err.Error())
			}
		}
		for j, mm := range m.Models {
			if strings.TrimSpace(mm.Name) == "" {
				add(fmt.Sprintf("%s.models[%d]: name is required", at, j))
			}
			add(oneOf(fmt.Sprintf("%s.models[%d].source", at, j), mm.Source, Sources))
		}
	}
	return out
}

// TagRef is a tag of the team's chat.
type TagRef struct{ ID, Name string }

// MentionPlan is a mention as declared, resolved: the tag's ID and name, the model IDs.
type MentionPlan struct {
	// Slack: a Slack user group (else a Teams tag)
	Slack bool
	// Tag is the tag's ID, Name its name as the chat has it; Declared is the name the entry gave
	Tag, Name, Declared string
	// Models are the IDs of the models named; Match the pattern
	Models []string
	Match  string
	// Rules maps Unhealthy and Degraded to once or every
	Rules map[string]string
	// Scoped: the entry names models or a pattern
	Scoped bool
	// Unresolved: the tag could not be told (no tag of the name, several, or the chat can't be read), so the entry
	// changes nothing: the mention the team has under the declared name stays
	Unresolved bool
}

// mentions resolves a team's mentions: each tag by name among the channel's tags, each model by name.
func (r *resolver) mentions(t Placed[TeamEntry], teamID string, p *TeamPlan) {
	e := t.Entry
	if e.Mentions == nil {
		return
	}
	lists := map[bool]struct {
		tags    []TagRef
		problem string
		read    bool
	}{}
	list := func(slack bool) ([]TagRef, string) {
		l := lists[slack]
		if !l.read {
			chat := "teams"
			if slack {
				chat = "slack"
			}
			l.read = true
			if r.in.Tags == nil {
				l.problem = "the tags can't be read"
			} else {
				channel := e.TeamsChannel
				if slack {
					channel = e.SlackChannel
				}
				l.tags, l.problem = r.in.Tags(teamID, chat, channel)
			}
			lists[slack] = l
		}
		return l.tags, l.problem
	}
	out := []MentionPlan{}
	for _, m := range *e.Mentions {
		slack := m.Chat == "slack"
		mp := MentionPlan{Slack: slack, Declared: strings.TrimSpace(m.Tag), Match: strings.TrimSpace(m.Match), Scoped: len(m.Models) > 0 || strings.TrimSpace(m.Match) != "", Rules: map[string]string{}}
		for state, rule := range map[string]string{"Unhealthy": m.Unhealthy, "Degraded": m.Degraded} {
			if rule == "once" || rule == "every" {
				mp.Rules[state] = rule
			}
		}
		what := "tag"
		if slack {
			what = "Slack user group"
		}
		tags, problem := list(slack)
		var found []TagRef
		for _, tg := range tags {
			if fold(tg.Name, m.Tag) && (m.TagID == "" || fold(tg.ID, m.TagID)) {
				found = append(found, tg)
			}
		}
		switch {
		case problem != "":
			r.note("warning", t.At, "", e.Name, "Team %q: the %s %q is not applied: %s", e.Name, what, m.Tag, problem).Unread = true
			r.plan.Transient = true // not judged this round: the lock the mentions give stays
			mp.Unresolved = true
		case len(found) == 0:
			r.note("warning", t.At, "", e.Name, "Team %q: no %s is named %q in the team's chat, so that mention is not applied", e.Name, what, m.Tag)
			mp.Unresolved = true
		case len(found) > 1:
			ids := make([]string, len(found))
			for i, tg := range found {
				ids[i] = tg.ID
			}
			r.note("warning", t.At, "", e.Name, "Team %q: %d %ss are named %q (IDs %s): add tagId to say which; that mention is not applied", e.Name, len(found), what, m.Tag, strings.Join(ids, ", "))
			mp.Unresolved = true
		default:
			mp.Tag, mp.Name = found[0].ID, found[0].Name
		}
		for _, mm := range m.Models {
			if lm, ok := r.pick(mm.Name, mm.Narrow, t.At, " (mentioned by team "+e.Name+")"); ok && !slices.Contains(mp.Models, lm.ID) {
				mp.Models = append(mp.Models, lm.ID)
			}
		}
		if len(m.Models) > 0 && len(mp.Models) == 0 && mp.Match == "" {
			mp.Unresolved = true // its models are not listed (yet): without them the tag would be mentioned for every card
		}
		out = append(out, mp)
	}
	p.Mentions = &out
}
