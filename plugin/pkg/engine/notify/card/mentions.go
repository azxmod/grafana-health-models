package card

import (
	"context"
	glob "path"
	"slices"
	"strings"
	"time"
)

// Who to notify (docs/contributing/design/chat-platforms.md): a team picks tags of its chat team and, per health state, when each
// is mentioned. The card and the thread carry the tags a notice names (Notice.Notify, Mentioner); the chat turns a
// tag into its own mention (Teams: a mention entity of type tag). Email ignores them.

// Tag is a group of people in the team's chat that can be mentioned: the chat's ID for it and its name.
type Tag struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// AddNotified keeps tags a thread reply mentioned with the ones the card shows (Notified), each once, and says whether
// one was new. The card shows them as if its post had mentioned them; the reply did the notifying.
func (t *Timeline) AddNotified(tags []Tag) bool {
	added := false
	for _, tag := range tags {
		if !slices.ContainsFunc(t.Notified, func(n Tag) bool { return n.ID == tag.ID }) {
			t.Notified = append(slices.Clone(t.Notified), tag) // (a copy: Clone shares the slice)
			added = true
		}
	}
	return added
}

// Mention is one tag a team mentions and its rule for each state: Rules maps Unhealthy or Degraded to MentionOnce or
// MentionEvery; a state without a rule is Off.
type Mention struct {
	// Chat names the chat the tag is in: "" for Teams, ChatSlack for a Slack user group
	Chat  string            `json:"chat,omitempty"`
	Tag   string            `json:"tag"`
	Name  string            `json:"name"`
	Rules map[string]string `json:"rules,omitempty"`
	// Models are the IDs of the models the tag is mentioned for, Match a name pattern (* and ?, case ignored) for more;
	// a card's model in either is in scope. Neither: every card of the team.
	Models []string `json:"models,omitempty"`
	Match  string   `json:"match,omitempty"`
}

// ModelRef is the model of a card: its ID and name, as the alert's labels carry them.
type ModelRef struct{ ID, Name string }

// Scoped says whether the mention is limited to some models.
func (m Mention) Scoped() bool { return len(m.Models) > 0 || m.Match != "" }

// InScope says whether a card of the model mentions the tag: always for a tag without a scope, never for a card
// without a model (a read error's) when it has one.
func (m Mention) InScope(model ModelRef) bool {
	if !m.Scoped() {
		return true
	}
	if model.ID != "" && slices.ContainsFunc(m.Models, func(id string) bool { return strings.EqualFold(id, model.ID) }) {
		return true
	}
	if m.Match != "" && model.Name != "" {
		ok, err := glob.Match(strings.ToLower(m.Match), strings.ToLower(model.Name))
		return err == nil && ok
	}
	return false
}

// ChatSlack is Mention.Chat of a Slack user group.
const ChatSlack = "slack"

// The rules of a Mention.
const (
	// MentionOnce mentions the tag the first time the card reaches the state
	MentionOnce = "once"
	// MentionEvery mentions it at each change reported while the card is in the state
	MentionEvery = "every"
)

// MentionStates are the states a rule can name, worst first.
var MentionStates = []string{"Unhealthy", "Degraded"}

// MaxTags is how many tags one message mentions (Teams' limit).
const MaxTags = 10

// MentionGap is the least time between two messages of a thread that mention: Teams allows a bot 2 such messages in
// 5 s and 5 in 60 s per thread, so one in 12 s stays inside both. A message that comes sooner goes without its mention.
const MentionGap = 12 * time.Second

// Due are the tags to mention for a card that reached or changed within state, and the told list that goes with
// them: told holds the "tag|state" pairs a Once rule has mentioned already.
func Due(ms []Mention, state string, told []string) (tags []Tag, newTold []string) {
	newTold = told
	for _, m := range ms {
		key := m.Tag + "|" + state
		switch m.Rules[state] {
		case MentionEvery:
		case MentionOnce:
			if slices.Contains(newTold, key) {
				continue
			}
			newTold = append(slices.Clone(newTold), key)
		default:
			continue
		}
		if len(tags) < MaxTags {
			tags = append(tags, Tag{ID: m.Tag, Name: m.Name})
		}
	}
	return tags, newTold
}

// StateOf is the health state a card's phase says ("Unhealthy|new" is Unhealthy).
func StateOf(phase string) string {
	s, _, _ := strings.Cut(phase, "|")
	return s
}

// Mentioner is an optional feature of a channel that can mention (the Teams bot): a reply that mentions the tags.
// dropped says why the tags were left out when the chat refused them and the reply went without (a deleted tag).
type Mentioner interface {
	ReplyMentioning(ctx context.Context, ref Ref, lines []ThreadLine, at time.Time, notify []Tag) (dropped string, err error)
}

// mentionParts are the text of a mention line ("<at>oncall</at> <at>app-team</at>") and the Teams entities that go
// with it; nil without tags.
func mentionParts(tags []Tag) (line map[string]any, entities []any) {
	if len(tags) == 0 {
		return nil, nil
	}
	var texts []string
	for _, t := range tags {
		at := "<at>" + t.Name + "</at>"
		texts = append(texts, at)
		entities = append(entities, map[string]any{"type": "mention", "text": at,
			"mentioned": map[string]any{"type": "tag", "id": t.ID, "name": t.Name}})
	}
	return map[string]any{"type": "TextBlock", "text": strings.Join(texts, " "), "wrap": true, "spacing": "Small"}, entities
}
