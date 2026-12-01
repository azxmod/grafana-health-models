package email

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// Channel sends the cards as email through the app's own SMTP settings (docs/contributing/design/chat-platforms.md). A target is a
// team's addresses (card.EmailAddresses). Email can't change a message, so a card is a thread: the first notice is a
// new message with a Message-ID of its own, and every later change (a state change, a thread line) is a reply to it
// (In-Reply-To and References), short: the new line, and the image when it was drawn again.
type Channel struct {
	Settings Settings
	// Addresses are a team's addresses now (the team's settings): a reply goes to them, so an address that was removed
	// gets no more of the thread. The card's reference names the team, never an address. nil: no replies.
	Addresses func(team string) []string
	// Members are the addresses of the team's members now, when the team emails them (nil: no members); read at each
	// send, so a member added today gets the next email. A team's mail goes to its Addresses and its Members, each
	// address once and only a valid one.
	Members func(ctx context.Context, team string) ([]string, error)
	// LinkedImages says the emails link the image (the app's Email images setting) instead of attaching it
	LinkedImages bool
	// send delivers a raw message; nil: over SMTP (the tests replace it)
	send func(ctx context.Context, to []string, raw []byte) error
	// now is the clock (the tests set it)
	now func() time.Time

	mu sync.Mutex
	// pending are the notices Update saw, by thread, for the Reply that follows at once when the state changed (it
	// says the state and shows the image). Only for pendingTTL: a notice that no reply followed is dropped, so it
	// can't attach an old image to a later reply.
	pending map[string]pendingNotice
}

// pendingTTL is how long Update's notice waits for its Reply: the notifier replies right after updating.
const pendingTTL = 30 * time.Second

// maxPending bounds the notices waiting for a reply.
const maxPending = 16

type pendingNotice struct {
	n  card.Notice
	at time.Time
}

var _ card.Updater = (*Channel)(nil)

// Name names the channel for the Configuration page.
func (*Channel) Name() string { return "Email" }

func (c *Channel) clock() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

// ref is what a card keeps of its first message: its Message-ID, the subject, and the team whose addresses a reply
// goes to. No address: the reference is also in the Resolve link, which shows in URLs and logs.
type ref struct {
	MessageID string `json:"mid"`
	Subject   string `json:"subject"`
	Team      string `json:"team,omitempty"`
}

func refOf(r card.Ref) (ref, error) {
	var x ref
	if err := json.Unmarshal(r.ID, &x); err != nil || r.Kind != card.KindEmail || x.MessageID == "" {
		return x, fmt.Errorf("not an email thread: %s %s", r.Kind, r.ID)
	}
	return x, nil
}

func (c *Channel) deliver(ctx context.Context, to []string, raw []byte) error {
	var err error
	if c.send != nil {
		err = c.send(ctx, to, raw)
	} else {
		err = c.Settings.send(ctx, to, raw)
	}
	if err != nil {
		return &card.Failure{
			Reason: "the email wasn't sent: " + err.Error(),
			Short:  "the email wasn't sent",
			Next:   "Check the addresses and the SMTP settings on the plugin's Configuration page.",
			Err:    err,
		}
	}
	return nil
}

func (c *Channel) from() mail.Address {
	name := c.Settings.FromName
	if name == "" {
		name = "AzX Health Models"
	}
	return mail.Address{Name: name, Address: c.Settings.From}
}

// maxRecipients is how many recipients one message has: a relay often refuses more (about 100) for everyone.
const maxRecipients = 50

// recipients are who a message goes to: the listed addresses (To, which the readers see) and the team's members'
// (Bcc, which nobody sees). Each address once (the case doesn't count), invalid ones left out.
type recipients struct{ to, bcc []string }

func (r recipients) empty() bool { return len(r.to)+len(r.bcc) == 0 }

// recipientsOf are the listed addresses and the team's members' (when it emails them). err is the members' read
// error; the listed addresses are there whatever it says.
func (c *Channel) recipientsOf(ctx context.Context, team string, listed []string) (recipients, error) {
	var members []string
	var err error
	if c.Members != nil {
		members, err = c.Members(ctx, team)
	}
	var r recipients
	seen := map[string]bool{}
	add := func(list []string, into *[]string) {
		for _, a := range list {
			a = strings.TrimSpace(a)
			if _, perr := mail.ParseAddress(a); perr != nil || seen[strings.ToLower(a)] {
				continue
			}
			seen[strings.ToLower(a)] = true
			*into = append(*into, a)
		}
	}
	add(listed, &r.to)
	add(members, &r.bcc)
	return r, err
}

// batch is one message's addresses: the To header's and every recipient (Bcc ones included).
type batch struct{ header, rcpt []string }

// batches split the recipients into messages of at most maxRecipients. The first has the listed addresses in To; a
// message of members only has the sender in To. Every message is one copy of the same email.
func (r recipients) batches(sender string) []batch {
	var out []batch
	bcc := r.bcc
	first := batch{header: r.to, rcpt: slices.Clone(r.to)}
	take := min(max(maxRecipients-len(r.to), 0), len(bcc))
	first.rcpt, bcc = append(first.rcpt, bcc[:take]...), bcc[take:]
	if len(first.header) == 0 {
		first.header = []string{sender}
	}
	out = append(out, first)
	for len(bcc) > 0 {
		n := min(maxRecipients, len(bcc))
		out = append(out, batch{header: []string{sender}, rcpt: bcc[:n]})
		bcc = bcc[n:]
	}
	return out
}

// sendTo sends the email to the recipients, one message per batch with the same subject and thread headers, so every
// recipient's replies and updates thread. A failed batch is logged and doesn't stop the others; the error is returned
// when no batch was sent.
func (c *Channel) sendTo(ctx context.Context, r recipients, mid, inReplyTo, subject string, e card.Email) error {
	batches := r.batches(c.Settings.From)
	var errs []error
	for _, b := range batches {
		raw, err := build(envelope{from: c.from(), to: b.header, messageID: mid, inReplyTo: inReplyTo, at: c.clock()}, subject, e)
		if err != nil {
			return err
		}
		if err := c.deliver(ctx, b.rcpt, raw); err != nil {
			slog.Warn("An email to part of the team wasn't sent", "recipients", len(b.rcpt), "error", err)
			errs = append(errs, err)
		}
	}
	if len(errs) == len(batches) {
		return errs[0]
	}
	return nil
}

// Post sends the card's first message to the addresses of target and the team's members. A team that only emails
// its members, none of whom has an address, has nobody to email: card.ErrNothingToSend, no card.
func (c *Channel) Post(ctx context.Context, target string, n card.Notice) (card.Ref, error) {
	to, err := c.recipientsOf(ctx, n.Team, card.EmailAddresses(target))
	switch {
	case to.empty() && err != nil:
		return card.Ref{}, &card.Failure{Reason: "the team has no email address, and its members can't be read: " + err.Error(), Err: err}
	case to.empty() && card.OnlyMembers(target):
		slog.Debug("The team emails its members and none has an email address: nothing sent", "team", n.Team)
		return card.Ref{}, card.ErrNothingToSend
	case to.empty():
		return card.Ref{}, &card.Failure{Reason: "the team has no email address", Err: errors.New("no recipients")}
	}
	if !c.Settings.Configured() {
		return card.Ref{}, &card.Failure{Reason: "the plugin has no SMTP settings", Next: "Ask your Grafana admin to set them on the plugin's Configuration page.", Err: errors.New("no SMTP settings")}
	}
	n.LinkedImages = c.LinkedImages
	mid := "<hm." + card.EmailThreadID(n) + "@" + c.Settings.domain() + ">"
	subject := card.EmailMessage(n).Subject
	id, _ := json.Marshal(ref{MessageID: mid, Subject: subject, Team: n.Team})
	out := card.Ref{Kind: card.KindEmail, ID: id}
	// The reference is known before the post, so the first message has its Resolve link
	if n.Resolve == "" && n.SignResolve != nil {
		n.Resolve = n.SignResolve(out)
	}
	e := card.EmailMessage(n)
	if err := c.sendTo(ctx, to, mid, "", e.Subject, e); err != nil {
		return card.Ref{}, err
	}
	return out, nil
}

// Update sends nothing: a changed message can't replace the one in the inbox. It keeps the notice for the Reply that
// follows when the state changed.
func (c *Channel) Update(_ context.Context, r card.Ref, n card.Notice) error {
	if _, err := refOf(r); err != nil {
		return card.ErrCardGone
	}
	n.LinkedImages = c.LinkedImages
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dropStale()
	if len(c.pending) >= maxPending {
		c.pending = nil
	}
	if c.pending == nil {
		c.pending = map[string]pendingNotice{}
	}
	c.pending[string(r.ID)] = pendingNotice{n, c.clock()}
	return nil
}

// dropStale forgets the notices no reply came for. mu held.
func (c *Channel) dropStale() {
	for k, p := range c.pending {
		if c.clock().Sub(p.at) > pendingTTL {
			delete(c.pending, k)
		}
	}
}

// Reply sends the lines as a reply in the card's thread, to the team's addresses now: with the image and the model's
// link when Update just saw the card's notice. A team without addresses any more gets nothing.
func (c *Channel) Reply(ctx context.Context, r card.Ref, lines []card.ThreadLine, at time.Time) error {
	x, err := refOf(r)
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.dropStale()
	p, ok := c.pending[string(r.ID)]
	delete(c.pending, string(r.ID))
	c.mu.Unlock()
	var listed []string
	if c.Addresses != nil {
		listed = c.Addresses(x.Team)
	}
	to, _ := c.recipientsOf(ctx, x.Team, listed)
	if to.empty() {
		return nil
	}
	var np *card.Notice
	if ok {
		np = &p.n
	}
	e := card.EmailReply(lines, np)
	mid := fmt.Sprintf("<hm.%d@%s>", c.clock().UnixNano(), c.Settings.domain())
	return c.sendTo(ctx, to, mid, x.MessageID, "Re: "+x.Subject, e)
}
