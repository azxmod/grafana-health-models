package email

import (
	"context"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

type sent struct {
	to  []string
	raw []byte
}

// capture is a channel whose messages are kept, not sent.
func capture(s Settings) (*Channel, *[]sent) {
	var out []sent
	c := &Channel{Settings: s, Addresses: func(string) []string { return []string{"a@x.com"} },
		send: func(_ context.Context, to []string, raw []byte) error {
			out = append(out, sent{to, raw})
			return nil
		}}
	return c, &out
}

var settings = Settings{Host: "smtp.example.com", From: "health@example.com"}

func notice() card.Notice {
	a := card.Alert{Status: "firing", StartsAt: time.Date(2026, 10, 22, 9, 36, 0, 0, time.UTC), Labels: map[string]string{
		"alertname": "Health model alert", "model": "shop", "model_id": "custom/shop", "entity": "checkout",
		"commitment": "Checkout", "state": "Unhealthy", "severity": "Sev1", "fired": "2026-10-22T09:12:00Z"}}
	return card.Notice{Team: "7", Payload: card.Payload{Alerts: []card.Alert{a}, ExternalURL: "http://g:3000"},
		Image: card.GraphImage{PNG: "\x89PNG-bytes"}}
}

func parse(t *testing.T, raw []byte) (*mail.Message, map[string]string) {
	t.Helper()
	m, err := mail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatalf("not a message: %v", err)
	}
	parts := map[string]string{}
	var walk func(header textproto.MIMEHeader, body io.Reader)
	walk = func(header textproto.MIMEHeader, body io.Reader) {
		typ, params, err := mime.ParseMediaType(header.Get("Content-Type"))
		if err != nil {
			t.Fatalf("content type %q: %v", header.Get("Content-Type"), err)
		}
		if strings.HasPrefix(typ, "multipart/") {
			mr := multipart.NewReader(body, params["boundary"])
			for {
				p, err := mr.NextPart()
				if err != nil {
					return
				}
				walk(p.Header, p)
			}
		}
		if header.Get("Content-Transfer-Encoding") == "quoted-printable" {
			body = quotedprintable.NewReader(body)
		}
		b, _ := io.ReadAll(body)
		parts[typ] = string(b)
		if id := header.Get("Content-Id"); id != "" {
			parts["cid"] = id
		}
	}
	walk(textproto.MIMEHeader(m.Header), m.Body)
	return m, parts
}

func TestPostSendsTheCardWithItsImageInline(t *testing.T) {
	c, out := capture(settings)
	ref, err := c.Post(context.Background(), "a@x.com, b@x.com", notice())
	if err != nil || ref.Kind != card.KindEmail || len(*out) != 1 {
		t.Fatalf("post: %+v %v, %d sent", ref, err, len(*out))
	}
	got := (*out)[0]
	if strings.Join(got.to, "|") != "a@x.com|b@x.com" {
		t.Errorf("recipients %v", got.to)
	}
	m, parts := parse(t, got.raw)
	if from := m.Header.Get("From"); from != `"AzX Health Models" <health@example.com>` {
		t.Errorf("from %q", from)
	}
	if s, _ := (&mime.WordDecoder{}).DecodeHeader(m.Header.Get("Subject")); s != "[Unhealthy] Checkout · shop" {
		t.Errorf("subject %q", s)
	}
	if id := m.Header.Get("Message-Id"); !strings.HasPrefix(id, "<hm.") || !strings.HasSuffix(id, "@example.com>") || m.Header.Get("In-Reply-To") != "" {
		t.Errorf("message id %q, in-reply-to %q", id, m.Header.Get("In-Reply-To"))
	}
	if parts["cid"] != "<"+card.EmailImageCID+">" {
		t.Errorf("the image's content id %q", parts["cid"])
	}
	if !strings.Contains(parts["text/plain"], "State: Unhealthy") || !strings.Contains(parts["text/html"], "cid:"+card.EmailImageCID) {
		t.Errorf("the alternatives: %q", parts)
	}
}

func TestFirstEmailHasTheResolveLinkOfItsOwnReference(t *testing.T) {
	c, out := capture(settings)
	n := notice()
	var signed card.Ref
	n.SignResolve = func(r card.Ref) string { signed = r; return "TOKEN" }
	ref, err := c.Post(context.Background(), "a@x.com", n)
	if err != nil || !ref.Same(signed) {
		t.Fatalf("the link was signed for %+v, the card is %+v (%v)", signed, ref, err)
	}
	if _, parts := parse(t, (*out)[0].raw); !strings.Contains(parts["text/plain"], "resolve?c=TOKEN") {
		t.Errorf("no Resolve link in the first email: %s", parts["text/plain"])
	}
}

func TestStateChangeIsAReplyInTheThread(t *testing.T) {
	c, out := capture(settings)
	n := notice()
	ref, _ := c.Post(context.Background(), "a@x.com", n)
	first, _ := parse(t, (*out)[0].raw)

	// The notifier updates the card, then replies with the line of the change
	n.Payload.Alerts[0].Labels["state"] = "Degraded"
	if err := c.Update(context.Background(), ref, n); err != nil || len(*out) != 1 {
		t.Fatalf("update: %v, %d sent: an update sends nothing", err, len(*out))
	}
	if err := c.Reply(context.Background(), ref, []card.ThreadLine{{Text: "Checkout is degraded (was unhealthy)"}}, time.Now()); err != nil || len(*out) != 2 {
		t.Fatalf("reply: %v, %d sent", err, len(*out))
	}
	reply, parts := parse(t, (*out)[1].raw)
	if irt := reply.Header.Get("In-Reply-To"); irt != first.Header.Get("Message-Id") || reply.Header.Get("References") != irt {
		t.Errorf("in-reply-to %q, references %q, want %q", irt, reply.Header.Get("References"), first.Header.Get("Message-Id"))
	}
	if reply.Header.Get("Message-Id") == first.Header.Get("Message-Id") {
		t.Error("the reply has the thread's Message-ID")
	}
	if s, _ := (&mime.WordDecoder{}).DecodeHeader(reply.Header.Get("Subject")); s != "Re: [Unhealthy] Checkout · shop" {
		t.Errorf("subject %q", s)
	}
	if parts["cid"] == "" {
		t.Error("the reply after an update lacks the image")
	}
	if strings.Join((*out)[1].to, "|") != "a@x.com" {
		t.Errorf("recipients %v", (*out)[1].to)
	}

	// A reply the watcher sends (no update before it) has the line only
	if err := c.Reply(context.Background(), ref, []card.ThreadLine{{Text: "Storage account is healthy again"}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, parts := parse(t, (*out)[2].raw); parts["cid"] != "" {
		t.Error("a dependency line came with a stale image")
	}
}

func TestMessageIDIsStablePerCard(t *testing.T) {
	c, out := capture(settings)
	_, _ = c.Post(context.Background(), "a@x.com", notice())
	_, _ = c.Post(context.Background(), "a@x.com", notice())
	a, _ := parse(t, (*out)[0].raw)
	b, _ := parse(t, (*out)[1].raw)
	if a.Header.Get("Message-Id") != b.Header.Get("Message-Id") {
		t.Error("the same card has two Message-IDs")
	}
}

func TestPostNeedsAddressesAndSettings(t *testing.T) {
	c, out := capture(settings)
	if _, err := c.Post(context.Background(), " ,", notice()); err == nil || card.Explain(err) != "the team has no email address" {
		t.Errorf("no addresses: %v", err)
	}
	c, _ = capture(Settings{})
	if _, err := c.Post(context.Background(), "a@x.com", notice()); err == nil || card.NextStep(err) == "" {
		t.Errorf("no settings: %v", err)
	}
	if len(*out) != 0 {
		t.Error("something was sent")
	}
}

func TestFailedSendSaysWhy(t *testing.T) {
	c := &Channel{Settings: settings, send: func(context.Context, []string, []byte) error { return errors.New("550 no such user") }}
	_, err := c.Post(context.Background(), "a@x.com", notice())
	if err == nil || !strings.Contains(card.Explain(err), "550 no such user") || card.NextStep(err) == "" {
		t.Errorf("%v / %q", err, card.NextStep(err))
	}
}

func TestUpdateOfAnotherChannelsCardIsGone(t *testing.T) {
	c, _ := capture(settings)
	if err := c.Update(context.Background(), card.Ref{Kind: card.KindTeams}, notice()); !errors.Is(err, card.ErrCardGone) {
		t.Errorf("%v", err)
	}
}
