package slack

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// Channel posts, updates and replies through a Slack app's bot (card.Updater), mentions user groups (card.Mentioner)
// and checks a channel (card.Checker).
type Channel struct {
	Client *Client

	mu    sync.Mutex
	files map[string]string // hash of a PNG to the Slack file it was uploaded as
	// byMessage is the picture each message shows (channel, NUL, ts to hash), shown how many messages show each
	byMessage map[string]string
	shown     map[string]int
}

var (
	_ card.Updater   = (*Channel)(nil)
	_ card.Mentioner = (*Channel)(nil)
	_ card.Checker   = (*Channel)(nil)
	_ card.Locator   = (*Channel)(nil)
)

func (*Channel) Name() string { return "Slack" }

// ref is a posted card: the channel and the message's timestamp, which is its ID there.
type ref struct {
	Channel string `json:"channel"`
	TS      string `json:"ts"`
}

func refOf(r card.Ref) (ref, error) {
	var x ref
	if err := json.Unmarshal(r.ID, &x); err != nil || r.Kind != card.KindSlack || x.Channel == "" || x.TS == "" {
		return ref{}, fmt.Errorf("not a Slack message: %s %s", r.Kind, r.ID)
	}
	return x, nil
}

// InTarget is whether the message is in the channel (card.Locator).
func (*Channel) InTarget(r card.Ref, target string) bool {
	x, err := refOf(r)
	return err == nil && x.Channel == target
}

func (c *Channel) Post(ctx context.Context, target string, n card.Notice) (card.Ref, error) {
	msg, key, file := c.messageOf(ctx, n)
	channel, ts, err := c.Client.post(ctx, message{Channel: target, Text: msg.Text, Blocks: msg.Blocks})
	if err != nil && file != "" && refusedImage(err) {
		// A refused image never blocks the card: it goes without it, and says so
		c.forget(key)
		key = ""
		msg = card.SlackMessageOf(withoutImage(n, "Slack refused the image"), "")
		channel, ts, err = c.Client.post(ctx, message{Channel: target, Text: msg.Text, Blocks: msg.Blocks})
	}
	if err != nil {
		return card.Ref{}, explain(err)
	}
	id, err := json.Marshal(ref{Channel: channel, TS: ts})
	if err != nil {
		return card.Ref{}, err
	}
	c.show(ctx, channel+"\x00"+ts, key)
	link, _ := c.Client.permalink(ctx, channel, ts) // best effort: the timeline's Posted row opens it
	return card.Ref{Kind: card.KindSlack, ID: id, Link: link}, nil
}

func (c *Channel) Update(ctx context.Context, r card.Ref, n card.Notice) error {
	x, err := refOf(r)
	if err != nil {
		return cardGone{err} // posted elsewhere: a new card
	}
	msg, key, file := c.messageOf(ctx, n)
	err = c.Client.update(ctx, message{Channel: x.Channel, TS: x.TS, Text: msg.Text, Blocks: msg.Blocks})
	if err != nil && file != "" && refusedImage(err) {
		c.forget(key)
		key = ""
		msg = card.SlackMessageOf(withoutImage(n, "Slack refused the image"), "")
		err = c.Client.update(ctx, message{Channel: x.Channel, TS: x.TS, Text: msg.Text, Blocks: msg.Blocks})
	}
	var ae *apiError
	if errors.As(err, &ae) {
		switch ae.code {
		case "message_not_found", "cant_update_message", "channel_not_found", "not_in_channel", "is_archived", "edit_window_closed":
			return cardGone{err}
		}
	}
	if err == nil {
		c.show(ctx, x.Channel+"\x00"+x.TS, key)
	}
	return explain(err)
}

func (c *Channel) Reply(ctx context.Context, r card.Ref, lines []card.ThreadLine, at time.Time) error {
	_, err := c.ReplyMentioning(ctx, r, lines, at, nil)
	return err
}

// ReplyMentioning posts the lines in the card's thread, mentioning the user groups (card.Mentioner).
func (c *Channel) ReplyMentioning(ctx context.Context, r card.Ref, lines []card.ThreadLine, at time.Time, notify []card.Tag) (string, error) {
	x, err := refOf(r)
	if err != nil {
		return "", err
	}
	msg := card.SlackThread(lines, at, notify)
	_, _, err = c.Client.post(ctx, message{Channel: x.Channel, ThreadTS: x.TS, Text: msg.Text, Blocks: msg.Blocks})
	return "", explain(err)
}

// Check is whether the channel would take a card (card.Checker): it exists and the bot is in it.
func (c *Channel) Check(ctx context.Context, target string) error {
	member, err := c.Client.channelInfo(ctx, target)
	if err == nil && !member {
		return explain(&apiError{method: "conversations.info", code: "not_in_channel"})
	}
	var ae *apiError
	if errors.As(err, &ae) && ae.code == "missing_scope" {
		return nil // the app can't look (channels:read, groups:read): a post tells
	}
	return explain(err)
}

// Groups are the workspace's user groups, as tags a team can mention (usergroups:read).
func (c *Channel) Groups(ctx context.Context) ([]card.Tag, error) {
	groups, err := c.Client.userGroups(ctx)
	if err != nil {
		return nil, explain(err)
	}
	tags := make([]card.Tag, 0, len(groups))
	for _, g := range groups {
		name := g.Name
		if g.Handle != "" {
			name = "@" + g.Handle
		}
		tags = append(tags, card.Tag{ID: g.ID, Name: strings.TrimSpace(name)})
	}
	return tags, nil
}

// SignIn is auth.test: the Configuration page's check that the bot token works.
func (c *Channel) SignIn(ctx context.Context) error {
	_, err := c.Client.authTest(ctx)
	return explain(err)
}

// cardGone is card.ErrCardGone with Slack's own message.
type cardGone struct{ err error }

func (e cardGone) Error() string        { return e.err.Error() }
func (e cardGone) Is(target error) bool { return target == card.ErrCardGone }
