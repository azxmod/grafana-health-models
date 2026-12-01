package card

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestDue(t *testing.T) {
	ms := []Mention{
		{Tag: "a", Name: "oncall", Rules: map[string]string{"Unhealthy": MentionOnce}},
		{Tag: "b", Name: "app", Rules: map[string]string{"Degraded": MentionEvery, "Unhealthy": MentionEvery}},
		{Tag: "c", Name: "off"},
	}
	names := func(tags []Tag) string {
		var o []string
		for _, x := range tags {
			o = append(o, x.Name)
		}
		return strings.Join(o, ",")
	}
	tags, told := Due(ms, "Unhealthy", nil)
	if names(tags) != "oncall,app" || len(told) != 1 {
		t.Fatalf("first Unhealthy: %v %v", tags, told)
	}
	// Once is told once; Every each time; a state without a rule says nothing
	if tags, told = Due(ms, "Unhealthy", told); names(tags) != "app" || len(told) != 1 {
		t.Errorf("second Unhealthy: %v %v", tags, told)
	}
	if tags, _ = Due(ms, "Degraded", told); names(tags) != "app" {
		t.Errorf("Degraded: %v", tags)
	}
	if tags, _ = Due(ms, "Healthy", told); len(tags) != 0 {
		t.Errorf("Healthy: %v", tags)
	}
	// At most MaxTags in one message
	var many []Mention
	for i := 0; i < 15; i++ {
		many = append(many, Mention{Tag: string(rune('a' + i)), Name: "t", Rules: map[string]string{"Unhealthy": MentionEvery}})
	}
	if tags, _ = Due(many, "Unhealthy", nil); len(tags) != MaxTags {
		t.Errorf("%d tags", len(tags))
	}
}

// A tag is a text with <at> and a mention entity of type tag, in the post and in the reply; none without tags.
// Every message carries a plain-text summary, which Teams shows in its Activity feed and toasts instead of "Card".
func TestMessagesHaveSummaries(t *testing.T) {
	n := Notice{Payload: Payload{Alerts: []Alert{alert("firing", "Unhealthy")}}}
	if got, want := AdaptiveMessage(n)["summary"], noticeState(n).heading; got == "" || got != want {
		t.Errorf("card summary %q, want %q", got, want)
	}
	lines := []ThreadLine{{Text: "Payment gateway  Unhealthy"}, {Text: "Checkout  Unhealthy"}}
	if got, want := ThreadSummary(lines), "Payment gateway Unhealthy · Checkout Unhealthy"; got != want {
		t.Errorf("thread summary %q, want %q", got, want)
	}
	if got := AdaptiveThread(lines, time.Now(), nil)["summary"]; got != ThreadSummary(lines) {
		t.Errorf("reply summary %q", got)
	}
	if got := closedMessage("Closed by admin")["summary"]; got != "Closed by admin" {
		t.Errorf("closed summary %q", got)
	}
}

func TestMentionsInTheMessages(t *testing.T) {
	tags := []Tag{{ID: "dGFn", Name: "oncall"}}
	post, _ := json.Marshal(AdaptiveMessage(Notice{Payload: Payload{Alerts: []Alert{alert("firing", "Unhealthy")}}, Notify: tags}))
	reply, _ := json.Marshal(AdaptiveThread([]ThreadLine{{Text: "Checkout  Unhealthy"}}, time.Now(), tags))
	for name, b := range map[string]string{"post": string(post), "reply": string(reply)} {
		for _, want := range []string{`"text":"\u003cat\u003eoncall\u003c/at\u003e"`, `"mentioned":{"id":"dGFn","name":"oncall","type":"tag"}`, `"type":"mention"`} {
			if !strings.Contains(b, want) {
				t.Errorf("%s lacks %s:\n%s", name, want, b)
			}
		}
	}
	plain, _ := json.Marshal(AdaptiveMessage(Notice{Payload: Payload{Alerts: []Alert{alert("firing", "Unhealthy")}}}))
	if strings.Contains(string(plain), "entities") {
		t.Error("a card without tags has entities")
	}
}
