package teams

import (
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// channelID is a Teams channel's conversation ID; messageID the numeric ID of a message in it.
var (
	channelID = regexp.MustCompile(`^19:[A-Za-z0-9_-]+@thread\.(tacv2|skype)$`)
	messageID = regexp.MustCompile(`^[0-9]{1,20}$`)
)

// ParseLink is the reference of the card a Teams message link points at ("Copy link" on a message:
// https://teams.microsoft.com/l/message/<channel ID>/<message ID>?…), as the bot stores it for a card it posted: the
// card starts a thread, so the message is the thread's root, its conversation is "<channel ID>;messageid=<message ID>"
// and its activity the message ID. Strict: https, a Teams host, exactly that path, a channel ID and a numeric message
// ID, and no link to a reply (a parentMessageId other than the message's own). card.Linker.
func (BotChannel) ParseLink(link string) (card.Ref, error) {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil || u.Scheme != "https" || u.User != nil || (u.Host != "teams.microsoft.com" && u.Host != "teams.cloud.microsoft") {
		return card.Ref{}, errors.New("not a Teams message link (https://teams.microsoft.com/l/message/…)")
	}
	parts := strings.Split(strings.TrimPrefix(u.EscapedPath(), "/"), "/")
	if len(parts) != 4 || parts[0] != "l" || parts[1] != "message" {
		return card.Ref{}, errors.New("not a Teams message link (https://teams.microsoft.com/l/message/<channel>/<message>)")
	}
	channel, err := url.PathUnescape(parts[2])
	if err != nil || !channelID.MatchString(channel) {
		return card.Ref{}, errors.New("the link's channel is not a Teams channel")
	}
	msg, err := url.PathUnescape(parts[3])
	if err != nil || !messageID.MatchString(msg) {
		return card.Ref{}, errors.New("the link's message ID is not a message ID")
	}
	if parent := u.Query().Get("parentMessageId"); parent != "" && parent != msg {
		return card.Ref{}, errors.New("the link is to a reply; use the link of the card itself, the first message of its thread")
	}
	id, _ := json.Marshal(teamsRef{ConversationID: channel + ";messageid=" + msg, ActivityID: msg})
	return card.Ref{Kind: card.KindTeams, ID: id}, nil
}
