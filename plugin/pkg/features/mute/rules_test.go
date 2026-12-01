package mute

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestMuteLength(t *testing.T) {
	for name, c := range map[string]struct {
		forKey    string
		recovered bool
		want      time.Duration
		refused   bool
	}{
		"one hour":                  {"1h", false, time.Hour, false},
		"a day":                     {"24h", true, 24 * time.Hour, false},
		"until it recovers":         {"recovered", false, 0, false},
		"recovered has no recovery": {"recovered", true, 0, true},
		"unknown":                   {"2h", false, 0, true},
		"empty":                     {"", false, 0, true},
	} {
		d, r := muteLength(c.forKey, c.recovered)
		if (r != nil) != c.refused || d != c.want {
			t.Errorf("%s: %v %v", name, d, r)
		}
		if r != nil && r.Status != http.StatusBadRequest {
			t.Errorf("%s: status %d", name, r.Status)
		}
	}
}

func TestMuteAction(t *testing.T) {
	for in, ok := range map[string]bool{"mute": true, "unmute": true, "": false, "delete": false} {
		got, r := muteAction(in)
		if (r == nil) != ok || (ok && got != in) {
			t.Errorf("%q: %q %v", in, got, r)
		}
	}
}

func TestNewMute(t *testing.T) {
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	m := newMute("ann", "  "+strings.Repeat("x", 300)+" ", 4*time.Hour, now, "checkout", "m1")
	if len(m.Reason) != 200 || m.By != "ann" || !m.Until.Equal(now.Add(4*time.Hour)) || m.Commitment != "checkout" || m.Model != "m1" {
		t.Errorf("%+v", m)
	}
	if m := newMute("ann", "", 0, now, "c", "m"); !m.Until.IsZero() {
		t.Errorf("until recovered has no end: %+v", m)
	}
}
