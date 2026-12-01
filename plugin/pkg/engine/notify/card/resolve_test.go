package card

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

var testClaims = Claims{Key: "teams|team:7|/m/shop|checkout", Ref: Ref{Kind: KindTeams, ID: json.RawMessage(`{"conversationId":"19:c@thread.tacv2;messageid=5","activityId":"5"}`)}}

func TestResolveTokenRoundTripsAndRefusesTampering(t *testing.T) {
	s := NewSigner("secret")
	token := s.Sign(testClaims, time.Now())
	if strings.ContainsAny(token, "/&%+=") {
		t.Errorf("token %q: want one base64url parameter, no slashes or &", token)
	}
	got, err := s.Verify(token)
	if err != nil || got.Key != testClaims.Key || !got.Ref.Same(testClaims.Ref) {
		t.Fatalf("Verify = %+v, %v; want the claims back", got, err)
	}

	body, sig, _ := strings.Cut(token, ".")
	other := NewSigner("secret").Sign(Claims{Key: "teams|team:8|x", Ref: testClaims.Ref}, time.Now())
	otherBody, _, _ := strings.Cut(other, ".")
	for name, tc := range map[string]struct {
		signer *Signer
		token  string
		want   error
	}{
		"another secret":  {NewSigner("other"), token, ErrSignature},
		"altered claims":  {s, otherBody + "." + sig, ErrSignature},
		"altered mac":     {s, body + "." + sig[:len(sig)-2] + "AA", ErrSignature},
		"no signer":       {nil, token, ErrSignature},
		"no dot":          {s, body, ErrToken},
		"not base64":      {s, "%%%.%%%", ErrToken},
		"empty":           {s, "", ErrToken},
		"signed non-JSON": {s, "e30." + sig, ErrSignature},
	} {
		if _, err := tc.signer.Verify(tc.token); !errors.Is(err, tc.want) {
			t.Errorf("%s: Verify = %v, want %v", name, err, tc.want)
		}
	}
}

func TestResolveTokenExpires(t *testing.T) {
	s := NewSigner("secret")
	now := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	token := s.Sign(testClaims, now)
	now = now.Add(ResolveTTL - time.Hour)
	if _, err := s.Verify(token); err != nil {
		t.Errorf("before the term ends: %v", err)
	}
	now = now.Add(2 * time.Hour)
	if _, err := s.Verify(token); !errors.Is(err, ErrExpired) {
		t.Errorf("after the term: %v, want ErrExpired", err)
	}
}

func TestNoSignerWithoutSecret(t *testing.T) {
	if NewSigner("") != nil {
		t.Error("an empty secret must sign nothing")
	}
}

func firingNotice() Notice {
	return Notice{Payload: Payload{ExternalURL: "http://g", Alerts: []Alert{{Status: "firing", StartsAt: time.Now(), Labels: map[string]string{
		"model_id": "/m/shop", "model": "shop", "entity": "checkout", "commitment": "Checkout", "state": "Unhealthy",
		"azure_model_url": "https://portal.azure.com/#m", "azure_alert_id": "a1", "azure_alert_url": "https://portal.azure.com/#a",
	}}}}}
}

func noticeJSON(n Notice) string {
	b, _ := json.Marshal(AdaptiveMessage(n))
	return string(b)
}

func TestResolveIsInTheDropdownOfTheLastButton(t *testing.T) {
	n := firingNotice()
	if s := noticeJSON(n); strings.Contains(s, "/resolve?c=") {
		t.Errorf("a card without a token has Resolve:\n%s", s)
	}
	n.Resolve = "TOKEN"
	s := noticeJSON(n)
	if !strings.Contains(s, `"url":"http://g/a/azxmod-healthmodels-app/resolve?c=TOKEN"`) || !strings.Contains(s, `"title":"Resolve"`) {
		t.Errorf("card lacks Resolve:\n%s", s)
	}
	// In the menu of the last button (Acknowledge's), not a button of its own
	last := s[strings.Index(s, `"title":"Acknowledge"`):]
	if strings.Index(last, `"title":"Resolve"`) < strings.Index(last, `"menuActions"`) {
		t.Errorf("Resolve is not behind the last button's dropdown:\n%s", last)
	}

	// Also on a resolved card (its details)
	n.Payload.Alerts[0].Status = "resolved"
	if s := noticeJSON(n); !strings.Contains(s, "/resolve?c=TOKEN") {
		t.Errorf("a resolved bot card lacks Resolve:\n%s", s)
	}
}

func TestClosedCards(t *testing.T) {
	n := firingNotice()
	n.Resolve = "TOKEN"
	n.Closed = &Closed{By: "alice", At: time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)}
	s := noticeJSON(n)
	for _, want := range []string{"Checkout closed by alice"} {
		if !strings.Contains(s, want) {
			t.Errorf("closed card lacks %q:\n%s", want, s)
		}
	}
	for _, not := range []string{"/resolve?c=", `"title":"Acknowledge"`, "is unhealthy", `"isVisible":false`} {
		if not == `"isVisible":false` {
			if !strings.Contains(s, not) {
				t.Errorf("a closed card is collapsed like a resolved one")
			}
			continue
		}
		if strings.Contains(s, not) {
			t.Errorf("closed card has %q:\n%s", not, s)
		}
	}

	// Without a record: the short card, no buttons
	o := noticeJSON(Notice{Closed: &Closed{By: "alice", At: time.Now(), NoRecord: true}})
	if !strings.Contains(o, "Closed by alice. Grafana had no record of this card.") || strings.Contains(o, "Action.") {
		t.Errorf("short closed card wrong:\n%s", o)
	}

	if l := ClosedLine("Checkout", "alice"); l.Text != "Checkout  Closed by alice; the alert had stopped" {
		t.Errorf("ClosedLine = %q", l.Text)
	}
}
