package email

import (
	"context"
	"fmt"
	"mime"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// A reply goes to the team's addresses as they are when it is sent: an address that was removed gets no more of the
// thread, and the card's reference, which is also in the Resolve link, has no address.
func TestReplyGoesToTheTeamsAddressesNow(t *testing.T) {
	c, out := capture(settings)
	addrs := []string{"a@x.com", "b@x.com"}
	c.Addresses = func(team string) []string {
		if team != "7" {
			t.Errorf("addresses asked for team %q", team)
		}
		return addrs
	}
	n := notice()
	var signed card.Ref
	n.SignResolve = func(r card.Ref) string { signed = r; return "T" }
	ref, err := c.Post(context.Background(), "a@x.com, b@x.com", n)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(ref.ID), "@x.com") || strings.Contains(string(signed.ID), "@x.com") {
		t.Errorf("the reference has an address: %s", ref.ID)
	}
	addrs = []string{"a@x.com"}
	if err := c.Reply(context.Background(), ref, []card.ThreadLine{{Text: "Checkout is degraded"}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	m, _ := parse(t, (*out)[1].raw)
	if strings.Join((*out)[1].to, "|") != "a@x.com" || strings.Contains(m.Header.Get("To"), "b@x.com") {
		t.Errorf("the reply went to %v, To %q", (*out)[1].to, m.Header.Get("To"))
	}
	// No address left: nothing is sent, and it is no failure
	addrs = nil
	if err := c.Reply(context.Background(), ref, []card.ThreadLine{{Text: "Checkout recovered"}}, time.Now()); err != nil || len(*out) != 2 {
		t.Errorf("a team without addresses: %v, %d sent", err, len(*out))
	}
}

// The notice Update keeps is for the reply that follows at once: it is used once, and not after it is old.
func TestPendingNoticeIsUsedOnceAndExpires(t *testing.T) {
	c, out := capture(settings)
	clock := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return clock }
	ref, _ := c.Post(context.Background(), "a@x.com", notice())
	line := []card.ThreadLine{{Text: "Checkout is degraded"}}
	hasImage := func(i int) bool { _, parts := parse(t, (*out)[i].raw); return parts["cid"] != "" }

	_ = c.Update(context.Background(), ref, notice())
	_ = c.Reply(context.Background(), ref, line, clock)
	_ = c.Reply(context.Background(), ref, line, clock) // a reply with no update before it
	if !hasImage(1) || hasImage(2) {
		t.Errorf("the image of an update goes to the reply after it only: %v, %v", hasImage(1), hasImage(2))
	}

	// An update no reply followed (the state didn't change) can't give its image to a later, unrelated reply
	_ = c.Update(context.Background(), ref, notice())
	clock = clock.Add(pendingTTL + time.Second)
	_ = c.Reply(context.Background(), ref, line, clock)
	if hasImage(3) {
		t.Error("a stale image was attached to a later reply")
	}
	if len(c.pending) != 0 {
		t.Errorf("%d notices kept", len(c.pending))
	}

	// What waits is bounded
	for i := 0; i < 3*maxPending; i++ {
		r := card.Ref{Kind: card.KindEmail, ID: []byte(fmt.Sprintf(`{"mid":"<%d@x>"}`, i))}
		_ = c.Update(context.Background(), r, notice())
	}
	if len(c.pending) > maxPending {
		t.Errorf("%d notices kept, at most %d", len(c.pending), maxPending)
	}
}

// Long headers are folded: twenty addresses and a long subject don't make lines past what RFC 5322 asks for.
func TestToHeaderAndSubjectAreFolded(t *testing.T) {
	c, out := capture(settings)
	var to []string
	for i := 0; i < 20; i++ {
		to = append(to, fmt.Sprintf("a-rather-long-mailbox-name-%02d@a-long-domain-name.example.com", i))
	}
	n := notice()
	n.Payload.Alerts[0].Labels["commitment"] = strings.Repeat("Checkout and its dependencies ", 20)
	if _, err := c.Post(context.Background(), strings.Join(to, ","), n); err != nil {
		t.Fatal(err)
	}
	raw := string((*out)[0].raw)
	head, _, _ := strings.Cut(raw, "\r\n\r\n")
	for _, l := range strings.Split(head, "\r\n") {
		if len(l) > 998 {
			t.Errorf("a line of %d characters", len(l))
		}
		if !strings.HasPrefix(l, "Content-Type:") && len(l) > 90 {
			t.Errorf("a header line of %d characters: %q", len(l), l)
		}
	}
	m, _ := parse(t, (*out)[0].raw)
	if got := strings.Count(m.Header.Get("To"), "@"); got != 20 {
		t.Errorf("%d addresses in To", got)
	}
	if s, _ := (&mime.WordDecoder{}).DecodeHeader(m.Header.Get("Subject")); len([]rune(s)) > 150 || !strings.HasPrefix(s, "[Unhealthy] Checkout and its") {
		t.Errorf("subject %q", s)
	}
}
