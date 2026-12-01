package teams

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// BotChannel posts, updates and replies through the Teams bot.
type BotChannel struct{ Bot *Bot }

var _ card.Updater = BotChannel{}

func (BotChannel) Name() string { return "Teams bot" }

// InTarget is whether the message is in the channel (card.Locator): its conversation is the channel's ID and the thread.
func (BotChannel) InTarget(ref card.Ref, target string) bool {
	r, err := teamsRefOf(ref)
	return err == nil && strings.HasPrefix(r.ConversationID, target+";")
}

func (c BotChannel) Post(ctx context.Context, target string, n card.Notice) (card.Ref, error) {
	dropped := ""
	ref, err := c.Bot.post(ctx, target, card.AdaptiveMessage(n))
	if err != nil && len(n.Notify) > 0 && tagRefused(err) {
		// A deleted tag, or a channel that takes none: the card goes without its mentions
		n.Notify, dropped = nil, droppedReason
		ref, err = c.Bot.post(ctx, target, card.AdaptiveMessage(n))
	}
	if err != nil {
		return card.Ref{}, explain(err)
	}
	id, err := json.Marshal(ref)
	return card.Ref{Kind: card.KindTeams, ID: id, Link: c.Bot.messageLink(target, ref, n.Space), Dropped: dropped}, err
}

var _ card.Checker = BotChannel{}

// Check is whether the channel would take a card (card.Checker), asked without posting.
func (c BotChannel) Check(ctx context.Context, target string) error {
	return explain(c.Bot.check(ctx, target))
}

// teamsRefOf reads the bot's reference out of a card.Ref.
func teamsRefOf(ref card.Ref) (teamsRef, error) {
	var r teamsRef
	if err := json.Unmarshal(ref.ID, &r); err != nil || ref.Kind != card.KindTeams || r.ConversationID == "" || r.ActivityID == "" {
		return teamsRef{}, fmt.Errorf("not a Teams bot message: %s %s", ref.Kind, ref.ID)
	}
	return r, nil
}

func (c BotChannel) Update(ctx context.Context, ref card.Ref, n card.Notice) error {
	r, err := teamsRefOf(ref)
	if err != nil {
		return cardGone{err} // posted elsewhere: a new card
	}
	err = c.Bot.update(ctx, r, card.AdaptiveMessage(n))
	dropped := false
	if err != nil && len(n.Notify) > 0 && tagRefused(err) {
		n.Notify, dropped = nil, true // a tag deleted since the post: the card is drawn without its mentions
		err = c.Bot.update(ctx, r, card.AdaptiveMessage(n))
	}
	var be *botError
	if errors.As(err, &be) && (be.status == http.StatusNotFound || be.status == http.StatusBadRequest || be.status == http.StatusForbidden) {
		return cardGone{err}
	}
	if err == nil && dropped {
		return card.ErrTagsDropped
	}
	return explain(err)
}

func (c BotChannel) Reply(ctx context.Context, ref card.Ref, lines []card.ThreadLine, at time.Time) error {
	r, err := teamsRefOf(ref)
	if err != nil {
		return err
	}
	err = c.Bot.reply(ctx, r, card.AdaptiveThread(lines, at, nil))
	return err
}

var _ card.Mentioner = BotChannel{}

// ReplyMentioning is Reply with the tags mentioned (card.Mentioner); a tag Teams refuses leaves the reply to go
// without them, and dropped says so.
func (c BotChannel) ReplyMentioning(ctx context.Context, ref card.Ref, lines []card.ThreadLine, at time.Time, notify []card.Tag) (dropped string, err error) {
	r, err := teamsRefOf(ref)
	if err != nil {
		return "", err
	}
	err = c.Bot.reply(ctx, r, card.AdaptiveThread(lines, at, notify))
	if err != nil && len(notify) > 0 && tagRefused(err) {
		err = c.Bot.reply(ctx, r, card.AdaptiveThread(lines, at, nil))
		return droppedReason, err
	}
	return "", err
}

// cardGone is card.ErrCardGone with the bot's own message.
type cardGone struct{ err error }

func (e cardGone) Error() string        { return e.err.Error() }
func (e cardGone) Is(target error) bool { return target == card.ErrCardGone }

// Workflow posts through a Teams Workflow link ("Send webhook alerts to a channel"), a team's own (the target), to its one channel, without
// a reference to update.
type Workflow struct {
	URL  string
	HTTP *http.Client
	// AnyHost skips CheckWorkflowURL: the fake chat channel, which never connects to the link
	AnyHost bool
}

var _ card.Poster = Workflow{}

func (Workflow) Name() string { return "Teams Workflow link" }

func (w Workflow) Post(ctx context.Context, target string, n card.Notice) (card.Ref, error) {
	link := target
	if link == "" {
		link = w.URL
	}
	if !w.AnyHost {
		if err := CheckWorkflowURL(link); err != nil {
			return card.Ref{}, &card.Failure{Reason: "The Workflow link is refused: " + err.Error(),
				Next: "Make a new Workflow in the channel and paste its link in your team settings.", Err: errors.New("workflow link refused")}
		}
	}
	b, err := json.Marshal(card.AdaptiveMessage(n))
	if err != nil {
		return card.Ref{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, link, bytes.NewReader(b))
	if err != nil {
		return card.Ref{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := w.HTTP.Do(req)
	if err != nil {
		// The URL holds the Workflow's signature: don't log or return it
		return card.Ref{}, fmt.Errorf("posting to Teams failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
		return card.Ref{}, &card.Failure{Reason: "The Workflow link didn't accept the card (" + resp.Status + "): check the link, or make a new one in Teams",
			Next: "Make a new Workflow in the channel and paste its link in your team settings.",
			Err:  fmt.Errorf("teams answered %s: %s", resp.Status, body)}
	}
	return card.Ref{Kind: card.KindWorkflow}, nil
}
