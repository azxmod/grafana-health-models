package resolve

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
)

// handle calls the handle resource as the user: GET with a query, or POST with a form.
func (x fixture) handle(role, login, method, query string, form url.Values) (int, handleState, string) {
	var r *http.Request
	if method == http.MethodPost {
		r = httptest.NewRequest(method, "/handle", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("X-Grafana-Org-Id", "1")
	} else {
		r = httptest.NewRequest(method, "/handle"+query, nil)
	}
	r = r.WithContext(backend.WithUser(r.Context(), &backend.User{Login: login, Role: role}))
	w := httptest.NewRecorder()
	x.r.HandleAlert(w, r)
	var s handleState
	_ = json.Unmarshal(w.Body.Bytes(), &s)
	return w.Code, s, w.Body.String()
}

// muteKey is the Mute key of the one open alert's team.
func (x fixture) muteKey(t *testing.T) string {
	t.Helper()
	open := x.n.Records().OpenAlerts()
	if len(open) != 1 {
		t.Fatalf("open alerts: %+v", open)
	}
	return open[0].Teams[0].MuteKey
}

func TestHandleListsTheAlertsWithAnOpenCard(t *testing.T) {
	x := newFixture(t, "")
	list := func() []handleItem {
		t.Helper()
		code, _, body := x.handle("Viewer", "viewer", http.MethodGet, "", nil)
		var items []handleItem
		if code != http.StatusOK || json.Unmarshal([]byte(body), &items) != nil {
			t.Fatalf("list: %d %s", code, body)
		}
		return items
	}
	if got := list(); len(got) != 0 || !strings.HasPrefix(strings.TrimSpace(func() string { _, _, b := x.handle("Viewer", "viewer", http.MethodGet, "", nil); return b }()), "[") {
		t.Errorf("list without cards: %+v", got)
	}
	x.send(t, firing)
	got := list()
	if len(got) != 1 || got[0].ModelID != notifytest.ShopID || got[0].Entity != "checkout" || got[0].Card != x.muteKey(t) {
		t.Errorf("list = %+v", got)
	}
	x.send(t, resolved)
	if got := list(); len(got) != 0 {
		t.Errorf("list after the resolve: %+v", got)
	}
}

func TestHandleAlertFactsAndRights(t *testing.T) {
	x := newFixture(t, "")
	// As in Grafana, the team admin is a member of the team too
	x.r = New(x.n, func(ctx context.Context, u *backend.User, team string) (bool, error) {
		if u != nil && u.Login == "teamadmin" && team == "7" {
			return true, nil
		}
		return mayMembers(ctx, u, team)
	}, teamAdmins, x.am.Fired)
	x.send(t, firing)
	key := x.muteKey(t)

	if code, _, _ := x.handle("Admin", "admin", http.MethodGet, "?card=0000", nil); code != http.StatusNotFound {
		t.Errorf("unknown card: %d, want 404", code)
	}
	// Facts for everyone; what each may do differs
	for _, c := range []struct {
		name, role, login   string
		canMute, canResolve bool
	}{
		{"viewer", "Viewer", "viewer", false, false},
		{"member of the team", "Editor", "member", true, false},
		{"team admin", "Editor", "teamadmin", true, true},
		{"org Admin", "Admin", "admin", true, true},
	} {
		code, s, body := x.handle(c.role, c.login, http.MethodGet, "?card="+key, nil)
		if code != http.StatusOK || s.Commitment != "Checkout" || s.Model != "shop" || s.Severity != "Sev1" || s.State != "Unhealthy" ||
			s.Fired == 0 || len(s.Teams) != 1 || s.Teams[0].Card != key {
			t.Fatalf("%s: %d %s", c.name, code, body)
		}
		if s.CanMute != c.canMute || s.CanResolve != c.canResolve {
			t.Errorf("%s: canMute %v canResolve %v, want %v and %v", c.name, s.CanMute, s.CanResolve, c.canMute, c.canResolve)
		}
		// The team's own canMute follows the alert's: a member of the card's team mutes
		if got := s.Teams[0].CanMute; got != (c.canMute) {
			t.Errorf("%s: the team's canMute = %v", c.name, got)
		}
	}
}

func TestHandleResolveClosesTheCardWithItsReason(t *testing.T) {
	x := newFixture(t, "")
	x.send(t, firing)
	key := x.muteKey(t)
	form := func(extra ...string) url.Values {
		v := url.Values{"card": {key}, "action": {"resolve"}}
		for i := 0; i+1 < len(extra); i += 2 {
			v.Set(extra[i], extra[i+1])
		}
		return v
	}
	// A plain member, and a Viewer, may not
	for _, who := range [][2]string{{"Editor", "member"}, {"Viewer", "viewer"}} {
		if code, _, body := x.handle(who[0], who[1], http.MethodPost, "", form()); code != http.StatusForbidden ||
			!strings.Contains(body, "needs an admin") {
			t.Errorf("%s resolves: %d %s, want 403", who[1], code, body)
		}
	}
	if len(x.n.Records().OpenAlerts()) != 1 {
		t.Fatal("a refused resolve closed the card")
	}
	// Another action, or none, is refused
	if code, _, _ := x.handle("Admin", "admin", http.MethodPost, "", form("action", "nope")); code != http.StatusBadRequest {
		t.Errorf("unknown action: %d, want 400", code)
	}
	// A form without the frontend's header is refused
	r := httptest.NewRequest(http.MethodPost, "/handle", strings.NewReader(form().Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r = r.WithContext(backend.WithUser(r.Context(), &backend.User{Login: "admin", Role: "Admin"}))
	w := httptest.NewRecorder()
	x.r.HandleAlert(w, r)
	if w.Code != http.StatusForbidden {
		t.Errorf("cross-site form: %d, want 403", w.Code)
	}

	// The team's admin resolves it, with a reason that the card and the thread show
	code, s, body := x.handle("Editor", "teamadmin", http.MethodPost, "", form("reason", "  Resolved manually: rolled back "))
	if code != http.StatusOK || s.Message == "" || s.Warning != "" {
		t.Fatalf("resolve: %d %s", code, body)
	}
	if open := x.n.Records().OpenAlerts(); len(open) != 0 {
		t.Errorf("open after the resolve: %+v", open)
	}
	card := notifytest.LastUpdate(t, x.bot)
	if !strings.Contains(card, "closed by teamadmin") || !strings.Contains(card, "rolled back") || strings.Contains(card, "Resolved manually:") {
		t.Errorf("the closed card lacks who and why:\n%s", card)
	}
	if n := len(x.bot.Replies); n != 1 || !strings.Contains(string(mustJSON(t, x.bot.Replies[0])), "Resolved manually by teamadmin: rolled back") {
		t.Errorf("thread replies = %d: %v", n, x.bot.Replies)
	}
	// The card is gone from the alerts that can be handled
	if code, _, _ := x.handle("Admin", "admin", http.MethodGet, "?card="+key, nil); code != http.StatusNotFound {
		t.Errorf("a closed alert: %d, want 404", code)
	}
}

// An org Admin resolves without a reason, and the thread says only who.
func TestHandleResolveByAnOrgAdminWithoutAReason(t *testing.T) {
	x := newFixture(t, "")
	x.send(t, firing)
	code, _, body := x.handle("Admin", "admin", http.MethodPost, "", url.Values{"card": {x.muteKey(t)}, "action": {"resolve"}})
	if code != http.StatusOK {
		t.Fatalf("resolve: %d %s", code, body)
	}
	if n := len(x.bot.Replies); n != 1 || !strings.Contains(string(mustJSON(t, x.bot.Replies[0])), "Resolved manually by admin") ||
		strings.Contains(string(mustJSON(t, x.bot.Replies[0])), "Resolved manually by admin:") {
		t.Errorf("replies: %v", x.bot.Replies)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
