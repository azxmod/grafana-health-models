package notify

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// Who to notify: a team's tags (card.Mention) go on a card's first post and on the replies of its thread, in the
// channel that can mention (card.Mentioner: the Teams bot) and only there. A Following copy, a recovered card, a
// muted card and the replies about what people did never mention. The rules are the team's, by state: Once is told
// on the card's timeline (Told), Every at each reply while the card is in the state.

// mentionsOf are the tags the team (a Following copy's team part is the team it was made for) mentions now in a
// channel kind: its Teams tags for the Teams bot, its Slack user groups for Slack, those whose model scope holds the
// card's model.
func (n *Notifier) mentionsOf(team, kind string, model card.ModelRef) []card.Mention {
	if _, copied := card.FollowOf(team); copied {
		return nil
	}
	chat := ""
	if kind == card.KindSlack {
		chat = card.ChatSlack
	}
	for _, t := range n.operations().Teams {
		if t.ID == team {
			var out []card.Mention
			for _, m := range t.Mentions {
				if m.Chat == chat && m.InScope(model) {
					out = append(out, m)
				}
			}
			return out
		}
	}
	return nil
}

// modelOf is the model of a card's payload.
func modelOf(p card.Payload) card.ModelRef {
	lead, _ := p.Lead()
	return card.ModelRef{ID: lead.Labels["model_id"], Name: lead.Labels["model"]}
}

// mentionedAt is now when tags are mentioned, else the zero time.
func mentionedAt(tags []card.Tag) time.Time {
	if len(tags) == 0 {
		return time.Time{}
	}
	return time.Now()
}

// openingWindow is how long after the card's first post a reply is still its opening one: Release holds a reply's lines
// up to a minute, and the gap between messages that mention comes on top.
const openingWindow = time.Minute + card.MentionGap

// mentionedState is the state of the card's phase when the first post mentioned tags, else "".
func mentionedState(tags []card.Tag, phase string) string {
	if len(tags) == 0 {
		return ""
	}
	return card.StateOf(phase)
}

// mentionFor are the tags a reply of the card's thread mentions, and records them on the timeline (tl, a copy about
// to be kept). A reply that comes less than card.MentionGap after one that mentioned goes without: Teams limits
// the messages that mention.
func (n *Notifier) mentionFor(kind, team string, model card.ModelRef, tl *card.Timeline, phase string, firing bool, r card.Reply, now time.Time) []card.Tag {
	if (kind != card.KindTeams && kind != card.KindSlack) || !firing || !slices.ContainsFunc(r.Lines, func(l card.ThreadLine) bool { return !l.Quiet }) {
		return nil
	}
	if _, ok := n.channels[kind].(card.Mentioner); !ok {
		return nil
	}
	state := card.StateOf(phase)
	opening := !tl.Replied
	tl.Replied = true
	since := now.Sub(tl.MentionedAt)
	if since < card.MentionGap || (opening && tl.MentionedState == state && since < openingWindow) {
		return nil // too soon after a mention, or the opening reply (it is held up to a minute) of a card whose first post mentioned for this state
	}
	tags, told := card.Due(n.mentionsOf(team, kind, model), state, tl.Told)
	tl.Told = told
	if len(tags) > 0 {
		tl.MentionedAt, tl.MentionedState = now, state
	}
	return tags
}

// showMentioned keeps the tags the replies mention with the card's (tl, a copy about to be kept): the card shows them
// as if its post had mentioned them, drawn after the replies, which notify; a redraw doesn't. It says whether there is
// a new one to draw.
func showMentioned(tl *card.Timeline, replies [][]card.Tag) bool {
	shown := false
	for _, tags := range replies {
		shown = tl.AddNotified(tags) || shown
	}
	return shown
}

// sendReply posts a reply of the card's thread, mentioning the tags when there are any; a chat that refuses them
// posts it without, and the team's last delivery says so.
func (n *Notifier) sendReply(ctx context.Context, d dest, ref card.Ref, r card.Reply, tags []card.Tag) error {
	ch := n.channels[d.kind].(card.Updater)
	if m, ok := ch.(card.Mentioner); ok && len(tags) > 0 {
		dropped, err := m.ReplyMentioning(ctx, ref, r.Lines, r.At, tags)
		if dropped != "" {
			slog.Warn("The chat refused a mention; the reply went without", "team", d.team, "reason", dropped)
			n.noteDropped(d, dropped)
		}
		if err == nil && dropped == "" {
			n.noteMentioned(d)
		}
		return err
	}
	return ch.Reply(ctx, ref, r.Lines, r.At)
}

// noteMentioned ends the warning of a team's delivery: a message that mentions was accepted.
func (n *Notifier) noteMentioned(d dest) {
	team := d.team
	if id, copied := card.FollowOf(team); copied {
		team = id
	}
	last, ok := n.messages.Deliveries(team)[d.kind]
	if !ok || last.Warning == "" {
		return
	}
	last.Warning = ""
	if e := n.messages.SetDelivery(team, d.kind, last); e != nil {
		slog.Warn("Saving the delivery result failed", "team", team, "error", e)
	}
}

// noteDropped records on the team's last delivery that a message went without its mentions.
func (n *Notifier) noteDropped(d dest, reason string) {
	team := d.team
	if id, copied := card.FollowOf(team); copied {
		team = id
	}
	del := records.Delivery{At: time.Now().UTC(), OK: true, Warning: reason}
	if e := n.messages.SetDelivery(team, d.kind, del); e != nil {
		slog.Warn("Saving the delivery result failed", "team", team, "error", e)
	}
}
