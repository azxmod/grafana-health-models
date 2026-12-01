package card

import (
	"encoding/json"
	"strings"
	"testing"
)

// The owner's card has no mode element at any width, in any state: no Owner word and no mode icon.
func TestOwnerCardHasNoMode(t *testing.T) {
	tags := []Tag{{ID: "a", Name: "oncall"}}
	for name, n := range map[string]Notice{
		"firing":   {Payload: Payload{Alerts: []Alert{alert("firing", "Unhealthy")}}, Mode: ModeOwner},
		"mention":  {Payload: Payload{Alerts: []Alert{alert("firing", "Unhealthy")}}, Mode: ModeOwner, Notify: tags},
		"resolved": {Payload: Payload{Alerts: []Alert{alert("resolved", "Unhealthy")}}, Mode: ModeOwner},
	} {
		b, _ := json.Marshal(AdaptiveMessage(n))
		for _, no := range []string{`"text":"Owner"`, `"name":"Person"`, `"name":"PersonAvailable"`, `"name":"Eye"`} {
			if strings.Contains(string(b), no) {
				t.Errorf("%s: an owner card has %s: %s", name, no, b)
			}
		}
	}
}

func bodyOf(n Notice) []any {
	return AdaptiveMessage(n)["attachments"].([]any)[0].(map[string]any)["content"].(map[string]any)["body"].([]any)
}

// The card has no date line; the mentions are at the right end of the cause line (the description), and the header
// has the channel's mode.
func TestMentionIsAtTheRightOfTheCauseAndHeaderTheMode(t *testing.T) {
	a := alert("firing", "Unhealthy")
	a.Labels["owner"] = "Ops *team*"
	p := Payload{Alerts: []Alert{a}, ExternalURL: "http://g:3000"}
	act, _ := json.Marshal(AdaptiveMessage(Notice{Payload: p}))
	if strings.Contains(string(act), "Ops") || strings.Contains(string(act), "shop ·") || strings.Contains(string(act), "Since") || strings.Contains(string(act), "DATE(") {
		t.Errorf("the card names the model or owner, or has a date line: %s", act)
	}
	tagged := bodyOf(Notice{Payload: p, Notify: []Tag{{ID: "dGFn", Name: "oncall"}}})
	row, _ := json.Marshal(tagged[2]) // after the header and the row of badges (narrow)
	if !strings.Contains(string(row), `"horizontalAlignment":"Right"`) || !strings.Contains(string(row), "Checkout is Unhealthy") || !strings.Contains(string(row), "oncall") {
		t.Errorf("the cause row lacks the description or the mention at its right: %s", row)
	}
	if len(tagged) != len(bodyOf(Notice{Payload: p}))+2 {
		t.Errorf("a card with a mention has %d body rows: the narrow and very narrow variants are the two more", len(tagged))
	}
	if strings.Contains(string(act), CopyLabel) {
		t.Errorf("acting card: %s", act)
	}
	cp, _ := json.Marshal(AdaptiveMessage(Notice{Payload: p, Follow: &Following{}}))
	if !strings.Contains(string(cp), CopyLabel) {
		t.Errorf("follow copy: %s", cp)
	}
	own, _ := json.Marshal(AdaptiveMessage(Notice{Payload: p, Mode: ModeOwner}))
	if strings.Contains(string(own), `"text":"Owner"`) {
		t.Errorf("owner card says its mode: %s", own)
	}
}

// A resolved card is one row when collapsed from the standard width: the header, with the mode, the badges and the Details toggle;
// the row under it for very narrow (mode icon and badges), and the hidden details.
func TestResolvedCardHasNoExtraRows(t *testing.T) {
	a := alert("resolved", "Unhealthy")
	a.Labels["owner"] = "Ops"
	for _, mode := range []string{ModeOwner, ModeAssigned} {
		msg := AdaptiveMessage(Notice{Payload: Payload{Alerts: []Alert{a}, ExternalURL: "http://g:3000"}, Mode: mode})
		content := msg["attachments"].([]any)[0].(map[string]any)["content"].(map[string]any)
		if rows := len(content["body"].([]any)); rows != 3 {
			t.Errorf("%s: a resolved card has %d rows, want 3", mode, rows)
		}
		b, _ := json.Marshal(content["body"].([]any)[0])
		if !strings.Contains(string(b), `"id":"showDetails"`) || !strings.Contains(string(b), `"title":"Details"`) || !strings.Contains(string(b), `"title":"Hide details"`) {
			t.Errorf("%s: the header lacks the mode or the Details toggle: %s", mode, b)
		}
	}
}

// More than two tags are under the cause text at the wide widths too, so the text is never squeezed; a card that no
// longer fires has them in its details, in the cause rows the open card had (no "Mentioned:" line), and nothing at the
// right of the collapsed header.
func TestManyMentionsStackUnderTheCause(t *testing.T) {
	p := Payload{Alerts: []Alert{alert("firing", "Unhealthy")}, ExternalURL: "http://g:3000"}
	tags := []Tag{{ID: "a", Name: "oncall"}, {ID: "b", Name: "sre"}, {ID: "c", Name: "app-team"}}
	three, _ := json.Marshal(bodyOf(Notice{Payload: p, Notify: tags})[3:5])
	if strings.Contains(string(three), "horizontalAlignment") || !strings.Contains(string(three), "app-team") {
		t.Errorf("three tags are not stacked under the cause: %s", three)
	}
	rec := Payload{Alerts: []Alert{alert("resolved", "Unhealthy")}, ExternalURL: "http://g:3000"}
	done, _ := json.Marshal(bodyOf(Notice{Payload: rec, Notify: tags[:1]}))
	if strings.Contains(string(done), "Mentioned") || !strings.Contains(string(done), "oncall") || strings.Contains(string(done), "horizontalAlignment") {
		t.Errorf("a recovered card lacks the mention in its details: %s", done)
	}
}

// A resolved card's details start with the cause rows the open card had: the cause as it was while the card fired
// and the tags at its right end (from the standard width), not a "Mentioned:" line; without tags the cause alone.
func TestResolvedDetailsKeepTheCauseAndMentions(t *testing.T) {
	rec := Payload{Alerts: []Alert{alert("resolved", "Unhealthy")}, ExternalURL: "http://g:3000"}
	cause := "Cause: Web frontend"
	with := bodyOf(Notice{Payload: rec, Notify: []Tag{{ID: "a", Name: "oncall"}}, Cause: cause})
	details := with[len(with)-1].(map[string]any)
	if details["id"] != detailsID {
		t.Fatalf("the last row is not the details: %v", details["id"])
	}
	first, _ := json.Marshal(details["items"].([]any)[0])
	if !strings.Contains(string(first), `"text":"`+cause+`"`) || !strings.Contains(string(first), `"horizontalAlignment":"Right"`) || !strings.Contains(string(first), "oncall") {
		t.Errorf("the first details row is not the cause with the tag at its right end: %s", first)
	}
	all, _ := json.Marshal(with)
	if strings.Contains(string(all), "Mentioned") {
		t.Errorf("a Mentioned line is left: %s", all)
	}
	bare, _ := json.Marshal(bodyOf(Notice{Payload: rec, Cause: cause}))
	if !strings.Contains(string(bare), cause) || strings.Contains(string(bare), "<at>") || strings.Contains(string(bare), "Mentioned") {
		t.Errorf("a resolved card without tags: %s", bare)
	}
	// The cause also reaches the email
	m := EmailMessage(Notice{Payload: rec, Cause: cause})
	if !strings.Contains(m.HTML, cause) || !strings.Contains(m.Text, cause) {
		t.Errorf("the resolved email lacks the cause:\n%s", m.Text)
	}
}

// CauseOf is what a firing card says; a resolved notice has none, and its card shows Notice.Cause.
func TestCauseOf(t *testing.T) {
	f := Notice{Payload: Payload{Alerts: []Alert{alert("firing", "Unhealthy")}}, Image: GraphImage{Cause: "Cause: Web frontend"}}
	if got := CauseOf(f); got != "Cause: Web frontend" {
		t.Errorf("CauseOf = %q", got)
	}
	if got := CauseOf(Notice{Payload: Payload{Alerts: []Alert{alert("resolved", "Unhealthy")}}, Cause: "x"}); got != "" {
		t.Errorf("a resolved notice has the cause %q", got)
	}
}
