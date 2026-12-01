package slack

import (
	"errors"
	"net/http"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// explain gives a failed call its reason in words and the team's next step (card.Failure); an error that says nothing
// about the team's settings (a network error) stays as it is. nil stays nil.
func explain(err error) error {
	if err == nil {
		return nil
	}
	var ae *apiError
	if !errors.As(err, &ae) {
		return err
	}
	f := &card.Failure{Err: err}
	switch ae.code {
	case "not_in_channel":
		f.Reason, f.Checkable = "The Slack app isn't in the channel.", true
		f.Next = "In the channel, type /invite and pick the app."
	case "channel_not_found":
		f.Reason, f.Checkable = "Slack has no channel with that ID, or it is a private channel the app isn't in.", true
		f.Next = "Check the channel ID, and /invite the app to a private channel."
	case "is_archived":
		f.Reason, f.Checkable = "The Slack channel is archived.", true
		f.Next = "Pick another channel in your team settings."
	case "invalid_auth", "not_authed", "token_revoked", "token_expired", "account_inactive":
		f.Reason = "Slack refused the bot token."
		f.Next = "Install the app again and put its new bot token in the plugin's settings."
	case "missing_scope":
		f.Reason = "The Slack app lacks a permission" + prefixed(": ", ae.needed) + "."
		f.Next = "Add the scope to the app, reinstall it and put the new bot token in the plugin's settings."
	case "ratelimited":
		f.Reason = "Slack is limiting the app's messages; it tries again."
	case "msg_too_long", "invalid_blocks", "invalid_blocks_format":
		f.Reason = "Slack refused the card's content (" + ae.code + ")."
	default:
		if ae.status == http.StatusTooManyRequests {
			f.Reason = "Slack is limiting the app's messages; it tries again."
		} else {
			f.Reason = "Slack refused the call (" + short(err) + ")."
		}
	}
	return f
}

// short is the error's code or status in a few words, for a sentence.
func short(err error) string {
	var ae *apiError
	if errors.As(err, &ae) {
		if ae.code != "" {
			return ae.code
		}
		return http.StatusText(ae.status)
	}
	return "the call failed"
}

func prefixed(p, s string) string {
	if s == "" {
		return ""
	}
	return p + s
}
