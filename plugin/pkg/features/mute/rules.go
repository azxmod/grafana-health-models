package mute

import (
	"net/http"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// The rules of a mute request as plain functions: what the form asks, and the mute or the refusal it makes. The
// handlers (resource.go, alert.go) read the request and the records, call these, and answer.

const (
	actionMute   = "mute"
	actionUnmute = "unmute"
)

// durations are the Mute page's choices; "recovered" lasts until the card resolves.
var durations = map[string]time.Duration{"1h": time.Hour, "4h": 4 * time.Hour, "24h": 24 * time.Hour, "recovered": 0}

// muteAction is the form's action, mute or unmute.
func muteAction(action string) (string, *reply.Refusal) {
	if action != actionMute && action != actionUnmute {
		return "", reply.Refuse(http.StatusBadRequest, "Invalid form: no action.")
	}
	return action, nil
}

// muteLength is how long the form's "for" mutes (0: until the card recovers). A card that has recovered has no
// recovery to wait for.
func muteLength(forKey string, recovered bool) (time.Duration, *reply.Refusal) {
	d, ok := durations[forKey]
	if !ok || (d == 0 && recovered) {
		return 0, reply.Refuse(http.StatusBadRequest, "Choose how long: 1 h, 4 h, 24 h or until it recovers.")
	}
	return d, nil
}

// newMute is the mute of a commitment, set by `by` at now for d (0: until it recovers); reason is trimmed and clipped.
func newMute(by, reason string, d time.Duration, now time.Time, commitment, model string) records.Mute {
	m := records.Mute{Muted: card.Muted{By: by, Reason: notify.Clip(strings.TrimSpace(reason), 200)},
		At: now.UTC(), Commitment: commitment, Model: model}
	if d > 0 {
		m.Until = now.Add(d).UTC()
	}
	return m
}
