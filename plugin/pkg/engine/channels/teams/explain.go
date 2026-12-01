package teams

import (
	"errors"
	"net/http"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// signInError is a failed token request: the bot can't sign in to Entra (an expired secret, a wrong app ID or
// tenant).
type signInError struct{ err error }

func (e signInError) Error() string { return e.err.Error() }
func (e signInError) Unwrap() error { return e.err }

// explain gives the bot's error a reason in plain words (card.Failure): what the person who set the team up can fix.
// Errors it has no words for pass unchanged.
func explain(err error) error {
	if err == nil {
		return nil
	}
	var si signInError
	var be *botError
	switch {
	case errors.As(err, &si):
		return &card.Failure{Reason: "The bot can't sign in (see Configuration > Connections)",
			Next: "Contact your Grafana admin: the Teams bot can't sign in.", Checkable: true, Err: err}
	case errors.As(err, &be) && be.status == http.StatusForbidden && strings.Contains(be.msg, "BotNotInConversationRoster"):
		return &card.Failure{Reason: "The AzX Health Models app isn't in this team or channel: add it in Teams, then post a test card",
			Next: "Add the AzX Health Models app to the team in Teams again, then send a test card from your team settings.", Checkable: true, Err: err}
	case errors.As(err, &be) && be.status == http.StatusForbidden && strings.Contains(be.msg, "BotDisabledByAdmin"):
		return &card.Failure{Reason: "Your organization blocked the AzX Health Models app in Teams",
			Next: "Contact your Microsoft Teams admin: the AzX Health Models app is blocked.", Checkable: true, Err: err}
	case errors.As(err, &be) && (be.status == http.StatusNotFound || be.status == http.StatusBadRequest && mentionsChannel(be.answer)):
		return &card.Failure{Reason: "The channel wasn't found: check the channel ID",
			Next: "Paste the channel's link in your team settings again; if the channel was deleted, use another one.", Checkable: true, Err: err}
	}
	return err
}

func mentionsChannel(msg string) bool {
	m := strings.ToLower(msg)
	return strings.Contains(m, "conversation") || strings.Contains(m, "channel")
}
