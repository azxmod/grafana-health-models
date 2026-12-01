package reply

import (
	"fmt"
	"net/http"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
)

// ConflictBody is the 409 of a stale save (docs/contributing/design/state-layout.md).
type ConflictBody struct {
	Message  string   `json:"message"`
	Conflict Conflict `json:"conflict"`
}

// Conflict is the document as it is now.
type Conflict struct {
	// Rev is the revision of the document now
	Rev int64 `json:"rev"`
	// LastChange is who changed it last
	LastChange *ownership.Change `json:"lastChange,omitempty"`
	// Current is the page's resource as GET answers it now
	Current any `json:"current"`
}

// SendConflict answers a stale save (409) with the document as it is now.
func SendConflict(w http.ResponseWriter, what string, rev int64, last *ownership.Change, current any, now time.Time) {
	msg := fmt.Sprintf("Not saved: %s was changed since you opened it.", what)
	if last != nil {
		msg = fmt.Sprintf("Not saved: %s was changed by %s %s (%s) since you opened it.", what, last.By, Ago(last.At, now), last.What)
	}
	SendJSON(w, http.StatusConflict, ConflictBody{Message: msg + " The page shows what they saved; make your change again.",
		Conflict: Conflict{Rev: rev, LastChange: last, Current: current}})
}

// Ago says how long before now a time was, for a person: "just now", "3 minutes ago", "at 14:05".
func Ago(t, now time.Time) string {
	switch d := now.Sub(t); {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		n := int(d / time.Minute)
		if n == 1 {
			return "1 minute ago"
		}
		return fmt.Sprintf("%d minutes ago", n)
	case d < 24*time.Hour:
		return "at " + t.Local().Format("15:04")
	}
	return "on " + t.Local().Format("2 Jan")
}
