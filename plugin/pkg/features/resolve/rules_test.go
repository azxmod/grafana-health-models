package resolve

import (
	"net/http"
	"strings"
	"testing"
)

func TestUnrecorded(t *testing.T) {
	for name, c := range map[string]struct {
		owners     int
		followOnly bool
		status     int
		text       string
	}{
		"owned":       {1, false, 0, ""},
		"owned, copy": {2, true, 0, ""},
		"copies only": {0, true, http.StatusBadRequest, "only gets copies"},
		"nobody":      {0, false, http.StatusForbidden, "any owner"},
	} {
		r := unrecorded(c.owners, c.followOnly)
		if c.status == 0 {
			if r != nil {
				t.Errorf("%s: %v", name, r)
			}
			continue
		}
		if r == nil || r.Status != c.status || !strings.Contains(r.Msg, c.text) {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

func TestDenied(t *testing.T) {
	if r := denied(false); r.Status != http.StatusForbidden || !strings.Contains(r.Msg, "no record") {
		t.Errorf("%+v", r)
	}
	if r := denied(true); r.Status != http.StatusForbidden || !strings.Contains(r.Msg, "member of its team") {
		t.Errorf("%+v", r)
	}
}

func TestPossible(t *testing.T) {
	for _, c := range []struct {
		action, outcome string
		want            bool
	}{
		{Resolve, Resolve, true},
		{Reconnect, Reconnect, true},
		{Resolve, Reconnect, false},
		{Reconnect, Keep, false},
		{"", "", false},
		{Keep, Keep, false},
	} {
		if got := possible(c.action, c.outcome); got != c.want {
			t.Errorf("%q %q: %v", c.action, c.outcome, got)
		}
	}
}

func TestResolveOnly(t *testing.T) {
	if resolveOnly(Resolve) != nil {
		t.Error("resolve is fine")
	}
	if r := resolveOnly("mute"); r == nil || r.Status != http.StatusBadRequest {
		t.Errorf("%+v", r)
	}
}
