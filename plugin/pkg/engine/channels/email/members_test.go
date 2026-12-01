package email

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

func members(emails ...string) func(context.Context, string) ([]string, error) {
	return func(context.Context, string) ([]string, error) { return emails, nil }
}

// header is a message's To header.
func header(t *testing.T, raw []byte) string {
	t.Helper()
	m, _ := parse(t, raw)
	return m.Header.Get("To")
}

func TestListedAddressesAreToAndMembersBccEachOnce(t *testing.T) {
	c, out := capture(settings)
	c.Members = func(_ context.Context, team string) ([]string, error) {
		if team != "7" {
			t.Errorf("members of team %q", team)
		}
		return []string{"A@X.com", "ana@x.com", "", "not an address", "bob@x.com"}, nil
	}
	// The members target is no address, dropped
	if _, err := c.Post(context.Background(), "a@x.com, "+card.EmailMembersTarget("7"), notice()); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join((*out)[0].to, "|"); got != "a@x.com|ana@x.com|bob@x.com" {
		t.Errorf("recipients %s", got)
	}
	// The readers see the listed address only
	if h := header(t, (*out)[0].raw); h != "a@x.com" || strings.Contains(string((*out)[0].raw), "bob@x.com") {
		t.Errorf("To %q, and the members show in the message:\n%s", h, (*out)[0].raw)
	}
}

func TestMembersAloneAreEnough(t *testing.T) {
	c, out := capture(settings)
	c.Members = members("ana@x.com")
	if _, err := c.Post(context.Background(), card.EmailMembersTarget("7"), notice()); err != nil || len(*out) != 1 {
		t.Fatalf("post: %v, %d sent", err, len(*out))
	}
	if h := header(t, (*out)[0].raw); !strings.Contains(h, "health@example.com") || strings.Contains(h, "ana@x.com") {
		t.Errorf("To %q: the sender, not the member", h)
	}
}

// Nobody to email is no card: the notifier keeps no record of it.
func TestMembersWithoutAddressesAreNothingToSend(t *testing.T) {
	c, out := capture(settings)
	c.Members = members("no email", "")
	if _, err := c.Post(context.Background(), card.EmailMembersTarget("7"), notice()); !errors.Is(err, card.ErrNothingToSend) || len(*out) != 0 {
		t.Fatalf("post: %v, %d sent", err, len(*out))
	}
}

func TestUnreadableMembersAreAFailureOnlyWithoutListedAddresses(t *testing.T) {
	c, out := capture(settings)
	c.Members = func(context.Context, string) ([]string, error) { return nil, errors.New("grafana down") }
	if _, err := c.Post(context.Background(), card.EmailMembersTarget("7"), notice()); err == nil || errors.Is(err, card.ErrNothingToSend) || len(*out) != 0 {
		t.Fatalf("no listed address: %v, %d sent", err, len(*out))
	}
	if _, err := c.Post(context.Background(), "a@x.com, "+card.EmailMembersTarget("7"), notice()); err != nil || len(*out) != 1 {
		t.Fatalf("with a listed address: %v, %d sent", err, len(*out))
	}
}

// A big team is several messages, each with at most 50 recipients and the same thread headers.
func TestBigTeamsAreSentInBatches(t *testing.T) {
	var many []string
	for i := range 120 {
		many = append(many, fmt.Sprintf("m%d@x.com", i))
	}
	c, out := capture(settings)
	c.Members = members(many...)
	if _, err := c.Post(context.Background(), "a@x.com, b@x.com, "+card.EmailMembersTarget("7"), notice()); err != nil {
		t.Fatal(err)
	}
	total, ids := 0, map[string]bool{}
	for i, s := range *out {
		if len(s.to) > 50 {
			t.Errorf("message %d has %d recipients", i, len(s.to))
		}
		total += len(s.to)
		m, _ := parse(t, s.raw)
		ids[m.Header.Get("Message-Id")+"|"+m.Header.Get("Subject")] = true
	}
	if len(*out) != 3 || total != 122 || len(ids) != 1 {
		t.Errorf("%d messages, %d recipients, %d distinct Message-ID and subject", len(*out), total, len(ids))
	}
	if h := header(t, (*out)[0].raw); h != "a@x.com, b@x.com" {
		t.Errorf("the first message's To is %q", h)
	}
}

// A batch that fails doesn't stop the others; the email is sent when any batch was.
func TestAFailedBatchDoesNotStopTheOthers(t *testing.T) {
	var many []string
	for i := range 80 {
		many = append(many, fmt.Sprintf("m%d@x.com", i))
	}
	c, _ := capture(settings)
	c.Members = members(many...)
	calls := 0
	c.send = func(context.Context, []string, []byte) error {
		calls++
		if calls == 1 {
			return errors.New("relay refused")
		}
		return nil
	}
	if _, err := c.Post(context.Background(), card.EmailMembersTarget("7"), notice()); err != nil || calls != 2 {
		t.Fatalf("post: %v after %d sends", err, calls)
	}
	calls = 0
	c.send = func(context.Context, []string, []byte) error { calls++; return errors.New("relay refused") }
	if _, err := c.Post(context.Background(), card.EmailMembersTarget("7"), notice()); err == nil || calls != 2 {
		t.Fatalf("every batch failed: %v after %d sends", err, calls)
	}
}
