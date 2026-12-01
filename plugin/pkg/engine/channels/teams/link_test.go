package teams

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// The reference a link gives is the one the bot keeps for the card it posted: a conversation "<channel>;messageid=<id>"
// (what the Bot Connector returns for a new thread, and what the fake channel records) and the message ID.
func TestParseLinkIsTheRefTheBotKeeps(t *testing.T) {
	want := func(channel, msg string) card.Ref {
		id, _ := json.Marshal(teamsRef{ConversationID: channel + ";messageid=" + msg, ActivityID: msg})
		return card.Ref{Kind: card.KindTeams, ID: id}
	}
	for name, tc := range map[string]struct {
		link string
		want card.Ref
	}{
		"encoded, as Teams copies it": {"https://teams.microsoft.com/l/message/19%3Aabc-DEF_1%40thread.tacv2/1700000000000?tenantId=t&groupId=g&parentMessageId=1700000000000&teamName=T&channelName=C&createdTime=1700000000000",
			want("19:abc-DEF_1@thread.tacv2", "1700000000000")},
		"not encoded":       {"https://teams.microsoft.com/l/message/19:abc@thread.tacv2/12", want("19:abc@thread.tacv2", "12")},
		"around whitespace": {"  https://teams.microsoft.com/l/message/19%3Aabc%40thread.skype/12  ", want("19:abc@thread.skype", "12")},
		"the new domain":    {"https://teams.cloud.microsoft/l/message/19%3Aabc%40thread.tacv2/12", want("19:abc@thread.tacv2", "12")},
	} {
		got, err := BotChannel{}.ParseLink(tc.link)
		if err != nil || !got.Same(tc.want) {
			t.Errorf("%s: %s, %v; want %s", name, got.ID, err, tc.want.ID)
		}
	}
	// A card of that ref is in its channel (the Locator the page's channel check uses)
	got, _ := BotChannel{}.ParseLink("https://teams.microsoft.com/l/message/19%3Aabc%40thread.tacv2/12")
	if !(BotChannel{}).InTarget(got, "19:abc@thread.tacv2") || (BotChannel{}).InTarget(got, "19:other@thread.tacv2") {
		t.Error("InTarget does not follow the parsed ref")
	}
}

func TestParseLinkRefusesAnythingElse(t *testing.T) {
	for name, link := range map[string]string{
		"empty":               "",
		"words":               "close the card",
		"http":                "http://teams.microsoft.com/l/message/19%3Aabc%40thread.tacv2/12",
		"another host":        "https://teams.microsoft.com.evil.example/l/message/19%3Aabc%40thread.tacv2/12",
		"user info":           "https://x@teams.microsoft.com/l/message/19%3Aabc%40thread.tacv2/12",
		"not a message":       "https://teams.microsoft.com/l/channel/19%3Aabc%40thread.tacv2/General",
		"no message":          "https://teams.microsoft.com/l/message/19%3Aabc%40thread.tacv2",
		"an extra segment":    "https://teams.microsoft.com/l/message/19%3Aabc%40thread.tacv2/12/x",
		"a chat, not channel": "https://teams.microsoft.com/l/message/19%3Aabc_def%40unq.gbl.spaces/12",
		"a bad channel":       "https://teams.microsoft.com/l/message/not-a-channel/12",
		"a bad message ID":    "https://teams.microsoft.com/l/message/19%3Aabc%40thread.tacv2/12ab",
		"a reply":             "https://teams.microsoft.com/l/message/19%3Aabc%40thread.tacv2/13?parentMessageId=12",
		"a bad escape":        "https://teams.microsoft.com/l/message/19%3Aabc%ZZthread.tacv2/12",
	} {
		if ref, err := (BotChannel{}).ParseLink(link); err == nil {
			t.Errorf("%s: parsed as %s, want an error", name, ref.ID)
		} else if strings.TrimSpace(err.Error()) == "" {
			t.Errorf("%s: the error says nothing", name)
		}
	}
}
