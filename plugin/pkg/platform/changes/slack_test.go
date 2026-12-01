package changes

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

func TestSlackChannelID(t *testing.T) {
	for in, want := range map[string]string{
		"":              "",
		" C0123456789 ": "C0123456789",
		"https://acme.slack.com/archives/C0123456789":                   "C0123456789",
		"https://acme.slack.com/archives/G0123456789/p1700000000000000": "G0123456789",
	} {
		if got, err := slackChannelID(in); err != nil || got != want {
			t.Errorf("%q: %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"general", "c0123456789", "C01", "https://example.com/archives/C0123456789", "https://acme.slack.com/messages/C0123456789"} {
		if got, err := slackChannelID(in); err == nil {
			t.Errorf("%q accepted as %q", in, got)
		}
	}
}

func TestMentionsKeepTheirChat(t *testing.T) {
	rules := map[string]string{"Unhealthy": card.MentionOnce}
	out, err := cleanMentions([]card.Mention{
		{Tag: "S0X", Name: "oncall", Rules: rules},
		{Chat: card.ChatSlack, Tag: "S0X", Name: "@oncall", Rules: rules},
		{Chat: card.ChatSlack, Tag: "S0X", Name: "@oncall", Rules: rules},
	})
	if err != nil || len(out) != 2 || out[1].Chat != card.ChatSlack {
		t.Errorf("%+v, %v", out, err)
	}
	if _, err := cleanMentions([]card.Mention{{Chat: "irc", Tag: "x", Name: "n", Rules: rules}}); err == nil {
		t.Error("a mention in an unknown chat is accepted")
	}
	rules2 := map[string]string{"Unhealthy": card.MentionOnce}
	for _, tag := range []string{"S1><!channel", "s0sre", "S0 SRE", "U012"} {
		if _, err := cleanMentions([]card.Mention{{Chat: card.ChatSlack, Tag: tag, Name: "@x", Rules: rules2}}); err == nil {
			t.Errorf("the Slack group ID %q is accepted", tag)
		}
	}
	if SameMentions(out[:1], out[1:]) {
		t.Error("a Teams tag and a Slack group with the same ID are the same mention")
	}
}
