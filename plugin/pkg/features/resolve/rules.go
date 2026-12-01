package resolve

import (
	"net/http"

	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// The rules of a resolve request as plain functions: what a page may ask for, and the refusal when it may not. The
// handlers (resource.go, handle.go) read the request and the records, call these, and answer.

// unrecorded is the refusal of a pasted link to a message Grafana has no record of, or nil when the message is in a
// channel an owner set up (owners: the teams that own it; followOnly: it is in a channel that only gets copies).
func unrecorded(owners int, followOnly bool) *reply.Refusal {
	switch {
	case owners == 0 && followOnly:
		return reply.Refuse(http.StatusBadRequest, "This message is in a channel that only gets copies. A copy closes with the card it copies.")
	case owners == 0:
		return reply.Refuse(http.StatusForbidden, "This message is not in a channel any owner has set up.")
	}
	return nil
}

// denied is the refusal of a user who may not resolve: recorded says Grafana has the card's record.
func denied(recorded bool) *reply.Refusal {
	if !recorded {
		return reply.Refuse(http.StatusForbidden, "Grafana has no record of this card, so closing it needs an org Admin or the admin of the team whose channel it is.")
	}
	return reply.Refuse(http.StatusForbidden, "Resolving this card needs a member of its team, or an org Admin.")
}

// possible is whether the action asked for is what the page was offered: Resolve closes a card that Resolve is the
// outcome for, Reconnect takes back one that Reconnect is for. Anything else changed since the page was read.
func possible(action, outcome string) bool {
	return (action == Resolve || action == Reconnect) && action == outcome
}

// resolveOnly is the refusal of an alert's Resolve form that asks for anything but Resolve.
func resolveOnly(action string) *reply.Refusal {
	if action != Resolve {
		return reply.Refuse(http.StatusBadRequest, "Invalid form: no action.")
	}
	return nil
}
