package timeline

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// A channel's error text is for Editors and Admins, as Diagnostics' integrations are: a Viewer sees the row, not the error.
func TestViewersDoNotSeeTheDeliveryError(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	tl := &Timeline{Store: s}
	fired := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	e := alertevents.Event{Model: "m", Entity: "checkout", Fired: fired, At: fired, Kind: alertevents.DeliveryFailed, Actor: "plugin", Team: "1",
		Detail: map[string]any{"channel": "teams", "error": "the bot was removed from the team"}}
	if err := s.Record(ctx, e); err != nil {
		t.Fatal(err)
	}
	target := "/timeline?" + url.Values{"model": {"m"}, "entity": {"checkout"}, "fired": {strconv.FormatInt(fired.UnixMilli(), 10)}}.Encode()
	as := func(role string) Answer {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, target, nil).WithContext(backend.WithUser(ctx, &backend.User{Login: "u", Role: role}))
		tl.HandleTimeline(w, r)
		return answer(t, w)
	}
	for role, sees := range map[string]bool{"Viewer": false, "Editor": true, "Admin": true} {
		got := as(role)
		if len(got.Events) != 1 || got.Events[0].Kind != "delivery_failed" || got.Events[0].Detail["channel"] != "teams" {
			t.Fatalf("%s: %+v", role, got.Events)
		}
		if _, has := got.Events[0].Detail["error"]; has != sees {
			t.Errorf("%s sees the error: %v, want %v", role, has, sees)
		}
	}
}

// Acknowledging is for Editors and Admins, from Grafana's pages.
func TestAcknowledgedIsForEditorsFromGrafana(t *testing.T) {
	tl := &Timeline{Store: testStore(t), N: (*notify.Notifier)(nil)}
	post := func(role string, header bool) int {
		r := httptest.NewRequest(http.MethodPost, "/timeline/acknowledged", strings.NewReader("alert=a1"))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if header {
			r.Header.Set(reply.OrgHeader, "1")
		}
		w := httptest.NewRecorder()
		tl.HandleAcknowledged(w, r.WithContext(backend.WithUser(context.Background(), &backend.User{Login: "u", Role: role})))
		return w.Code
	}
	if code := post("Viewer", true); code != http.StatusForbidden {
		t.Errorf("a Viewer: %d", code)
	}
	if code := post("Editor", false); code != http.StatusForbidden {
		t.Errorf("not from Grafana's pages: %d", code)
	}
}
