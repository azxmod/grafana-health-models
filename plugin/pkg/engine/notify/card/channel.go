package card

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// ErrNothingToSend is what a channel's Post answers when the target has nobody to send to (a team that only emails
// its members, none of whom has an address): no card, no delivery result, no event.
var ErrNothingToSend = errors.New("nothing to send: nobody to send to")

// Poster is where the alert cards go (docs/contributing/design/chat-platforms.md), one per kind: Teams today, through the bot or the
// Workflow link. The notifier hands it the content; the Poster renders it in its own format.
type Poster interface {
	// Post sends a new card to target (the team's target for this kind), returning
	// its reference.
	Post(ctx context.Context, target string, n Notice) (Ref, error)
	// Name names the channel for the Configuration page ("Teams bot").
	Name() string
}

// The channel kinds: the keys of the notifier's channels, of a team's targets (pkg/engine/notify) and a Ref's
// Kind. Teams is the Teams bot (a target is a channel ID); Workflow a team's own Teams Workflow link (the target is
// the link), which only posts.
const (
	KindTeams    = "teams"
	KindWorkflow = "workflow"
	// KindEmail is a team's email addresses (a target is the addresses, comma separated), sent by the app's own SMTP
	// settings
	KindEmail = "email"
	// KindSlack is a Slack app's bot posting to a team's Slack channel (a target is the channel ID)
	KindSlack = "slack"
)

// KindEnriched is the channel that keeps no chat message: its "card" is the open alert the datasource's openCards
// query hands to the enriched alert rule (pkg/engine/notify, enriched.go).
const KindEnriched = "enriched"

// Ref identifies a posted card: the kind of channel that posted it, so updates, replies and the watcher go
// back to that channel, and the channel's own reference, which only that channel reads.
type Ref struct {
	Kind string          `json:"kind"`
	ID   json.RawMessage `json:"ref,omitempty"`
	// Link is the address of the posted message in the chat, an opaque URL the notifier puts on the posted event and
	// the timeline links; empty when the channel can't tell (a Workflow link, email). Never stored with the reference
	// (which rides in the Resolve tokens): the event keeps it.
	Link string `json:"-"`
	// Dropped is set by a Post that left the card's mentions out because the chat refused them: why, in words (never kept)
	Dropped string `json:"-"`
}

// Same is whether two references are the same card.
func (r Ref) Same(o Ref) bool { return r.Kind == o.Kind && bytes.Equal(r.ID, o.ID) }

// Updater is a channel that updates a posted card in place and replies in its thread (the Teams bot; the
// Workflow link can only post).
type Updater interface {
	Poster
	// Update redraws the card; ErrCardGone when it can't be updated any more (deleted, the bot removed),
	// ErrTagsDropped when it was redrawn without the tags the chat refused.
	Update(ctx context.Context, ref Ref, n Notice) error
	// Reply posts the changes in the card's thread.
	Reply(ctx context.Context, ref Ref, lines []ThreadLine, at time.Time) error
}

// Notice is what a card shows: the alerts, the graph images, and the commitment's mute (nil: not muted). Team is
// the Grafana team the card is for ("": none), whose group its Mute link names.
type Notice struct {
	Payload Payload
	Team    string
	Image   GraphImage
	// Cause is the text the card had while it fired (CauseOf, kept in Timeline.Cause): a resolved card's details
	// show it again, since the image of a healthy graph has no cause
	Cause string
	Mute  *Muted
	// Resolve is the card's signed Resolve link token (Signer.Sign); "" without one (no bot secret to sign with)
	Resolve string
	// Closed is set when someone closed the card with Resolve: it is drawn as closed
	Closed *Closed
	// Follow is set for a Following copy (docs/contributing/design/model-ownership.md): the same content as the card, without its
	// Acknowledge, Mute and Resolve
	Follow *Following
	// Incident is when the alert's incident opened (the card's Timeline.Since): the Timeline button names it, so an old card
	// opens the timeline of its own incident, not the newest one of the group; zero: not known
	Incident time.Time `json:"-"`
	// IncidentNumber is the incident's running number (Timeline.Number): the card, the thread and the email say it; 0: none
	IncidentNumber int64 `json:"-"`
	// Flapped is how many times the alert fired again soon after recovering (Timeline.Flapped): the card's badge; 0: none
	Flapped int `json:"-"`
	// Mode is what the team does with the card, as the header says: ModeOwner (the model's owner gets it and doesn't act
	// on the entity) or ModeAssigned; "" is Assigned. A Following copy is ModeFollowing whatever Mode says.
	Mode string
	// LinkedImages: the team's emails show the graph image as the storage link (Image.Light, else Dark) instead of
	// attaching it; an email without the link still attaches the PNG. Set by the email channel from the Email images setting
	LinkedImages bool `json:"-"`
	// EmbedImages: a Teams card carries the image as a data URI (GraphImage.DarkPNG, LightPNG) instead of the storage link, when it has those; the Teams images setting is not Linked
	EmbedImages bool `json:"-"`
	// LinkOnlyImages: the channel can't carry the image (a Workflow link: Teams Workflows take messages of 28 KB at most),
	// so the card shows the storage link or says why it has none
	LinkOnlyImages bool `json:"-"`
	// Space is where the destination's target sits in the chat, for the channel to build the message's link (Teams: the
	// Microsoft 365 group's ID of the channel's team, the groupId of its link); "" when not known
	Space string `json:"-"`
	// Notify are the tags the card mentions (who to notify: set only for a channel that can mention, on a first post;
	// Teams: mention entities), none on an update
	Notify []Tag `json:"-"`
	// SignResolve signs a Resolve link for the card at ref, for a channel that knows its reference before it posts
	// (email: the Message-ID); nil without one. Other channels get their Resolve link in the update after the post
	SignResolve func(Ref) string `json:"-"`
}

// Following marks a Following copy (Notice.Follow). It says nothing more: who gets the card is configured, so the copy does
// not repeat it.
type Following struct{}

// Linker is an optional feature of a channel: the reference of the card a message link of the chat points at (what its
// "Copy link" gives), parsed strictly; an error says why the link is not one.
type Linker interface {
	ParseLink(link string) (Ref, error)
}

// Locator is an optional feature of a channel: whether a card's reference points into a team's target (the Resolve
// page checks that the card is in a channel the team owns).
type Locator interface {
	InTarget(ref Ref, target string) bool
}

// Failure is a channel's error with the reason in plain words for the people who set the channel up (shown on the
// team settings); Next is what the team does about it, or whom it asks (the team's email when its cards don't reach
// Teams); Err is the technical error, for the log.
type Failure struct {
	Reason string
	// Short is the reason for the alert's timeline, where the technical detail of Reason (an SMTP answer, an address)
	// doesn't belong; "": Reason
	Short string
	Next  string
	// Checkable: the channel's check sees this failure too (Checker), so a check that passes ends it
	Checkable bool
	Err       error
}

func (f *Failure) Error() string { return f.Err.Error() }
func (f *Failure) Unwrap() error { return f.Err }

// Explain is the reason in plain words of a failed post or update, for the team's settings and the alert's timeline: the
// channel's own (Failure), else a short sentence. The raw error (an address with conversation IDs, a dial error) is for
// the log only: a reason that carries an address is cut before it.
func Explain(err error) string {
	var f *Failure
	if errors.As(err, &f) && f.Reason != "" {
		reason := f.Reason
		if strings.Contains(reason, "://") {
			reason, _, _ = strings.Cut(reason, ": ")
		}
		return reason
	}
	return "The chat couldn't be reached"
}

// Brief is Explain for the alert's timeline: the channel's short reason when it has one, else Explain's.
func Brief(err error) string {
	var f *Failure
	if errors.As(err, &f) && f.Short != "" {
		return f.Short
	}
	return Explain(err)
}

// NextStep is the channel's next step for a failed post or update (Failure.Next); "" when the channel has none.
func NextStep(err error) string {
	var f *Failure
	if errors.As(err, &f) {
		return f.Next
	}
	return ""
}

// Checkable is whether the channel's check sees the failure too (Failure.Checkable).
func Checkable(err error) bool {
	var f *Failure
	return errors.As(err, &f) && f.Checkable
}

// Checker is an optional feature of a channel: asking whether a target would take a card, without posting. The
// error is a Failure with Checkable set when the check knows the target takes none; any other error says nothing
// about the target (the check itself failed).
type Checker interface {
	Check(ctx context.Context, target string) error
}

// ErrTagsDropped is what Update answers when the chat refused the card's mention tags (one was deleted) and the card was
// redrawn without them: the update worked, and the notifier forgets the tags (Timeline.Notified).
var ErrTagsDropped = errors.New("the card was drawn without its mentions")

// ErrCardGone is an update of a card that's no longer there: the notifier posts a new one.
var ErrCardGone = errors.New("the card can't be updated any more")
