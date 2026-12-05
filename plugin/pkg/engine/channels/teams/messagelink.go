package teams

import (
	"net/url"
)

// messageLink is the link of the thread a post started, the "Copy link" of its first message
// (https://learn.microsoft.com/microsoftteams/platform/concepts/build-and-test/deep-link-teams#deep-link-to-navigate-to-channel-conversation):
// the channel and the message ID in the path, the tenant, the channel's team (group, when known) and the message again
// as its own parent, which is how a message that starts a thread is named. ParseLink reads the same shape back.
// channel "" is the bot's default channel; "" when the post has no message ID to name.
func (b *Bot) messageLink(channel string, ref teamsRef, group string) string {
	if channel == "" {
		channel = b.channelID
	}
	if channel == "" || ref.ActivityID == "" {
		return ""
	}
	q := url.Values{}
	q.Set("tenantId", b.channelTenant())
	if group != "" {
		q.Set("groupId", group)
	}
	q.Set("parentMessageId", ref.ActivityID)
	return "https://teams.microsoft.com/l/message/" + url.PathEscape(channel) + "/" + url.PathEscape(ref.ActivityID) + "?" + q.Encode()
}
