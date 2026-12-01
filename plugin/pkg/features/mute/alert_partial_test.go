package mute

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// A member of a team that only got the Following copy may not mute the alert.
func TestAlertMuteNeedsAMemberOfAnActingTeam(t *testing.T) {
	x, _ := alertFixture(t)
	key := x.n.Records().OpenAlerts()[0].Teams[0].MuteKey
	if w := x.alertPost("followmember", "Editor", url.Values{"card": {key}, "action": {"mute"}, "for": {"1h"}}); w.Code != http.StatusForbidden {
		t.Errorf("followmember mutes the alert: %d %s, want 403", w.Code, w.Body.String())
	}
	for _, tm := range x.n.Records().OpenAlerts()[0].Teams {
		if _, ok := x.n.Records().MuteOf(tm.Group, time.Now()); ok {
			t.Errorf("team %s was muted by a refused request", tm.Team)
		}
	}
}

// A mute a team set before is not overwritten by the alert's mute, which sets the rest; an unmute from a drawer that
// showed another mute is refused (409) and changes nothing.
func TestAlertMuteKeepsWhatIsMutedAndRefusesAStaleUnmute(t *testing.T) {
	x, _ := alertFixture(t)
	a := x.n.Records().OpenAlerts()[0]
	key := a.Teams[0].MuteKey
	own := records.Mute{Muted: card.Muted{By: "team admin", Reason: "own mute", Until: time.Now().Add(2 * time.Hour)}, At: time.Now().UTC(), Commitment: "Checkout"}
	if err := x.m.Set(t.Context(), a.Teams[0].Group, &own); err != nil {
		t.Fatal(err)
	}
	if w := x.alertPost("admin", "Admin", url.Values{"card": {key}, "action": {"mute"}, "for": {"1h"}, "reason": {"all"}}); w.Code != http.StatusOK {
		t.Fatalf("mute: %d %s", w.Code, w.Body.String())
	}
	if m, ok := x.n.Records().MuteOf(a.Teams[0].Group, time.Now()); !ok || m.Reason != "own mute" || m.By != "team admin" {
		t.Errorf("the team's own mute was overwritten: %+v %v", m, ok)
	}
	if m, ok := x.n.Records().MuteOf(a.Teams[1].Group, time.Now()); !ok || m.Reason != "all" || m.By != "admin" {
		t.Errorf("the other team's mute: %+v %v", m, ok)
	}

	// An unmute that saw a mute from another time changes nothing
	w := x.alertPost("admin", "Admin", url.Values{"card": {key}, "action": {"unmute"}, "seen": {"2000-01-01T00:00:00Z"}})
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"mutedTeams":2`) {
		t.Errorf("stale unmute: %d %s, want 409 with the muted teams", w.Code, w.Body.String())
	}
	for _, tm := range a.Teams {
		if _, ok := x.n.Records().MuteOf(tm.Group, time.Now()); !ok {
			t.Errorf("a stale unmute ended team %s's mute", tm.Team)
		}
	}
	// With what it showed, it ends both
	seen := own.At.UTC().Format(time.RFC3339Nano)
	if w := x.alertPost("admin", "Admin", url.Values{"card": {key}, "action": {"unmute"}, "seen": {seen}}); w.Code != http.StatusOK {
		t.Errorf("unmute: %d %s", w.Code, w.Body.String())
	}
	for _, tm := range a.Teams {
		if _, ok := x.n.Records().MuteOf(tm.Group, time.Now()); ok {
			t.Errorf("team %s is still muted", tm.Team)
		}
	}
}
