package changes

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// channelIDPattern is a Teams channel ID: 19:<id>@thread.tacv2 (older ones end in .skype).
var channelIDPattern = regexp.MustCompile(`^19:[^/\s@]+@thread\.(tacv2|skype)$`)

// channelID is the Teams channel ID out of what someone pastes: the ID itself, or the channel's link from
// Teams ("Copy link": https://teams.microsoft.com/l/channel/19%3A…%40thread.tacv2/<name>?groupId=…, also on
// teams.cloud.microsoft), whose path carries the ID URL-encoded. "" is no channel. The page has the same rules
// (src/components/AppConfig/teamsChannel.ts).
func channelID(input string) (string, error) {
	v := strings.TrimSpace(input)
	if v == "" {
		return "", nil
	}
	bad := fmt.Errorf("the Teams channel %q is neither a channel link (in Teams: the channel's ... menu > Copy link) nor a channel ID like 19:…@thread.tacv2", v)
	id := v
	if lower := strings.ToLower(v); strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		u, err := url.Parse(v)
		if err != nil || (!strings.EqualFold(u.Hostname(), "teams.microsoft.com") && !strings.EqualFold(u.Hostname(), "teams.cloud.microsoft")) {
			return "", bad
		}
		parts := strings.Split(strings.Trim(u.EscapedPath(), "/"), "/")
		if len(parts) < 3 || parts[0] != "l" || parts[1] != "channel" {
			return "", bad
		}
		if id, err = url.PathUnescape(parts[2]); err != nil {
			return "", bad
		}
	}
	if !channelIDPattern.MatchString(id) {
		return "", bad
	}
	return id, nil
}

// ValidChannel is the Teams channel ID of a channel override, given as the ID or the channel's link ("": none); an
// error for anything else, or when the Teams bot, the only thing that posts to a channel, isn't set up.
func ValidChannel(c string, hasBot bool) (string, error) {
	id, err := channelID(c)
	if err != nil || id == "" {
		return "", err
	}
	if !hasBot {
		return "", errors.New("a channel for a model needs the Teams bot, which isn't set up in the plugin's settings (a Workflow link posts to its own channel only)")
	}
	return id, nil
}

// slackChannelPattern is a Slack channel ID: C for a public channel, G for a private one (older), then letters and digits.
var slackChannelPattern = regexp.MustCompile(`^[CG][A-Z0-9]{8,}$`)

// slackChannelID is the Slack channel ID out of what someone pastes: the ID itself, or the channel's link from Slack
// ("Copy link": https://<workspace>.slack.com/archives/C0123456789, with a message's /p… after it). "" is no channel. The
// page has the same rules (src/components/AppConfig/slackChannel.ts).
func slackChannelID(input string) (string, error) {
	v := strings.TrimSpace(input)
	if v == "" {
		return "", nil
	}
	bad := fmt.Errorf("the Slack channel %q is neither a channel link (in Slack: the channel's name > Copy > Copy link) nor a channel ID like C0123456789", v)
	id := v
	if lower := strings.ToLower(v); strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		u, err := url.Parse(v)
		if err != nil || !strings.HasSuffix(strings.ToLower(u.Hostname()), ".slack.com") {
			return "", bad
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) < 2 || parts[0] != "archives" {
			return "", bad
		}
		id = parts[1]
	}
	if !slackChannelPattern.MatchString(id) {
		return "", bad
	}
	return id, nil
}
