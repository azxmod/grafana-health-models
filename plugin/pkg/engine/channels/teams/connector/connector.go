// Package connector holds what the Teams bot (pkg/engine/channels/teams) and the fake Bot Connector (pkg/engine/channels/teams/teamsfake)
// share: the REST paths and the JSON bodies of the three calls the bot makes. A change to one is a compile error
// in the other.
//
// Must not import: anything of this module.
package connector

import (
	"encoding/json"
	"net/url"
	"strings"
)

// Conversations is the path (below the service URL) that starts a conversation: a new thread in a channel.
const Conversations = "v3/conversations"

// ActivityPath is the path of one activity in a conversation (update: PUT; reply: POST).
func ActivityPath(conversation, activity string) string {
	return Conversations + "/" + url.PathEscape(conversation) + "/activities/" + url.PathEscape(activity)
}

// MembersPath and PagedMembersPath are the paths of a conversation's members (GET): the bot's check that a channel
// would take a card. Teams answers the paged one 502 for a shared channel, and the plain one 200.
func MembersPath(conversation string) string {
	return Conversations + "/" + url.PathEscape(conversation) + "/members"
}

func PagedMembersPath(conversation string) string {
	return Conversations + "/" + url.PathEscape(conversation) + "/pagedmembers?pageSize=50"
}

// ParsePath reads a request's escaped path, whatever prefix the service URL has: the start of a conversation
// (isConversations), or an activity in one (isActivity, with the conversation's and the activity's IDs).
func ParsePath(escapedPath string) (conversation, activity string, isActivity, isConversations bool) {
	i := strings.Index(escapedPath, "/"+Conversations)
	if i < 0 {
		return "", "", false, false
	}
	rest := strings.Trim(escapedPath[i+len("/"+Conversations):], "/")
	if rest == "" {
		return "", "", false, true
	}
	parts := strings.Split(rest, "/")
	if len(parts) != 3 || parts[1] != "activities" {
		return "", "", false, false
	}
	c, err1 := url.PathUnescape(parts[0])
	a, err2 := url.PathUnescape(parts[2])
	if err1 != nil || err2 != nil || c == "" || a == "" {
		return "", "", false, false
	}
	return c, a, true, false
}

// Account is a bot or a channel: an ID.
type Account struct {
	ID string `json:"id"`
}

// ChannelData says where a conversation starts: the Teams channel and tenant.
type ChannelData struct {
	Channel Account `json:"channel"`
	Tenant  Account `json:"tenant"`
}

// ConversationParameters is the body of "Create conversation" (POST Conversations): a message with its card
// (Activity) starting a thread in a channel.
type ConversationParameters struct {
	IsGroup     bool            `json:"isGroup"`
	Activity    json.RawMessage `json:"activity"`
	Bot         Account         `json:"bot"`
	ChannelData ChannelData     `json:"channelData"`
	TenantID    string          `json:"tenantId"`
}

// ResourceResponse is what creating a conversation (ID: the conversation, ActivityID: its first message) and
// replying (ID: the reply) answer; updating answers an ID too, which the bot ignores.
type ResourceResponse struct {
	ID         string `json:"id"`
	ActivityID string `json:"activityId,omitempty"`
}

// Channel is the channel the conversation starts in.
func (p ConversationParameters) Channel() string { return p.ChannelData.Channel.ID }
